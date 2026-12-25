// Package prismart is the runtime of the Prisma clients gode compiles: it
// runs a model's queries (findMany, create, ...), with their where,
// select, include and orderBy, raw SQL and transactions, on PostgreSQL
// through database/sql and lib/pq, as Prisma's query engine does, and
// gives the rows as the JSON of what Prisma returns. The generator
// copies this file into the program (without the package clause), so its
// names start with godeP.
package prismart

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lib/pq"
)

// The schema, as the compiler writes it (internal/prisma's JSON).
type godePSchema struct {
	Provider string        `json:"provider"`
	URLEnv   string        `json:"urlEnv"`
	URL      string        `json:"url"`
	Models   []*godePModel `json:"models"`
	Enums    []*godePEnum  `json:"enums"`
	models   map[string]*godePModel
	enums    map[string]*godePEnum
}

type godePModel struct {
	Name       string         `json:"name"`
	DBName     string         `json:"dbName"`
	Schema     string         `json:"schema"`
	Fields     []*godePField  `json:"fields"`
	PrimaryKey []string       `json:"primaryKey"`
	Uniques    []*godePUnique `json:"uniques"`
	fields     map[string]*godePField
}

type godePUnique struct {
	Name   string   `json:"name"`
	Fields []string `json:"fields"`
}

type godePField struct {
	Name      string         `json:"name"`
	DBName    string         `json:"dbName"`
	Type      string         `json:"type"`
	Kind      string         `json:"kind"`
	List      bool           `json:"list"`
	Optional  bool           `json:"optional"`
	ID        bool           `json:"id"`
	UpdatedAt bool           `json:"updatedAt"`
	Default   *godePDefault  `json:"default"`
	DBType    string         `json:"dbType"`
	Relation  *godePRelation `json:"relation"`
	Ignored   bool           `json:"ignored"`
}

type godePDefault struct {
	Func string `json:"func"`
	Args []any  `json:"args"`
}

type godePRelation struct {
	Name       string   `json:"name"`
	Fields     []string `json:"fields"`
	References []string `json:"references"`
}

type godePEnum struct {
	Name     string            `json:"name"`
	DBName   string            `json:"dbName"`
	Values   []string          `json:"values"`
	DBValues map[string]string `json:"dbValues"`
}

func (s *godePSchema) index() {
	s.models = map[string]*godePModel{}
	s.enums = map[string]*godePEnum{}
	for _, m := range s.Models {
		s.models[m.Name] = m
		m.fields = map[string]*godePField{}
		for _, f := range m.Fields {
			m.fields[f.Name] = f
		}
	}
	for _, e := range s.Enums {
		s.enums[e.Name] = e
	}
}

// godePClient is a PrismaClient: its database, opened at the first query.
type godePClient struct {
	schema *godePSchema
	url    string
	once   sync.Once
	db     *sql.DB
	err    error
}

// godePConn is what a handle names: a client, in a transaction or not.
type godePConn struct {
	c  *godePClient
	tx *sql.Tx
	mu sync.Mutex // a transaction's queries, one at a time
	// cancel ends the transaction's time.
	cancel context.CancelFunc
	done   bool
}

var (
	godePMu      sync.Mutex
	godePHandles = map[float64]*godePConn{}
	godePNext    float64
	godePSchemas = map[string]*godePSchema{}
)

// godePrismaOpen is new PrismaClient(...): a handle of a client of the
// schema, which connects to url (the datasource's env when "") at its
// first query.
func godePrismaOpen(schemaJSON, dbURL string) float64 {
	godePMu.Lock()
	defer godePMu.Unlock()
	s := godePSchemas[schemaJSON]
	if s == nil {
		s = &godePSchema{}
		if err := json.Unmarshal([]byte(schemaJSON), s); err != nil {
			panic("gode: the Prisma schema does not read: " + err.Error())
		}
		s.index()
		godePSchemas[schemaJSON] = s
	}
	if dbURL == "" {
		dbURL = s.URL
		if s.URLEnv != "" {
			dbURL = os.Getenv(s.URLEnv)
		}
	}
	c := &godePClient{schema: s, url: dbURL}
	godePNext++
	godePHandles[godePNext] = &godePConn{c: c}
	return godePNext
}

func godePConnOf(h float64) *godePConn {
	godePMu.Lock()
	defer godePMu.Unlock()
	conn := godePHandles[h]
	if conn == nil {
		panic("gode: a Prisma client that is not open")
	}
	return conn
}

// godePDSN is the URL of Prisma's as lib/pq reads it: schema is the
// search_path, and the parameters only Prisma reads are left out.
func godePDSN(raw string) (dsn string, maxConns int, sslPrefer bool, err error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "postgres" && u.Scheme != "postgresql" {
		return "", 0, false, &godePError{Code: "P1013", Msg: "The provided database string is invalid. The scheme is not recognized in database URL."}
	}
	q := u.Query()
	if s := q.Get("schema"); s != "" {
		q.Set("search_path", s)
	}
	if n, err := strconv.Atoi(q.Get("connection_limit")); err == nil {
		maxConns = n
	}
	for _, k := range []string{"schema", "connection_limit", "pool_timeout", "pgbouncer", "statement_cache_size", "socket_timeout", "sslaccept", "sslidentity", "sslpassword", "max_connection_lifetime", "max_idle_connection_lifetime"} {
		q.Del(k)
	}
	switch q.Get("sslmode") {
	case "", "prefer":
		q.Set("sslmode", "require")
		sslPrefer = true
	}
	if q.Get("host") != "" && strings.HasPrefix(q.Get("host"), "/") {
		// A unix socket (Cloud SQL): no SSL.
		q.Set("sslmode", "disable")
		sslPrefer = false
	}
	u.RawQuery = q.Encode()
	return u.String(), maxConns, sslPrefer, nil
}

func (c *godePClient) open() (*sql.DB, error) {
	c.once.Do(func() {
		if c.url == "" {
			env := c.schema.URLEnv
			c.err = &godePError{Code: "P1012", Msg: fmt.Sprintf("error: Environment variable not found: %s.", env), Init: true}
			return
		}
		dsn, max, prefer, err := godePDSN(c.url)
		if err != nil {
			c.err = err
			return
		}
		db, err := sql.Open("postgres", dsn)
		if err == nil {
			err = db.Ping()
			if err != nil && prefer && strings.Contains(err.Error(), "SSL is not enabled") {
				// sslmode=prefer: the server has no SSL.
				db.Close()
				db, err = sql.Open("postgres", strings.Replace(dsn, "sslmode=require", "sslmode=disable", 1))
				if err == nil {
					err = db.Ping()
				}
			}
		}
		if err != nil {
			c.err = &godePError{Code: "P1001", Msg: "Can't reach database server: " + err.Error(), Init: true}
			return
		}
		if max <= 0 {
			// Prisma's pool: twice the physical CPUs, and one.
			max = 2*godePPhysicalCPUs() + 1
		}
		db.SetMaxOpenConns(max)
		db.SetMaxIdleConns(max)
		c.db = db
	})
	return c.db, c.err
}

// godePPhysicalCPUs is the count of physical CPUs, as Prisma's pool
// counts them: the cores /proc/cpuinfo names, or the logical CPUs where
// it names none.
func godePPhysicalCPUs() int {
	b, _ := os.ReadFile("/proc/cpuinfo")
	if n := godePCores(string(b)); n > 0 {
		return n
	}
	return runtime.NumCPU()
}

// godePCores counts the cores of a /proc/cpuinfo: its pairs of physical
// id and core id.
func godePCores(cpuinfo string) int {
	cores := map[string]bool{}
	physical := ""
	for _, line := range strings.Split(cpuinfo, "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		switch strings.TrimSpace(k) {
		case "physical id":
			physical = strings.TrimSpace(v)
		case "core id":
			cores[physical+"/"+strings.TrimSpace(v)] = true
		}
	}
	return len(cores)
}

// godePQuerier is a database or a transaction.
type godePQuerier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// q is where the handle's queries run, locked for a transaction.
func (conn *godePConn) q() (godePQuerier, func(), error) {
	if conn.tx != nil {
		conn.mu.Lock()
		if conn.done {
			conn.mu.Unlock()
			return nil, nil, &godePError{Code: "P2028", Msg: "Transaction API error: Transaction already closed: A query cannot be executed on a committed transaction."}
		}
		return conn.tx, conn.mu.Unlock, nil
	}
	db, err := conn.c.open()
	if err != nil {
		return nil, nil, err
	}
	return db, func() {}, nil
}

// godePrismaBegin is $transaction's start: a handle of the client in a
// transaction, with options' isolationLevel and timeout.
func godePrismaBegin(ctx context.Context, h float64, options string) (float64, error) {
	defer godePYield(ctx)()
	conn := godePConnOf(h)
	db, err := conn.c.open()
	if err != nil {
		return 0, err
	}
	opts := godePParse(options)
	timeout := 5 * time.Second
	level := sql.LevelDefault
	if o, ok := opts.(*godePObj); ok {
		if t, ok := o.get("timeout").(json.Number); ok {
			if ms, err := t.Float64(); err == nil {
				timeout = time.Duration(ms * float64(time.Millisecond))
			}
		}
		switch o.str("isolationLevel") {
		case "ReadUncommitted":
			level = sql.LevelReadUncommitted
		case "ReadCommitted":
			level = sql.LevelReadCommitted
		case "RepeatableRead":
			level = sql.LevelRepeatableRead
		case "Serializable":
			level = sql.LevelSerializable
		}
	}
	tctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	tx, err := db.BeginTx(tctx, &sql.TxOptions{Isolation: level})
	if err != nil {
		cancel()
		return 0, godePDBError(nil, err)
	}
	godePMu.Lock()
	defer godePMu.Unlock()
	godePNext++
	godePHandles[godePNext] = &godePConn{c: conn.c, tx: tx, cancel: cancel}
	return godePNext, nil
}

// godePrismaEnd commits or rolls back the transaction of the handle.
func godePrismaEnd(ctx context.Context, h float64, commit bool) error {
	defer godePYield(ctx)()
	conn := godePConnOf(h)
	conn.mu.Lock()
	defer conn.mu.Unlock()
	defer func() {
		godePMu.Lock()
		delete(godePHandles, h)
		godePMu.Unlock()
	}()
	if conn.done {
		return nil
	}
	conn.done = true
	defer conn.cancel()
	if commit {
		if err := conn.tx.Commit(); err != nil {
			if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, sql.ErrTxDone) {
				return &godePError{Code: "P2028", Msg: "Transaction API error: Transaction already closed: A commit cannot be executed on an expired transaction."}
			}
			return godePDBError(nil, err)
		}
		return nil
	}
	conn.tx.Rollback()
	return nil
}

// godePrismaClose is $disconnect.
func godePrismaClose(h float64) {
	conn := godePConnOf(h)
	if conn.tx != nil || conn.c.db == nil {
		return
	}
	// The pool stays for the client's next query, as Prisma reconnects.
}

// godePError is an error of Prisma's, with its code (P2002, ...) and
// meta, which the program's PrismaClientKnownRequestError holds.
type godePError struct {
	Code string
	Meta map[string]any
	Msg  string
	// Init is an error of the connection, a PrismaClientInitializationError.
	Init bool
}

func (e *godePError) Error() string {
	meta := "null"
	if e.Meta != nil {
		b, _ := json.Marshal(e.Meta)
		meta = string(b)
	}
	kind := "known"
	if e.Init {
		kind = "init"
	}
	return "PRISMA\x1f" + kind + "\x1f" + e.Code + "\x1f" + meta + "\x1f" + e.Msg
}

// godePDBError is a database error as Prisma's error of it.
func godePDBError(m *godePModel, err error) error {
	var pe *pq.Error
	if !errors.As(err, &pe) {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, sql.ErrTxDone) {
			return &godePError{Code: "P2028", Msg: "Transaction API error: Transaction already closed: A query cannot be executed on an expired transaction. The timeout for this transaction was 5000 ms, however more time passed since the start of the transaction."}
		}
		return err
	}
	name := ""
	if m != nil {
		name = m.Name
	}
	switch pe.Code {
	case "23505":
		target := godePConstraintFields(m, pe.Constraint)
		quoted := make([]string, len(target))
		for i, t := range target {
			quoted[i] = "`" + t + "`"
		}
		tl := make([]any, len(target))
		for i, t := range target {
			tl[i] = t
		}
		return &godePError{Code: "P2002", Meta: map[string]any{"modelName": name, "target": tl},
			Msg: "Unique constraint failed on the fields: (" + strings.Join(quoted, ",") + ")"}
	case "23503":
		return &godePError{Code: "P2003", Meta: map[string]any{"modelName": name, "field_name": pe.Constraint},
			Msg: "Foreign key constraint violated on the constraint: `" + pe.Constraint + "`"}
	case "23502":
		return &godePError{Code: "P2011", Meta: map[string]any{"modelName": name, "constraint": []any{pe.Column}},
			Msg: "Null constraint violation on the fields: (`" + pe.Column + "`)"}
	case "22001":
		return &godePError{Code: "P2000", Meta: map[string]any{"modelName": name},
			Msg: "The provided value for the column is too long for the column's type."}
	case "40001":
		return &godePError{Code: "P2034", Meta: map[string]any{"modelName": name},
			Msg: "Transaction failed due to a write conflict or a deadlock. Please retry your transaction"}
	case "40P01":
		return &godePError{Code: "P2034", Meta: map[string]any{"modelName": name},
			Msg: "Transaction failed due to a write conflict or a deadlock. Please retry your transaction"}
	}
	return &godePError{Code: "P2010", Meta: map[string]any{"code": string(pe.Code), "message": pe.Message},
		Msg: "Raw query failed. Code: `" + string(pe.Code) + "`. Message: `" + pe.Message + "`"}
}

