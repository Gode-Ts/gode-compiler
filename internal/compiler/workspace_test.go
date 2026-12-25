package compiler_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Gode-Ts/gode-compiler/internal/compiler"
	"github.com/Gode-Ts/gode-compiler/internal/config"
	"github.com/Gode-Ts/gode-compiler/internal/gen"
	"github.com/Gode-Ts/gode-compiler/internal/npm"
)

// TestWorkspaceMatchesNode compiles apps/app of testdata/workspace, a pnpm
// workspace: its packages, linked into node_modules, are compiled with the
// program, two of them declaring a type Item. The output is Node's.
func TestWorkspaceMatchesNode(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	ws, _ := filepath.Abs(filepath.Join("testdata", "workspace"))
	app := filepath.Join(ws, "apps", "app")
	cfg := config.Default().WithPackage("main")
	cfg.NPMRoot = app
	result := compiler.CompileDir(filepath.Join(app, "src"), cfg)
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	for _, want := range []string{"packages/contracts/src/item.ts", "packages/contracts/src/errors.ts", "packages/domain/src/index.ts", "linked/core/src/index.ts"} {
		found := false
		for _, f := range result.Workspace {
			found = found || strings.HasSuffix(filepath.ToSlash(f), want)
		}
		if !found {
			t.Errorf("%s is not compiled with the program: %q", want, result.Workspace)
		}
	}
	if len(result.NPMModules) != 1 || result.NPMModules[0] != "tinyslug" {
		t.Fatalf("npm modules = %q, want only tinyslug, which the domain package imports", result.NPMModules)
	}
	// tinyslug is in the domain package's node_modules, not the app's.
	got, want := runBesideNode(t, node, app, result)
	t.Logf("go output:\n%s", got)
	if !bytes.Equal(got, want) {
		t.Errorf("output differs\n--- node\n%s--- go\n%s", want, got)
	}
}

// runBesideNode builds and runs the program result compiled from app's
// src/main.ts, with its npm packages bundled, and runs main.ts in Node.
func runBesideNode(t *testing.T, node, app string, result compiler.Result) (got, want []byte) {
	t.Helper()
	got = buildAndRun(t, app, result)
	main, _ := os.ReadFile(filepath.Join(app, "src", "main.ts"))
	script := filepath.Join(app, "src", "main_node_test.ts")
	os.WriteFile(script, append(main, []byte("\nmain()\n")...), 0o644)
	defer os.Remove(script)
	want, err := exec.Command(node, "--no-warnings", script).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, want)
	}
	return got, want
}

// buildAndRun builds and runs the program result compiled from app's
// src/main.ts, with its npm packages bundled: its output.
func buildAndRun(t *testing.T, app string, result compiler.Result) []byte {
	t.Helper()
	got, err := exec.Command(buildProgram(t, app, result)).CombinedOutput()
	if err != nil {
		t.Fatalf("go program: %v\n%s", err, got)
	}
	return got
}

// buildProgram builds the program result compiled from app's sources and
// gives its binary.
func buildProgram(t *testing.T, app string, result compiler.Result) string {
	t.Helper()
	return buildProgramMain(t, app, result, "")
}

// buildProgramMain is buildProgram, of mainSrc, a file of its own, as the
// main of the program when it is not "".
func buildProgramMain(t *testing.T, app string, result compiler.Result, mainSrc string) string {
	t.Helper()
	bundle, err := npm.Bundle(result.NPMModules, app, gen.NPMGlobal, result.NPMPaths...)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module run\n\ngo 1.22\n\nrequire "+npm.GojaModule+" "+npm.GojaVersion+"\n")
	if mainSrc != "" {
		write("main.go", result.Go)
		write("wrapper.go", mainSrc)
	} else if strings.Contains(result.Go, "func Main(ctx context.Context) error") {
		write("main.go", result.Go+"\nfunc main() {\nif err := Main(context.Background()); err != nil {\npanic(err)\n}\n}\n")
	} else if strings.Contains(result.Go, "func Main() error") {
		write("main.go", result.Go+"\nfunc main() {\nif err := Main(); err != nil {\npanic(err)\n}\n}\n")
	} else {
		write("main.go", result.Go+"\nfunc main() { Main() }\n")
	}
	write(gen.NPMBundle, string(bundle))
	for name, src := range result.GoFiles {
		write(name, src)
	}
	build := exec.Command("go", "build", "-mod=mod", "-o", "prog", ".")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		if bytes.Contains(out, []byte("dial tcp")) || bytes.Contains(out, []byte("no such host")) {
			t.Skipf("goja is not in the module cache and the network is unreachable:\n%s", out)
		}
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return filepath.Join(root, "prog")
}

