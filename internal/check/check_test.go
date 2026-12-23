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
		"type mismatch":                   {"function f(n: number): string {\n  return n\n}", "in.ts:2:10 GODE_TYPE_002 error: type number is not assignable to string"},
		"typeof outside its branch":       {"function f(v: unknown): number {\n  if (typeof v === \"number\") {\n    return v\n  }\n  return v\n}", "in.ts:5:10 GODE_TYPE_002 error: type unknown is not assignable to number"},
		"typeof other kind":               {"function f(v: unknown): number {\n  return typeof v === \"string\" ? v * 2 : 0\n}", "expected number, got string"},
		"unknown compared to array":       {"function f(v: unknown, xs: number[]): boolean {\n  return v === xs\n}", "comparing unknown and number[] is always false"},
		"decorator returns a class":       {"function D(t: unknown): unknown {\n  return t\n}\n@D\nclass C {}", "in.ts:4:2 GODE_SUBSET_001 error: a class decorator that returns a class is not supported yet"},
		"decorator of another class":      {"function D(t: number): void {}\n@D\nclass C {}", "in.ts:2:2 GODE_TYPE_001 error: the decorator (t: number) => void does not take the class C"},
		"decorator of a property":         {"function F(t: unknown, k: string): void {}\nclass C {\n  @F id!: string\n}", "in.ts:3:3 GODE_SUBSET_001 error: decorators of class properties are not supported"},
		"copy written by its callee":      {"interface P {\n  x: number\n}\nfunction move(input: { at: P }): void {\n  input.at = { x: 0 }\n}\nexport function main(): void {\n  const p = { at: { x: 5 } }\n  move(p)\n}", "in.ts:9:8 GODE_SUBSET_001 error: move writes to its parameter"},
		"decorator of a method":           {"function F(t: unknown, k: string): void {}\nclass C {\n  @F\n  m(): void {}\n}", "in.ts:4:3 GODE_SUBSET_001 error: decorators of methods are not supported"},
		"decorator not a function":        {"const D = 1\n@D\nclass C {}", "in.ts:2:2 GODE_TYPE_001 error: a decorator is a function that takes the class, not number"},
		"defineProperty of an object":     {"const k = Symbol(\"k\")\nfunction f(o: { a: number }): void {\n  Object.defineProperty(o, k, { value: 1 })\n}", "Object.defineProperty is supported on classes, keyed by a symbol, not on { a: number }"},
		"computed key of a string":        {"const k = \"a\"\ntype T = { readonly prototype: object; [k]?: number }", "in.ts:2:40 GODE_TYPE_001 error: a property [k] is keyed by a const of a symbol"},
		"new of an abstract class type":   {"function f(c: abstract new () => object): object {\n  return new c()\n}", "cannot create an instance of an abstract class type"},
		"new of a class type without new": {"const k = Symbol.for(\"k\")\ntype Cls = (new (...args: any[]) => object) & { readonly [k]?: string }\nfunction f(c: { readonly prototype: object }): object {\n  return new c()\n}", "c is not a class new can make: its type has no new (...)"},
		"abstract class as a class type":  {"abstract class A {}\nconst c: new () => A = A", "type typeof A is not assignable to (new () => A)"},
		"class type read by a string":     {"const k = Symbol.for(\"k\")\ntype Cls = (new (...args: any[]) => object) & { readonly [k]?: string }\nfunction f(c: Cls): unknown {\n  return c[\"k\"]\n}", "a class type is read by a const of a symbol, as c[key]"},
		"callback needs more args":        {"function add(a: number, b: number, c: number): number {\n  return a + b + c\n}\nfunction f(xs: number[]): number[] {\n  return xs.map(add)\n}", `in.ts:5:17 GODE_TYPE_002 error: add needs 3 argument(s), but it is called with 2 here`},
		"use before const":                {"const words: string[] = []\nfunction f(): number {\n  const n = words.length\n  const words = 3\n  return n + words\n}", `in.ts:3:13 GODE_BIND_005 error: "words" is used before its declaration`},
		"const in its own value":          {"function f(): number {\n  const x = x + 1\n  return x\n}", `in.ts:2:13 GODE_BIND_005 error: "x" is used before its declaration`},
		"use in an inner block":           {"function f(): number {\n  {\n    console.log(t)\n  }\n  const t = 5\n  return t\n}", `in.ts:3:17 GODE_BIND_005 error: "t"`},
		"assign before let":               {"function f(): number {\n  y = 2\n  let y = 1\n  return y\n}", `in.ts:2:3 GODE_BIND_005 error: "y"`},
		"call before const":               {"function f(): number {\n  const r = g()\n  const g = (): number => 1\n  return r\n}", `in.ts:2:13 GODE_BIND_005 error: "g"`},
		"use before destructuring":        {"function f(): number {\n  const s = a\n  const [a, b] = pair()\n  return s + b\n}\nfunction pair(): [number, number] {\n  return [1, 2]\n}", `in.ts:2:13 GODE_BIND_005 error: "a"`},
		"closure before its var":          {"function f(): number {\n  const g = (): number => later * 2\n  const later = 4\n  return g()\n}", `in.ts:2:27 GODE_SUBSET_001 error: "later" is declared after this function`},
		"ever deeper instances":           {"function grow<T>(x: T, n: number): number {\n  if (n === 0) return 0\n  return 1 + grow([x], n - 1)\n}\nfunction f(): number {\n  return grow(\"a\", 3)\n}", "in.ts:3:14 GODE_SUBSET_001 error: grow has too many instances"},
		"ever more instances":             {"function wrap<T>(x: T, n: number): number {\n  if (n === 0) return 0\n  return 1 + wrap({ inner: x }, n - 1)\n}\nfunction f(): number {\n  return wrap(\"a\", 3)\n}", "in.ts:3:14 GODE_SUBSET_001 error: wrap has too many instances"},
		"unknown name":                    {"function f(): number {\n  return y\n}", `in.ts:2:10 GODE_BIND_002 error: unknown name "y"`},
		"nullable access":                 {"type U = { n?: string }\nfunction f(u: U): number {\n  return u.n.length\n}", "in.ts:3:10 GODE_TYPE_002 error: u.n may be null"},
		"missing property":                {"type U = { a: string, b: number }\nfunction f(): U {\n  return { a: \"x\" }\n}", `property "b" is missing in U`},
		"npm import":                      {"import { v4 } from \"uuid\"", `cannot import "uuid": declare the package's types`},
		"push to param":                   {"function f(xs: string[]): number {\n  return xs.push(\"a\")\n}", `cannot push to or pop from parameter "xs"`},
		"module let not narrowed":         {"type B = { kind: \"x\"; v: number } | { kind: \"y\"; w: string }\nlet b: B = { kind: \"x\", v: 1 }\nfunction f(): number {\n  if (b.kind === \"x\") return b.v\n  return 0\n}", "property \"v\" is not on every member of"},
		"union member property":           {"type B = { kind: \"x\"; v: number } | { kind: \"y\"; w: string }\nfunction f(b: B): number {\n  return b.v\n}", "property \"v\" is not on every member of"},
		"union property set":              {"type B = { kind: \"x\"; v: number } | { kind: \"y\"; w: string }\nfunction f(b: B): void {\n  b.kind = \"y\"\n}", "cannot be set on a union"},
		"async callback":                  {"function f(xs: number[]): number[] {\n  return xs.map(async (x: number): Promise<number> => x)\n}", "async callbacks are not supported"},
		"const assign":                    {"function f(): number {\n  const a = 1\n  a = 2\n  return a\n}", `cannot assign to "a" because it is a constant`},
		"continue in switch":              {"function f(n: number): number {\n  switch (n) {\n    case 1:\n      continue\n  }\n  return n\n}", "break and continue must be inside a loop"},
		"for in array":                    {"function f(xs: number[]): number {\n  for (const k in xs) {\n    return 1\n  }\n  return 0\n}", "for...in is supported over Record<string, T>"},
		"switch breaks":                   {"function f(n: number): number {\n  switch (n) {\n    case 1:\n      break\n    default:\n      return 2\n  }\n}", `function "f" must return a number on every path`},
		"map without types":               {"function f(): number {\n  const m = new Map()\n  return 1\n}", "cannot infer the types of new Map()"},
		"array map key":                   {"function f(): number {\n  const m = new Map<number[], string>()\n  return 1\n}", "Map keys must be strings, numbers, booleans, objects or Dates"},
		"iterator method":                 {"function f(m: Map<string, number>): string {\n  return m.keys().join(\",\")\n}", "method join() on IterableIterator<string> is not supported"},
		"missing return":                  {"function f(n: number): number {\n  if (n > 1) {\n    return 1\n  }\n}", `function "f" must return a number on every path`},
		"empty array":                     {"function f(): number {\n  const xs = []\n  return 1\n}", "cannot infer the element type of []"},
		"exclude of objects":              {"interface A {\n  a: number\n}\ntype B = Exclude<A, string>", "Exclude is supported of unions of literals"},
		"computed method of no fit":       {"class C {\n  f(n: number): number {\n    return n\n  }\n}\nfunction g(c: C, k: string): number {\n  return c[k](\"x\")\n}", "no method of C takes these arguments"},
		"computed methods of two results": {"class C {\n  f(n: number): number {\n    return n\n  }\n  g(n: number): string {\n    return \"\"\n  }\n}\nfunction h(c: C, k: string): void {\n  c[k](1)\n}", "a method called by a computed name returns one type"},
		"class in a function called":      {"function f(): number {\n  class L {\n    v = 1\n  }\n  return 1\n}", "unsupported class"},
		"construct signature used":        {"interface K {\n  new (x: number): object\n}\nfunction f(k: K): number {\n  return 1\n}", "unsupported object type member"},
		"reject a non-error":              {"function f(): Promise<number> {\n  return Promise.reject(\"no\")\n}", "only Error values can be rejected with"},
		"as never of a value":             {"function f(n: number): string {\n  return n as never\n}", "x as never is supported of Promise.reject"},
		"then of two functions":           {"async function g(): Promise<number> {\n  return 1\n}\nasync function f(): Promise<number> {\n  return g().then((n) => n, () => 0)\n}", "then takes one function in gode"},
		"floating promise":                {"async function g(): Promise<number> {\n  return 1\n}\nfunction f(): number {\n  const p = g()\n  return 0\n}", `async call "g" must be awaited`},
		"getter of a writable property":   {"interface C {\n  n: number\n}\nfunction f(): C {\n  return { get n() { return 1 } }\n}\nfunction g(c: C): void {\n  c.n = 2\n}", `the getter n needs a readonly property`},
		"getter without a type":           {"function f(): number {\n  const o = { get n() { return 1 } }\n  return o.n\n}", `the getter n needs the object's type`},
		"async not awaited":               {"declare function a(): Promise<string>\nasync function f(): Promise<string> {\n  const x = a()\n  return \"\"\n}", `async call "a" must be awaited`},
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

