package compiler_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Gode-Ts/gode-compiler/internal/compiler"
	"github.com/Gode-Ts/gode-compiler/internal/config"
)

// TestCompileDirLeavesOutTests: a project's tests, its test runner's
// config and its __tests__ folders are not compiled with it, as Next.js
// leaves them out of a build: they import the runner and use what a test
// does (import.meta, a dynamic import).
func TestCompileDirLeavesOutTests(t *testing.T) {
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
	const test = "const here = import.meta.url\nexport const loaded = await import(\"./main\")\n"
	write("main.ts", "export function main(): void {\n  console.log(\"ok\")\n}\n")
	write("main.test.ts", test)
	write("ui/page.spec.tsx", test)
	write("db/repo.integration.test.ts", test)
	write("vitest.config.ts", test)
	write("__tests__/main.ts", test)
	result := compiler.CompileDir(dir, config.Default().WithPackage("main"))
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
}

// TestSourcesConfig: a package installed as a registry's build, only
// JavaScript, is compiled from the TypeScript sources the config's
// "sources" gives for its scope, not run as an npm package.
func TestSourcesConfig(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	root := t.TempDir()
	write := func(name, src string) {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// The registry's build, which gode would run in goja.
	write("app/node_modules/@acme/money/package.json", `{ "name": "@acme/money", "type": "module", "exports": { ".": { "types": "./dist/index.d.ts", "import": "./dist/index.js" } } }`)
	write("app/node_modules/@acme/money/dist/index.js", "export function format(cents) { return 'js:' + cents }\n")
	write("app/node_modules/@acme/money/dist/index.d.ts", "export declare function format(cents: number): string\n")
	// Its sources, in another checkout.
	write("framework/packages/money/package.json", `{ "name": "@acme/money", "type": "module", "exports": { ".": "./src/index.ts" } }`)
	write("framework/packages/money/src/index.ts", "export interface Money {\n  readonly cents: number\n  readonly currency: string\n}\n\nexport function format(m: Money): string {\n  return `${(m.cents / 100).toFixed(2)} ${m.currency}`\n}\n\n// What gode does not compile, which the program does not call.\nexport function counter(): { value: number } {\n  let n = 0\n  return {\n    get value() {\n      return n\n    },\n    set value(v: number) {\n      n = v\n    },\n  }\n}\n")
	write("app/src/main.ts", "import { format } from \"@acme/money\"\n\nexport function main(): void {\n  console.log(format({ cents: 12345, currency: \"UYU\" }))\n}\n")
	write("app/gode.json", `{ "sources": { "@acme/*": "../framework/packages/*" } }`)
	cfg, err := config.Load(filepath.Join(root, "app", "gode.json"))
	if err != nil {
		t.Fatal(err)
	}
	cfg = cfg.WithPackage("main")
	cfg.NPMRoot = filepath.Join(root, "app")
	result := compiler.CompileDir(filepath.Join(root, "app", "src"), cfg)
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	if len(result.NPMModules) != 0 {
		t.Fatalf("npm modules = %q, want none: @acme/money compiles from its sources", result.NPMModules)
	}
	// The function gode does not compile is left out, with a warning.
	left := false
	for _, d := range result.Diagnostics {
		left = left || d.Code == "GODE_BIND_007" && strings.Contains(d.Message, "counter of the package @acme/money")
	}
	if !left {
		t.Errorf("no warning that counter is left out: %s", result.Diagnostics.String())
	}
	if got := strings.TrimSpace(string(buildAndRun(t, t.TempDir(), result))); got != "123.45 UYU" {
		t.Errorf("output: %q", got)
	}
}