// godePConstraintFields are the fields of a unique constraint, by its
// name as Prisma's migrations make it (Model_a_b_key, Model_pkey).
func godePConstraintFields(m *godePModel, constraint string) []string {
	if m == nil {
		return []string{constraint}
	}
	if constraint == m.DBName+"_pkey" {
		return m.PrimaryKey
	}
	for _, u := range m.Uniques {
		cols := make([]string, len(u.Fields))
		for i, f := range u.Fields {
			cols[i] = m.fields[f].DBName
		}
		if constraint == m.DBName+"_"+strings.Join(cols, "_")+"_key" {
			return u.Fields
		}
	}
	return []string{constraint}
}

// The values of the arguments: JSON read with the order of the keys.
type godePObj struct {
	keys []string
	vals map[string]any
}

func (o *godePObj) get(k string) any {
	if o == nil {
		return nil
	}
	return o.vals[k]
}

func (o *godePObj) has(k string) bool {
	if o == nil {
		return false
	}
	_, ok := o.vals[k]
	return ok
}

func (o *godePObj) obj(k string) *godePObj {
	x, _ := o.get(k).(*godePObj)
	return x
}

func (o *godePObj) str(k string) string {
	s, _ := o.get(k).(string)
	return s
}

func (o *godePObj) num(k string) (float64, bool) {
	n, ok := o.get(k).(json.Number)
	if !ok {
		return 0, false
	}
	f, err := n.Float64()
	return f, err == nil
}

func godePParse(s string) any {
	if s == "" {
		return nil
	}
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	v, err := godePValue(dec)
	if err != nil {
		return nil
	}
	return v
}

func godePValue(dec *json.Decoder) (any, error) {
	t, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch d := t.(type) {
	case json.Delim:
		switch d {
		case '{':
			o := &godePObj{vals: map[string]any{}}
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, err
				}
				k := kt.(string)
				v, err := godePValue(dec)
				if err != nil {
					return nil, err
				}
				if _, dup := o.vals[k]; !dup {
					o.keys = append(o.keys, k)
				}
				o.vals[k] = v
			}
			_, err := dec.Token()
			return o, err
		case '[':
			list := []any{}
			for dec.More() {
				v, err := godePValue(dec)
				if err != nil {
					return nil, err
				}
				list = append(list, v)
			}
			_, err := dec.Token()
			return list, err
		}
	}
	return t, nil
}

// godePJSONNull is how the program's Prisma.JsonNull, DbNull and AnyNull
// read: an object of one key.
func godePNullKind(v any) string {
	o, ok := v.(*godePObj)
	if !ok || len(o.keys) != 1 || o.keys[0] != "__godePrismaNull" {
		return ""
	}
	return o.str("__godePrismaNull")
}

// The SQL of a query: its text and parameters.
type godePSQL struct {
	b    strings.Builder
	args []any
	n    int // aliases
}

func (s *godePSQL) w(parts ...string) {
	for _, p := range parts {
		s.b.WriteString(p)
	}
}

func (s *godePSQL) param(v any) string {
	s.args = append(s.args, v)
	return "$" + strconv.Itoa(len(s.args))
}

func (s *godePSQL) alias() string {
	s.n++
	return "t" + strconv.Itoa(s.n)
}

func godePIdent(name string) string { return `"` + strings.ReplaceAll(name, `"`, `""`) + `"` }

func godePTable(m *godePModel) string {
	if m.Schema != "" {
		return godePIdent(m.Schema) + "." + godePIdent(m.DBName)
	}
	return godePIdent(m.DBName)
}

func godePCol(alias string, f *godePField) string { return alias + "." + godePIdent(f.DBName) }

// godePSQLType is the type of a column of the field, for casts.
func (r *godePRun) sqlType(f *godePField) string {
	if f.Kind == "enum" {
		e := r.s.enums[f.Type]
		t := godePIdent(f.Type)
		if e != nil {
			t = godePIdent(e.DBName)
		}
		return t
	}
	switch f.Type {
	case "String":
		if f.DBType == "Uuid" {
			return "uuid"
		}
		return "text"
	case "Int":
		return "integer"
	case "BigInt":
		return "bigint"
	case "Float":
		return "double precision"
	case "Decimal":
		return "numeric"
	case "Boolean":
		return "boolean"
	case "DateTime":
		switch f.DBType {
		case "Date":
			return "date"
		case "Timestamptz":
			return "timestamptz"
		}
		return "timestamp(3)"
	case "Json":
		return "jsonb"
	case "Bytes":
		return "bytea"
	}
	return "text"
}

// godePRun is one query of a model, in a handle.
type godePRun struct {
	ctx context.Context
	s   *godePSchema
	q   godePQuerier
	// inTx is set when the handle is in a transaction already.
	inTx bool
	db   *sql.DB
}

func (r *godePRun) query(m *godePModel, s *godePSQL) (*sql.Rows, error) {
	rows, err := r.q.QueryContext(r.ctx, s.b.String(), s.args...)
	if err != nil {
		return nil, godePDBError(m, err)
	}
	return rows, nil
}