func TestCheckDates(t *testing.T) {
	_, diags := checkSrc(t, `
function stamp(d: Date): string {
  return d.toString()
}
export function main(): void {
  const d = new Date(true)
  console.log(`+"`at ${d}`"+`, d - d, d.getYear(), new Date(1, 2, 3, 4, 5, 6, 7, 8))
  const items = [new Date()]
  items.forEach((x) => { console.log(x.toISOString()) })
}
`)
	for _, want := range []string{
		"in.ts:3:10 GODE_SUBSET_001 error: Date method toString() is not supported; use toISOString, toUTCString, toDateString or toLocaleString",
		"in.ts:6:22 GODE_TYPE_002 error: new Date takes a number, a string or a Date, got boolean",
		"cannot put a Date in a template string",
		"Date method getYear() is not supported",
		"new Date takes at most 7 numbers, got 8",
	} {
		if !strings.Contains(diags, want) {
			t.Errorf("missing %q in:\n%s", want, diags)
		}
	}
}

// Module values that never change after they are made are shared without
// a lock; a database's queries read and its other calls write.
func TestCheckSharedModuleValues(t *testing.T) {
	info, diags := checkSrc(t, `
class Config {
  private name: string
  constructor(name: string) {
    this.name = name
  }
  label(): string {
    return "<" + this.name + ">"
  }
}
class Counter {
  private n: number
  constructor() {
    this.n = 0
  }
  next(): number {
    this.n++
    return this.n
  }
}
const config = new Config("app")
const counter = new Counter()
const LEVELS = ["low", "high"]
const NAMES = ["a", "b"]
const metadata = { title: "Tareas" }
const meta2 = { title: "x" }
function useConfig(): string {
  return config.label()
}
function useCounter(): number {
  return counter.next()
}
function hasLevel(l: string): boolean {
  return LEVELS.includes(l) && LEVELS.length > 0 && LEVELS[0] !== ""
}
function addName(n: string): void {
  NAMES.push(n)
}
function meta(): string {
  return JSON.stringify(metadata)
}
function touchMeta(): void {
  meta2.title = "y"
}
const FILTERS = [{ key: "all", label: "Todas" }, { key: "done", label: "Hechas" }]
const ROWS = [{ id: 1, count: 0 }]
function filterLabels(): string {
  return FILTERS.map((f) => f.label).join(",") + FILTERS.length
}
function rowCount(): number {
  for (const r of ROWS) {
    r.count++
  }
  return ROWS[0].count
}
type TitleTemplate = { template: string; default: string }
const layoutMeta: { title: string | TitleTemplate; keywords: string[] } = { title: { template: "%s · App", default: "App" }, keywords: ["a"] }
const FEEDS = [{ name: "x", tags: ["a"] }]
function layoutMetaJSON(): string {
  return JSON.stringify(layoutMeta)
}
function feedNames(): string {
  return FEEDS.map((f) => f.name).join(",")
}
function addTag(o: { tags: string[] }): void {
  o.tags.push("b")
}
const LABELS: Record<string, string> = { a: "A" }
const SEEN: Record<string, number> = {}
const GONE: Record<string, string> = { a: "A" }
function labelOf(k: string): string {
  return LABELS[k] ?? k
}
function seeKey(k: string): number {
  SEEN[k] = 1
  return SEEN[k]
}
function forgetKey(k: string): string {
  delete GONE[k]
  return GONE[k] ?? ""
}
`)
	if diags != "" {
		t.Fatal(diags)
	}
	want := map[string]bool{"useConfig": false, "useCounter": true, "hasLevel": false, "addName": true, "meta": false, "touchMeta": true, "filterLabels": false, "rowCount": true, "layoutMetaJSON": false, "feedNames": true, "labelOf": false, "seeKey": true, "forgetKey": true}
	for _, fi := range info.Funcs {
		if w, ok := want[fi.Name]; ok && fi.UsesModuleState != w {
			t.Errorf("%s: state=%v, want %v", fi.Name, fi.UsesModuleState, w)
		}
	}
}

