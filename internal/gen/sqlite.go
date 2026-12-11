package gen

// The runtime of gode:sqlite: database/sql with modernc.org/sqlite, pure
// Go. Rows go to the program as JSON, which JSON.parse reads as objects.
func init() {
	helperDefs["godeSqlite"] = helperDef{imports: []string{"bytes", "database/sql", "encoding/json", "errors", "math", "runtime", "strings", "sync", "sync/atomic", "time", "_ modernc.org/sqlite"}, code: `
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
}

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

// godeSqliteArgs reads the parameters, a JSON array; whole numbers go to
// SQLite as integers.
func godeSqliteArgs(params string) ([]any, error) {
	var args []any
	if err := json.Unmarshal([]byte(params), &args); err != nil {
		return nil, err
	}
	for i, a := range args {
		if f, ok := a.(float64); ok && f == math.Trunc(f) && math.Abs(f) < 1<<53 {
			args[i] = int64(f)
		}
	}
	return args, nil
}

// godeSqliteExec runs statements and returns {changes, lastInsertRowid}.
func godeSqliteExec(h float64, query, params string) (string, error) {
	args, err := godeSqliteArgs(params)
	if err != nil {
		return "", err
	}
	conn := godeSqliteDB(h)
	conn.track(query)
	res, err := conn.w.Exec(query, args...)
	if err != nil {
		return "", godeSqliteErr(err)
	}
	n, _ := res.RowsAffected()
	id, _ := res.LastInsertId()
	out, _ := json.Marshal(map[string]int64{"changes": n, "lastInsertRowid": id})
	return string(out), nil
}

// godeSqliteQuery returns the rows of a query as a JSON array of objects,
// their properties in the columns' order.
func godeSqliteQuery(h float64, query, params string) (string, error) {
	args, err := godeSqliteArgs(params)
	if err != nil {
		return "", err
	}
	conn := godeSqliteDB(h)
	rows, err := conn.reader(query).Query(query, args...)
	if err != nil {
		return "", godeSqliteErr(err)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return "", godeSqliteErr(err)
	}
	var b bytes.Buffer
	b.WriteByte('[')
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	for n := 0; rows.Next(); n++ {
		if err := rows.Scan(ptrs...); err != nil {
			return "", godeSqliteErr(err)
		}
		if n > 0 {
			b.WriteByte(',')
		}
		b.WriteByte('{')
		for i, c := range cols {
			if i > 0 {
				b.WriteByte(',')
			}
			k, _ := json.Marshal(c)
			b.Write(k)
			b.WriteByte(':')
			v := vals[i]
			switch x := v.(type) {
			case []byte:
				v = string(x)
			case time.Time:
				v = x.UTC().Format("2006-01-02 15:04:05")
			}
			enc, err := json.Marshal(v)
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