func (r *godePRun) exec(m *godePModel, s *godePSQL) (int64, error) {
	res, err := r.q.ExecContext(r.ctx, s.b.String(), s.args...)
	if err != nil {
		return 0, godePDBError(m, err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// godePYield lets go of the program's lock while a query waits on the
// database, as Node runs other code at the query's await, and gives what
// takes it again. The generator makes it the program's godeWait and
// godeResume; here, for this package's tests, it does nothing.
func godePYield(ctx context.Context) func() {
	return func() {}
}

// godePrismaQuery runs action of model with args (JSON) and gives what it
// returns, read into T.
func godePrismaQuery[T any](ctx context.Context, h float64, model, action, args string) (T, error) {
	var zero T
	out, err := godePrismaRun(ctx, h, model, action, args)
	if err != nil {
		return zero, err
	}
	return godePDecode[T](out)
}

// godePDecode reads the JSON a query gives into T: the generator gives it
// the program's JSON.parse, which reads Dates and classes.
func godePDecode[T any](data []byte) (T, error) {
	var v T
	err := json.Unmarshal(data, &v)
	return v, err
}

func godePrismaRun(ctx context.Context, h float64, model, action, args string) ([]byte, error) {
	defer godePYield(ctx)()
	conn := godePConnOf(h)
	q, unlock, err := conn.q()
	if err != nil {
		return nil, err
	}
	defer unlock()
	m := conn.c.schema.models[model]
	if m == nil {
		return nil, fmt.Errorf("gode: no model %s in the Prisma schema", model)
	}
	r := &godePRun{ctx: ctx, s: conn.c.schema, q: q, inTx: conn.tx != nil, db: conn.c.db}
	a, _ := godePParse(args).(*godePObj)
	if a == nil {
		a = &godePObj{vals: map[string]any{}}
	}
	switch action {
	case "findMany":
		rows, err := r.findMany(m, a, nil)
		if err != nil {
			return nil, err
		}
		return godePRowsJSON(rows), nil
	case "findFirst", "findFirstOrThrow", "findUnique", "findUniqueOrThrow":
		lim := &godePObj{keys: append([]string(nil), a.keys...), vals: map[string]any{}}
		for k, v := range a.vals {
			lim.vals[k] = v
		}
		if !lim.has("take") {
			lim.keys = append(lim.keys, "take")
		}
		lim.vals["take"] = json.Number("1")
		rows, err := r.findMany(m, lim, nil)
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			if strings.HasSuffix(action, "OrThrow") {
				return nil, &godePError{Code: "P2025", Meta: map[string]any{"modelName": m.Name, "cause": "No record was found for a query."}, Msg: "No record was found for a query."}
			}
			return []byte("null"), nil
		}
		return rows[0].json(), nil
	case "count":
		return r.count(m, a)
	case "aggregate":
		return r.aggregate(m, a)
	case "groupBy":
		return r.groupBy(m, a)
	}
	// Writes: in a transaction of their own, for those of related records.
	return r.write(conn, m, action, a)
}

func (r *godePRun) write(conn *godePConn, m *godePModel, action string, a *godePObj) ([]byte, error) {
	if !r.inTx && godePNested(m, a) {
		tx, err := r.db.BeginTx(r.ctx, nil)
		if err != nil {
			return nil, godePDBError(m, err)
		}
		r2 := *r
		r2.q, r2.inTx = tx, true
		out, err := r2.write(conn, m, action, a)
		if err != nil {
			tx.Rollback()
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, godePDBError(m, err)
		}
		return out, nil
	}
	switch action {
	case "create":
		key, err := r.create(m, a.obj("data"))
		if err != nil {
			return nil, err
		}
		return r.readBack(m, key, a)
	case "createMany":
		n, err := r.createMany(m, a, false)
		if err != nil {
			return nil, err
		}
		return []byte(`{"count":` + strconv.FormatInt(n, 10) + `}`), nil
	case "createManyAndReturn":
		return r.createManyAndReturn(m, a)
	case "update":
		key, err := r.uniqueKey(m, a.obj("where"), "update")
		if err != nil {
			return nil, err
		}
		key, err = r.update(m, key, a.obj("data"))
		if err != nil {
			return nil, err
		}
		return r.readBack(m, key, a)
	case "upsert":
		key, err := r.findKey(m, a.obj("where"))
		if err != nil {
			return nil, err
		}
		if key == nil {
			key, err = r.create(m, a.obj("create"))
		} else {
			key, err = r.update(m, key, a.obj("update"))
		}
		if err != nil {
			return nil, err
		}
		return r.readBack(m, key, a)
	case "updateMany", "updateManyAndReturn":
		n, err := r.updateMany(m, a)
		if err != nil {
			return nil, err
		}
		return []byte(`{"count":` + strconv.FormatInt(n, 10) + `}`), nil
	case "delete":
		key, err := r.uniqueKey(m, a.obj("where"), "delete")
		if err != nil {
			return nil, err
		}
		out, err := r.readBack(m, key, a)
		if err != nil {
			return nil, err
		}
		s := &godePSQL{}
		s.w("DELETE FROM ", godePTable(m), " AS t0 WHERE ")
		r.keyWhere(s, m, "t0", key)
		if _, err := r.exec(m, s); err != nil {
			return nil, err
		}
		return out, nil
	case "deleteMany":
		s := &godePSQL{}
		s.w("DELETE FROM ", godePTable(m), " AS t0")
		if w := a.obj("where"); w != nil && len(w.keys) > 0 {
			s.w(" WHERE ")
			if err := r.where(s, m, "t0", w); err != nil {
				return nil, err
			}
		}
		n, err := r.exec(m, s)
		if err != nil {
			return nil, err
		}
		return []byte(`{"count":` + strconv.FormatInt(n, 10) + `}`), nil
	}
	return nil, fmt.Errorf("gode: prisma.%s.%s() is not supported", godePLower(m.Name), action)
}

func godePLower(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

// godePNested reports whether a write writes related records too.
func godePNested(m *godePModel, a *godePObj) bool {
	for _, k := range []string{"data", "create", "update"} {
		d := a.obj(k)
		if d == nil {
			continue
		}
		for _, f := range d.keys {
			if fd := m.fields[f]; fd != nil && fd.Kind == "object" {
				return true
			}
		}
	}
	return false
}

// A key is the values of a record's primary key, by field.
type godePKey map[string]any

func (r *godePRun) keyWhere(s *godePSQL, m *godePModel, alias string, key godePKey) {
	for i, f := range m.PrimaryKey {
		if i > 0 {
			s.w(" AND ")
		}
		fd := m.fields[f]
		s.w(godePCol(alias, fd), " = ", s.param(key[f]))
	}
}

// findKey is the key of the record a unique where finds, nil if none.
func (r *godePRun) findKey(m *godePModel, where *godePObj) (godePKey, error) {
	s := &godePSQL{}
	s.w("SELECT ")
	for i, f := range m.PrimaryKey {
		if i > 0 {
			s.w(", ")
		}
		s.w(godePCol("t0", m.fields[f]), "::text")
	}
	s.w(" FROM ", godePTable(m), " AS t0")
	if where != nil && len(where.keys) > 0 {
		s.w(" WHERE ")
		if err := r.where(s, m, "t0", where); err != nil {
			return nil, err
		}
	}
	s.w(" LIMIT 1")
	rows, err := r.query(m, s)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, rows.Err()
	}
	vals := make([]sql.NullString, len(m.PrimaryKey))
	ptrs := make([]any, len(vals))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	if err := rows.Scan(ptrs...); err != nil {
		return nil, err
	}
	key := godePKey{}
	for i, f := range m.PrimaryKey {
		key[f] = vals[i].String
	}
	return key, nil
}

func (r *godePRun) uniqueKey(m *godePModel, where *godePObj, op string) (godePKey, error) {
	key, err := r.findKey(m, where)
	if err != nil {
		return nil, err
	}
	if key == nil {
		cause := "Record to update not found."
		msg := "An operation failed because it depends on one or more records that were required but not found. Record to update not found."
		if op == "delete" {
			cause = "Record to delete does not exist."
			msg = "An operation failed because it depends on one or more records that were required but not found. Record to delete does not exist."
		}
		return nil, &godePError{Code: "P2025", Meta: map[string]any{"modelName": m.Name, "cause": cause}, Msg: msg}
	}
	return key, nil
}

// readBack reads the record of key with the select and include of a.
func (r *godePRun) readBack(m *godePModel, key godePKey, a *godePObj) ([]byte, error) {
	where := &godePObj{vals: map[string]any{}}
	for _, f := range m.PrimaryKey {
		where.keys = append(where.keys, f)
		where.vals[f] = key[f]
	}
	b := &godePObj{keys: []string{"where", "take"}, vals: map[string]any{"where": where, "take": json.Number("1")}}
	for _, k := range []string{"select", "include", "omit"} {
		if a.has(k) {
			b.keys = append(b.keys, k)
			b.vals[k] = a.get(k)
		}
	}
	rows, err := r.findMany(m, b, nil)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return []byte("null"), nil
	}
	return rows[0].json(), nil
}

// A row read: its fields, in order, as JSON.
type godePRow struct {
	keys []string
	vals map[string]json.RawMessage
	// hidden are the columns read to load relations, not given.
	hidden map[string]string
}

func (r *godePRow) set(k string, v json.RawMessage) {
	if _, ok := r.vals[k]; !ok {
		r.keys = append(r.keys, k)
	}
	r.vals[k] = v
}

func (r *godePRow) json() []byte {
	var b []byte
	b = append(b, '{')
	for i, k := range r.keys {
		if i > 0 {
			b = append(b, ',')
		}
		b = strconv.AppendQuote(b, k)
		b = append(b, ':')
		b = append(b, r.vals[k]...)
	}
	return append(b, '}')
}

func godePRowsJSON(rows []*godePRow) []byte {
	b := []byte{'['}
	for i, row := range rows {
		if i > 0 {
			b = append(b, ',')
		}
		b = append(b, row.json()...)
	}
	return append(b, ']')
}

// godePSel is what a query reads of a model: scalar fields, relations
// with their own arguments, and _count of relations.
type godePSel struct {
	scalars   []*godePField
	relations []godePRelSel
	counts    []godePCountSel
	// order is the order of the output keys.
	order []string
}

type godePRelSel struct {
	f    *godePField
	args *godePObj
}

type godePCountSel struct {
	f     *godePField
	where *godePObj
}

func (r *godePRun) selection(m *godePModel, a *godePObj) (*godePSel, error) {
	sel := &godePSel{}
	addCounts := func(v any) {
		cs, ok := v.(*godePObj)
		if v == true {
			for _, f := range m.Fields {
				if f.Kind == "object" && f.List {
					sel.counts = append(sel.counts, godePCountSel{f: f})
				}
			}
			return
		}
		if !ok {
			return
		}
		if inner := cs.obj("select"); inner != nil {
			cs = inner
		}
		for _, k := range cs.keys {
			f := m.fields[k]
			if f == nil || f.Kind != "object" || cs.get(k) == false {
				continue
			}
			c := godePCountSel{f: f}
			if o, ok := cs.get(k).(*godePObj); ok {
				c.where = o.obj("where")
			}
			sel.counts = append(sel.counts, c)
		}
	}
	if s := a.obj("select"); s != nil {
		for _, k := range s.keys {
			v := s.get(k)
			if v == false || v == nil {
				continue
			}
			if k == "_count" {
				addCounts(v)
				sel.order = append(sel.order, k)
				continue
			}
			f := m.fields[k]
			if f == nil {
				return nil, fmt.Errorf("gode: unknown field %s of %s in select", k, m.Name)
			}
			if f.Kind == "object" {
				args, _ := v.(*godePObj)
				sel.relations = append(sel.relations, godePRelSel{f: f, args: args})
			} else {
				sel.scalars = append(sel.scalars, f)
			}
			sel.order = append(sel.order, k)
		}
		return sel, nil
	}
	omit := a.obj("omit")
	for _, f := range m.Fields {
		if f.Kind != "object" && !f.Ignored && omit.get(f.Name) != true {
			sel.scalars = append(sel.scalars, f)
			sel.order = append(sel.order, f.Name)
		}
	}
	if inc := a.obj("include"); inc != nil {
		for _, k := range inc.keys {
			v := inc.get(k)
			if v == false || v == nil {
				continue
			}
			if k == "_count" {
				addCounts(v)
				sel.order = append(sel.order, k)
				continue
			}
			f := m.fields[k]
			if f == nil || f.Kind != "object" {
				return nil, fmt.Errorf("gode: unknown relation %s of %s in include", k, m.Name)
			}
			args, _ := v.(*godePObj)
			sel.relations = append(sel.relations, godePRelSel{f: f, args: args})
			sel.order = append(sel.order, k)
		}
	}
	return sel, nil
}

// godePLink is how a relation joins: the columns of this model and those
// of the other that are equal.
type godePLink struct {
	from, to []*godePField
	target   *godePModel
}

func (r *godePRun) link(m *godePModel, f *godePField) (*godePLink, error) {
	t := r.s.models[f.Type]
	if t == nil {
		return nil, fmt.Errorf("gode: no model %s", f.Type)
	}
	l := &godePLink{target: t}
	if f.Relation != nil && len(f.Relation.Fields) > 0 {
		for i, n := range f.Relation.Fields {
			l.from = append(l.from, m.fields[n])
			l.to = append(l.to, t.fields[f.Relation.References[i]])
		}
		return l, nil
	}
	// The other side holds the key.
	name := ""
	if f.Relation != nil {
		name = f.Relation.Name
	}
	for _, o := range t.Fields {
		if o.Kind != "object" || o.Type != m.Name || o.Relation == nil || len(o.Relation.Fields) == 0 {
			continue
		}
		if name != "" && o.Relation.Name != name || name == "" && o.Relation.Name != "" {
			continue
		}
		for i, n := range o.Relation.Fields {
			l.to = append(l.to, t.fields[n])
			l.from = append(l.from, m.fields[o.Relation.References[i]])
		}
		return l, nil
	}
	return nil, fmt.Errorf("gode: the relation %s.%s has no foreign key gode reads (implicit many-to-many relations are not supported)", m.Name, f.Name)
}

// colExpr is the text a column is read as, which the row's JSON is
// written from.
func (r *godePRun) colExpr(alias string, f *godePField) string {
	c := godePCol(alias, f)
	if f.List {
		return "to_jsonb(" + c + ")::text"
	}
	switch f.Type {
	case "DateTime":
		return "(extract(epoch from " + c + ") * 1000)::text"
	case "Json":
		return c + "::text"
	}
	return c + "::text"
}

// value is the JSON of a column's text.
func (r *godePRun) value(f *godePField, v sql.NullString) json.RawMessage {
	if !v.Valid {
		return json.RawMessage("null")
	}
	if f.List {
		if f.Type == "DateTime" || f.Type == "Decimal" {
			var items []any
			json.Unmarshal([]byte(v.String), &items)
			out := make([]json.RawMessage, len(items))
			for i, it := range items {
				out[i] = r.value(&godePField{Type: f.Type, Kind: f.Kind, DBType: f.DBType}, sql.NullString{String: fmt.Sprint(it), Valid: it != nil})
			}
			b, _ := json.Marshal(out)
			return b
		}
		return json.RawMessage(v.String)
	}
	switch f.Kind {
	case "enum":
		e := r.s.enums[f.Type]
		s := v.String
		if e != nil {
			for k, db := range e.DBValues {
				if db == s {
					s = k
				}
			}
		}
		b, _ := json.Marshal(s)
		return b
	}
	switch f.Type {
	case "Int", "Float", "BigInt":
		if v.String == "NaN" || strings.Contains(v.String, "Infinity") {
			return json.RawMessage("null")
		}
		return json.RawMessage(v.String)
	case "Boolean":
		if v.String == "true" || v.String == "t" {
			return json.RawMessage("true")
		}
		return json.RawMessage("false")
	case "Decimal":
		b, _ := json.Marshal(map[string]string{"d": godePDecimal(v.String)})
		return b
	case "DateTime":
		ms, err := strconv.ParseFloat(v.String, 64)
		if err != nil {
			return json.RawMessage("null")
		}
		t := time.UnixMilli(int64(math.Round(ms))).UTC()
		b, _ := json.Marshal(t.Format("2006-01-02T15:04:05.000Z"))
		return b
	case "Json":
		return json.RawMessage(v.String)
	case "Bytes":
		b, _ := json.Marshal(v.String)
		return b
	}
	b, _ := json.Marshal(v.String)
	return b
}

// godePDecimal is a numeric's text as decimal.js writes it: no trailing
// zeros.
func godePDecimal(s string) string {
	if strings.Contains(s, ".") && !strings.ContainsAny(s, "eE") {
		s = strings.TrimRight(s, "0")
		s = strings.TrimSuffix(s, ".")
	}
	if s == "-0" {
		s = "0"
	}
	return s
}

// findMany reads the records of a's where, select and include. extra, if
// set, adds a condition (the relation to the parents being read).
func (r *godePRun) findMany(m *godePModel, a *godePObj, extra func(s *godePSQL, alias string)) ([]*godePRow, error) {
	sel, err := r.selection(m, a)
	if err != nil {
		return nil, err
	}
	rows, err := r.readRows(m, a, sel, extra, nil)
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// readRows runs the SELECT of sel, then loads its relations. part, if
// set, is the columns to number rows by for a take or skip of each
// parent.
func (r *godePRun) readRows(m *godePModel, a *godePObj, sel *godePSel, extra func(s *godePSQL, alias string), part []*godePField) ([]*godePRow, error) {
	s := &godePSQL{}
	cols := []string{}
	type colOut struct {
		f      *godePField
		hidden bool
		count  *godePCountSel
	}
	var outs []colOut
	seen := map[string]bool{}
	for _, f := range sel.scalars {
		cols = append(cols, r.colExpr("t0", f))
		outs = append(outs, colOut{f: f})
		seen[f.Name] = true
	}
	// The columns relations join by.
	need := map[string]bool{}
	for _, rs := range sel.relations {
		l, err := r.link(m, rs.f)
		if err != nil {
			return nil, err
		}
		for _, f := range l.from {
			need[f.Name] = true
		}
	}
	for _, f := range part {
		need[f.Name] = true
	}
	for _, f := range m.Fields {
		if need[f.Name] {
			cols = append(cols, godePCol("t0", f)+"::text")
			outs = append(outs, colOut{f: f, hidden: true})
		}
	}
	for i := range sel.counts {
		c := &sel.counts[i]
		l, err := r.link(m, c.f)
		if err != nil {
			return nil, err
		}
		sub := &godePSQL{args: s.args, n: s.n + 100}
		alias := "c" + strconv.Itoa(i)
		sub.w("(SELECT COUNT(*) FROM ", godePTable(l.target), " AS ", alias, " WHERE ")
		for j := range l.from {
			if j > 0 {
				sub.w(" AND ")
			}
			sub.w(godePCol(alias, l.to[j]), " = ", godePCol("t0", l.from[j]))
		}
		if c.where != nil && len(c.where.keys) > 0 {
			sub.w(" AND ")
			if err := r.where(sub, l.target, alias, c.where); err != nil {
				return nil, err
			}
		}
		sub.w(")::text")
		s.args = sub.args
		cols = append(cols, sub.b.String())
		outs = append(outs, colOut{count: c})
	}
	if len(cols) == 0 {
		cols = append(cols, "1")
		outs = append(outs, colOut{hidden: true, f: &godePField{Name: "__none", Type: "Int"}})
	}
	take, hasTake := a.num("take")
	skip, hasSkip := a.num("skip")
	perParent := part != nil && (hasTake || hasSkip)
	if perParent {
		s.w("SELECT * FROM (")
	}
	s.w("SELECT ", strings.Join(cols, ", "))
	order, err := r.orderBy(s, m, "t0", a.get("orderBy"))
	if err != nil {
		return nil, err
	}
	if hasTake && take < 0 {
		order = godePReverse(order)
	}
	if perParent {
		pcols := make([]string, len(part))
		for i, f := range part {
			pcols[i] = godePCol("t0", f)
		}
		ob := ""
		if len(order) > 0 {
			ob = " ORDER BY " + strings.Join(order, ", ")
		}
		s.w(", ROW_NUMBER() OVER (PARTITION BY ", strings.Join(pcols, ", "), ob, ") AS godep_rn")
	}
	s.w(" FROM ", godePTable(m), " AS t0")
	conds := 0
	if w := a.obj("where"); w != nil && len(w.keys) > 0 {
		s.w(" WHERE ")
		if err := r.where(s, m, "t0", w); err != nil {
			return nil, err
		}
		conds++
	}
	if extra != nil {
		if conds == 0 {
			s.w(" WHERE ")
		} else {
			s.w(" AND ")
		}
		extra(s, "t0")
	}
	if perParent {
		s.w(") AS godep_p WHERE godep_rn > ", strconv.Itoa(int(skip)))
		if hasTake {
			s.w(" AND godep_rn <= ", strconv.Itoa(int(skip+math.Abs(take))))
		}
		s.w(" ORDER BY godep_rn")
	} else {
		if len(order) > 0 {
			s.w(" ORDER BY ", strings.Join(order, ", "))
		}
		if hasTake {
			s.w(" LIMIT ", strconv.Itoa(int(math.Abs(take))))
		}
		if hasSkip && skip > 0 {
			s.w(" OFFSET ", strconv.Itoa(int(skip)))
		}
	}
	rs, err := r.query(m, s)
	if err != nil {
		return nil, err
	}
	var out []*godePRow
	ncols := len(outs)
	if perParent {
		ncols++
	}
	vals := make([]sql.NullString, ncols)
	ptrs := make([]any, ncols)
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	for rs.Next() {
		if err := rs.Scan(ptrs...); err != nil {
			rs.Close()
			return nil, err
		}
		row := &godePRow{vals: map[string]json.RawMessage{}, hidden: map[string]string{}}
		for i, o := range outs {
			switch {
			case o.count != nil:
				row.set("_count."+o.count.f.Name, json.RawMessage(vals[i].String))
			case o.hidden:
				row.hidden[o.f.Name] = vals[i].String
				if !vals[i].Valid {
					row.hidden[o.f.Name] = "\x00null"
				}
			default:
				row.set(o.f.Name, r.value(o.f, vals[i]))
				if vals[i].Valid && !o.f.List && o.f.Type != "Json" {
					row.hidden[o.f.Name] = godePRawText(o.f, vals[i].String)
				} else if !vals[i].Valid {
					row.hidden[o.f.Name] = "\x00null"
				}
			}
		}
		out = append(out, row)
	}
	rs.Close()
	if err := rs.Err(); err != nil {
		return nil, godePDBError(m, err)
	}
	if hasTake && take < 0 {
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	// Relations: one query each, for all the rows.
	for _, rsel := range sel.relations {
		if err := r.loadRelation(m, out, rsel); err != nil {
			return nil, err
		}
	}
	// _count, and the keys in the order of the selection.
	for _, row := range out {
		if len(sel.counts) > 0 {
			var b []byte
			b = append(b, '{')
			for i, c := range sel.counts {
				if i > 0 {
					b = append(b, ',')
				}
				b = strconv.AppendQuote(b, c.f.Name)
				b = append(b, ':')
				b = append(b, row.vals["_count."+c.f.Name]...)
				delete(row.vals, "_count."+c.f.Name)
			}
			b = append(b, '}')
			row.vals["_count"] = b
		}
		row.keys = append(row.keys[:0], sel.order...)
	}
	return out, nil
}

// godePRawText is a column's text as a key compares: the time of a
// DateTime is its epoch ms, which comparing the other side reads too.
func godePRawText(f *godePField, s string) string { return s }

func godePReverse(order []string) []string {
	out := make([]string, len(order))
	for i, o := range order {
		switch {
		case strings.HasSuffix(o, " ASC"):
			out[i] = strings.TrimSuffix(o, " ASC") + " DESC"
		case strings.HasSuffix(o, " DESC"):
			out[i] = strings.TrimSuffix(o, " DESC") + " ASC"
		case strings.Contains(o, " ASC NULLS"):
			out[i] = strings.Replace(o, " ASC NULLS", " DESC NULLS", 1)
		case strings.Contains(o, " DESC NULLS"):
			out[i] = strings.Replace(o, " DESC NULLS", " ASC NULLS", 1)
		default:
			out[i] = o
		}
	}
	return out
}

// loadRelation reads the records of a relation of the rows, and sets them
// on each row.
func (r *godePRun) loadRelation(m *godePModel, rows []*godePRow, rs godePRelSel) error {
	l, err := r.link(m, rs.f)
	if err != nil {
		return err
	}
	keyOf := func(vals map[string]string, fields []*godePField) (string, bool) {
		parts := make([]string, len(fields))
		for i, f := range fields {
			v, ok := vals[f.Name]
			if !ok || v == "\x00null" {
				return "", false
			}
			parts[i] = v
		}
		return strings.Join(parts, "\x00"), true
	}
	var keys [][]string
	seen := map[string]bool{}
	for _, row := range rows {
		k, ok := keyOf(row.hidden, l.from)
		if ok && !seen[k] {
			seen[k] = true
			keys = append(keys, strings.Split(k, "\x00"))
		}
	}
	args := rs.args
	if args == nil {
		args = &godePObj{vals: map[string]any{}}
	}
	children := map[string][]*godePRow{}
	if len(keys) > 0 {
		sel, err := r.selection(l.target, args)
		if err != nil {
			return err
		}
		// The columns the children are grouped by are read.
		var part []*godePField
		if rs.f.List {
			part = l.to
		} else {
			part = l.to
		}
		extra := func(s *godePSQL, alias string) {
			if len(l.to) == 1 {
				s.w(godePCol(alias, l.to[0]), "::text = ANY(", s.param(pq.Array(godePFirst(keys))), ")")
				return
			}
			s.w("(")
			for i, k := range keys {
				if i > 0 {
					s.w(" OR ")
				}
				s.w("(")
				for j, f := range l.to {
					if j > 0 {
						s.w(" AND ")
					}
					s.w(godePCol(alias, f), "::text = ", s.param(k[j]))
				}
				s.w(")")
			}
			s.w(")")
		}
		childArgs := args
		if !rs.f.List {
			// A to-one relation reads its record: where is not its own.
			childArgs = &godePObj{vals: map[string]any{}}
			for _, k := range []string{"select", "include", "omit"} {
				if args.has(k) {
					childArgs.keys = append(childArgs.keys, k)
					childArgs.vals[k] = args.get(k)
				}
			}
		}
		crows, err := r.readRows(l.target, childArgs, sel, extra, part)
		if err != nil {
			return err
		}
		for _, c := range crows {
			k, ok := keyOf(c.hidden, l.to)
			if ok {
				children[k] = append(children[k], c)
			}
		}
	}
	for _, row := range rows {
		k, ok := keyOf(row.hidden, l.from)
		var cs []*godePRow
		if ok {
			cs = children[k]
		}
		if rs.f.List {
			row.set(rs.f.Name, godePRowsJSON(cs))
		} else if len(cs) > 0 {
			row.set(rs.f.Name, cs[0].json())
		} else {
			row.set(rs.f.Name, json.RawMessage("null"))
		}
	}
	return nil
}

func godePFirst(keys [][]string) []string {
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = k[0]
	}
	return out
}

// orderBy is the ORDER BY terms of an orderBy argument.
func (r *godePRun) orderBy(s *godePSQL, m *godePModel, alias string, v any) ([]string, error) {
	var items []*godePObj
	switch x := v.(type) {
	case *godePObj:
		items = []*godePObj{x}
	case []any:
		for _, it := range x {
			if o, ok := it.(*godePObj); ok {
				items = append(items, o)
			}
		}
	}
	var out []string
	for _, it := range items {
		for _, k := range it.keys {
			f := m.fields[k]
			if f == nil {
				return nil, fmt.Errorf("gode: unknown field %s of %s in orderBy", k, m.Name)
			}
			dir, nulls := "", ""
			switch d := it.get(k).(type) {
			case string:
				dir = d
			case *godePObj:
				if f.Kind == "object" {
					// A to-one relation's field.
					l, err := r.link(m, f)
					if err != nil {
						return nil, err
					}
					sub, err := r.orderBy(s, l.target, "o"+strconv.Itoa(len(out)), d)
					if err != nil {
						return nil, err
					}
					for _, term := range sub {
						a := "o" + strconv.Itoa(len(out))
						var b strings.Builder
						b.WriteString("(SELECT " + strings.SplitN(term, " ", 2)[0] + " FROM " + godePTable(l.target) + " AS " + a + " WHERE ")
						for j := range l.from {
							if j > 0 {
								b.WriteString(" AND ")
							}
							b.WriteString(godePCol(a, l.to[j]) + " = " + godePCol(alias, l.from[j]))
						}
						b.WriteString(") " + strings.SplitN(term, " ", 2)[1])
						out = append(out, b.String())
					}
					continue
				}
				dir = d.str("sort")
				nulls = d.str("nulls")
			}
			term := godePCol(alias, f)
			if strings.EqualFold(dir, "desc") {
				term += " DESC"
			} else {
				term += " ASC"
			}
			switch nulls {
			case "first":
				term += " NULLS FIRST"
			case "last":
				term += " NULLS LAST"
			}
			out = append(out, term)
		}
	}
	return out, nil
}

// param is a value of the program as the parameter of a field's column.
func (r *godePRun) param(s *godePSQL, f *godePField, v any) string {
	t := r.sqlType(f)
	if f.List {
		b, _ := json.Marshal(godePPlain(v))
		return "ARRAY(SELECT jsonb_array_elements_text(" + s.param(string(b)) + "::jsonb))::" + t + "[]"
	}
	switch f.Type {
	case "Json":
		switch godePNullKind(v) {
		case "JsonNull", "AnyNull":
			return "'null'::jsonb"
		case "DbNull":
			return "NULL"
		}
		b, _ := json.Marshal(godePPlain(v))
		return s.param(string(b)) + "::jsonb"
	case "Decimal":
		if o, ok := v.(*godePObj); ok {
			return s.param(o.str("d")) + "::numeric"
		}
	case "DateTime":
		if str, ok := v.(string); ok {
			if tm, ok := godePTime(str); ok {
				if f.DBType == "Date" {
					return s.param(tm.Format("2006-01-02")) + "::date"
				}
				return s.param(tm.Format("2006-01-02T15:04:05.000Z")) + "::timestamptz::" + t
			}
		}
	}
	return s.param(godePArg(v)) + "::" + t
}

func godePTime(s string) (time.Time, bool) {
	for _, layout := range []string{"2006-01-02T15:04:05.999Z07:00", "2006-01-02T15:04:05Z07:00", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

// godePArg is a value as a parameter's text.
func godePArg(v any) any {
	switch x := v.(type) {
	case json.Number:
		return x.String()
	case bool:
		return x
	case string:
		return x
	case nil:
		return nil
	case *godePObj:
		if x.has("d") && len(x.keys) == 1 {
			return x.str("d")
		}
	}
	b, _ := json.Marshal(godePPlain(v))
	return string(b)
}

// godePPlain is a value read as plain Go, for JSON.
func godePPlain(v any) any {
	switch x := v.(type) {
	case *godePObj:
		m := make(map[string]any, len(x.keys))
		for _, k := range x.keys {
			m[k] = godePPlain(x.vals[k])
		}
		return godePOrdered{x, m}
	case []any:
		out := make([]any, len(x))
		for i, it := range x {
			out[i] = godePPlain(it)
		}
		return out
	}
	return v
}

// godePOrdered writes an object's JSON with its keys in order.
type godePOrdered struct {
	o *godePObj
	m map[string]any
}

func (o godePOrdered) MarshalJSON() ([]byte, error) {
	b := []byte{'{'}
	for i, k := range o.o.keys {
		if i > 0 {
			b = append(b, ',')
		}
		b = strconv.AppendQuote(b, k)
		b = append(b, ':')
		v, err := json.Marshal(o.m[k])
		if err != nil {
			return nil, err
		}
		b = append(b, v...)
	}
	return append(b, '}'), nil
}

// where writes the condition of a where.
func (r *godePRun) where(s *godePSQL, m *godePModel, alias string, w *godePObj) error {
	if w == nil || len(w.keys) == 0 {
		s.w("TRUE")
		return nil
	}
	first := true
	and := func() {
		if !first {
			s.w(" AND ")
		}
		first = false
	}
	for _, k := range w.keys {
		v := w.get(k)
		switch k {
		case "AND", "OR", "NOT":
			var subs []*godePObj
			switch x := v.(type) {
			case *godePObj:
				subs = []*godePObj{x}
			case []any:
				for _, it := range x {
					if o, ok := it.(*godePObj); ok {
						subs = append(subs, o)
					}
				}
			}
			and()
			switch k {
			case "AND":
				s.w("(")
				if len(subs) == 0 {
					s.w("TRUE")
				}
				for i, sub := range subs {
					if i > 0 {
						s.w(" AND ")
					}
					s.w("(")
					if err := r.where(s, m, alias, sub); err != nil {
						return err
					}
					s.w(")")
				}
				s.w(")")
			case "OR":
				s.w("(")
				if len(subs) == 0 {
					s.w("FALSE")
				}
				for i, sub := range subs {
					if i > 0 {
						s.w(" OR ")
					}
					s.w("(")
					if err := r.where(s, m, alias, sub); err != nil {
						return err
					}
					s.w(")")
				}
				s.w(")")
			case "NOT":
				s.w("NOT (")
				if len(subs) == 0 {
					s.w("FALSE")
				}
				for i, sub := range subs {
					if i > 0 {
						s.w(" AND ")
					}
					s.w("(")
					if err := r.where(s, m, alias, sub); err != nil {
						return err
					}
					s.w(")")
				}
				s.w(")")
			}
			continue
		}
		f := m.fields[k]
		if f == nil {
			// A unique of several fields: tenantId_email: { ... }.
			var u *godePUnique
			for _, x := range m.Uniques {
				if x.Name == k {
					u = x
				}
			}
			o, ok := v.(*godePObj)
			if u == nil || !ok {
				return fmt.Errorf("gode: unknown field %s of %s in where", k, m.Name)
			}
			for _, fn := range u.Fields {
				and()
				fd := m.fields[fn]
				if o.get(fn) == nil {
					s.w(godePCol(alias, fd), " IS NULL")
					continue
				}
				s.w(godePCol(alias, fd), " = ", r.param(s, fd, o.get(fn)))
			}
			continue
		}
		if v == nil && !w.has(k) {
			continue
		}
		and()
		if f.Kind == "object" {
			if err := r.relationWhere(s, m, alias, f, v); err != nil {
				return err
			}
			continue
		}
		if err := r.fieldWhere(s, alias, f, v); err != nil {
			return err
		}
	}
	if first {
		s.w("TRUE")
	}
	return nil
}

// fieldWhere writes the condition of a scalar field: a value, null, or a
// filter object.
func (r *godePRun) fieldWhere(s *godePSQL, alias string, f *godePField, v any) error {
	col := godePCol(alias, f)
	o, isFilter := v.(*godePObj)
	if isFilter && (f.Type == "Decimal" && o.has("d") && len(o.keys) == 1 || godePNullKind(v) != "") {
		isFilter = false
	}
	if isFilter && f.Type == "Json" {
		isFilter = o.has("equals") || o.has("not") || o.has("path")
	}
	if !isFilter {
		if v == nil {
			s.w(col, " IS NULL")
			return nil
		}
		if f.List {
			s.w(col, " = ", r.param(s, f, v))
			return nil
		}
		s.w(col, " = ", r.param(s, f, v))
		return nil
	}
	insensitive := o.str("mode") == "insensitive"
	first := true
	and := func() {
		if !first {
			s.w(" AND ")
		}
		first = false
	}
	s.w("(")
	for _, op := range o.keys {
		x := o.get(op)
		if op == "mode" {
			continue
		}
		and()
		elem := &godePField{Name: f.Name, DBName: f.DBName, Type: f.Type, Kind: f.Kind, DBType: f.DBType}
		lhs := col
		if insensitive {
			lhs = "LOWER(" + col + "::text)"
		}
		val := func(x any) string {
			if insensitive {
				if str, ok := x.(string); ok {
					return "LOWER(" + s.param(str) + ")"
				}
			}
			return r.param(s, elem, x)
		}
		switch op {
		case "equals":
			if x == nil {
				s.w(col, " IS NULL")
			} else if f.List {
				s.w(col, " = ", r.param(s, f, x))
			} else {
				s.w(lhs, " = ", val(x))
			}
		case "not":
			switch nx := x.(type) {
			case nil:
				s.w(col, " IS NOT NULL")
			case *godePObj:
				if f.Type == "Decimal" && nx.has("d") {
					s.w("(", lhs, " <> ", val(x), " OR ", col, " IS NULL)")
					continue
				}
				s.w("NOT (")
				if err := r.fieldWhere(s, alias, f, nx); err != nil {
					return err
				}
				s.w(")")
			default:
				s.w("(", lhs, " <> ", val(x), " OR ", col, " IS NULL)")
			}
		case "in", "notIn":
			list, _ := x.([]any)
			if len(list) == 0 {
				if op == "in" {
					s.w("FALSE")
				} else {
					s.w("TRUE")
				}
				continue
			}
			if op == "notIn" {
				s.w("NOT ")
			}
			s.w(lhs, " IN (")
			for i, it := range list {
				if i > 0 {
					s.w(", ")
				}
				s.w(val(it))
			}
			s.w(")")
		case "lt", "lte", "gt", "gte":
			sym := map[string]string{"lt": " < ", "lte": " <= ", "gt": " > ", "gte": " >= "}[op]
			s.w(lhs, sym, val(x))
		case "contains", "startsWith", "endsWith":
			str, _ := x.(string)
			esc := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(str)
			switch op {
			case "contains":
				esc = "%" + esc + "%"
			case "startsWith":
				esc = esc + "%"
			case "endsWith":
				esc = "%" + esc
			}
			like := " LIKE "
			if insensitive {
				like = " ILIKE "
			}
			s.w(col, "::text", like, s.param(esc))
		case "has":
			s.w(r.param(s, elem, x), " = ANY(", col, ")")
		case "hasEvery":
			s.w(col, " @> ", r.param(s, f, x))
		case "hasSome":
			s.w(col, " && ", r.param(s, f, x))
		case "isEmpty":
			if x == true {
				s.w("COALESCE(cardinality(", col, "), 0) = 0")
			} else {
				s.w("cardinality(", col, ") > 0")
			}
		case "search":
			str, _ := x.(string)
			s.w("to_tsvector(", col, "::text) @@ to_tsquery(", s.param(str), ")")
		default:
			return fmt.Errorf("gode: the filter %s of %s is not supported", op, f.Name)
		}
	}
	if first {
		s.w("TRUE")
	}
	s.w(")")
	return nil
}

// relationWhere writes a filter of a relation: some, every, none of a
// list; is, isNot, or the where of a to-one.
func (r *godePRun) relationWhere(s *godePSQL, m *godePModel, alias string, f *godePField, v any) error {
	l, err := r.link(m, f)
	if err != nil {
		return err
	}
	exists := func(not bool, w *godePObj, negate bool) error {
		a := s.alias()
		if not {
			s.w("NOT ")
		}
		s.w("EXISTS (SELECT 1 FROM ", godePTable(l.target), " AS ", a, " WHERE ")
		for j := range l.from {
			if j > 0 {
				s.w(" AND ")
			}
			s.w(godePCol(a, l.to[j]), " = ", godePCol(alias, l.from[j]))
		}
		if w != nil && len(w.keys) > 0 {
			s.w(" AND ")
			if negate {
				s.w("NOT (")
			}
			if err := r.where(s, l.target, a, w); err != nil {
				return err
			}
			if negate {
				s.w(")")
			}
		}
		s.w(")")
		return nil
	}
	o, _ := v.(*godePObj)
	if v == nil {
		// A to-one that is null.
		return exists(true, nil, false)
	}
	if f.List {
		first := true
		for _, k := range o.keys {
			if !first {
				s.w(" AND ")
			}
			first = false
			w, _ := o.get(k).(*godePObj)
			switch k {
			case "some":
				err = exists(false, w, false)
			case "none":
				err = exists(true, w, false)
			case "every":
				err = exists(true, w, true)
			default:
				return fmt.Errorf("gode: the relation filter %s of %s is not supported", k, f.Name)
			}
			if err != nil {
				return err
			}
		}
		if first {
			s.w("TRUE")
		}
		return nil
	}
	if o != nil && (o.has("is") || o.has("isNot")) {
		first := true
		for _, k := range o.keys {
			if !first {
				s.w(" AND ")
			}
			first = false
			w, _ := o.get(k).(*godePObj)
			switch {
			case k == "is" && o.get(k) == nil:
				err = exists(true, nil, false)
			case k == "is":
				err = exists(false, w, false)
			case k == "isNot" && o.get(k) == nil:
				err = exists(false, nil, false)
			case k == "isNot":
				err = exists(true, w, false)
			}
			if err != nil {
				return err
			}
		}
		return nil
	}
	return exists(false, o, false)
}

// count is count(): a number, or the counts of select.
func (r *godePRun) count(m *godePModel, a *godePObj) ([]byte, error) {
	s := &godePSQL{}
	sel := a.get("select")
	var fields []string
	if so, ok := sel.(*godePObj); ok {
		fields = so.keys
	}
	inner := &godePSQL{}
	inner.w("SELECT ")
	if len(fields) == 0 {
		inner.w("1")
	} else {
		for i, k := range fields {
			if i > 0 {
				inner.w(", ")
			}
			if k == "_all" {
				inner.w("1 AS godep_all")
				continue
			}
			f := m.fields[k]
			if f == nil {
				return nil, fmt.Errorf("gode: unknown field %s of %s in count", k, m.Name)
			}
			inner.w(godePCol("t0", f))
		}
	}
	inner.w(" FROM ", godePTable(m), " AS t0")
	if w := a.obj("where"); w != nil && len(w.keys) > 0 {
		inner.w(" WHERE ")
		if err := r.where(inner, m, "t0", w); err != nil {
			return nil, err
		}
	}
	order, err := r.orderBy(inner, m, "t0", a.get("orderBy"))
	if err != nil {
		return nil, err
	}
	if len(order) > 0 {
		inner.w(" ORDER BY ", strings.Join(order, ", "))
	}
	if t, ok := a.num("take"); ok {
		inner.w(" LIMIT ", strconv.Itoa(int(math.Abs(t))))
	}
	if sk, ok := a.num("skip"); ok && sk > 0 {
		inner.w(" OFFSET ", strconv.Itoa(int(sk)))
	}
	s.args = inner.args
	s.w("SELECT ")
	if len(fields) == 0 {
		s.w("COUNT(*)")
	} else {
		for i, k := range fields {
			if i > 0 {
				s.w(", ")
			}
			if k == "_all" {
				s.w("COUNT(*)")
				continue
			}
			s.w("COUNT(", godePIdent(m.fields[k].DBName), ")")
		}
	}
	s.w(" FROM (", inner.b.String(), ") AS godep_c")
	rows, err := r.query(m, s)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	n := len(fields)
	if n == 0 {
		n = 1
	}
	vals := make([]int64, n)
	ptrs := make([]any, n)
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	if rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
	}
	if len(fields) == 0 {
		return []byte(strconv.FormatInt(vals[0], 10)), nil
	}
	row := &godePRow{vals: map[string]json.RawMessage{}}
	for i, k := range fields {
		row.set(k, json.RawMessage(strconv.FormatInt(vals[i], 10)))
	}
	return row.json(), nil
}

// godePAggs are the aggregates of aggregate and groupBy.
var godePAggs = []string{"_count", "_avg", "_sum", "_min", "_max"}

type godePAggCol struct {
	agg   string
	field string // "_all" for _count's
	f     *godePField
}

func (r *godePRun) aggCols(m *godePModel, a *godePObj) ([]godePAggCol, error) {
	var out []godePAggCol
	for _, agg := range godePAggs {
		v := a.get(agg)
		if v == nil || v == false {
			continue
		}
		if v == true && agg == "_count" {
			out = append(out, godePAggCol{agg: agg, field: "_all"})
			continue
		}
		o, ok := v.(*godePObj)
		if !ok {
			continue
		}
		for _, k := range o.keys {
			if o.get(k) != true {
				continue
			}
			if k == "_all" {
				out = append(out, godePAggCol{agg: agg, field: "_all"})
				continue
			}
			f := m.fields[k]
			if f == nil {
				return nil, fmt.Errorf("gode: unknown field %s of %s in %s", k, m.Name, agg)
			}
			out = append(out, godePAggCol{agg: agg, field: k, f: f})
		}
	}
	return out, nil
}

func (r *godePRun) aggExpr(c godePAggCol, alias string) string {
	if c.field == "_all" {
		return "COUNT(*)::text"
	}
	col := godePCol(alias, c.f)
	switch c.agg {
	case "_count":
		return "COUNT(" + col + ")::text"
	case "_avg":
		return "AVG(" + col + ")::text"
	case "_sum":
		return "SUM(" + col + ")::text"
	case "_min":
		return r.colExprOf("MIN("+col+")", c.f)
	case "_max":
		return r.colExprOf("MAX("+col+")", c.f)
	}
	return "NULL"
}

func (r *godePRun) colExprOf(expr string, f *godePField) string {
	if f.Type == "DateTime" {
		return "(extract(epoch from " + expr + ") * 1000)::text"
	}
	return expr + "::text"
}

// aggValue is the JSON of an aggregate: _count a number, _avg a number
// (a Decimal of Decimals), _sum of the field's type, _min and _max of it.
func (r *godePRun) aggValue(c godePAggCol, v sql.NullString) json.RawMessage {
	if c.field == "_all" || c.agg == "_count" {
		if !v.Valid {
			return json.RawMessage("0")
		}
		return json.RawMessage(v.String)
	}
	if !v.Valid {
		return json.RawMessage("null")
	}
	f := c.f
	if c.agg == "_avg" && f.Type != "Decimal" {
		f = &godePField{Type: "Float"}
	}
	if c.agg == "_avg" || c.agg == "_sum" {
		if f.Type == "Decimal" {
			return r.value(f, v)
		}
		n, err := strconv.ParseFloat(v.String, 64)
		if err != nil {
			return json.RawMessage("null")
		}
		return json.RawMessage(strconv.FormatFloat(n, 'g', -1, 64))
	}
	return r.value(f, v)
}

func godePAggJSON(cols []godePAggCol, vals []json.RawMessage) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	for _, agg := range godePAggs {
		var b []byte
		for i, c := range cols {
			if c.agg != agg {
				continue
			}
			if b == nil {
				b = []byte{'{'}
			} else {
				b = append(b, ',')
			}
			b = strconv.AppendQuote(b, c.field)
			b = append(b, ':')
			b = append(b, vals[i]...)
		}
		if b != nil {
			if b[0] == '{' {
				b = append(b, '}')
			}
			out[agg] = b
		}
	}
	return out
}

func (r *godePRun) aggregate(m *godePModel, a *godePObj) ([]byte, error) {
	cols, err := r.aggCols(m, a)
	if err != nil {
		return nil, err
	}
	countTrue := a.get("_count") == true
	inner := &godePSQL{}
	inner.w("SELECT * FROM ", godePTable(m), " AS t0")
	if w := a.obj("where"); w != nil && len(w.keys) > 0 {
		inner.w(" WHERE ")
		if err := r.where(inner, m, "t0", w); err != nil {
			return nil, err
		}
	}
	order, err := r.orderBy(inner, m, "t0", a.get("orderBy"))
	if err != nil {
		return nil, err
	}
	if len(order) > 0 {
		inner.w(" ORDER BY ", strings.Join(order, ", "))
	}
	if t, ok := a.num("take"); ok {
		inner.w(" LIMIT ", strconv.Itoa(int(math.Abs(t))))
	}
	if sk, ok := a.num("skip"); ok && sk > 0 {
		inner.w(" OFFSET ", strconv.Itoa(int(sk)))
	}
	s := &godePSQL{args: inner.args}
	exprs := make([]string, len(cols))
	for i, c := range cols {
		exprs[i] = r.aggExpr(c, "t0")
	}
	if len(exprs) == 0 {
		exprs = []string{"1"}
	}
	s.w("SELECT ", strings.Join(exprs, ", "), " FROM (", inner.b.String(), ") AS t0")
	rows, err := r.query(m, s)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	vals := make([]sql.NullString, len(exprs))
	ptrs := make([]any, len(exprs))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	if rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
	}
	jv := make([]json.RawMessage, len(cols))
	for i, c := range cols {
		jv[i] = r.aggValue(c, vals[i])
	}
	parts := godePAggJSON(cols, jv)
	if countTrue {
		for i, c := range cols {
			if c.agg == "_count" {
				parts["_count"] = jv[i]
			}
		}
	}
	row := &godePRow{vals: map[string]json.RawMessage{}}
	for _, agg := range godePAggs {
		if p, ok := parts[agg]; ok {
			row.set(agg, p)
		}
	}
	return row.json(), nil
}

func (r *godePRun) groupBy(m *godePModel, a *godePObj) ([]byte, error) {
	var by []*godePField
	switch x := a.get("by").(type) {
	case []any:
		for _, it := range x {
			name, _ := it.(string)
			f := m.fields[name]
			if f == nil {
				return nil, fmt.Errorf("gode: unknown field %s of %s in groupBy", name, m.Name)
			}
			by = append(by, f)
		}
	case string:
		if f := m.fields[x]; f != nil {
			by = append(by, f)
		}
	}
	cols, err := r.aggCols(m, a)
	if err != nil {
		return nil, err
	}
	countTrue := a.get("_count") == true
	s := &godePSQL{}
	exprs := []string{}
	for _, f := range by {
		exprs = append(exprs, r.colExpr("t0", f))
	}
	for _, c := range cols {
		exprs = append(exprs, r.aggExpr(c, "t0"))
	}
	s.w("SELECT ", strings.Join(exprs, ", "), " FROM ", godePTable(m), " AS t0")
	if w := a.obj("where"); w != nil && len(w.keys) > 0 {
		s.w(" WHERE ")
		if err := r.where(s, m, "t0", w); err != nil {
			return nil, err
		}
	}
	if len(by) > 0 {
		gcols := make([]string, len(by))
		for i, f := range by {
			gcols[i] = godePCol("t0", f)
		}
		s.w(" GROUP BY ", strings.Join(gcols, ", "))
	}
	if h := a.obj("having"); h != nil && len(h.keys) > 0 {
		s.w(" HAVING ")
		if err := r.having(s, m, h); err != nil {
			return nil, err
		}
	}
	// orderBy: of the fields, or of an aggregate ({ _count: { id: "desc" } }).
	var order []string
	var items []*godePObj
	switch x := a.get("orderBy").(type) {
	case *godePObj:
		items = []*godePObj{x}
	case []any:
		for _, it := range x {
			if o, ok := it.(*godePObj); ok {
				items = append(items, o)
			}
		}
	}
	for _, it := range items {
		for _, k := range it.keys {
			if strings.HasPrefix(k, "_") {
				o, _ := it.get(k).(*godePObj)
				for _, fk := range o.keys {
					dir := strings.ToUpper(o.str(fk))
					fn := map[string]string{"_count": "COUNT", "_avg": "AVG", "_sum": "SUM", "_min": "MIN", "_max": "MAX"}[k]
					if f := m.fields[fk]; f != nil {
						order = append(order, fn+"("+godePCol("t0", f)+") "+dir)
					}
				}
				continue
			}
			sub, err := r.orderBy(s, m, "t0", &godePObj{keys: []string{k}, vals: map[string]any{k: it.get(k)}})
			if err != nil {
				return nil, err
			}
			order = append(order, sub...)
		}
	}
	if len(order) > 0 {
		s.w(" ORDER BY ", strings.Join(order, ", "))
	}
	if t, ok := a.num("take"); ok {
		s.w(" LIMIT ", strconv.Itoa(int(math.Abs(t))))
	}
	if sk, ok := a.num("skip"); ok && sk > 0 {
		s.w(" OFFSET ", strconv.Itoa(int(sk)))
	}
	rows, err := r.query(m, s)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	vals := make([]sql.NullString, len(exprs))
	ptrs := make([]any, len(exprs))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	var out []*godePRow
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := &godePRow{vals: map[string]json.RawMessage{}}
		for i, f := range by {
			row.set(f.Name, r.value(f, vals[i]))
		}
		jv := make([]json.RawMessage, len(cols))
		for i, c := range cols {
			jv[i] = r.aggValue(c, vals[len(by)+i])
		}
		parts := godePAggJSON(cols, jv)
		if countTrue {
			for i, c := range cols {
				if c.agg == "_count" {
					parts["_count"] = jv[i]
				}
			}
		}
		for _, agg := range godePAggs {
			if p, ok := parts[agg]; ok {
				row.set(agg, p)
			}
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, godePDBError(m, err)
	}
	return godePRowsJSON(out), nil
}

// having writes groupBy's having: of fields' aggregates, as
// { amount: { _sum: { gt: 10 } } }.
func (r *godePRun) having(s *godePSQL, m *godePModel, h *godePObj) error {
	for i, k := range h.keys {
		if i > 0 {
			s.w(" AND ")
		}
		f := m.fields[k]
		o, _ := h.get(k).(*godePObj)
		if f == nil || o == nil {
			return fmt.Errorf("gode: the having of %s is not supported", k)
		}
		for j, agg := range o.keys {
			if j > 0 {
				s.w(" AND ")
			}
			fn := map[string]string{"_count": "COUNT", "_avg": "AVG", "_sum": "SUM", "_min": "MIN", "_max": "MAX"}[agg]
			cond, _ := o.get(agg).(*godePObj)
			if fn == "" || cond == nil {
				return fmt.Errorf("gode: the having of %s is not supported", k)
			}
			for c, op := range cond.keys {
				if c > 0 {
					s.w(" AND ")
				}
				sym := map[string]string{"equals": " = ", "lt": " < ", "lte": " <= ", "gt": " > ", "gte": " >= ", "not": " <> "}[op]
				if sym == "" {
					return fmt.Errorf("gode: the having filter %s is not supported", op)
				}
				s.w(fn, "(", godePCol("t0", f), ")", sym, s.param(godePArg(cond.get(op))), "::numeric")
			}
		}
	}
	return nil
}

// godeP ids: cuid, uuid and nanoid of Prisma's defaults.
var godePCounter atomic.Uint32

func godePCuid() string {
	const alphabet = "0123456789abcdefghijklmnopqrstuvwxyz"
	b36 := func(n uint64, width int) string {
		s := strconv.FormatUint(n, 36)
		for len(s) < width {
			s = "0" + s
		}
		return s[len(s)-width:]
	}
	var r [8]byte
	rand.Read(r[:])
	host, _ := os.Hostname()
	var fp uint64
	for _, c := range host {
		fp = fp*31 + uint64(c)
	}
	fp += uint64(os.Getpid())
	_ = alphabet
	return "c" + b36(uint64(time.Now().UnixMilli()), 8) + b36(uint64(godePCounter.Add(1)), 4) + b36(fp, 4) +
		b36(uint64(binary.BigEndian.Uint32(r[:4])), 4) + b36(uint64(binary.BigEndian.Uint32(r[4:])), 4)
}

func godePUUID(version int) string {
	var b [16]byte
	rand.Read(b[:])
	if version == 7 {
		ms := uint64(time.Now().UnixMilli())
		b[0], b[1], b[2], b[3], b[4], b[5] = byte(ms>>40), byte(ms>>32), byte(ms>>24), byte(ms>>16), byte(ms>>8), byte(ms)
		b[6] = b[6]&0x0f | 0x70
	} else {
		b[6] = b[6]&0x0f | 0x40
	}
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

func godePNanoid(size int) string {
	const alphabet = "useandom-26T198340PX75pxJACKVERYMINDBUSHWOLF_GQZbfghjklqvwyzrict"
	b := make([]byte, size)
	rand.Read(b)
	for i := range b {
		b[i] = alphabet[b[i]&63]
	}
	return string(b)
}

// clientDefault is the value of a default Prisma's client makes, not the
// database's: cuid(), uuid(), nanoid(), ulid().
func godePClientDefault(f *godePField) (any, bool) {
	if f.Default == nil {
		return nil, false
	}
	switch f.Default.Func {
	case "cuid":
		return godePCuid(), true
	case "uuid":
		v := 4
		if len(f.Default.Args) > 0 {
			if n, ok := f.Default.Args[0].(float64); ok {
				v = int(n)
			}
		}
		return godePUUID(v), true
	case "nanoid":
		n := 21
		if len(f.Default.Args) > 0 {
			if x, ok := f.Default.Args[0].(float64); ok {
				n = int(x)
			}
		}
		return godePNanoid(n), true
	}
	return nil, false
}

// create inserts a record of data, with the records it relates, and gives
// its key.
func (r *godePRun) create(m *godePModel, data *godePObj) (godePKey, error) {
	if data == nil {
		data = &godePObj{vals: map[string]any{}}
	}
	cols, vals := []string{}, []string{}
	s := &godePSQL{}
	set := map[string]bool{}
	now := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	var after []func(key godePKey, parent map[string]string) error
	for _, k := range data.keys {
		v := data.get(k)
		f := m.fields[k]
		if f == nil {
			return nil, fmt.Errorf("gode: unknown field %s of %s in data", k, m.Name)
		}
		if f.Kind == "object" {
			fn, err := r.relationWrite(m, f, v, s, &cols, &vals, set, true)
			if err != nil {
				return nil, err
			}
			if fn != nil {
				after = append(after, fn)
			}
			continue
		}
		if o, ok := v.(*godePObj); ok && o.has("set") && len(o.keys) == 1 && f.Type != "Json" {
			v = o.get("set")
		}
		cols = append(cols, godePIdent(f.DBName))
		if v == nil && f.Type != "Json" {
			vals = append(vals, "NULL")
		} else if v == nil {
			vals = append(vals, "NULL")
		} else {
			vals = append(vals, r.param(s, f, v))
		}
		set[f.Name] = true
	}
	for _, f := range m.Fields {
		if set[f.Name] || f.Kind == "object" {
			continue
		}
		if v, ok := godePClientDefault(f); ok {
			cols = append(cols, godePIdent(f.DBName))
			vals = append(vals, r.param(s, f, v))
			set[f.Name] = true
		} else if f.UpdatedAt {
			cols = append(cols, godePIdent(f.DBName))
			vals = append(vals, r.param(s, f, now))
			set[f.Name] = true
		}
	}
	q := &godePSQL{args: s.args}
	q.w("INSERT INTO ", godePTable(m))
	if len(cols) == 0 {
		q.w(" DEFAULT VALUES")
	} else {
		q.w(" (", strings.Join(cols, ", "), ") VALUES (", strings.Join(vals, ", "), ")")
	}
	// The key, and the columns the related records reference.
	ret := []*godePField{}
	retSeen := map[string]bool{}
	for _, f := range m.PrimaryKey {
		ret = append(ret, m.fields[f])
		retSeen[f] = true
	}
	for _, f := range m.Fields {
		if !retSeen[f.Name] && f.Kind != "object" && !f.List && f.Type != "Json" {
			ret = append(ret, f)
			retSeen[f.Name] = true
		}
	}
	names := make([]string, len(ret))
	for i, f := range ret {
		names[i] = godePIdent(f.DBName) + "::text"
	}
	q.w(" RETURNING ", strings.Join(names, ", "))
	rows, err := r.query(m, q)
	if err != nil {
		return nil, err
	}
	out := make([]sql.NullString, len(ret))
	ptrs := make([]any, len(ret))
	for i := range out {
		ptrs[i] = &out[i]
	}
	if !rows.Next() {
		rows.Close()
		return nil, fmt.Errorf("gode: the insert into %s gave no row", m.Name)
	}
	if err := rows.Scan(ptrs...); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	key := godePKey{}
	parent := map[string]string{}
	for i, f := range ret {
		parent[f.Name] = out[i].String
		if !out[i].Valid {
			parent[f.Name] = "\x00null"
		}
	}
	for _, f := range m.PrimaryKey {
		key[f] = parent[f]
	}
	for _, fn := range after {
		if err := fn(key, parent); err != nil {
			return nil, err
		}
	}
	return key, nil
}

// relationWrite reads a relation of data: on the side of the foreign key
// (connect, create of the record referenced) it sets the columns of the
// write; on the other (create, createMany, connect of the records that
// reference it) it gives what runs after it.
func (r *godePRun) relationWrite(m *godePModel, f *godePField, v any, s *godePSQL, cols, vals *[]string, set map[string]bool, creating bool) (func(godePKey, map[string]string) error, error) {
	l, err := r.link(m, f)
	if err != nil {
		return nil, err
	}
	o, _ := v.(*godePObj)
	if o == nil {
		return nil, fmt.Errorf("gode: the write of the relation %s.%s is not an object", m.Name, f.Name)
	}
	ownsKey := f.Relation != nil && len(f.Relation.Fields) > 0
	if ownsKey {
		// This record references the other: its key columns.
		setFK := func(vals2 map[string]string) {
			for i, from := range l.from {
				*cols = append(*cols, godePIdent(from.DBName))
				v := vals2[l.to[i].Name]
				if v == "\x00null" {
					*vals = append(*vals, "NULL")
				} else {
					*vals = append(*vals, r.param(s, from, v))
				}
				set[from.Name] = true
			}
		}
		for _, op := range o.keys {
			switch op {
			case "connect":
				w, _ := o.get(op).(*godePObj)
				ref, err := r.refValues(l.target, w, l.to)
				if err != nil {
					return nil, err
				}
				if ref == nil {
					return nil, &godePError{Code: "P2025", Meta: map[string]any{"modelName": m.Name, "cause": fmt.Sprintf("No '%s' record(s) (needed to inline the relation on '%s' record(s)) was found for a nested connect on one-to-many relation '%s'.", l.target.Name, m.Name, godePRelName(m, f))},
						Msg: "An operation failed because it depends on one or more records that were required but not found."}
				}
				setFK(ref)
			case "create":
				cd, _ := o.get(op).(*godePObj)
				key, err := r.create(l.target, cd)
				if err != nil {
					return nil, err
				}
				ref, err := r.refValues(l.target, godePKeyWhere(l.target, key), l.to)
				if err != nil {
					return nil, err
				}
				setFK(ref)
			case "connectOrCreate":
				co, _ := o.get(op).(*godePObj)
				ref, err := r.refValues(l.target, co.obj("where"), l.to)
				if err != nil {
					return nil, err
				}
				if ref == nil {
					key, err := r.create(l.target, co.obj("create"))
					if err != nil {
						return nil, err
					}
					if ref, err = r.refValues(l.target, godePKeyWhere(l.target, key), l.to); err != nil {
						return nil, err
					}
				}
				setFK(ref)
			case "disconnect":
				if !creating && o.get(op) == true {
					for _, from := range l.from {
						*cols = append(*cols, godePIdent(from.DBName))
						*vals = append(*vals, "NULL")
						set[from.Name] = true
					}
				}
			default:
				return nil, fmt.Errorf("gode: the nested %s of %s.%s is not supported", op, m.Name, f.Name)
			}
		}
		return nil, nil
	}
	// The other records reference this one.
	return func(key godePKey, parent map[string]string) error {
		fk := &godePObj{vals: map[string]any{}}
		for i, to := range l.to {
			fk.keys = append(fk.keys, to.Name)
			fk.vals[to.Name] = parent[l.from[i].Name]
		}
		withFK := func(d *godePObj) *godePObj {
			out := &godePObj{vals: map[string]any{}}
			for _, k := range d.keys {
				out.keys = append(out.keys, k)
				out.vals[k] = d.vals[k]
			}
			for _, k := range fk.keys {
				if !out.has(k) {
					out.keys = append(out.keys, k)
				}
				out.vals[k] = fk.vals[k]
			}
			return out
		}
		for _, op := range o.keys {
			items := godePList(o.get(op))
			switch op {
			case "create":
				for _, it := range items {
					d, _ := it.(*godePObj)
					if d == nil {
						continue
					}
					if _, err := r.create(l.target, withFK(d)); err != nil {
						return err
					}
				}
			case "createMany":
				cm, _ := o.get(op).(*godePObj)
				var data []any
				for _, it := range godePList(cm.get("data")) {
					if d, ok := it.(*godePObj); ok {
						data = append(data, withFK(d))
					}
				}
				args := &godePObj{keys: []string{"data", "skipDuplicates"}, vals: map[string]any{"data": data, "skipDuplicates": cm.get("skipDuplicates")}}
				if _, err := r.createMany(l.target, args, false); err != nil {
					return err
				}
			case "connect", "set":
				if op == "set" {
					q := &godePSQL{}
					q.w("UPDATE ", godePTable(l.target), " AS t0 SET ")
					for i, to := range l.to {
						if i > 0 {
							q.w(", ")
						}
						q.w(godePIdent(to.DBName), " = NULL")
					}
					q.w(" WHERE ")
					if err := r.where(q, l.target, "t0", fk); err != nil {
						return err
					}
					if _, err := r.exec(l.target, q); err != nil {
						return err
					}
				}
				for _, it := range items {
					w, _ := it.(*godePObj)
					q := &godePSQL{}
					q.w("UPDATE ", godePTable(l.target), " AS t0 SET ")
					for i, to := range l.to {
						if i > 0 {
							q.w(", ")
						}
						q.w(godePIdent(to.DBName), " = ", r.param(q, to, fk.get(to.Name)))
					}
					q.w(" WHERE ")
					if err := r.where(q, l.target, "t0", w); err != nil {
						return err
					}
					n, err := r.exec(l.target, q)
					if err != nil {
						return err
					}
					if n == 0 {
						return &godePError{Code: "P2025", Meta: map[string]any{"modelName": m.Name},
							Msg: fmt.Sprintf("An operation failed because it depends on one or more records that were required but not found. Expected 1 records to be connected, found only 0.")}
					}
				}
			case "deleteMany", "updateMany", "update", "delete", "disconnect", "upsert":
				if creating {
					return fmt.Errorf("gode: the nested %s of %s.%s in a create", op, m.Name, f.Name)
				}
				for _, it := range items {
					d, _ := it.(*godePObj)
					if it == true {
						d = &godePObj{vals: map[string]any{}}
					}
					if d == nil {
						continue
					}
					where := fk
					if w := d.obj("where"); w != nil && op != "deleteMany" {
						where = &godePObj{keys: []string{"AND"}, vals: map[string]any{"AND": []any{fk, w}}}
					} else if op == "deleteMany" || op == "disconnect" {
						where = &godePObj{keys: []string{"AND"}, vals: map[string]any{"AND": []any{fk, d}}}
					}
					switch op {
					case "deleteMany", "delete":
						q := &godePSQL{}
						q.w("DELETE FROM ", godePTable(l.target), " AS t0 WHERE ")
						if err := r.where(q, l.target, "t0", where); err != nil {
							return err
						}
						if _, err := r.exec(l.target, q); err != nil {
							return err
						}
					case "disconnect":
						q := &godePSQL{}
						q.w("UPDATE ", godePTable(l.target), " AS t0 SET ")
						for i, to := range l.to {
							if i > 0 {
								q.w(", ")
							}
							q.w(godePIdent(to.DBName), " = NULL")
						}
						q.w(" WHERE ")
						if err := r.where(q, l.target, "t0", where); err != nil {
							return err
						}
						if _, err := r.exec(l.target, q); err != nil {
							return err
						}
					case "updateMany", "update":
						args := &godePObj{keys: []string{"where", "data"}, vals: map[string]any{"where": where, "data": d.get("data")}}
						if !d.has("data") {
							args.vals["data"] = d
						}
						if _, err := r.updateMany(l.target, args); err != nil {
							return err
						}
					case "upsert":
						k, err := r.findKey(l.target, where)
						if err != nil {
							return err
						}
						if k == nil {
							if _, err := r.create(l.target, withFK(d.obj("create"))); err != nil {
								return err
							}
						} else if _, err := r.update(l.target, k, d.obj("update")); err != nil {
							return err
						}
					}
				}
			default:
				return fmt.Errorf("gode: the nested %s of %s.%s is not supported", op, m.Name, f.Name)
			}
		}
		return nil
	}, nil
}

func godePRelName(m *godePModel, f *godePField) string {
	if f.Relation != nil && f.Relation.Name != "" {
		return f.Relation.Name
	}
	a, b := m.Name, f.Type
	if b < a {
		a, b = b, a
	}
	return a + "To" + b
}

func godePList(v any) []any {
	switch x := v.(type) {
	case []any:
		return x
	case nil:
		return nil
	}
	return []any{v}
}

func godePKeyWhere(m *godePModel, key godePKey) *godePObj {
	w := &godePObj{vals: map[string]any{}}
	for _, f := range m.PrimaryKey {
		w.keys = append(w.keys, f)
		w.vals[f] = key[f]
	}
	return w
}

// refValues are the values of fields of the record a where finds, nil if
// none.
func (r *godePRun) refValues(m *godePModel, where *godePObj, fields []*godePField) (map[string]string, error) {
	s := &godePSQL{}
	names := make([]string, len(fields))
	for i, f := range fields {
		names[i] = godePCol("t0", f) + "::text"
	}
	s.w("SELECT ", strings.Join(names, ", "), " FROM ", godePTable(m), " AS t0 WHERE ")
	if err := r.where(s, m, "t0", where); err != nil {
		return nil, err
	}
	s.w(" LIMIT 1")
	rows, err := r.query(m, s)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, rows.Err()
	}
	out := make([]sql.NullString, len(fields))
	ptrs := make([]any, len(fields))
	for i := range out {
		ptrs[i] = &out[i]
	}
	if err := rows.Scan(ptrs...); err != nil {
		return nil, err
	}
	vals := map[string]string{}
	for i, f := range fields {
		vals[f.Name] = out[i].String
		if !out[i].Valid {
			vals[f.Name] = "\x00null"
		}
	}
	return vals, nil
}

func (r *godePRun) createMany(m *godePModel, a *godePObj, returning bool) (int64, error) {
	items := godePList(a.get("data"))
	if len(items) == 0 {
		return 0, nil
	}
	// The columns any item sets, with the client's defaults.
	colSet := map[string]bool{}
	for _, it := range items {
		if d, ok := it.(*godePObj); ok {
			for _, k := range d.keys {
				colSet[k] = true
			}
		}
	}
	var fields []*godePField
	for _, f := range m.Fields {
		if f.Kind == "object" {
			continue
		}
		_, gen := godePClientDefault(f)
		if colSet[f.Name] || gen || f.UpdatedAt {
			fields = append(fields, f)
		}
	}
	s := &godePSQL{}
	names := make([]string, len(fields))
	for i, f := range fields {
		names[i] = godePIdent(f.DBName)
	}
	s.w("INSERT INTO ", godePTable(m), " (", strings.Join(names, ", "), ") VALUES ")
	now := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	for i, it := range items {
		d, _ := it.(*godePObj)
		if i > 0 {
			s.w(", ")
		}
		s.w("(")
		for j, f := range fields {
			if j > 0 {
				s.w(", ")
			}
			v, has := d.vals[f.Name]
			switch {
			case has && v == nil:
				s.w("NULL")
			case has:
				if o, ok := v.(*godePObj); ok && o.has("set") && len(o.keys) == 1 && f.Type != "Json" {
					v = o.get("set")
				}
				s.w(r.param(s, f, v))
			default:
				if g, ok := godePClientDefault(f); ok {
					s.w(r.param(s, f, g))
				} else if f.UpdatedAt {
					s.w(r.param(s, f, now))
				} else {
					s.w("DEFAULT")
				}
			}
		}
		s.w(")")
	}
	if a.get("skipDuplicates") == true {
		s.w(" ON CONFLICT DO NOTHING")
	}
	return r.exec(m, s)
}

func (r *godePRun) createManyAndReturn(m *godePModel, a *godePObj) ([]byte, error) {
	var keys []godePKey
	for _, it := range godePList(a.get("data")) {
		d, _ := it.(*godePObj)
		key, err := r.create(m, d)
		if err != nil {
			return nil, err
		}
		keys = append(keys, key)
	}
	var out []*godePRow
	for _, key := range keys {
		b := &godePObj{keys: []string{"where", "take"}, vals: map[string]any{"where": godePKeyWhere(m, key), "take": json.Number("1")}}
		for _, k := range []string{"select", "omit", "include"} {
			if a.has(k) {
				b.keys = append(b.keys, k)
				b.vals[k] = a.get(k)
			}
		}
		rows, err := r.findMany(m, b, nil)
		if err != nil {
			return nil, err
		}
		out = append(out, rows...)
	}
	return godePRowsJSON(out), nil
}

// setList writes the SET of an update's data.
func (r *godePRun) setList(s *godePSQL, m *godePModel, data *godePObj, cols *[]string, after *[]func(godePKey, map[string]string) error) error {
	set := map[string]bool{}
	for _, k := range data.keys {
		v := data.get(k)
		f := m.fields[k]
		if f == nil {
			return fmt.Errorf("gode: unknown field %s of %s in data", k, m.Name)
		}
		if f.Kind == "object" {
			var c, vv []string
			fn, err := r.relationWrite(m, f, v, s, &c, &vv, set, false)
			if err != nil {
				return err
			}
			for i := range c {
				*cols = append(*cols, c[i]+" = "+vv[i])
			}
			if fn != nil {
				*after = append(*after, fn)
			}
			continue
		}
		col := godePIdent(f.DBName)
		set[f.Name] = true
		o, isOp := v.(*godePObj)
		if isOp && (f.Type == "Json" || f.Type == "Decimal" && o.has("d") && len(o.keys) == 1 || godePNullKind(v) != "") {
			isOp = false
		}
		if !isOp {
			if v == nil {
				*cols = append(*cols, col+" = NULL")
			} else {
				*cols = append(*cols, col+" = "+r.param(s, f, v))
			}
			continue
		}
		for _, op := range o.keys {
			x := o.get(op)
			switch op {
			case "set":
				if x == nil {
					*cols = append(*cols, col+" = NULL")
				} else {
					*cols = append(*cols, col+" = "+r.param(s, f, x))
				}
			case "increment":
				*cols = append(*cols, col+" = "+col+" + "+r.param(s, f, x))
			case "decrement":
				*cols = append(*cols, col+" = "+col+" - "+r.param(s, f, x))
			case "multiply":
				*cols = append(*cols, col+" = "+col+" * "+r.param(s, f, x))
			case "divide":
				*cols = append(*cols, col+" = "+col+" / "+r.param(s, f, x))
			case "push":
				elem := &godePField{Type: f.Type, Kind: f.Kind, DBType: f.DBType}
				if list, ok := x.([]any); ok {
					*cols = append(*cols, col+" = COALESCE("+col+", '{}') || "+r.param(s, f, list))
				} else {
					*cols = append(*cols, col+" = array_append(COALESCE("+col+", '{}'), "+r.param(s, elem, x)+")")
				}
			default:
				return fmt.Errorf("gode: the update %s of %s is not supported", op, f.Name)
			}
		}
	}
	now := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	for _, f := range m.Fields {
		if f.UpdatedAt && !set[f.Name] {
			*cols = append(*cols, godePIdent(f.DBName)+" = "+r.param(s, f, now))
		}
	}
	return nil
}

// update writes data on the record of key, and gives its key (which data
// may change).
func (r *godePRun) update(m *godePModel, key godePKey, data *godePObj) (godePKey, error) {
	if data == nil {
		data = &godePObj{vals: map[string]any{}}
	}
	s := &godePSQL{}
	var cols []string
	var after []func(godePKey, map[string]string) error
	if err := r.setList(s, m, data, &cols, &after); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(m.Fields))
	var ret []*godePField
	for _, f := range m.Fields {
		if f.Kind != "object" && !f.List && f.Type != "Json" {
			names = append(names, godePIdent(f.DBName)+"::text")
			ret = append(ret, f)
		}
	}
	if len(cols) > 0 {
		s.w("UPDATE ", godePTable(m), " AS t0 SET ", strings.Join(cols, ", "), " WHERE ")
	} else {
		s.w("SELECT ", strings.Join(names, ", "), " FROM ", godePTable(m), " AS t0 WHERE ")
	}
	r.keyWhere(s, m, "t0", key)
	if len(cols) > 0 {
		s.w(" RETURNING ", strings.Join(names, ", "))
	}
	rows, err := r.query(m, s)
	if err != nil {
		return nil, err
	}
	out := make([]sql.NullString, len(ret))
	ptrs := make([]any, len(ret))
	for i := range out {
		ptrs[i] = &out[i]
	}
	if !rows.Next() {
		rows.Close()
		return nil, &godePError{Code: "P2025", Meta: map[string]any{"modelName": m.Name, "cause": "Record to update not found."},
			Msg: "An operation failed because it depends on one or more records that were required but not found. Record to update not found."}
	}
	err = rows.Scan(ptrs...)
	rows.Close()
	if err != nil {
		return nil, err
	}
	parent := map[string]string{}
	for i, f := range ret {
		parent[f.Name] = out[i].String
		if !out[i].Valid {
			parent[f.Name] = "\x00null"
		}
	}
	nk := godePKey{}
	for _, f := range m.PrimaryKey {
		nk[f] = parent[f]
	}
	for _, fn := range after {
		if err := fn(nk, parent); err != nil {
			return nil, err
		}
	}
	return nk, nil
}

