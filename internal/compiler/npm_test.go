package compiler_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Gode-Ts/gode-compiler/internal/compiler"
	"github.com/Gode-Ts/gode-compiler/internal/config"
)

const npmTypes = `declare module "lib" {
  export type Opts = { lower?: boolean }
  export default function slug(s: string, o?: Opts): string
  export function each(xs: string[], f: (s: string) => void): void
  export function maker(): () => string
  export const obj: { run(n: number): number, version: string }
  function hidden(): string
}
`

func compileNPM(t *testing.T, main string) compiler.Result {
	t.Helper()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "lib.d.ts"), []byte(npmTypes), 0o644)
	os.WriteFile(filepath.Join(dir, "main.ts"), []byte(main), 0o644)
	return compiler.CompileDir(dir, config.Default().WithPackage("main"))
}

func TestNPMImportCompiles(t *testing.T) {
	result := compileNPM(t, `import slug, { obj } from "lib"
import type { Opts } from "lib"

export function run(s: string): string {
  const o: Opts = { lower: true }
  return slug(s, o) + obj.run(2)
}
`)
	if result.Diagnostics.HasErrors() {
		t.Fatalf("unexpected diagnostics:\n%s", result.Diagnostics.String())
	}
	for _, want := range []string{
		"func npmLib(s string, o *NpmLibOpts) (string, error) {",
		`godeJSLookup("lib()", "m0", "default")`,
		"func npmLibObjRun(n float64) (float64, error) {",
		`godeJSLookup("obj.run()", "m0", "obj", "run")`,
		"//go:embed gode_npm_bundle.js",
	} {
		if !strings.Contains(result.Go, want) {
			t.Errorf("generated Go missing %q:\n%s", want, result.Go)
		}
	}
	if strings.Join(result.NPMModules, ",") != "lib" {
		t.Errorf("NPMModules = %v", result.NPMModules)
	}
}

func TestNPMDiagnostics(t *testing.T) {
	cases := map[string]struct{ src, want string }{
		"undeclared package": {`import x from "other"
export function f(): void {}`, `cannot import "other": declare the package's types in a .d.ts file with declare module "other"`},
		"callback parameter": {`import { each } from "lib"
export function f(): void { each([], (s: string) => {}) }`, "(s: string) => void cannot be passed to or from an npm package yet"},
		"callback result": {`import { maker } from "lib"
export function f(): void {}`, "() => string cannot be passed to or from an npm package yet"},
		"not exported": {`import { hidden } from "lib"
export function f(): void {}`, `module "lib" has no export "hidden"`},
		"property": {`import { obj } from "lib"
export function f(): string { return obj.version }`, "obj.version: only methods of npm objects can be used yet"},
		"object as value": {`import { obj } from "lib"
export function f(): void { const o = obj }`, "obj can only be used to call its methods"},
		"unawaited throw in callback": {`import slug from "lib"
export function f(xs: string[]): string[] { return xs.map((x) => slug(x)) }`, "slug"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			result := compileNPM(t, tc.src)
			if !strings.Contains(result.Diagnostics.String(), tc.want) {
				t.Errorf("want %q in:\n%s", tc.want, result.Diagnostics.String())
			}
		})
	}
}
