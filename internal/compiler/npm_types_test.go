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

// TestPackageTypingsMatchNode compiles testdata/npm-types, which declares
// nothing itself: the types come from the packages' own .d.ts files and
// from @types. It runs the program and compares its output with Node.
func TestPackageTypingsMatchNode(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	dir, _ := filepath.Abs(filepath.Join("testdata", "npm-types"))
	src := t.TempDir()
	main, err := os.ReadFile(filepath.Join(dir, "main.ts"))
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(src, "main.ts"), main, 0o644)
	cfg := config.Default().WithPackage("main")
	cfg.NPMRoot = dir
	result := compiler.CompileDir(src, cfg)
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	bundle, err := npm.Bundle(result.NPMModules, dir, gen.NPMGlobal)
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
	write("main.go", result.Go+"\nfunc main() {\nif err := Main(context.Background()); err != nil {\npanic(err)\n}\n}\n")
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
	script := filepath.Join(dir, "main_node_test.ts")
	os.WriteFile(script, append(main, []byte("\nawait main()\n")...), 0o644)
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

func TestPackageTypingsDiagnostics(t *testing.T) {
	dir, _ := filepath.Abs(filepath.Join("testdata", "npm-types"))
	cases := map[string]struct{ src, want string }{
		"unsupported result": {`import { bad } from "textcase"
export function f(): void { bad(1) }`, `GODE_BIND_005 warning: "bad" from "textcase" is used with opaque JavaScript values (unknown) where gode cannot represent its types: its result: type RegExp is not supported (read from `},
		"source without return type": {`import { summary, note } from "srckit"
export function f(): string { return JSON.stringify(summary(note("x"))) }`, `GODE_BIND_005 warning: "summary" from "srckit" is used with opaque JavaScript values (unknown) where gode cannot represent its types: it has no return type (read from `},
		"opaque result is unknown": {`import { bad } from "textcase"
export function f(): number { return bad(1).length }`, `property "length" does not exist on unknown`},
		"no typings": {`import x from "nothing-here"
export function f(): void {}`, `cannot import "nothing-here": declare the package's types`},
		"method not usable": {`import moment from "moment-lite"
export function f(): void { moment().toDate() }`, `Moment has no method toDate`},
		"method not called": {`import moment from "moment-lite"
export function f(): void { const g = moment().format }`, `method format of Moment must be called`},
		"no overload": {`import moment from "moment-lite"
export function f(): void { moment().day(1, 2) }`, `no overload of Moment.day takes 2 argument(s) (they take 0, 1)`},
		"class as value": {`import { Tally } from "tally"
export function f(): void { const c = Tally }`, `class Tally can only be used as new Tally(...)`},
		"type-only class": {`import type { Moment } from "moment-lite"
export function f(m: Moment): number { return m.day() }`, ""},
		"option callback read": {`import { encode } from "optkit"
import type { EncodeOptions } from "optkit"
export function f(o: EncodeOptions): string { return o.prefix ?? "" }
export function g(o: EncodeOptions): boolean { return o.filter !== null }`, `property "filter" is a callback for an npm package: it can be set, not read`},
		"option callback type": {`import { render } from "optkit"
export function f(): string { return render("x", { escape: (s: number) => "" }) }`, `cannot be set as a callback of type`},
		"option callback async": {`import { render } from "optkit"
export function f(): string { return render("x", { escape: async (s) => s }) }`, `cannot be set as a callback of type`},
		"omitted option": {`import { list } from "optkit"
export function f(): string { return list([], { secret: "x" }) }`, `property "secret" does not exist`},
		"incomplete built": {`import type { Heading } from "optkit"
export function f(): number { const h: Heading = { depth: 1, text: "x" }; return h.depth }`, `Heading has properties gode cannot represent`},
		"incomplete passed back": {`import { headings, reprint } from "optkit"
export function f(): string { return reprint(headings("# a")) }`, `cannot be passed back`},
		"incomplete property": {`import { headings } from "optkit"
export function f(): number { return headings("# a")[0].children.length }`, `property "children" does not exist`},
		"one of read": {`import type { KeysOptions } from "optkit"
export function f(o: KeysOptions): boolean { return o.sortKeys === true }`, `property "sortKeys" is a callback`},
		"one of wrong member": {`import { keys } from "optkit"
export function f(): string { return keys({}, { sortKeys: "yes" }) }`, `string cannot be set as boolean | ((a: string, b: string) => number)`},
		"one of wrong callback": {`import { keys } from "optkit"
export function f(): string { return keys({}, { sortKeys: (a: number) => 1 }) }`, `cannot be set as boolean |`},
		"callback result not a member": {`import { print } from "optkit"
export function f(): string { return print("# a", { renderer: { heading: (h) => 1 } }) }`, `expected string | boolean, got number`},
		"callback result branch not a member": {`import { print } from "optkit"
export function f(): string { return print("# a", { renderer: { heading: (h) => (h.depth > 1 ? 2 : false) } }) }`, `expected string | boolean, got number`},
		"callback result literals": {`import { choose } from "optkit"
export function f(): string { return choose(["a"], (s) => (s === "a" ? "keep" : 2)) }`, ""},
		"fn or value wrong member": {`import { pluck } from "optkit"
export function f(): string[] { return pluck([], 3) }`, `expected string | ((x: Record<string, string>) => string), got number`},
		"fn or value wrong callback": {`import { rank } from "optkit"
export function f(): number[] { return rank([1, 2], (s: string) => 1) }`, `parameter "s" should be number`},
		"fn or value generic member": {`import { rank } from "optkit"
export function f(): number[] { return rank([1, 2], true) }`, `expected string | [string, unknown] | ((value: number) => unknown) | null, got boolean`},
		"guard to a Date from unknown": {`import { pick } from "keykit"
function isDay(v: unknown): v is Date { return true }
export function f(v: unknown): number { if (isDay(v)) { return 1 } return 0 }`, `a type guard narrows unknown only to string, number, boolean, a Record, an array or a plain object type, not Date`},
		"guard of no parameter": {`function isText(v: unknown): w is string { return true }
export function f(): void {}`, `"w" is not a parameter`},
		"guard keeps unknown outside": {`import { isText } from "guardkit"
export function f(v: unknown): number { if (isText(v)) { return 1 } return v.length }`, `property "length" does not exist on unknown`},
		"infer without a match": {`import { head } from "guardkit"
export function f(): number { return head(5) }`, `this conditional type is number here, which gode cannot represent`},
		"guard callback narrows": {`import { keep } from "guardkit"
export function f(xs: unknown[]): number { return keep(xs, (v): v is string => typeof v === "string")[0].length }`, ""},
		"generic function as a value": {`import { blank } from "pairkit"
export function f(): void { const g = blank }`, `blank is generic or overloaded, so its type needs a context`},
		"tuple index not literal": {`import { stats } from "pairkit"
export function f(i: number): number { return stats([1])[i] }`, `a tuple [number, number, number] is indexed by a number literal from 0 to 2`},
		"tuple index out of range": {`import { stats } from "pairkit"
export function f(): number { return stats([1])[3] }`, `indexed by a number literal from 0 to 2`},
		"destructure too many": {`import { stats } from "pairkit"
export function f(): number { const [a, b, c, d] = stats([1]); return a }`, `[number, number, number] has 3 element(s), not 4`},
		"destructure an array": {`export function f(xs: number[]): number { const [a, b] = xs; return a }`, `type number | null is not assignable to number`},
		"tuple literal length": {`export function f(): [string, number] { return ["a"] }`, `expected [string, number], got 1 element(s)`},
		"tuple element type": {`import { fromPairs } from "pairkit"
export function f(): void { const p: [string, number][] = [["a", "b"]] }`, `expected number, got string`},
		"generic without arguments": {`import type { Box } from "boxkit"
export function f(b: Box): number { return 1 }`, `Box needs 1 type argument(s)`},
		"generic too many arguments": {`import { Stack } from "boxkit"
export function f(): void { const s = new Stack<string, number>() }`, `new Stack takes 1 type argument(s), got 2`},
		"generic instance mismatch": {`import { box } from "boxkit"
import type { Box } from "boxkit"
export function f(): void { const b: Box<string> = box(1) }`, `type Box<number> is not assignable to Box<string>`},
		"generic method argument": {`import { List } from "boxkit"
export function f(): void { new List([1]).push("x") }`, `expected number, got string`},
		"type arguments on a plain function": {`import { encode } from "optkit"
export function f(): string { return encode<string>("x") }`, `takes no type arguments`},
		"generic nests itself": {`import { nest } from "boxkit"
export function f(): void { nest(1) }`, `type Nest nests itself too deeply`},
		"key misspelled": {`import { prop } from "keykit"
interface U { name: string; age: number }
export function f(u: U): string { return prop(u, "nmae") }`, `"nmae" is not a property: expected "name" | "age"`},
		"key from a variable": {`import { prop } from "keykit"
interface U { name: string; age: number }
export function f(u: U, k: string): number { return prop(u, k) }`, `expected a property name, "name" | "age", got string; write the name as a string literal`},
		"key result type": {`import { prop } from "keykit"
interface U { name: string; age: number }
export function f(u: U): number { return prop(u, "name") }`, `type string is not assignable to number`},
		"picked property": {`import { pick } from "keykit"
interface U { name: string; age: number }
export function f(u: U): number { return pick(u, "name").age }`, `property "age" does not exist on { name: string }`},
		"keyof parameter": {`import { has } from "keykit"
interface U { name: string; age: number }
export function f(u: U): boolean { return has(u, "agee") }`, `expected "name" | "age", got "agee"`},
		"mapped property left out": {`import { where } from "keykit"
interface P { name: string; tags: string[] }
export function f(ps: P[]): number { return where(ps, { tags: ["a"] }).length }`, `property "tags" does not exist`},
		"mapped property type": {`import { where } from "keykit"
interface P { name: string; legs: number }
export function f(ps: P[]): number { return where(ps, { legs: "4" }).length }`, `expected number | null, got string`},
		"conditional branch": {`import { describe } from "keykit"
export function f(): number { return describe("x").value }`, `property "value" does not exist on { text: string }`},
		"conditional never": {`import { odd } from "keykit"
export function f(): number { return odd(1) + (odd("x") === null ? 0 : 1) }`, `this conditional type is string here, which gode cannot represent`},
		"conditional infer": {`import { head } from "keykit"
export function f(): number { return head([1]) + 1 }`, ""},
		"inference conflict": {`import { same } from "gen"
export function f(): boolean { return same(1, "a") }`, `cannot infer T: it is both number and string`},
		"generic inferred": {`import { same, map } from "gen"
export function f(): number { return same("x", "y") ? 1 : map([1], (n) => n * 2)[0] }`, ""},
		"generic callback result": {`import { map } from "gen"
export function f(): string[] { return map([1], (n) => n * 2) }`, "type number[] is not assignable to string[]"},
		"one or many": {`import { Poppins } from "fontkit"
export function f(): string { return Poppins({ subsets: ["latin"], weight: ["400", "500"], variable: "--font-x" }).className + Poppins({ weight: "100", style: "italic" }).className }`, ""},
		"one or many wrong member": {`import { Poppins } from "fontkit"
export function f(): string { return Poppins({ weight: [400] }).className }`, "GODE_TYPE_002"},
		"own declaration wins": {`import textcase from "textcase"
export function f(): number { return textcase(2) }`, ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			src := t.TempDir()
			os.WriteFile(filepath.Join(src, "main.ts"), []byte(tc.src), 0o644)
			if name == "own declaration wins" {
				os.WriteFile(filepath.Join(src, "types.d.ts"), []byte(`declare module "textcase" {
  export default function textcase(n: number): number
}`), 0o644)
			}
			cfg := config.Default().WithPackage("main")
			cfg.NPMRoot = dir
			got := compiler.CompileDir(src, cfg).Diagnostics.String()
			if tc.want == "" && got != "" || !strings.Contains(got, tc.want) {
				t.Errorf("want %q in:\n%s", tc.want, got)
			}
		})
	}
}

// A callback a package calls runs within that call: the function passing
// it takes the lock for what the callback writes, whether an arrow or a
// function passed by name.
func TestPackageCallbacksTakeTheLock(t *testing.T) {
	dir, _ := filepath.Abs(filepath.Join("testdata", "npm-types"))
	src := t.TempDir()
	os.WriteFile(filepath.Join(src, "main.ts"), []byte(`import { each, times } from "iter"
let seen = 0
function label(i: number): string {
  seen += i
  return "n" + i
}
export function count(xs: string[]): number {
  each(xs, (x) => {
    seen += x.length
  })
  return 0
}
export function labels(n: number): string[] {
  return times(n, label)
}
`), 0o644)
	cfg := config.Default().WithPackage("main")
	cfg.NPMRoot = dir
	result := compiler.CompileDir(src, cfg)
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	for _, name := range []string{"func Count(", "func Labels("} {
		i := strings.Index(result.Go, name)
		if i < 0 || !strings.Contains(result.Go[i:i+200], "godeMu.Lock()") {
			t.Errorf("%s should take the lock:\n%s", name, result.Go)
		}
	}
}
