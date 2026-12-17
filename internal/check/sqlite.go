package check

import "github.com/Gode-Ts/gode-compiler/internal/syntax"

// The module gode:sqlite is a class of the program, SQLiteSource, added
// to it when a file imports it; it reads and writes a database through
// four functions of the runtime, which Go implements with database/sql
// and modernc.org/sqlite: rows come as the T a query asks for, with no
// JSON in between.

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
    __godeSqliteExec(this.handle, sql)
  }

  // run runs one statement with parameters for its ? marks.
  run(sql: string, ...params: SqlValue[]): RunResult {
    const r = __godeSqliteRun(this.handle, sql, params)
    return { changes: r[0], lastInsertRowid: r[1] }
  }

  // all reads the rows of a query, each a T.
  all<T>(sql: string, ...params: SqlValue[]): T[] {
    return __godeSqliteRows<T>(this.handle, sql, params)
  }

  // get reads the first row of a query, undefined when there is none.
  get<T>(sql: string, ...params: SqlValue[]): T | undefined {
    const rows = __godeSqliteRows<T>(this.handle, sql, params)
    return rows.length > 0 ? rows[0] : undefined
  }
}
`

// SQLiteCall stands for the runtime functions of gode:sqlite, which throw
// the database's errors.
var SQLiteCall = &FuncInfo{Name: "sqlite", GoName: "sqlite", Type: &Func{Result: String, Throws: true}}

// sqliteParams stands for the parameters of a statement, an array of
// SqlValue, in the arguments of the runtime functions.
var sqliteParams = &Type{Kind: KArray}

func (c *Checker) sqliteCall(e *syntax.CallExpr, name string) *Type {
	params := map[string][]*Type{
		"__godeSqliteOpen": {String},
		"__godeSqliteExec": {Number, String},
		"__godeSqliteRun":  {Number, String, sqliteParams},
		"__godeSqliteRows": {Number, String, sqliteParams},
	}[name]
	if len(e.Args) != len(params) {
		c.errorf(e.Pos, "GODE_TYPE_002", "%s takes %d arguments", name, len(params))
		c.args(e.Args)
		return Invalid
	}
	for i, a := range e.Args {
		if params[i] == sqliteParams {
			if t := c.expr(a, nil); t.Kind != KArray && t.Kind != KInvalid {
				c.errorf(a.ExprPos(), "GODE_TYPE_002", "%s takes the parameters as an array, got %s", name, t)
			}
			continue
		}
		c.want(a, c.expr(a, params[i]), params[i])
	}
	var rowType *Type
	if name == "__godeSqliteRows" {
		if len(e.TypeArgs) != 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "%s takes the type of a row, as %s<T>(...)", name, name)
			return Invalid
		}
		rowType = c.resolveType(e.TypeArgs[0])
	}
	c.noteCall(e.Pos, SQLiteCall)
	c.Info.UsesSQLite = true
	// A query reads the database, which other requests may write; the
	// other calls write it.
	if c.fn != nil {
		read := name == "__godeSqliteRows"
		if c.fn.info != nil {
			c.fn.info.ReadsState = c.fn.info.ReadsState || read
			c.fn.info.UsesModuleState = c.fn.info.UsesModuleState || !read
		}
		if c.fn.arrow != nil {
			c.fn.arrow.ReadsState = c.fn.arrow.ReadsState || read
			c.fn.arrow.UsesModuleState = c.fn.arrow.UsesModuleState || !read
		}
	}
	switch name {
	case "__godeSqliteOpen":
		return Number
	case "__godeSqliteRun":
		return ArrayOf(Number)
	case "__godeSqliteRows":
		return ArrayOf(rowType)
	}
	return Void
}