// A callback reads and writes for the function it runs in: an inline one,
// as xs.forEach(...), for the function around it, and one kept as a value
// for every call of a function value.
func TestCheckModuleStateThroughCallbacks(t *testing.T) {
	info, diags := checkSrc(t, `
let hits = 0
const bump = (): number => {
  hits += 1
  return hits
}
function bumpNamed(): number {
  hits += 10
  return hits
}
function call(f: () => number): number {
  return f()
}
function callNamed(): number {
  return call(bumpNamed)
}
function sumInline(xs: number[]): void {
  xs.forEach((x) => {
    hits += x
  })
}
function nestedInline(xss: number[][]): void {
  xss.forEach((xs) => xs.forEach((x) => {
    hits += x
  }))
}
function pure(xs: number[]): number[] {
  return xs.map((x) => x * 2)
}
function main(): number {
  return call(bump)
}
interface Store {
  add(n: number): number
}
class MemStore implements Store {
  add(n: number): number {
    hits += n
    return hits
  }
}
const store: Store = new MemStore()
function callValue(f: (n: number) => number): number {
  return f(1)
}
function viaMember(): number {
  return callValue(store.add)
}
`)
	if diags != "" {
		t.Fatal(diags)
	}
	want := map[string]bool{"call": true, "callNamed": true, "sumInline": true, "nestedInline": true, "pure": false, "main": true, "callValue": true, "viaMember": true}
	for _, fi := range info.Funcs {
		if w, ok := want[fi.Name]; ok && fi.UsesModuleState != w {
			t.Errorf("%s: state=%v, want %v", fi.Name, fi.UsesModuleState, w)
		}
	}
}