// TestWorkspaceDiagnostics: errors in a workspace package are reported in
// its file, with the names as written.
func TestWorkspaceDiagnostics(t *testing.T) {
	ws := t.TempDir()
	write := func(name, content string) {
		p := filepath.Join(ws, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("pnpm-workspace.yaml", "packages:\n  - \"apps/*\"\n  - \"packages/*\"\n")
	write("packages/lib/package.json", `{"name": "@w/lib", "exports": "./src/index.ts"}`)
	write("packages/lib/src/index.ts", "export type Item = { id: string }\nexport function make(id: number): Item {\n  return { id: String(id) }\n}\nexport function first(xs: Item[]): Item {\n  return xs\n}\nexport function unused(): number {\n  return \"not a number\"\n}\n")
	write("packages/off/package.json", `{"name": "@w/off", "exports": "./src/index.ts", "gode": {"native": false}}`)
	write("packages/off/src/index.ts", "export function off(): number { return 1 }\n")
	write("apps/app/src/main.ts", "import { make, missing } from \"@w/lib\"\nexport function main(): void { console.log(make(1).id) }\n")
	os.MkdirAll(filepath.Join(ws, "apps/app/node_modules/@w"), 0o755)
	os.Symlink("../../../../packages/lib", filepath.Join(ws, "apps/app/node_modules/@w/lib"))
	os.Symlink("../../../../packages/off", filepath.Join(ws, "apps/app/node_modules/@w/off"))
	cfg := config.Default().WithPackage("main")
	cfg.NPMRoot = filepath.Join(ws, "apps/app")
	result := compiler.CompileDir(filepath.Join(ws, "apps/app/src"), cfg)
	got := result.Diagnostics.String()
	for _, want := range []string{`@w/lib has no export "missing"`} {
		if !strings.Contains(got, want) {
			t.Errorf("want %q in:\n%s", want, got)
		}
	}
	write("apps/app/src/main.ts", "import { first, make } from \"@w/lib\"\nexport function main(): void { console.log(make(1).id, first([make(2)]).id) }\n")
	result = compiler.CompileDir(filepath.Join(ws, "apps/app/src"), cfg)
	got = result.Diagnostics.String()
	if !strings.Contains(got, filepath.Join("packages", "lib", "src", "index.ts")+":6") || !strings.Contains(got, "Item") || strings.Contains(got, "_lib") {
		t.Errorf("want the error in the package's file, with Item as written:\n%s", got)
	}
	// What the program does not use is not compiled, as a bundler leaves
	// it out: unused's error is none.
	if strings.Contains(got, ":9") || strings.Contains(got, "not a number") {
		t.Errorf("an unused function of the package was compiled:\n%s", got)
	}
	// A package that opts out is an npm package.
	write("apps/app/src/main.ts", "import { off } from \"@w/off\"\nexport function main(): void { console.log(off()) }\n")
	result = compiler.CompileDir(filepath.Join(ws, "apps/app/src"), cfg)
	if len(result.Workspace) != 0 || len(result.NPMModules) != 1 || result.NPMModules[0] != "@w/off" {
		t.Errorf("an opted-out package should be an npm package: workspace %q, npm %q\n%s", result.Workspace, result.NPMModules, result.Diagnostics.String())
	}
}

// TestLinkedPackageFallsBackToGoja: a package linked from another
// checkout that does not compile as Go runs in goja, as it did before
// linked packages were compiled, with a warning that says why; one that
// only it imported is not mentioned. A package of the workspace that does
// not compile is an error.
func TestLinkedPackageFallsBackToGoja(t *testing.T) {
	ws, other := t.TempDir(), t.TempDir()
	write := func(root, name, content string) {
		p := filepath.Join(root, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// A static setter does not compile yet.
	unsupported := "export class Box<T> {\n  kind: string\n  constructor() { this.kind = \"base\" }\n}\nexport class Base<T> extends Box<T> {\n  static set made(v: number) {}\n}\n"
	write(other, "errs/package.json", `{"name": "@x/errs", "exports": "./src/index.ts"}`)
	write(other, "errs/src/index.ts", unsupported+"export function kindOf(): string { return new Base<number>().kind }\n")
	write(other, "vo/package.json", `{"name": "@x/vo", "exports": "./src/index.ts", "dependencies": {"@x/errs": "workspace:*"}}`)
	// @x/vo does not compile either: once it runs in goja, @x/errs is
	// not compiled, and only @x/vo is mentioned.
	write(other, "vo/src/index.ts", "import { kindOf } from \"@x/errs\"\nexport function describe(n: number): string { return kindOf() + \" \" + n }\nexport class Pair<T> { constructor(readonly a: T) {} }\nexport class Twin<T> extends Pair<T> {\n  static set made(v: number) {}\n}\n")
	os.MkdirAll(filepath.Join(other, "vo/node_modules/@x"), 0o755)
	os.Symlink(filepath.Join(other, "errs"), filepath.Join(other, "vo/node_modules/@x/errs"))
	write(other, "ok/package.json", `{"name": "@x/ok", "exports": "./src/index.ts"}`)
	write(other, "ok/src/index.ts", "export function twice(n: number): number { return n * 2 }\n")
	write(ws, "pnpm-workspace.yaml", "packages:\n  - \"apps/*\"\n  - \"packages/*\"\n")
	write(ws, "apps/app/src/main.ts", "import { describe } from \"@x/vo\"\nimport { twice } from \"@x/ok\"\nexport function main(): void { console.log(describe(twice(2))) }\n")
	os.MkdirAll(filepath.Join(ws, "apps/app/node_modules/@x"), 0o755)
	for _, name := range []string{"vo", "ok"} {
		os.Symlink(filepath.Join(other, name), filepath.Join(ws, "apps/app/node_modules/@x", name))
	}
	cfg := config.Default().WithPackage("main")
	cfg.NPMRoot = filepath.Join(ws, "apps/app")
	result := compiler.CompileDir(filepath.Join(ws, "apps/app/src"), cfg)
	got := result.Diagnostics.String()
	if result.Diagnostics.HasErrors() || result.Go == "" {
		t.Fatalf("want the program compiled, with @x/vo in goja:\n%s", got)
	}
	if !strings.Contains(got, "GODE_BIND_006") || !strings.Contains(got, "@x/vo, linked from another checkout, does not compile as Go") || strings.Contains(got, "@x/errs,") {
		t.Errorf("want one warning, for @x/vo, which the program imports:\n%s", got)
	}
	if len(result.NPMModules) != 1 || result.NPMModules[0] != "@x/vo" {
		t.Errorf("npm modules = %q, want @x/vo", result.NPMModules)
	}
	if len(result.Workspace) != 1 || !strings.HasSuffix(filepath.ToSlash(result.Workspace[0]), "ok/src/index.ts") {
		t.Errorf("@x/ok compiles, so it is compiled with the program: %q", result.Workspace)
	}
	// The same package in the workspace is the program's: its error is one.
	write(ws, "packages/errs/package.json", `{"name": "@w/errs", "exports": "./src/index.ts"}`)
	write(ws, "packages/errs/src/index.ts", unsupported+"export function kindOf(): string { return new Base<number>().kind }\n")
	write(ws, "apps/app/src/main.ts", "import { kindOf } from \"@w/errs\"\nexport function main(): void { console.log(kindOf()) }\n")
	os.MkdirAll(filepath.Join(ws, "apps/app/node_modules/@w"), 0o755)
	os.Symlink("../../../../packages/errs", filepath.Join(ws, "apps/app/node_modules/@w/errs"))
	result = compiler.CompileDir(filepath.Join(ws, "apps/app/src"), cfg)
	if got := result.Diagnostics.String(); !result.Diagnostics.HasErrors() || !strings.Contains(got, "static setters") || strings.Contains(got, "GODE_BIND_006") {
		t.Errorf("want the workspace package's error:\n%s", got)
	}
}

// TestLinkedFallbackMatchesNode: a linked package that compiles calls one
// that runs in goja, and the program's output is Node's.
func TestLinkedFallbackMatchesNode(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	ws, other := t.TempDir(), t.TempDir()
	write := func(root, name, content string) {
		p := filepath.Join(root, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(other, "errs/package.json", `{"name": "@x/errs", "type": "module", "exports": "./src/index.ts"}`)
	write(other, "errs/src/index.ts", `export class Box<T> {
  kind: string
  constructor(kind: string) { this.kind = kind }
}
export class Base<T> extends Box<T> {
  static set made(v: number) {}
  constructor() { super("Base") }
}
export function kindOf(special: boolean): string { return special ? new Box<number>("Special").kind : new Base<number>().kind }
`)
	write(other, "vo/package.json", `{"name": "@x/vo", "type": "module", "exports": "./src/index.ts"}`)
	write(other, "vo/src/index.ts", `import { kindOf } from "@x/errs"
export type Described = { text: string; n: number }
export function describe(n: number): Described {
  return { text: kindOf(n > 2) + " " + n, n }
}
`)
	os.MkdirAll(filepath.Join(other, "vo/node_modules/@x"), 0o755)
	os.Symlink(filepath.Join(other, "errs"), filepath.Join(other, "vo/node_modules/@x/errs"))
	write(ws, "pnpm-workspace.yaml", "packages:\n  - \"apps/*\"\n")
	write(ws, "apps/app/package.json", `{"name": "app", "type": "module"}`)
	write(ws, "apps/app/src/main.ts", `import { describe } from "@x/vo"
export function main(): void {
  for (const n of [1, 3]) {
    const d = describe(n)
    console.log(d.text, d.n)
  }
}
`)
	os.MkdirAll(filepath.Join(ws, "apps/app/node_modules/@x"), 0o755)
	os.Symlink(filepath.Join(other, "vo"), filepath.Join(ws, "apps/app/node_modules/@x/vo"))
	app := filepath.Join(ws, "apps/app")
	cfg := config.Default().WithPackage("main")
	cfg.NPMRoot = app
	result := compiler.CompileDir(filepath.Join(app, "src"), cfg)
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	if len(result.Workspace) != 1 || len(result.NPMModules) != 1 || result.NPMModules[0] != "@x/errs" {
		t.Fatalf("want @x/vo compiled and @x/errs in goja: workspace %q, npm %q", result.Workspace, result.NPMModules)
	}
	got, want := runBesideNode(t, node, app, result)
	if !bytes.Equal(got, want) {
		t.Errorf("output differs\n--- node\n%s--- go\n%s", want, got)
	}
}

// TestWorkspaceClassNames: a class of a workspace package, renamed in the
// program, keeps its name for JavaScript: new.target.name and the name
// console.log shows, as in Node.
func TestWorkspaceClassNames(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	ws := t.TempDir()
	write := func(name, content string) {
		p := filepath.Join(ws, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("pnpm-workspace.yaml", "packages:\n  - \"apps/*\"\n  - \"packages/*\"\n")
	write("packages/errs/package.json", `{"name": "@w/errs", "type": "module", "exports": "./src/index.ts"}`)
	write("packages/errs/src/index.ts", `export class AppError extends Error {
  readonly kind: string
  constructor(message: string) {
    super(message)
    this.name = new.target.name
    this.kind = new.target.name
  }
}
export class DbError extends AppError {}
`)
	write("apps/app/package.json", `{"name": "app", "type": "module", "dependencies": {"@w/errs": "workspace:*"}}`)
	write("apps/app/src/main.ts", `import { AppError, DbError } from "@w/errs"
export function main(): void {
  const errors: AppError[] = [new AppError("a"), new DbError("b")]
  for (const e of errors) {
    console.log(e.name, e.kind, e.constructor.name, String(e))
  }
}
`)
	os.MkdirAll(filepath.Join(ws, "apps/app/node_modules/@w"), 0o755)
	os.Symlink("../../../../packages/errs", filepath.Join(ws, "apps/app/node_modules/@w/errs"))
	app := filepath.Join(ws, "apps/app")
	cfg := config.Default().WithPackage("main")
	cfg.NPMRoot = app
	result := compiler.CompileDir(filepath.Join(app, "src"), cfg)
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	if len(result.Workspace) != 1 || len(result.NPMModules) != 0 {
		t.Fatalf("want @w/errs compiled with the program: workspace %q, npm %q", result.Workspace, result.NPMModules)
	}
	got, want := runBesideNode(t, node, app, result)
	if !bytes.Equal(got, want) {
		t.Errorf("output differs\n--- node\n%s--- go\n%s", want, got)
	}
}

// TestWorkspaceLibraryNames: a package that imports z from "zod/v3", and
// passes it on, and a program that imports z from "zod" each keep their
// own: the package's schemas are zod 3's and the program's zod 4's.
func TestWorkspaceLibraryNames(t *testing.T) {
	ws := t.TempDir()
	write := func(name, content string) {
		p := filepath.Join(ws, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("pnpm-workspace.yaml", "packages:\n  - \"apps/*\"\n  - \"packages/*\"\n")
	write("packages/v3/package.json", `{"name": "@w/v3", "exports": "./src/index.ts"}`)
	write("packages/v3/src/index.ts", "import { z } from \"zod/v3\"\nexport { z } from \"zod/v3\"\nexport const Old = z.string().min(2)\n")
	write("packages/uses/package.json", `{"name": "@w/uses", "exports": "./src/index.ts"}`)
	write("packages/uses/src/index.ts", "import { z } from \"@w/v3\"\nexport const Older = z.number()\n")
	write("apps/app/src/main.ts", "import { Old } from \"@w/v3\"\nimport { Older } from \"@w/uses\"\nimport { z } from \"zod\"\nconst New = z.string().min(2)\nexport function main(): void {\n  console.log(Old.safeParse(\"x\").success, New.safeParse(\"x\").success, Older.safeParse(1).success)\n}\n")
	os.MkdirAll(filepath.Join(ws, "apps/app/node_modules/@w"), 0o755)
	for _, n := range []string{"v3", "uses"} {
		os.Symlink(filepath.Join("..", "..", "..", "..", "packages", n), filepath.Join(ws, "apps/app/node_modules/@w", n))
	}
	cfg := config.Default().WithPackage("main")
	cfg.NPMRoot = filepath.Join(ws, "apps/app")
	result := compiler.CompileDir(filepath.Join(ws, "apps/app/src"), cfg)
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	for _, line := range strings.Split(result.Go, "\n") {
		switch {
		case strings.HasPrefix(line, "var modNew") && strings.Contains(line, "godeZ3("):
			t.Errorf("the program's schema is zod 4's: %s", line)
		case strings.HasPrefix(line, "var modOld") && !strings.Contains(line, "godeZ3("):
			t.Errorf("the packages' schemas are zod 3's: %s", line)
		}
	}
	if !strings.Contains(result.Go, "godeZ3(") {
		t.Errorf("no zod 3 schema:\n%s", result.Go)
	}
}

// TestWorkspaceZodSpreadRenamed: a zod object that spreads a const of
// schemas reads it where the workspace named its z apart (z__1), as z
// from "zod" in the program and from "zod/v3" in a package.
func TestWorkspaceZodSpreadRenamed(t *testing.T) {
	ws := t.TempDir()
	write := func(name, content string) {
		p := filepath.Join(ws, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("pnpm-workspace.yaml", "packages:\n  - \"apps/*\"\n  - \"packages/*\"\n")
	write("packages/v3/package.json", `{"name": "@w/v3", "exports": "./src/index.ts"}`)
	write("packages/v3/src/index.ts", "import { z } from \"zod/v3\"\nconst fields = { brand: z.enum([\"a\", \"b\"]).optional() }\nexport const Login = z.strictObject({ ...fields, email: z.string().min(3) })\n")
	write("apps/app/src/main.ts", "import { Login } from \"@w/v3\"\nimport { z } from \"zod\"\nconst base = { name: z.string() }\nconst Person = z.object({ ...base, age: z.number() })\nexport function main(): void {\n  console.log(Login.safeParse({ email: \"ana@x\", brand: \"a\" }).success, Login.safeParse({ email: \"ana@x\", brand: \"c\" }).success, Person.safeParse({ name: \"Ana\", age: 3 }).success)\n}\n")
	os.MkdirAll(filepath.Join(ws, "apps/app/node_modules/@w"), 0o755)
	os.Symlink(filepath.Join("..", "..", "..", "..", "packages", "v3"), filepath.Join(ws, "apps/app/node_modules/@w", "v3"))
	cfg := config.Default().WithPackage("main")
	cfg.NPMRoot = filepath.Join(ws, "apps/app")
	result := compiler.CompileDir(filepath.Join(ws, "apps/app/src"), cfg)
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
}

// TestWorkspaceReExportsOnDemand: a file a package only re-exports is
// compiled once the program uses one of its names, as a bundler leaves
// out what is not used; one that does something when it loads is
// compiled when its re-export is, as JavaScript runs it then. The output
// is Node's.
func TestWorkspaceReExportsOnDemand(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	ws := t.TempDir()
	write := func(name, content string) {
		p := filepath.Join(ws, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("pnpm-workspace.yaml", "packages:\n  - \"apps/*\"\n  - \"packages/*\"\n")
	write("packages/lib/package.json", `{"name": "@w/lib", "type": "module", "exports": "./src/index.ts"}`)
	write("packages/lib/src/index.ts", "export { greet } from \"./greet.ts\"\nexport { Bag } from \"./bag.ts\"\nexport * from \"./effect.ts\"\n")
	write("packages/lib/src/greet.ts", "import { prefix } from \"./prefix.ts\"\nexport function greet(name: string): string {\n  return prefix + name\n}\n")
	write("packages/lib/src/prefix.ts", "export const prefix = \"hi \"\n")
	// gode does not compile a class with an index signature; the program
	// does not use Bag.
	write("packages/lib/src/bag.ts", "export class Bag {\n  [key: string]: unknown\n}\n")
	write("packages/lib/src/effect.ts", "console.log(\"effect loaded\")\nexport const effect = 1\n")
	write("apps/app/package.json", `{"name": "app", "type": "module"}`)
	write("apps/app/src/main.ts", "import { greet } from \"@w/lib\"\n\nexport function main(): void {\n  console.log(greet(\"ana\"))\n}\n")
	os.MkdirAll(filepath.Join(ws, "apps/app/node_modules/@w"), 0o755)
	os.Symlink("../../../../packages/lib", filepath.Join(ws, "apps/app/node_modules/@w/lib"))
	app := filepath.Join(ws, "apps/app")
	cfg := config.Default().WithPackage("main")
	cfg.NPMRoot = app
	result := compiler.CompileDir(filepath.Join(app, "src"), cfg)
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	for _, f := range result.Workspace {
		if strings.HasSuffix(f, "bag.ts") {
			t.Errorf("bag.ts, which the program does not use, is compiled: %q", result.Workspace)
		}
	}
	got, want := runBesideNode(t, node, app, result)
	if !bytes.Equal(got, want) {
		t.Errorf("output differs\n--- node\n%s--- go\n%s", want, got)
	}
}

// TestWorkspaceDormantConsts: an index's export const all = { a, b } as
// const compiles the files of a and b only once the program uses it, and
// export const greeter = Object.assign(greet, { again }) is compiled only
// once used; the
// package's types read the Web's Request, typeof a const array, and
// properties keyed by a const symbol of another file.
func TestWorkspaceDormantConsts(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	for _, useAll := range []bool{false, true} {
		ws := t.TempDir()
		write := func(name, content string) {
			p := filepath.Join(ws, name)
			os.MkdirAll(filepath.Dir(p), 0o755)
			if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		write("pnpm-workspace.yaml", "packages:\n  - \"apps/*\"\n  - \"packages/*\"\n")
		write("packages/lib/package.json", `{"name": "@w/lib", "type": "module", "exports": "./src/index.ts"}`)
		write("packages/lib/src/index.ts", "import { greet } from \"./greet.ts\"\nimport { Bag } from \"./bag.ts\"\nexport { greet } from \"./greet.ts\"\nexport type { Ctx, Kind, Tagged } from \"./types.ts\"\nexport { metaKey } from \"./keys.ts\"\n\nexport const all = { greet, Bag, id: \"lib\" } as const\n\n// gode does not compile Object.assign: only what uses greeter would.\nexport const greeter = Object.assign(greet, { again: greet })\n")
		write("packages/lib/src/greet.ts", "export function greet(name: string): string {\n  return \"hi \" + name\n}\n")
		write("packages/lib/src/keys.ts", "export const metaKey = Symbol.for(\"lib/meta\")\n")
		write("packages/lib/src/types.ts", "import type { metaKey } from \"./keys.ts\"\n\nexport const kinds = [\"page\", \"widget\"] as const\nexport type Kind = (typeof kinds)[number]\nexport interface Ctx {\n  readonly request?: Request\n  readonly kind: Kind\n}\nexport type Tagged = (new (...args: any[]) => unknown) & { readonly [metaKey]?: string }\n")
		// gode does not compile a class with an index signature: only all
		// uses Bag.
		write("packages/lib/src/bag.ts", "export class Bag {\n  [key: string]: unknown\n}\n")
		main := "import { greet, metaKey, type Ctx, type Tagged } from \"@w/lib\"\n\nclass Page {}\n\nexport function main(): void {\n  const ctx: Ctx = { kind: \"page\" }\n  const c: Tagged = Page\n  Object.defineProperty(c, metaKey, { value: \"meta\" })\n  console.log(greet(\"ana\"), ctx.kind, c[metaKey])\n}\n"
		if useAll {
			main = "import { all } from \"@w/lib\"\n\nexport function main(): void {\n  console.log(all.greet(\"ana\"), all.id)\n}\n"
		}
		write("apps/app/package.json", `{"name": "app", "type": "module"}`)
		write("apps/app/src/main.ts", main)
		os.MkdirAll(filepath.Join(ws, "apps/app/node_modules/@w"), 0o755)
		os.Symlink("../../../../packages/lib", filepath.Join(ws, "apps/app/node_modules/@w/lib"))
		app := filepath.Join(ws, "apps/app")
		cfg := config.Default().WithPackage("main")
		cfg.NPMRoot = app
		result := compiler.CompileDir(filepath.Join(app, "src"), cfg)
		if useAll {
			// all holds Bag: its file is compiled, and gode reports it.
			if !strings.Contains(result.Diagnostics.String(), "bag.ts") {
				t.Errorf("all.Bag: want bag.ts compiled, got:\n%s", result.Diagnostics.String())
			}
			continue
		}
		if result.Diagnostics.HasErrors() {
			t.Fatal(result.Diagnostics.String())
		}
		got, want := runBesideNode(t, node, app, result)
		if !bytes.Equal(got, want) {
			t.Errorf("output differs\n--- node\n%s--- go\n%s", want, got)
		}
	}
}

// TestWorkspaceReExportOfAnotherPackage: a package passes on names of
// another package of the workspace, export { hash } from
// "@w/contracts/password": they are compiled from its sources, not run as
// an npm package, as Node runs them.
func TestWorkspaceReExportOfAnotherPackage(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	ws := t.TempDir()
	write := func(name, content string) {
		p := filepath.Join(ws, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("pnpm-workspace.yaml", "packages:\n  - \"apps/*\"\n  - \"packages/*\"\n")
	write("packages/contracts/package.json", `{"name": "@w/contracts", "type": "module", "exports": {".": "./src/index.ts", "./password": "./src/password.ts"}}`)
	write("packages/contracts/src/index.ts", "export const contractsVersion = 1\n")
	write("packages/contracts/src/password.ts", `export class PasswordService {
  static readonly rounds = 3

  hash(password: string): string {
    return password.split("").reverse().join("") + ":" + PasswordService.rounds
  }
}

export function hashPassword(password: string) {
  return new PasswordService().hash(password)
}
`)
	write("packages/auth/package.json", `{"name": "@w/auth", "type": "module", "exports": {".": "./src/index.ts", "./password": "./src/password.ts"}}`)
	write("packages/auth/src/index.ts", "export const authVersion = 1\n")
	write("packages/auth/src/password.ts", "export { hashPassword, PasswordService } from \"@w/contracts/password\"\n")
	write("apps/app/package.json", `{"name": "app", "type": "module"}`)
	write("apps/app/src/main.ts", `import { hashPassword, PasswordService } from "@w/auth/password"

export function main(): void {
  const h = hashPassword("abc")
  console.log(h, h.length, new PasswordService().hash("xy"))
}
`)
	for _, link := range []struct{ at, to string }{
		{"apps/app/node_modules/@w/auth", "../../../../packages/auth"},
		{"packages/auth/node_modules/@w/contracts", "../../../contracts"},
	} {
		os.MkdirAll(filepath.Dir(filepath.Join(ws, link.at)), 0o755)
		os.Symlink(link.to, filepath.Join(ws, link.at))
	}
	app := filepath.Join(ws, "apps/app")
	cfg := config.Default().WithPackage("main")
	cfg.NPMRoot = app
	result := compiler.CompileDir(filepath.Join(app, "src"), cfg)
	if result.Diagnostics.HasErrors() || len(result.Diagnostics) > 0 {
		t.Fatal(result.Diagnostics.String())
	}
	got, want := runBesideNode(t, node, app, result)
	if !bytes.Equal(got, want) {
		t.Errorf("output differs\n--- node\n%s--- go\n%s", want, got)
	}
}
