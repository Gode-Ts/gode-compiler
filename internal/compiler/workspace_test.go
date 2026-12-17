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
	write("main.go", result.Go+"\nfunc main() {\nif err := Main(); err != nil {\npanic(err)\n}\n}\n")
	write(gen.NPMBundle, string(bundle))
	build := exec.Command("go", "build", "-mod=mod", "-o", "prog", ".")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		if bytes.Contains(out, []byte("dial tcp")) || bytes.Contains(out, []byte("no such host")) {
			t.Skipf("goja is not in the module cache and the network is unreachable:\n%s", out)
		}
		t.Fatalf("go build: %v\n%s", err, out)
	}
	got, err := exec.Command(filepath.Join(root, "prog")).CombinedOutput()
	if err != nil {
		t.Fatalf("go program: %v\n%s", err, got)
	}
	main, _ := os.ReadFile(filepath.Join(app, "src", "main.ts"))
	script := filepath.Join(app, "src", "main_node_test.ts")
	os.WriteFile(script, append(main, []byte("\nmain()\n")...), 0o644)
	defer os.Remove(script)
	want, err := exec.Command(node, "--no-warnings", script).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, want)
	}
	t.Logf("go output:\n%s", got)
	if !bytes.Equal(got, want) {
		t.Errorf("output differs\n--- node\n%s--- go\n%s", want, got)
	}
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
	write("packages/lib/src/index.ts", "export type Item = { id: string }\nexport function make(id: number): Item {\n  return { id: String(id) }\n}\nexport function first(xs: Item[]): Item {\n  return xs\n}\n")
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
	write("apps/app/src/main.ts", "import { make } from \"@w/lib\"\nexport function main(): void { console.log(make(1).id) }\n")
	result = compiler.CompileDir(filepath.Join(ws, "apps/app/src"), cfg)
	got = result.Diagnostics.String()
	if !strings.Contains(got, filepath.Join("packages", "lib", "src", "index.ts")+":6") || !strings.Contains(got, "Item") || strings.Contains(got, "_lib") {
		t.Errorf("want the error in the package's file, with Item as written:\n%s", got)
	}
	// A package that opts out is an npm package.
	write("apps/app/src/main.ts", "import { off } from \"@w/off\"\nexport function main(): void { console.log(off()) }\n")
	result = compiler.CompileDir(filepath.Join(ws, "apps/app/src"), cfg)
	if len(result.Workspace) != 0 || len(result.NPMModules) != 1 || result.NPMModules[0] != "@w/off" {
		t.Errorf("an opted-out package should be an npm package: workspace %q, npm %q\n%s", result.Workspace, result.NPMModules, result.Diagnostics.String())
	}
}