func (r *godePRun) updateMany(m *godePModel, a *godePObj) (int64, error) {
	data := a.obj("data")
	if data == nil {
		data = &godePObj{vals: map[string]any{}}
	}
	s := &godePSQL{}
	var cols []string
	var after []func(godePKey, map[string]string) error
	if err := r.setList(s, m, data, &cols, &after); err != nil {
		return 0, err
	}
	if len(after) > 0 {
		return 0, fmt.Errorf("gode: updateMany of %s writes no relations", m.Name)
	}
	if len(cols) == 0 {
		return 0, nil
	}
	s.w("UPDATE ", godePTable(m), " AS t0 SET ", strings.Join(cols, ", "))
	if w := a.obj("where"); w != nil && len(w.keys) > 0 {
		s.w(" WHERE ")
		if err := r.where(s, m, "t0", w); err != nil {
			return 0, err
		}
	}
	if lim, ok := a.num("limit"); ok {
		_ = lim
	}
	return r.exec(m, s)
}

// godePrismaRaw runs raw SQL with its values ($1, ...): the rows of a
// query, read into T, or the count of an execute.
func godePrismaRaw[T any](ctx context.Context, h float64, query, values string, exec bool) (T, error) {
	b, err := godePRawRun(ctx, h, query, values, exec)
	if err != nil {
		var zero T
		return zero, err
	}
	return godePDecode[T](b)
}

