package gen

// The runtime of gode:sqlite: database/sql with modernc.org/sqlite, pure
// Go. A statement is prepared once and kept; rows are read straight into
// the type the query asks for, a struct of the program, or through JSON
// for other types, as JSON.parse would read them.
func init() {
	helperDefs["godeSqlite"] = helperDef{imports: []string{"bytes", "database/sql", "encoding/json", "errors", "fmt", "math", "reflect", "runtime", "strings", "sync", "sync/atomic", "time", "_ modernc.org/sqlite"}, deps: []string{"godeJSONParse", "godeNull"}, code: `
var (
	godeSqliteMu  sync.Mutex
	godeSqliteDBs []*godeSqliteConn
)

// godeSqliteConn is an open database: one connection writes, as SQLite
// writes one at a time, and for a file others read, as many queries at
// once as requests make. A database in memory is one per connection, so
// it has the one.
type godeSqliteConn struct {
	w, r *sql.DB
	// tx is set between BEGIN and COMMIT or ROLLBACK, when queries see
	// the transaction's writes on the writing connection.
	tx atomic.Bool
	// stmts are the prepared statements, by connection pool and text,
	// up to godeSqliteStmtMax of them.
	stmts  sync.Map
	nstmts atomic.Int32
}

type godeSqliteStmtKey struct {
	db    *sql.DB
	query string
}

// godeSqliteStmtMax bounds the statements kept, for a program that builds
// its SQL text from values.
const godeSqliteStmtMax = 512

// godeSqliteOpen opens a database, a file or ":memory:", and returns its
// handle.
func godeSqliteOpen(path string) (float64, error) {
	plain := path != "" && path != ":memory:" && !strings.HasPrefix(path, "file:") && !strings.Contains(path, "?")
	dsn := path
	if plain {
		dsn = "file:" + path + "?_pragma=busy_timeout(5000)"
	}
	w, err := sql.Open("sqlite", dsn)
	if err != nil {
		return 0, godeSqliteErr(err)
	}
	w.SetMaxOpenConns(1)
	if err := w.Ping(); err != nil {
		return 0, godeSqliteErr(err)
	}
	conn := &godeSqliteConn{w: w, r: w}
	if plain {
		if r, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)&_pragma=query_only(1)"); err == nil {
			r.SetMaxOpenConns(runtime.NumCPU())
			r.SetMaxIdleConns(runtime.NumCPU())
			conn.r = r
		}
	}
	godeSqliteMu.Lock()
	defer godeSqliteMu.Unlock()
	godeSqliteDBs = append(godeSqliteDBs, conn)
	return float64(len(godeSqliteDBs) - 1), nil
}

func godeSqliteDB(h float64) *godeSqliteConn {
	godeSqliteMu.Lock()
	defer godeSqliteMu.Unlock()
	return godeSqliteDBs[int(h)]
}

// godeSqliteKeyword is the first word of a statement, in upper case.
func godeSqliteKeyword(query string) string {
	q := strings.TrimLeft(query, " \t\r\n(")
	end := strings.IndexFunc(q, func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') })
	if end < 0 {
		end = len(q)
	}
	return strings.ToUpper(q[:end])
}

// reader is the connection for a query: a reading one for a SELECT
// outside a transaction.
func (c *godeSqliteConn) reader(query string) *sql.DB {
	if c.r == c.w || c.tx.Load() {
		return c.w
	}
	switch godeSqliteKeyword(query) {
	case "SELECT", "VALUES":
		return c.r
	case "WITH":
		up := strings.ToUpper(query)
		for _, w := range []string{"INSERT", "UPDATE", "DELETE", "REPLACE"} {
			if strings.Contains(up, w) {
				return c.w
			}
		}
		return c.r
	}
	return c.w
}

// track notes a transaction begun or ended by an executed statement.
func (c *godeSqliteConn) track(query string) {
	switch godeSqliteKeyword(query) {
	case "BEGIN", "SAVEPOINT":
		c.tx.Store(true)
	case "COMMIT", "END":
		c.tx.Store(false)
	case "ROLLBACK":
		if !strings.Contains(strings.ToUpper(query), " TO ") {
			c.tx.Store(false)
		}
	}
}

func godeSqliteErr(err error) error { return errors.New(err.Error()) }

// godeSqliteSingle reports whether query is one statement, which can be
// prepared and kept; a script of several runs as it is.
func godeSqliteSingle(query string) bool {
	return !strings.Contains(strings.TrimRight(query, "; \t\r\n"), ";")
}

// stmt is query prepared on db, kept for its next runs: SQLite parses it
// once. It is nil for a script, or when too many are kept.
func (c *godeSqliteConn) stmt(db *sql.DB, query string) (*sql.Stmt, error) {
	key := godeSqliteStmtKey{db, query}
	if s, ok := c.stmts.Load(key); ok {
		return s.(*sql.Stmt), nil
	}
	if !godeSqliteSingle(query) || c.nstmts.Load() >= godeSqliteStmtMax {
		return nil, nil
	}
	s, err := db.Prepare(query)
	if err != nil {
		return nil, err
	}
	if prev, loaded := c.stmts.LoadOrStore(key, s); loaded {
		s.Close()
		return prev.(*sql.Stmt), nil
	}
	c.nstmts.Add(1)
	return s, nil
}

// godeSqliteArgs are a statement's parameters for database/sql: whole
// numbers go to SQLite as integers.
func godeSqliteArgs(params []any) []any {
	args := make([]any, len(params))
	for i, a := range params {
		if a == godeNull {
			a = nil
		}
		if f, ok := a.(float64); ok && f == math.Trunc(f) && math.Abs(f) < 1<<53 {
			a = int64(f)
		}
		args[i] = a
	}
	return args
}

// godeSqliteExec runs statements without parameters, as a schema.
func godeSqliteExec(h float64, query string) error {
	conn := godeSqliteDB(h)
	conn.track(query)
	if _, err := conn.w.Exec(query); err != nil {
		return godeSqliteErr(err)
	}
	return nil
}

// godeSqliteRun runs a statement and returns [changes, lastInsertRowid].
func godeSqliteRun(h float64, query string, params []any) ([]float64, error) {
	conn := godeSqliteDB(h)
	conn.track(query)
	args := godeSqliteArgs(params)
	s, err := conn.stmt(conn.w, query)
	if err != nil {
		return nil, godeSqliteErr(err)
	}
	var res sql.Result
	if s != nil {
		res, err = s.Exec(args...)
	} else {
		res, err = conn.w.Exec(query, args...)
	}
	if err != nil {
		return nil, godeSqliteErr(err)
	}
	n, _ := res.RowsAffected()
	id, _ := res.LastInsertId()
	return []float64{float64(n), float64(id)}, nil
}

// godeSqliteRows reads the rows of a query as T: a struct of the program
// straight from the columns, other types through JSON.
func godeSqliteRows[T any](h float64, query string, params []any) ([]T, error) {
	conn := godeSqliteDB(h)
	db := conn.reader(query)
	args := godeSqliteArgs(params)
	s, err := conn.stmt(db, query)
	if err != nil {
		return nil, godeSqliteErr(err)
	}
	var rows *sql.Rows
	if s != nil {
		rows, err = s.Query(args...)
	} else {
		rows, err = db.Query(query, args...)
	}
	if err != nil {
		return nil, godeSqliteErr(err)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, godeSqliteErr(err)
	}
	plan := godeSqlitePlanOf(reflect.TypeFor[T]())
	if plan == nil {
		text, err := godeSqliteJSON(rows, cols)
		if err != nil {
			return nil, err
		}
		return godeJSONParse[[]T](text)
	}
	fields := plan.fields(cols)
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	out := make([]T, 0)
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return nil, godeSqliteErr(err)
		}
		row := reflect.New(plan.elem)
		el := row.Elem()
		for i, f := range fields {
			if f < 0 {
				continue
			}
			if err := godeSqliteSet(el.Field(f), cols[i], vals[i]); err != nil {
				return nil, err
			}
		}
		out = append(out, row.Interface().(T))
	}
	if err := rows.Err(); err != nil {
		return nil, godeSqliteErr(err)
	}
	return out, nil
}

// godeSqlitePlan is how the rows of a struct type are read: the field
// of each JSON name.
type godeSqlitePlan struct {
	elem   reflect.Type
	byName map[string]int
	names  []string
}

var godeSqlitePlans sync.Map // reflect.Type → *godeSqlitePlan, or false

// godeSqlitePlanOf is the plan of T, a pointer to a struct of the program
// whose fields are numbers, strings, booleans, unknown, or one of them or
// null; nil for other types, read through JSON.
func godeSqlitePlanOf(t reflect.Type) *godeSqlitePlan {
	if p, ok := godeSqlitePlans.Load(t); ok {
		plan, _ := p.(*godeSqlitePlan)
		return plan
	}
	var plan *godeSqlitePlan
	if t.Kind() == reflect.Pointer && t.Elem().Kind() == reflect.Struct {
		plan = &godeSqlitePlan{elem: t.Elem(), byName: map[string]int{}}
		for i := 0; i < t.Elem().NumField(); i++ {
			f := t.Elem().Field(i)
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if !f.IsExported() {
				// A runtime type, as a Record: JSON reads it.
				plan = nil
				break
			}
			if name == "-" {
				continue
			}
			if name == "" {
				name = f.Name
			}
			if !godeSqliteScalar(f.Type) {
				plan = nil
				break
			}
			plan.byName[name] = i
			plan.names = append(plan.names, name)
		}
	}
	if plan != nil && len(plan.names) == 0 {
		plan = nil
	}
	if plan == nil {
		godeSqlitePlans.Store(t, false)
		return nil
	}
	godeSqlitePlans.Store(t, plan)
	return plan
}

func godeSqliteScalar(t reflect.Type) bool {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Float64, reflect.String, reflect.Bool:
		return true
	case reflect.Interface:
		return t.NumMethod() == 0
	}
	return false
}

// fields are the field of each column, -1 for none; a name matches its
// field exactly, else regardless of case, as JSON.parse's did.
func (p *godeSqlitePlan) fields(cols []string) []int {
	out := make([]int, len(cols))
	for i, c := range cols {
		out[i] = -1
		if f, ok := p.byName[c]; ok {
			out[i] = f
			continue
		}
		for _, n := range p.names {
			if strings.EqualFold(n, c) {
				out[i] = p.byName[n]
				break
			}
		}
	}
	return out
}

// godeSqliteValue is a column's value as JavaScript has it: a number, a
// string, or null.
func godeSqliteValue(v any) any {
	switch x := v.(type) {
	case int64:
		return float64(x)
	case []byte:
		return string(x)
	case time.Time:
		return x.UTC().Format("2006-01-02 15:04:05")
	}
	return v
}

// godeSqliteSet puts the value of column col in the field f.
func godeSqliteSet(f reflect.Value, col string, v any) error {
	v = godeSqliteValue(v)
	t := f.Type()
	if v == nil && t.Kind() == reflect.Interface && t.NumMethod() == 0 {
		f.Set(reflect.ValueOf(godeNull)) // NULL in an unknown is null
		return nil
	}
	if v == nil {
		f.Set(reflect.Zero(t))
		return nil
	}
	switch t.Kind() {
	case reflect.Interface:
		f.Set(reflect.ValueOf(v))
		return nil
	case reflect.Pointer:
		p := reflect.New(t.Elem())
		if err := godeSqliteSet(p.Elem(), col, v); err != nil {
			return err
		}
		f.Set(p)
		return nil
	case reflect.Float64:
		if n, ok := v.(float64); ok {
			f.SetFloat(n)
			return nil
		}
	case reflect.String:
		if s, ok := v.(string); ok {
			f.SetString(s)
			return nil
		}
	case reflect.Bool:
		if b, ok := v.(bool); ok {
			f.SetBool(b)
			return nil
		}
	}
	kind := map[bool]string{true: "a number", false: "a string"}[reflect.TypeOf(v).Kind() == reflect.Float64]
	want := map[reflect.Kind]string{reflect.Float64: "number", reflect.String: "string", reflect.Bool: "boolean"}[t.Kind()]
	return fmt.Errorf("column %s is %s, and the row type has a %s there", col, kind, want)
}

// godeSqliteJSON writes the rows as a JSON array of objects, their
// properties in the columns' order, for JSON.parse to read.
func godeSqliteJSON(rows *sql.Rows, cols []string) (string, error) {
	var b bytes.Buffer
	b.WriteByte('[')
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	keys := make([][]byte, len(cols))
	for i, c := range cols {
		keys[i], _ = json.Marshal(c)
	}
	for n := 0; rows.Next(); n++ {
		if err := rows.Scan(ptrs...); err != nil {
			return "", godeSqliteErr(err)
		}
		if n > 0 {
			b.WriteByte(',')
		}
		b.WriteByte('{')
		for i := range cols {
			if i > 0 {
				b.WriteByte(',')
			}
			b.Write(keys[i])
			b.WriteByte(':')
			enc, err := json.Marshal(godeSqliteValue(vals[i]))
			if err != nil {
				return "", err
			}
			b.Write(enc)
		}
		b.WriteByte('}')
	}
	if err := rows.Err(); err != nil {
		return "", godeSqliteErr(err)
	}
	b.WriteByte(']')
	return b.String(), nil
}
`}
}