// TestCheckBrandsAndJSONValues: a branded primitive is the primitive, and
// a union that holds itself with JSON's kinds is any JSON value; other
// unions of different kinds, and other intersections, are still errors.
func TestCheckBrandsAndJSONValues(t *testing.T) {
	_, diags := checkSrc(t, `
type Id = string & { readonly __idBrand: unique symbol }
type Cents = number & { readonly __cents: unique symbol }
type Json = string | number | boolean | null | Json[] | { [k: string]: Json }
type Value = string | number | boolean | null | Obj | readonly Value[]
interface Obj { readonly [key: string]: Value }

function id(s: string): Id { return s.trim() as Id }
function total(xs: Cents[]): number { let t = 0; for (const x of xs) { t += x } return t }

export function main(): void {
  const a = id(" x ")
  const n: number = a.length
  const j: Json = JSON.parse("[1]")
  const v: Value = j
  if (Array.isArray(v)) { console.log(v.length) }
  console.log(a.toUpperCase(), n, total([1 as Cents, 2 as Cents]))
}
`)
	if diags != "" {
		t.Fatalf("unexpected diagnostics:\n%s", diags)
	}
	for _, c := range []struct{ src, want string }{
		{"type Mixed = string[] | number[]\nexport const m: Mixed = [\"a\"]\n", "union types are only supported"},
		{"type Tree = string | Tree[] | Date\nexport const t: Tree = \"a\"\n", "union types are only supported"},
		{"type Two = string & number\nexport const x: Two = 1 as Two\n", "intersections are only supported"},
		{"type B = string & string[]\nexport const x: B = \"a\" as B\n", "intersections are only supported"},
	} {
		_, diags := checkSrc(t, c.src)
		if !strings.Contains(diags, c.want) {
			t.Errorf("%q: want %q in:\n%s", c.src, c.want, diags)
		}
	}
}

// TestCheckObjectAssignWritesItsKeys: Object.assign(x, { parseResult })
// writes parseResult only, so an object with more properties still passes,
// copied, where fewer are read.
func TestCheckObjectAssignWritesItsKeys(t *testing.T) {
	_, diags := checkSrc(t, `
type Point = { latitude: number; longitude: number }
type Place = { label: string; latitude: number; longitude: number }
function key(p: Point): string {
  return String(p.latitude)
}
function parse(text: string): number {
  return Number(text)
}
const parser = Object.assign(parse, { parseResult: 1 })
function f(origin: Place): string {
  return key(origin)
}
`)
	if strings.Contains(diags, "expected Point") {
		t.Errorf("a Place should pass as a Point:\n%s", diags)
	}
	if !strings.Contains(diags, "Object.assign() is not supported") {
		t.Errorf("want the error of Object.assign:\n%s", diags)
	}
}
