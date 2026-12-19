package compiler_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Gode-Ts/gode-compiler/internal/compiler"
	"github.com/Gode-Ts/gode-compiler/internal/config"
)

// TestZentraValidation compiles apps/app of testdata/zentra-validation,
// whose commands, queries and entities are declared by the validation
// decorators of Zentra's @zentra-os/decorators, with no goja. The
// packages are the parts of Zentra's that gode's validation module reads;
// main.out is what the program writes in Node (by tsx, which runs
// decorators) with Zentra's own packages.
func TestZentraValidation(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	app, _ := filepath.Abs(filepath.Join("testdata", "zentra-validation", "apps", "app"))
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

// TestZentraValidationDiagnostics: what the validation decorators cannot
// make of a class is reported where it is written.
func TestZentraValidationDiagnostics(t *testing.T) {
	fixture, _ := filepath.Abs(filepath.Join("testdata", "zentra-validation"))
	const head = "import { RequiredText, Refine, ValidatedCommand, ZentraCommand } from \"@zentra-os/decorators/validation\"\n"
	for _, tc := range []struct{ name, src, want string }{
		{"initializer", "@ZentraCommand(\"c\")\nexport class C extends ValidatedCommand {\n  @RequiredText title!: string\n  count = 1\n}\n",
			"main.ts:5:3 GODE_SUBSET_001 error: C.count: a @ZentraCommand class is made by create(input), which sets no property but those its decorators read"},
		{"constructor", "@ZentraCommand(\"c\")\nexport class C extends ValidatedCommand {\n  @RequiredText title!: string\n  constructor() {\n    super()\n  }\n}\n",
			"main.ts:5:3 GODE_SUBSET_001 error: a @ZentraCommand class is made by create(input), which runs no constructor"},
		{"no class decorator", "export class C {\n  @RequiredText title!: string\n}\n",
			"main.ts:3:3 GODE_SUBSET_001 error: @RequiredText of C: the validation decorators of properties are read on a @ZentraCommand, @ZentraQuery or @ZentraEntity class"},
		{"refine alone", "function r(data: { title: string }): void {}\n@Refine(r)\nexport class C {\n  title = \"\"\n}\n",
			"@Refine and @PostProcess of C are read on a @ZentraCommand, @ZentraQuery or @ZentraEntity class"},
		{"no type", "@ZentraCommand(\"c\")\nexport class C extends ValidatedCommand {\n  @RequiredText title\n}\n",
			"main.ts:4:3 GODE_SUBSET_001 error: C.title needs a type"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := filepath.Join(t.TempDir(), "app")
			os.MkdirAll(filepath.Join(app, "src"), 0o755)
			os.Symlink(filepath.Join(fixture, "apps", "app", "node_modules"), filepath.Join(app, "node_modules"))
			os.WriteFile(filepath.Join(app, "src", "main.ts"), []byte(head+tc.src+"export function main(): void {}\n"), 0o644)
			cfg := config.Default().WithPackage("main")
			cfg.NPMRoot = app
			got := compiler.CompileDir(filepath.Join(app, "src"), cfg).Diagnostics.String()
			if !strings.Contains(got, tc.want) {
				t.Errorf("want %q in:\n%s", tc.want, got)
			}
		})
	}
}