// godePRawRun runs raw SQL and gives its rows, or count, as JSON.
func godePRawRun(ctx context.Context, h float64, query, values string, exec bool) ([]byte, error) {
	defer godePYield(ctx)()
	var zero []byte
	conn := godePConnOf(h)
	q, unlock, err := conn.q()
	if err != nil {
		return zero, err
	}
	defer unlock()
	var params []any
	if list, ok := godePParse(values).([]any); ok {
		for _, v := range list {
			params = append(params, godePRawParam(v))
		}
	}
	if exec {
		res, err := q.ExecContext(ctx, query, params...)
		if err != nil {
			return zero, godePRawError(err)
		}
		n, _ := res.RowsAffected()
		return []byte(strconv.FormatInt(n, 10)), nil
	}
	rows, err := q.QueryContext(ctx, query, params...)
	if err != nil {
		return zero, godePRawError(err)
	}
	defer rows.Close()
	types, err := rows.ColumnTypes()
	if err != nil {
		return zero, err
	}
	cols, _ := rows.Columns()
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	b := []byte{'['}
	n := 0
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return zero, err
		}
		if n > 0 {
			b = append(b, ',')
		}
		n++
		b = append(b, '{')
		for i, c := range cols {
			if i > 0 {
				b = append(b, ',')
			}
			b = strconv.AppendQuote(b, c)
			b = append(b, ':')
			b = append(b, godePRawJSON(types[i].DatabaseTypeName(), vals[i])...)
		}
		b = append(b, '}')
	}
	if err := rows.Err(); err != nil {
		return zero, godePRawError(err)
	}
	b = append(b, ']')
	return b, nil
}

