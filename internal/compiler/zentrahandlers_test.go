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

// TestZentraRuntime runs a module through ZentraRuntime: its handlers
// found among the module's providers and in an imported module, made by
// the module's DI and run by id, and a class with no module metadata.
// Its output is Node's, with Zentra's own packages.
func TestZentraRuntime(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	app, _ := filepath.Abs(filepath.Join("testdata", "zentra-handlers", "apps", "runtime"))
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

// TestZentraHandlerLists runs a module whose list of handlers, as const
// and exported, is spread both into its providers and into another
// module's commandHandlers: each reads it as its own. Its output is
// Node's, with Zentra's own packages.
func TestZentraHandlerLists(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	app, _ := filepath.Abs(filepath.Join("testdata", "zentra-handlers", "apps", "handlerlists"))
	cfg := config.Default().WithPackage("main")
	cfg.NPMRoot = app
	result := compiler.CompileDir(filepath.Join(app, "src"), cfg)
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	got := buildAndRun(t, app, result)
	want, _ := os.ReadFile(filepath.Join(app, "main.out"))
	if !bytes.Equal(got, want) {
		t.Errorf("output differs\n--- node\n%s--- go\n%s", want, got)
	}
}

// TestZentraTransactional runs a repository's @Transactional methods:
// the body in this.prisma.$transaction with the options, its models read
// from the transaction, the client's $ members and a plain method's
// models from the client, a commit and a rollback. Its output is Node's,
// with Zentra's own packages.
func TestZentraTransactional(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	app, _ := filepath.Abs(filepath.Join("testdata", "zentra-handlers", "apps", "transactional"))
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

// TestZentraProviderLists runs a handler with a module's providers as
// Zentra apps write them: one list without a type of classes, provider
// objects of factories of different parameters and of values, and
// spreads of other lists, one of another file's. Its output is Node's,
// with Zentra's own packages.
func TestZentraProviderLists(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	app, _ := filepath.Abs(filepath.Join("testdata", "zentra-handlers", "apps", "providers"))
	cfg := config.Default().WithPackage("main")
	cfg.NPMRoot = app
	result := compiler.CompileDir(filepath.Join(app, "src"), cfg)
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	got := buildAndRun(t, app, result)
	want, _ := os.ReadFile(filepath.Join(app, "main.out"))
	if !bytes.Equal(got, want) {
		t.Errorf("output differs\n--- node\n%s--- go\n%s", want, got)
	}
}
