package compiler_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Gode-Ts/gode-compiler/internal/compiler"
	"github.com/Gode-Ts/gode-compiler/internal/config"
)

func compileFiles(t *testing.T, files map[string]string) compiler.Result {
	t.Helper()
	dir := t.TempDir()
	for name, src := range files {
		path := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(path), 0o755)
		os.WriteFile(path, []byte(src), 0o644)
	}
	return compiler.CompileDir(dir, config.Default().WithPackage("main"))
}

func TestSQLiteModuleAndRelativeImports(t *testing.T) {
	result := compileFiles(t, map[string]string{
		"lib/db.ts": `import { Database } from "gode:sqlite"
export interface Row { id: number; name: string }
const db = new Database(":memory:")
export function rows(): Row[] {
  db.exec("CREATE TABLE IF NOT EXISTS t (id INTEGER PRIMARY KEY, name TEXT)")
  db.run("INSERT INTO t (name) VALUES (?)", "a")
  return db.all<Row>("SELECT * FROM t WHERE id > ?", 0)
}
`,
		"main.ts": `import { rows, Row } from "./lib/db"
export function main(): void {
  const first: Row | undefined = rows()[0]
  console.log(first?.name)
}
`,
	})
	if result.Diagnostics.HasErrors() {
		t.Fatalf("unexpected diagnostics: %v", result.Diagnostics)
	}
	if result.GoRequires[compiler.SQLiteGoModule] != compiler.SQLiteGoVersion {
		t.Fatalf("GoRequires = %v", result.GoRequires)
	}
	// Rows of a struct type come straight from the columns, and the
	// parameters go as they are: no JSON in between.
	for _, want := range []string{`_ "modernc.org/sqlite"`, "func godeSqliteRows[T any](", "type Database struct", "godeSqliteRows[*Row](this.Handle, sql, params)", "godeSqliteRun(this.Handle, sql, params)"} {
		if !strings.Contains(result.Go, want) {
			t.Errorf("generated Go is missing %q", want)
		}
	}
	if strings.Contains(result.Go, "godeJSON(params)") {
		t.Errorf("the parameters go through JSON:\n%s", result.Go)
	}
}

func TestImportDiagnostics(t *testing.T) {
	for name, c := range map[string]struct{ src, want string }{
		"renamed relative": {`import { a as b } from "./x"
export function main(): void {}`, "renaming a on import is not supported"},
		"default relative": {`import x from "./x"
export function main(): void {}`, "./x has no default export"},
		"unknown sqlite export": {`import { Table } from "gode:sqlite"
export function main(): void {}`, `gode:sqlite has no export "Table"`},
		"gonext default": {`import next from "gonext"
export function main(): void {}`, "gonext has no default export"},
	} {
		t.Run(name, func(t *testing.T) {
			result := compileFiles(t, map[string]string{"main.ts": c.src, "x.ts": "export function a(): void {}\n"})
			if !strings.Contains(result.Diagnostics.String(), c.want) {
				t.Fatalf("want %q in:\n%s", c.want, result.Diagnostics.String())
			}
		})
	}
}