func godePRawError(err error) error {
	var pe *pq.Error
	if errors.As(err, &pe) {
		if pe.Code == "23505" || pe.Code == "23503" || pe.Code == "40001" || pe.Code == "40P01" {
			return godePDBError(nil, err)
		}
		return &godePError{Code: "P2010", Meta: map[string]any{"code": string(pe.Code), "message": pe.Message},
			Msg: "Raw query failed. Code: `" + string(pe.Code) + "`. Message: `" + pe.Message + "`"}
	}
	return godePDBError(nil, err)
}

// godePRawParam is a value of the program as a parameter of raw SQL: a
// Date (an ISO text) as a time, a list as an array.
func godePRawParam(v any) any {
	switch x := v.(type) {
	case json.Number:
		if i, err := x.Int64(); err == nil {
			return i
		}
		f, _ := x.Float64()
		return f
	case string:
		if len(x) >= 20 && x[4] == '-' && x[10] == 'T' && strings.HasSuffix(x, "Z") {
			if t, ok := godePTime(x); ok {
				return t
			}
		}
		return x
	case []any:
		strs := make([]string, len(x))
		allStr := true
		for i, it := range x {
			s, ok := it.(string)
			if !ok {
				allStr = false
				break
			}
			strs[i] = s
		}
		if allStr {
			return pq.Array(strs)
		}
		b, _ := json.Marshal(godePPlain(x))
		return string(b)
	case *godePObj:
		if x.has("d") && len(x.keys) == 1 {
			return x.str("d")
		}
		b, _ := json.Marshal(godePPlain(x))
		return string(b)
	}
	return v
}

