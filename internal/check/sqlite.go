package check

import "github.com/Gode-Ts/gode-compiler/internal/syntax"

// The module gode:sqlite is a class of the program, SQLiteSource, added
// to it when a file imports it; it reads and writes a database through
// three functions of the runtime, which Go implements with database/sql
// and modernc.org/sqlite.

// SQLiteModule is the module name, and SQLiteFile the file it is added as.
const (
	SQLiteModule = "gode:sqlite"
	SQLiteFile   = "gode_sqlite.ts"
)

var sqliteExports = map[string]bool{"Database": true, "RunResult": true, "SqlValue": true}

// SQLiteSource is the module's TypeScript.
const SQLiteSource = `// gode:sqlite: a SQLite database, as new Database(path) (":memory:" for
// one in memory). Rows are read as objects named by their columns.
export type SqlValue = string | number | boolean | null

export interface RunResult {
  changes: number
  lastInsertRowid: number
}

export class Database {
  private handle: number

  constructor(path: string) {
    this.handle = __godeSqliteOpen(path)
  }

  // exec runs statements without parameters, as a schema.
  exec(sql: string): void {
    __godeSqliteExec(this.handle, sql, "[]")
  }

  // run runs one statement with parameters for its ? marks.
  run(sql: string, ...params: SqlValue[]): RunResult {
    return JSON.parse(__godeSqliteExec(this.handle, sql, JSON.stringify(params))) as RunResult
  }

  // all reads the rows of a query.
  all<T>(sql: string, ...params: SqlValue[]): T[] {
    return JSON.parse(__godeSqliteQuery(this.handle, sql, JSON.stringify(params))) as T[]
  }

  // get reads the first row of a query, undefined when there is none.
  get<T>(sql: string, ...params: SqlValue[]): T | undefined {
    const rows = JSON.parse(__godeSqliteQuery(this.handle, sql, JSON.stringify(params))) as T[]
    return rows.length > 0 ? rows[0] : undefined
  }
}
`

// SQLiteCall stands for the runtime functions of gode:sqlite, which throw
// the database's errors.
var SQLiteCall = &FuncInfo{Name: "sqlite", GoName: "sqlite", Type: &Func{Result: String, Throws: true}}

func (c *Checker) sqliteCall(e *syntax.CallExpr, name string) *Type {
	params := map[string][]*Type{
		"__godeSqliteOpen":  {String},
		"__godeSqliteExec":  {Number, String, String},
		"__godeSqliteQuery": {Number, String, String},
	}[name]
	if len(e.Args) != len(params) {
		c.errorf(e.Pos, "GODE_TYPE_002", "%s takes %d arguments", name, len(params))
		c.args(e.Args)
		return Invalid
	}
	for i, a := range e.Args {
		c.want(a, c.expr(a, params[i]), params[i])
	}
	c.noteCall(e.Pos, SQLiteCall)
	c.Info.UsesSQLite = true
	// A query reads the database, which other requests may write; the
	// other calls write it.
	if c.fn != nil {
		read := name == "__godeSqliteQuery"
		if c.fn.info != nil {
			c.fn.info.ReadsState = c.fn.info.ReadsState || read
			c.fn.info.UsesModuleState = c.fn.info.UsesModuleState || !read
		}
		if c.fn.arrow != nil {
			c.fn.arrow.ReadsState = c.fn.arrow.ReadsState || read
			c.fn.arrow.UsesModuleState = c.fn.arrow.UsesModuleState || !read
		}
	}
	if name == "__godeSqliteOpen" {
		return Number
	}
	return String
}
