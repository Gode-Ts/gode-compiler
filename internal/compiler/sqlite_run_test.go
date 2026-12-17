package compiler_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Gode-Ts/gode-compiler/internal/compiler"
	"github.com/Gode-Ts/gode-compiler/internal/config"
)

// sqliteProgram reads and writes a database in memory and one in a file:
// rows of every kind of column, NULL, a row of no match, what run returns,
// transactions, unknown columns, Record rows, an error, and the same
// statements many times.
const sqliteProgram = `import { Database } from "gode:sqlite"

interface Item {
  id: number
  name: string
  price: number
  note: string | null
  active: number
}
interface Loose {
  id: number
  extra: unknown
}
type Count = { n: number }

function count(db: Database): number {
  const row = db.get<Count>("SELECT count(*) AS n FROM items")
  return row === undefined ? -1 : row.n
}

function fill(db: Database): void {
  db.exec("CREATE TABLE items (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, price REAL, note TEXT, active INTEGER);\nCREATE INDEX items_name ON items (name);")
  console.log(JSON.stringify(db.run("INSERT INTO items (name, price, note, active) VALUES (?, ?, ?, ?)", "té", 1.5, "uno", 1)))
  db.run("INSERT INTO items (name, price, note, active) VALUES (?, ?, ?, ?)", "café \"doble\"", 2, null, 0)
  console.log(JSON.stringify(db.run("INSERT INTO items (name, price, note, active) VALUES (?, ?, ?, ?)", "agua", 0.25, "", 1)))
}

function check(db: Database): void {
  console.log(JSON.stringify(db.all<Item>("SELECT id, name, price, note, active FROM items ORDER BY id")))
  const one = db.get<Item>("SELECT * FROM items WHERE name = ?", "agua")
  console.log(one === undefined ? "none" : one.name + " " + one.price)
  console.log(db.get<Item>("SELECT * FROM items WHERE id = ?", 99) === undefined)
  const active = db.get<Count>("SELECT count(*) AS n FROM items WHERE active = ?", 1)
  console.log(active === undefined ? -1 : active.n)
  console.log(db.run("UPDATE items SET price = price * 2 WHERE price < ?", 2).changes)
  db.exec("BEGIN")
  db.run("DELETE FROM items WHERE active = ?", 1)
  console.log("in the transaction", count(db))
  db.exec("ROLLBACK")
  console.log("after rollback", count(db))
  console.log(JSON.stringify(db.all<Loose>("SELECT id, name AS extra FROM items ORDER BY id")))
  console.log(JSON.stringify(db.all<Loose>("SELECT id, price AS extra FROM items ORDER BY id")))
  console.log(JSON.stringify(db.all<Record<string, unknown>>("SELECT id, name, note FROM items ORDER BY id DESC")))
  try {
    db.all<Item>("SELECT nope FROM items")
    console.log("no error")
  } catch (e) {
    console.log("error")
  }
  for (let i = 0; i < 50; i++) {
    db.run("INSERT INTO items (name, price, note, active) VALUES (?, ?, ?, ?)", "n" + i, i, i % 3 === 0 ? null : "x" + i, i % 2)
  }
  let total = 0
  for (let i = 0; i < 50; i++) {
    const rows = db.all<Item>("SELECT * FROM items WHERE price >= ? ORDER BY id", i)
    total += rows.length
  }
  console.log(count(db), total)
  const last = db.get<Item>("SELECT * FROM items ORDER BY id DESC LIMIT 1")
  console.log(JSON.stringify(last))
  // The same statement before and after the table changes.
  console.log(JSON.stringify(db.all<Record<string, unknown>>("SELECT * FROM items WHERE id = ?", 1)))
  db.exec("ALTER TABLE items ADD COLUMN label TEXT DEFAULT 'z'")
  console.log(JSON.stringify(db.all<Record<string, unknown>>("SELECT * FROM items WHERE id = ?", 1)))
  db.run("UPDATE items SET active = ? WHERE id = ?", true, 1)
  db.run("UPDATE items SET active = ? WHERE id = ?", false, 3)
  console.log(JSON.stringify(db.all<Item>("SELECT id, name, price, note, active FROM items WHERE id IN (1, 3) ORDER BY id")))
  // Statements built from values, more than the runtime keeps.
  let found = 0
  for (let i = 0; i < 600; i++) {
    found += db.all<Count>("SELECT count(*) AS n FROM items WHERE id = " + (i % 60)).length
  }
  console.log(found)
}

export function main(): void {
  const mem = new Database(":memory:")
  fill(mem)
  check(mem)
  const file = new Database("data.db")
  fill(file)
  check(file)
  file.exec("BEGIN")
  file.run("INSERT INTO items (name, price, note, active) VALUES (?, ?, ?, ?)", "dentro", 1, null, 1)
  console.log("file, in the transaction", count(file))
  file.exec("COMMIT")
  console.log("file, after commit", count(file))
}
`

