package compiler_test

import (
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/lib/pq"

	"github.com/Gode-Ts/gode-compiler/internal/compiler"
	"github.com/Gode-Ts/gode-compiler/internal/config"
)

// copyTree copies the directory src into dst.
func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		if info.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestNamespaceImports: import * as ns of a file of the program, its
// functions, classes (new, instanceof) and types read as ns.X.
func TestNamespaceImports(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	result := compiler.CompileDir(filepath.Join("testdata", "nsimport", "src"), config.Default().WithPackage("main"))
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	want := "SELECT ? + ? 2\nhi a@b\nADMIN USER\nP2002 dup\n"
	if got := string(buildAndRun(t, t.TempDir(), result)); got != want {
		t.Errorf("output:\n%s\nwant:\n%s", got, want)
	}
}

// TestProcess: Node's process, its env, argv and cwd().
func TestProcess(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	dir := t.TempDir()
	src := `const greeting = process.env.GODE_TEST_GREETING ?? "none"
const missing = process.env.GODE_TEST_MISSING ?? "unset"

export function main(): void {
  console.log(greeting, missing, process.argv.length >= 2, process.cwd().length > 0, typeof process.pid)
  process.setMaxListeners(process.getMaxListeners() + 5)
  console.log(process.getMaxListeners(), process.platform.length > 0)
}
`
	if err := os.WriteFile(filepath.Join(dir, "main.ts"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	result := compiler.CompileDir(dir, config.Default().WithPackage("main"))
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	t.Setenv("GODE_TEST_GREETING", "hola")
	if got, want := string(buildAndRun(t, t.TempDir(), result)), "hola unset true true number\n15 true\n"; got != want {
		t.Errorf("output: %q, want %q", got, want)
	}
}

// TestPrismaClient compiles a program of a client `prisma generate` wrote,
// from its schema, and runs it on GODE_TEST_POSTGRES_URL: its output is
// that of Prisma's own client on the same database (node.out).
func TestPrismaClient(t *testing.T) {
	base := os.Getenv("GODE_TEST_POSTGRES_URL")
	if base == "" {
		t.Skip("GODE_TEST_POSTGRES_URL is not set")
	}
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	app := t.TempDir()
	copyTree(t, filepath.Join("testdata", "prisma-shop"), app)
	result := compiler.CompileDir(filepath.Join(app, "src"), config.Default().WithPackage("main"))
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	if v := result.GoRequires["github.com/lib/pq"]; v == "" {
		t.Errorf("GoRequires = %v: the program needs the PostgreSQL driver", result.GoRequires)
	}
	url := shopDatabase(t, base, "gode_prisma_client_test")
	run := exec.Command(buildPrismaProgram(t, result))
	run.Env = append(os.Environ(), "SHOP_DATABASE_URL="+url)
	got, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("go program: %v\n%s", err, got)
	}
	want, err := os.ReadFile(filepath.Join("testdata", "prisma-shop", "node.out"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Errorf("output differs from Prisma's\n--- prisma\n%s--- gode\n%s", want, got)
	}
}

// shopDatabase makes the schema named schema in the database at base,
// with the tables of testdata/shop, and gives the URL of a client of it.
func shopDatabase(t *testing.T, base, schema string) string {
	t.Helper()
	// A schema of its own, with the tables `prisma db push` made.
	ddl, err := os.ReadFile(filepath.Join("..", "prisma", "testdata", "shop", "schema.sql"))
	if err != nil {
		t.Fatal(err)
	}
	dsn := base
	if !strings.Contains(dsn, "sslmode=") {
		if strings.Contains(dsn, "?") {
			dsn += "&sslmode=disable"
		} else {
			dsn += "?sslmode=disable"
		}
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"DROP SCHEMA IF EXISTS " + schema + " CASCADE", "CREATE SCHEMA " + schema} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		db.Exec("DROP SCHEMA IF EXISTS " + schema + " CASCADE")
		db.Close()
	})
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec("SET LOCAL search_path TO " + schema); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(strings.ReplaceAll(string(ddl), "public.", "")); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	url := base
	if strings.Contains(url, "?") {
		url += "&schema=" + schema
	} else {
		url += "?schema=" + schema
	}
	return url
}

// TestPrismaExtends: $extends({ query: { $allModels: { $allOperations } } }),
// as @zentra-os/db's tenant extensions: one that sets the tenant of what
// it reads and writes, a fail-closed one on top of it, the extensions of a
// transaction's client, run in the order Prisma runs them.
func TestPrismaExtends(t *testing.T) {
	base := os.Getenv("GODE_TEST_POSTGRES_URL")
	if base == "" {
		t.Skip("GODE_TEST_POSTGRES_URL is not set")
	}
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	app := t.TempDir()
	copyTree(t, filepath.Join("testdata", "prisma-extends"), app)
	result := compiler.CompileDir(filepath.Join(app, "src"), config.Default().WithPackage("main"))
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	url := shopDatabase(t, base, "gode_prisma_extends_test")
	run := exec.Command(buildPrismaProgram(t, result))
	run.Env = append(os.Environ(), "SHOP_DATABASE_URL="+url)
	got, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("go program: %v\n%s", err, got)
	}
	want, err := os.ReadFile(filepath.Join("testdata", "prisma-extends", "node.out"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Errorf("output differs from Prisma's\n--- prisma\n%s--- gode\n%s", want, got)
	}
}

