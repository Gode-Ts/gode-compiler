package gen

// The runtime of gode:sqlite: database/sql with modernc.org/sqlite, pure
// Go. Rows go to the program as JSON, which JSON.parse reads as objects.
func init() {
	helperDefs["godeSqlite"] = helperDef{imports: []string{"bytes", "database/sql", "encoding/json", "errors", "math", "sync", "time", "_ modernc.org/sqlite"}, code: `
var (
	godeSqliteMu  sync.Mutex
	godeSqliteDBs []*sql.DB
)

// godeSqliteOpen opens a database, a file or ":memory:", and returns its
// handle.
func godeSqliteOpen(path string) (float64, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return 0, godeSqliteErr(err)
	}
	// One connection: a database in memory is one per connection, and
	// SQLite writes one at a time.
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		return 0, godeSqliteErr(err)
	}
	godeSqliteMu.Lock()
	defer godeSqliteMu.Unlock()
	godeSqliteDBs = append(godeSqliteDBs, db)
	return float64(len(godeSqliteDBs) - 1), nil
}

func godeSqliteDB(h float64) *sql.DB {
	godeSqliteMu.Lock()
	defer godeSqliteMu.Unlock()
	return godeSqliteDBs[int(h)]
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
	res, err := godeSqliteDB(h).Exec(query, args...)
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
	rows, err := godeSqliteDB(h).Query(query, args...)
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
