package compiler_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/Gode-Ts/gode-compiler/internal/compiler"
	"github.com/Gode-Ts/gode-compiler/internal/config"
)

// TestZentraHandlers: handler classes of @ZentraCommandHandler and
// @ZentraQueryHandler, run by ZentraHandlerRuntime with their providers
// (classes of @ZentraRepository, a typed token, useValue, useFactory, a
// named inject and an array one), their input parsed as the class they
// handle and audited when @Audited, as Zentra runs them. main.out is what
// Node prints of the program with Zentra's own packages.
func TestZentraHandlers(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	app, _ := filepath.Abs(filepath.Join("testdata", "zentra-handlers", "apps", "app"))
	cfg := config.Default().WithPackage("main")
	cfg.NPMRoot = app
	result := compiler.CompileDir(filepath.Join(app, "src"), cfg)
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	if len(result.NPMModules) != 0 {
		t.Fatalf("npm modules = %q, want none: the decorators compile as Go", result.NPMModules)
	}
	got := buildAndRun(t, app, result)
	want, _ := os.ReadFile(filepath.Join(app, "main.out"))
	if !bytes.Equal(got, want) {
		t.Errorf("output differs\n--- node\n%s--- go\n%s", want, got)
	}
}