// TestPrismaOtherExtensions: an extension gode's client does not run is
// refused when it is added, not left out unseen.
func TestPrismaOtherExtensions(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	app := t.TempDir()
	copyTree(t, filepath.Join("testdata", "prisma-extends", "generated"), filepath.Join(app, "generated"))
	src := `import { PrismaClient } from "../generated/prisma/shop/index"

export async function main(): Promise<void> {
  const prisma = new PrismaClient({ datasourceUrl: "postgresql://localhost/none" })
  try {
    prisma.$extends({ query: { customer: { findMany: () => 0 } } })
    console.log("accepted")
  } catch (e) {
    console.log(e instanceof Error ? e.message : "refused")
  }
}
`
	os.MkdirAll(filepath.Join(app, "src"), 0o755)
	os.WriteFile(filepath.Join(app, "src", "main.ts"), []byte(src), 0o644)
	result := compiler.CompileDir(filepath.Join(app, "src"), config.Default().WithPackage("main"))
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	got, err := exec.Command(buildPrismaProgram(t, result)).CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, got)
	}
	if want := "gode: this Prisma extension is not supported; only $extends({ query: { $allModels: { $allOperations } } }) is\n"; string(got) != want {
		t.Errorf("output %q, want %q", got, want)
	}
}

// TestImportTypes: import("./x").T types, generic ones too, and export
// type * from.
func TestImportTypes(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	result := compiler.CompileDir(filepath.Join("testdata", "importtypes", "src"), config.Default().WithPackage("main"))
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	if got, want := string(buildAndRun(t, t.TempDir(), result)), "sq:9 a 1 9\n"; got != want {
		t.Errorf("output: %q, want %q", got, want)
	}
}

// TestWorkspaceReTypes: types re-exported under other names, by a file of
// the program and by a package's port passing on another package's
// types (export type { TransactionContext as TenantTransactionContext }
// from "@pt/core"), and a package's file importing those its port passes
// on.
func TestWorkspaceReTypes(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	app, _ := filepath.Abs(filepath.Join("testdata", "workspace-retypes", "apps", "app"))
	cfg := config.Default().WithPackage("main")
	cfg.NPMRoot = app
	result := compiler.CompileDir(filepath.Join(app, "src"), cfg)
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	got := buildAndRun(t, t.TempDir(), result)
	want, _ := os.ReadFile(filepath.Join(app, "main.out"))
	if string(got) != string(want) {
		t.Errorf("output differs\n--- node\n%s--- go\n%s", want, got)
	}
}

// TestWorkspaceDormantClash: a const of literals two files of a package
// export (routeIds of a module and of its public contract), compiled once
// the program imports it: by its file's name.
func TestWorkspaceDormantClash(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	app, _ := filepath.Abs(filepath.Join("testdata", "workspace-dormant-clash", "apps", "app"))
	cfg := config.Default().WithPackage("main")
	cfg.NPMRoot = app
	result := compiler.CompileDir(filepath.Join(app, "src"), cfg)
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	got := buildAndRun(t, t.TempDir(), result)
	want, _ := os.ReadFile(filepath.Join(app, "main.out"))
	if string(got) != string(want) {
		t.Errorf("output differs\n--- node\n%s--- go\n%s", want, got)
	}
}

