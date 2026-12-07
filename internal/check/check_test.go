package check

import (
	"strings"
	"testing"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

func checkSrc(t *testing.T, src string) (*Info, string) {
	t.Helper()
	file, diags := syntax.Parse("in.ts", []byte(src))
	if diags.HasErrors() {
		t.Fatalf("parse errors:\n%s", diags.String())
	}
	info, diags := Check([]*syntax.File{file})
	return info, diags.String()
}

func TestCheckAcceptsTheSubset(t *testing.T) {
	_, diags := checkSrc(t, `
export type User = { id: string, age: number, nick?: string, tags: string[] }
declare function fetchUser(id: string): Promise<User>

const cache: Record<string, User> = {}

function label(u: User): string {
  const nick = u.nick ?? "none"
  if (u.age >= 18) {
    return `+"`${u.id} (${nick}) adult`"+`
  }
  return u.id.toUpperCase() + " " + u.tags.join(",")
}

function check(n: number): number {
  if (n < 0) {
    throw new Error("negative")
  }
  return Math.sqrt(n)
}

export async function load(id: string): Promise<string> {
  const [a, b] = await Promise.all([fetchUser(id), fetchUser("x")])
  cache[id] = a
  let total = 0
  for (const t of a.tags) {
    total += t.length
  }
  const big = a.tags.filter((t) => t.length > 3).map((t) => t.trim())
  try {
    total = check(total)
  } catch (e) {
    console.log(e.message)
  }
  const maybe: User | null = cache[b.id] ?? null
  if (!maybe) {
    return "none"
  }
  return label(maybe) + String(total) + big.length
}
`)
	if diags != "" {
		t.Fatalf("unexpected diagnostics:\n%s", diags)
	}
}

func TestCheckReportsErrorsWithPositions(t *testing.T) {
	cases := map[string]struct{ src, want string }{
		"type mismatch":             {"function f(n: number): string {\n  return n\n}", "in.ts:2:10 GODE_TYPE_002 error: type number is not assignable to string"},
		"typeof outside its branch": {"function f(v: unknown): number {\n  if (typeof v === \"number\") {\n    return v\n  }\n  return v\n}", "in.ts:5:10 GODE_TYPE_002 error: type unknown is not assignable to number"},
		"typeof other kind":         {"function f(v: unknown): number {\n  return typeof v === \"string\" ? v * 2 : 0\n}", "expected number, got string"},
		"unknown compared to array": {"function f(v: unknown, xs: number[]): boolean {\n  return v === xs\n}", "comparing unknown and number[] is always false"},
		"unknown name":              {"function f(): number {\n  return y\n}", `in.ts:2:10 GODE_BIND_002 error: unknown name "y"`},
		"nullable access":           {"type U = { n?: string }\nfunction f(u: U): number {\n  return u.n.length\n}", "in.ts:3:10 GODE_TYPE_002 error: u.n may be null"},
		"missing property":          {"type U = { a: string, b: number }\nfunction f(): U {\n  return { a: \"x\" }\n}", `property "b" is missing in U`},
		"npm import":                {"import { v4 } from \"uuid\"", `cannot import "uuid": declare the package's types`},
		"push to param":             {"function f(xs: string[]): number {\n  return xs.push(\"a\")\n}", `cannot push to or pop from parameter "xs"`},
		"callback throws":           {"function g(n: number): number {\n  if (n > 1) {\n    throw new Error(\"x\")\n  }\n  return n\n}\nfunction f(xs: number[]): number[] {\n  return xs.map((x) => g(x))\n}", "g can raise an error, which a callback cannot pass on"},
		"const assign":              {"function f(): number {\n  const a = 1\n  a = 2\n  return a\n}", `cannot assign to "a" because it is a constant`},
		"missing return":            {"function f(n: number): number {\n  if (n > 1) {\n    return 1\n  }\n}", `function "f" must return a number on every path`},
		"empty array":               {"function f(): number {\n  const xs = []\n  return 1\n}", "cannot infer the element type of []"},
		"async not awaited":         {"declare function a(): Promise<string>\nasync function f(): Promise<string> {\n  const x = a()\n  return \"\"\n}", `async call "a" must be awaited`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, diags := checkSrc(t, tc.src)
			if !strings.Contains(diags, tc.want) {
				t.Fatalf("want %q in:\n%s", tc.want, diags)
			}
		})
	}
}

func TestCheckComputesThrowsAndModuleState(t *testing.T) {
	info, diags := checkSrc(t, `
const items: string[] = []
function inner(n: number): number {
  if (n > 1) {
    throw new Error("big")
  }
  return n
}
function outer(n: number): number {
  return inner(n) + 1
}
function safe(n: number): number {
  let r = 0
  try {
    r = inner(n)
  } catch (e) {
    r = -1
  }
  return r
}
function add(s: string): number {
  return items.push(s)
}
function viaAdd(): number {
  return add("x")
}
`)
	if diags != "" {
		t.Fatal(diags)
	}
	want := map[string][2]bool{"inner": {true, false}, "outer": {true, false}, "safe": {false, false}, "add": {false, true}, "viaAdd": {false, true}}
	for _, fi := range info.Funcs {
		w := want[fi.Name]
		if fi.Type.Throws != w[0] || fi.UsesModuleState != w[1] {
			t.Errorf("%s: throws=%v state=%v, want %v", fi.Name, fi.Type.Throws, fi.UsesModuleState, w)
		}
	}
}