// godePRawJSON is a column of raw SQL as Prisma gives it.
func godePRawJSON(typ string, v any) []byte {
	if v == nil {
		return []byte("null")
	}
	switch x := v.(type) {
	case int64:
		return strconv.AppendInt(nil, x, 10)
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return []byte("null")
		}
		return strconv.AppendFloat(nil, x, 'g', -1, 64)
	case bool:
		return strconv.AppendBool(nil, x)
	case time.Time:
		if typ == "DATE" {
			return strconv.AppendQuote(nil, time.Date(x.Year(), x.Month(), x.Day(), 0, 0, 0, 0, time.UTC).Format("2006-01-02T15:04:05.000Z"))
		}
		if typ == "TIMESTAMP" {
			x = time.Date(x.Year(), x.Month(), x.Day(), x.Hour(), x.Minute(), x.Second(), x.Nanosecond(), time.UTC)
		}
		return strconv.AppendQuote(nil, x.UTC().Format("2006-01-02T15:04:05.000Z"))
	case []byte:
		s := string(x)
		switch typ {
		case "NUMERIC":
			return []byte(godePDecimal(s))
		case "JSON", "JSONB":
			return x
		case "BYTEA":
			return strconv.AppendQuote(nil, s)
		}
		if strings.HasPrefix(typ, "_") {
			// An array: its text, as a list of strings.
			var list pq.StringArray
			if err := list.Scan(x); err == nil {
				b, _ := json.Marshal([]string(list))
				return b
			}
		}
		return strconv.AppendQuote(nil, s)
	case string:
		return strconv.AppendQuote(nil, x)
	}
	b, _ := json.Marshal(v)
	return b
}