// nodeSQLite is gode:sqlite on Node's node:sqlite, as the program's
// expected behavior.
const nodeSQLite = `import { DatabaseSync } from "node:sqlite"
const arg = (v) => (typeof v === "boolean" ? (v ? 1 : 0) : v)
export class Database {
  constructor(path) {
    this.db = new DatabaseSync(path)
  }
  exec(sql) {
    this.db.exec(sql)
  }
  run(sql, ...params) {
    const r = this.db.prepare(sql).run(...params.map(arg))
    return { changes: Number(r.changes), lastInsertRowid: Number(r.lastInsertRowid) }
  }
  all(sql, ...params) {
    return this.db.prepare(sql).all(...params.map(arg)).map((r) => ({ ...r }))
  }
  get(sql, ...params) {
    const r = this.db.prepare(sql).get(...params.map(arg))
    return r === undefined ? undefined : { ...r }
  }
}
`

func TestSQLiteProgramMatchesNode(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	// What Node prints, gode:sqlite resolved to node:sqlite.
	js := t.TempDir()
	for name, src := range map[string]string{
		"main.ts":      sqliteProgram,
		"sqlite.mjs":   nodeSQLite,
		"hooks.mjs":    `export async function resolve(spec, ctx, next) { return spec === "gode:sqlite" ? { url: new URL("./sqlite.mjs", import.meta.url).href, shortCircuit: true } : next(spec, ctx) }` + "\n",
		"run.mjs":      "import { register } from \"node:module\"\nregister(\"./hooks.mjs\", import.meta.url)\nconst { main } = await import(\"./main.ts\")\nmain()\n",
		"package.json": `{"type": "module"}`,
	} {
		if err := os.WriteFile(filepath.Join(js, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(node, "--no-warnings", "run.mjs")
	cmd.Dir = js
	want, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, want)
	}

	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "main.ts"), []byte(sqliteProgram), 0o644)
	result := compiler.CompileDir(dir, config.Default().WithPackage("main"))
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	run := t.TempDir()
	src := result.Go + "\nfunc main() {\n\tMain()\n}\n"
	os.WriteFile(filepath.Join(run, "main.go"), []byte(src), 0o644)
	requires := ""
	for mod, v := range result.GoRequires {
		requires += "require " + mod + " " + v + "\n"
	}
	os.WriteFile(filepath.Join(run, "go.mod"), []byte("module app\n\ngo 1.23.0\n\n"+requires), 0o644)
	build := exec.Command("go", "build", "-o", "app", ".")
	build.Dir = run
	build.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOTOOLCHAIN=local")
	if out, err := build.CombinedOutput(); err != nil {
		if strings.Contains(string(out), "dial tcp") || strings.Contains(string(out), "no such host") || strings.Contains(string(out), "GOPROXY=off") {
			t.Skipf("a module is not in the module cache and the network is unreachable:\n%s", out)
		}
		t.Fatalf("go build: %v\n%s", err, out)
	}
	prog := exec.Command(filepath.Join(run, "app"))
	prog.Dir = run
	got, err := prog.CombinedOutput()
	if err != nil {
		t.Fatalf("program: %v\n%s", err, got)
	}
	if string(got) != string(want) {
		t.Errorf("output differs\n--- node\n%s--- go\n%s", want, got)
	}
}
