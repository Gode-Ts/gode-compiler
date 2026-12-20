package compiler_test

import (
	"os"
	"path/filepath"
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