// TestGonextReachable: a Next.js app compiles the files it serves, not a
// script beside them that starts it under tsx.
func TestGonextReachable(t *testing.T) {
	dir := t.TempDir()
	write := func(name, src string) {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("app/page.tsx", "import { greeting } from \"@/src/lib/greeting\"\n\nexport default function Page() {\n  return <p>{greeting()}</p>\n}\n")
	write("src/lib/greeting.ts", "export function greeting(): string {\n  return \"hola\"\n}\n")
	// What gode does not compile, which no page imports.
	write("src/runtime/run-app.ts", "const here = import.meta.url\nconsole.log(here)\n")
	result := compiler.CompileDir(dir, config.Default().WithPackage("app"))
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	if !strings.Contains(result.Go, "hola") {
		t.Errorf("the page's import is not compiled")
	}
}

// TestWorkspaceClash: files of a workspace package are modules of their
// own: two may declare the same private helper or export the same name,
// and a file reads its own, or that of the file it imports it from, as
// import { describe as describeOrder } from "../orders/orders".
// main.out is what the program writes in Node.
func TestWorkspaceClash(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	app, _ := filepath.Abs(filepath.Join("testdata", "workspace-clash", "apps", "app"))
	cfg := config.Default().WithPackage("main")
	cfg.NPMRoot = app
	result := compiler.CompileDir(filepath.Join(app, "src"), cfg)
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	got := buildAndRun(t, t.TempDir(), result)
	want, _ := os.ReadFile(filepath.Join(app, "main.out"))
	if string(got) != string(want) {
		t.Errorf("output differs\n--- node\n%s--- go\n%s", want, got)
	}
}

// TestWorkspaceModules: a module's object, import("./api") as a value and
// typeof import("./api") as a type, of a file of the program and of a
// workspace package, as lazy loaders and facades write them. main.out is
// what the program writes in Node.
func TestWorkspaceModules(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	app, _ := filepath.Abs(filepath.Join("testdata", "workspace-modules", "apps", "app"))
	cfg := config.Default().WithPackage("main")
	cfg.NPMRoot = app
	result := compiler.CompileDir(filepath.Join(app, "src"), cfg)
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	got := buildAndRun(t, t.TempDir(), result)
	want, _ := os.ReadFile(filepath.Join(app, "main.out"))
	if string(got) != string(want) {
		t.Errorf("output differs\n--- node\n%s--- go\n%s", want, got)
	}
}

// TestWorkspaceClientStubs: a program that is not a Next.js app (a job)
// imports a module of a workspace package with a "use client" file: its
// components are functions that throw when they render. main.out is what
// the program writes in Node.
func TestWorkspaceClientStubs(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	app, _ := filepath.Abs(filepath.Join("testdata", "workspace-client-stub", "apps", "app"))
	cfg := config.Default().WithPackage("main")
	cfg.NPMRoot = app
	result := compiler.CompileDir(filepath.Join(app, "src"), cfg)
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	if !strings.Contains(result.Go, "Badge is a client component of @pz/ui: it renders only in a Next.js app") {
		t.Errorf("the component does not throw when it renders:\n%s", result.Go)
	}
	got := buildAndRun(t, t.TempDir(), result)
	want, _ := os.ReadFile(filepath.Join(app, "main.out"))
	if string(got) != string(want) {
		t.Errorf("output differs\n--- node\n%s--- go\n%s", want, got)
	}
}

// buildPrismaProgram builds a program of a Prisma client, with the
// PostgreSQL driver of the module's go.sum, and gives its binary.
func buildPrismaProgram(t *testing.T, result compiler.Result) string {
	t.Helper()
	root := t.TempDir()
	sum, err := os.ReadFile(filepath.Join("..", "..", "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	var pqSum []string
	for _, l := range strings.Split(string(sum), "\n") {
		if strings.HasPrefix(l, "github.com/lib/pq ") {
			pqSum = append(pqSum, l)
		}
	}
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module run\n\ngo 1.22\n\nrequire github.com/lib/pq "+result.GoRequires["github.com/lib/pq"]+"\n")
	write("go.sum", strings.Join(pqSum, "\n")+"\n")
	for name, src := range result.GoFiles {
		write(name, src)
	}
	switch {
	case strings.Contains(result.Go, "func Main(ctx context.Context) error"):
		write("main.go", result.Go+"\nfunc main() {\nif err := Main(context.Background()); err != nil {\npanic(err)\n}\n}\n")
	case strings.Contains(result.Go, "func Main() error"):
		write("main.go", result.Go+"\nfunc main() {\nif err := Main(); err != nil {\npanic(err)\n}\n}\n")
	default:
		write("main.go", result.Go+"\nfunc main() { Main() }\n")
	}
	build := exec.Command("go", "build", "-o", "prog", ".")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return filepath.Join(root, "prog")
}

// TestPrismaPassedOn: a client's type passed on by the files that import
// it, as export type { PrismaClient } of a unit of work, again by a file
// that imports it from there, and as an alias of its own name,
// export type PrismaClient = import("...").PrismaClient.
func TestPrismaPassedOn(t *testing.T) {
	runPrismaFixture(t, "prisma-passed-on")
}

// TestPrismaWhereParams: the where of a delegate's arguments, as
// NonNullable<Parameters<PrismaClient["order"]["count"]>[0]>["where"], is
// the model's, of which a property is read.
func TestPrismaWhereParams(t *testing.T) {
	runPrismaFixture(t, "prisma-where-params")
}

// TestPrismaPayloadTypeof: GetPayload<{ select: typeof rowSelect }>, of a
// select written as a variable of the file, has the relations it selects.
func TestPrismaPayloadTypeof(t *testing.T) {
	runPrismaFixture(t, "prisma-payload-typeof")
}

// TestPrismaMethodResults: Awaited<ReturnType<Db["customer"]["upsert"]>>
// is the model's row; of findUnique, findMany, count and updateMany,
// what each gives.
func TestPrismaMethodResults(t *testing.T) {
	runPrismaFixture(t, "prisma-method-results")
}

// runPrismaFixture compiles testdata/name, a program of a client that
// needs no database, runs it and compares its output with main.out.
func runPrismaFixture(t *testing.T, name string) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	app := t.TempDir()
	copyTree(t, filepath.Join("testdata", name), app)
	result := compiler.CompileDir(filepath.Join(app, "src"), config.Default().WithPackage("main"))
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	got, err := exec.Command(buildPrismaProgram(t, result)).CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, got)
	}
	want, _ := os.ReadFile(filepath.Join(app, "main.out"))
	if string(got) != string(want) {
		t.Errorf("output differs\n--- node\n%s--- go\n%s", want, got)
	}
}
