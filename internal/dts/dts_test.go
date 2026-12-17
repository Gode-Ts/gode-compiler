package dts

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

var fixtures, _ = filepath.Abs(filepath.Join("..", "compiler", "testdata", "npm-types"))

func signature(fd *syntax.FuncDecl) string {
	var params []string
	for _, p := range fd.Params {
		opt := ""
		if p.Optional {
			opt = "?"
		}
		params = append(params, p.Name+opt+": "+typeString(p.Type))
	}
	return fd.Name + "(" + strings.Join(params, ", ") + "): " + typeString(fd.Result)
}

func typeString(t *syntax.TypeExpr) string {
	switch t.Kind {
	case syntax.TypeArray:
		return typeString(t.Elem) + "[]"
	case syntax.TypeUnion:
		var m []string
		for _, x := range t.Members {
			m = append(m, typeString(x))
		}
		return strings.Join(m, " | ")
	case syntax.TypeObject:
		var f []string
		for _, x := range t.Fields {
			f = append(f, x.Name)
		}
		return "{" + strings.Join(f, ",") + "}"
	case syntax.TypeIndex:
		return typeString(t.Elem) + "[" + typeString(t.Args[0]) + "]"
	case syntax.TypeMapped:
		opt := map[int]string{1: "?", -1: "-?"}[t.MapOptional]
		return "{[" + t.Name + " in " + typeString(t.Elem) + "]" + opt + ": " + typeString(t.Result) + "}"
	case syntax.TypeTuple:
		parts := make([]string, len(t.Params))
		for i, p := range t.Params {
			parts[i] = typeString(p.Type)
			if p.Optional {
				parts[i] += "?"
			}
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case syntax.TypePredicate:
		return t.Name + " is " + typeString(t.Elem)
	case syntax.TypeConditional:
		return typeString(t.Elem) + " extends " + typeString(t.Args[0]) + " ? " + typeString(t.Members[0]) + " : " + typeString(t.Members[1])
	case syntax.TypeFunc:
		var p []string
		for _, x := range t.Params {
			opt := ""
			if x.Optional {
				opt = "?"
			}
			p = append(p, x.Name+opt+": "+typeString(x.Type))
		}
		return "(" + strings.Join(p, ", ") + ") => " + typeString(t.Result)
	}
	if len(t.Args) > 0 {
		var a []string
		for _, x := range t.Args {
			a = append(a, typeString(x))
		}
		return t.Name + "<" + strings.Join(a, ", ") + ">"
	}
	return t.Name
}

func TestLoad(t *testing.T) {
	cases := map[string]struct {
		funcs   []string
		types   []string
		consts  []string
		skipped map[string]string
		// opaque are exports read with types gode cannot represent as
		// unknown.
		opaque  map[string]string
		typed   map[string]string
		handles map[string][]string
		classes map[string]string
	}{
		// export = a function merged with a namespace; a union parameter
		// narrowed to its object member; any becomes unknown.
		"textcase": {
			funcs:  []string{"default(s: string, options?: Options | string): string", "words(s: string): string[]", "count(s: string, opts?: {min}): Record<string, number>"},
			types:  []string{"Options"},
			opaque: map[string]string{"bad": "its result: type RegExp is not supported"},
		},
		// Re-exports across files, an overloaded generic, typeof through a
		// namespace import, an object with a method.
		"kit": {
			funcs:  []string{"pick(xs: T[], i?: number): T", "dist(a: Point, b: Point): number", "later(n: number): Promise<number>", "greet(name: string, punct?: \"!\" | \"?\"): string"},
			types:  []string{"Point"},
			consts: []string{"tools"},
		},
		// Types from @types.
		"legacy": {funcs: []string{"default(n: number): string"}},
		// A class in a namespace merged with export =: overloads, this,
		// a getter; private and static members left out, never as void.
		"moment-lite": {
			funcs: []string{"default(days?: number): Moment", "isMoment(x: unknown): boolean"},
			handles: map[string][]string{"Moment": {
				"add: (n: number, unit?: \"day\" | \"week\") => Moment",
				"day: () => number", "day: (value: number) => Moment",
				"isAfter: (other: Moment) => boolean", "weeks: number", "fail: () => void", "toJSON: () => Json",
			}},
			classes: map[string]string{"Moment": "Moment"},
		},
		// Typed like @types/lodash: /// <reference>, augmentation of the
		// export = namespace from two files, interface merging, methods of
		// a const as named exports, a recursive alias left out of a union.
		"augkit": {
			funcs: []string{"twice(xs: Array<T> | null | undefined): T[]", "count(s: string): number", "flat(xs: Array<T>): T[]"},
		},
		// Functions in options objects are callbacks the program sets.
		"optkit": {
			funcs: []string{"render(tpl: string, opts?: {escape,upper}): string", "sortWith(xs: T[], opts: {compare}): T[]", "encode(obj: Record<string, number>, opts?: EncodeOptions): string",
				// A callback returns one of the members, but not a promise
				// beside void.
				`choose(xs: string[], fn: (s: string, i: number) => "skip" | "keep" | number | null): string`, "each(xs: string[], fn: (s: string) => void): number",
				// A parameter keeps a function beside the other members.
				"pluck(xs: Record<string, string>[], by: string | (x: Record<string, string>) => string): string[]"},
			types: []string{"EncodeOptions", "Hooks", "FormatOptions", "Formatter"},
		},
		// keyof, T[K], Pick and Omit over type parameters, left for each
		// call.
		"keykit": {
			funcs: []string{"prop(obj: T, key: K): T[K]", "pick(obj: T, keys?: K, keys2?: K, keys3?: K, keys4?: K): Pick<T, K>", "has(obj: T, key: keyof<T>): boolean", "column(xs: T[], key: K): Array<T[K]>",
				// Mapped and conditional types over them too; a branch gode
				// cannot represent is never.
				"where(xs: T[], match: {[P in keyof<T>]?: T[P] extends object ? never : T[P]}): T[]",
				"patch(obj: T, changes: {[P in keyof<T>]?: T[P]}): T",
				"describe(v: T): T extends string ? {text} : {value}",
				"settled(): number extends object ? string : boolean"},
		},
		// A recursive JSON type is unknown; a union of objects told apart
		// by ok is kept, from a type a generic function's result names.
		"resultkit": {
			funcs: []string{"succeed(data: T, warnings?: string[]): {ok,data,warnings} | {ok,error,warnings}",
				"fail(code: string, message: string): {ok,data,warnings} | {ok,error,warnings}",
				"isOk(result: {ok,data,warnings} | {ok,error,warnings}): boolean"},
			types: []string{"Json", "JsonObject", "Result", "Envelope"},
			typed: map[string]string{"Json": "unknown", "JsonObject": "Record<string, unknown>"},
		},
		// An alias that names a class whose methods take the alias.
		"cyclekit": {
			handles: map[string][]string{
				"Moment": {"diff: (other?: string | number | Moment | null | undefined, unit?: string) => number"},
			},
			classes: map[string]string{"Moment": "Moment"},
		},
		// ESM classes, one the default export.
		"tally": {
			handles: map[string][]string{
				"Tally":    {"name: string", "total: number", "add: (n: number) => Tally", "summary: () => Summary"},
				"Registry": {"open: (name: string) => Tally", "find: (name: string) => Tally | undefined", "size: number"},
			},
			classes: map[string]string{"Tally": "Tally", "default": "Registry"},
		},
		// Type guards keep their predicate; infer in a conditional type
		// is a variable of its extends type.
		// Tuples as results, parameters and elements; Exclude over type
		// parameters is read as its first argument.
		"pairkit": {
			funcs: []string{"partition(xs: T[], pred: (x: T) => x is S): [S[], T[]]", "toPairs(obj: Record<string, T>): [string, T][]",
				"fromPairs(pairs: [string, T][]): Record<string, T>", "stats(xs: number[]): [number, number, number]", "span(s: string, c: string): [number, number?]", "decode(text: string): T"},
		},
		"guardkit": {
			funcs: []string{"isText(v: unknown): v is string", "isCount(value?: unknown): value is number", "assertText(v: unknown): void",
				"keep(xs: T[], pred: (x: T, i: number) => x is S): S[]", "head(xs: T): T extends U[] ? U : never",
				"peel(w: T): T extends Wrapped<U> ? U : gode_member"},
		},
		// Generic interfaces and classes keep their type parameters, for
		// the checker to instantiate by each use; a class merged with a
		// namespace of option types is still the class.
		"boxkit": {
			funcs: []string{"box(value: T): Box<T>", "unbox(b: Box<T>): T", "zip(as: A[], bs: B[]): Pair<A, B>[]", "depth(t: Tree<T>): number", "listOf(items?: T, items2?: T, items3?: T, items4?: T): List<T>"},
			types: []string{"Box", "Pair", "Tree", "Nest"},
			handles: map[string][]string{
				"List":  {"size: number", "get: (i: number) => T", "push: (x: T) => List<T>", "map: (fn: (x: T, i: number) => U) => List<U>", "first: () => Box<T> | undefined"},
				"Stack": {"push: (x: T) => void", "pop: () => T | undefined"},
				"Cache": {"set: (k: K, v: V) => Cache<K, V>", "get: (k: K) => V | undefined", "limit: number"},
			},
			classes: map[string]string{"List": "List", "Stack": "Stack", "Cache": "Cache"},
		},
	}
	for module, want := range cases {
		t.Run(module, func(t *testing.T) {
			md, err := Load(module, fixtures)
			if err != nil || md == nil {
				t.Fatalf("Load: %v %v", md, err)
			}
			var funcs []string
			for _, fd := range md.Funcs {
				funcs = append(funcs, signature(fd))
			}
			for _, f := range want.funcs {
				if !contains(funcs, f) {
					t.Errorf("missing function %s in %q", f, funcs)
				}
			}
			for _, name := range want.types {
				found := false
				for _, td := range md.Types {
					found = found || td.Name == name
				}
				if !found {
					t.Errorf("missing type %s", name)
				}
			}
			for _, name := range want.consts {
				if !md.ExportedConsts[name] {
					t.Errorf("missing object %s", name)
				}
			}
			for name, members := range want.handles {
				var td *syntax.TypeDecl
				for _, x := range md.Types {
					if x.Name == name {
						td = x
					}
				}
				if td == nil || !td.Handle {
					t.Errorf("%s is not a handle: %+v", name, td)
					continue
				}
				if module == "boxkit" && len(td.TypeParams) == 0 {
					t.Errorf("%s lost its type parameters", name)
				}
				var got []string
				for _, f := range td.Type.Fields {
					got = append(got, f.Name+": "+typeString(f.Type))
				}
				for _, m := range members {
					if !contains(got, m) {
						t.Errorf("%s: missing member %s in %q", name, m, got)
					}
				}
				for _, hidden := range []string{"$d", "create"} {
					for _, f := range td.Type.Fields {
						if f.Name == hidden {
							t.Errorf("%s: %s should be left out", name, hidden)
						}
					}
				}
			}
			for export, typ := range want.classes {
				if md.Classes[export] != typ {
					t.Errorf("Classes[%s] = %q, want %q", export, md.Classes[export], typ)
				}
			}
			for name, why := range want.skipped {
				if !strings.Contains(md.Skipped[name], why) {
					t.Errorf("skipped[%s] = %q, want %q", name, md.Skipped[name], why)
				}
			}
			for name, want := range want.typed {
				for _, td := range md.Types {
					if td.Name == name && typeString(td.Type) != want {
						t.Errorf("type %s = %s, want %s", name, typeString(td.Type), want)
					}
				}
			}
			if module == "resultkit" && len(md.Opaque) > 0 {
				t.Errorf("opaque: %q", md.Opaque)
			}
			for name, why := range want.opaque {
				if !strings.Contains(md.Opaque[name], why) {
					t.Errorf("opaque[%s] = %q, want %q", name, md.Opaque[name], why)
				}
				if _, ok := md.Skipped[name]; ok {
					t.Errorf("%s is opaque, not skipped", name)
				}
			}
		})
	}
	if md, _ := Load("missing", fixtures); md != nil {
		t.Errorf("Load(missing) = %v", md)
	}
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// Reading stops at maxDecls types, as zod's generic classes would
// otherwise be read without end: the exports past it are skipped, saying
// why.
func TestLoadStopsAtMaxDecls(t *testing.T) {
	dir := t.TempDir()
	pkg := filepath.Join(dir, "node_modules", "tangle")
	if err := os.MkdirAll(pkg, 0o755); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	const n = 7
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "export interface N%d<T> {", i)
		for k := 1; k <= 3; k++ {
			fmt.Fprintf(&b, " m%d(): N%d<T[]>;", k, (i+k)%n)
		}
		b.WriteString(" }\n")
	}
	b.WriteString("export declare function start(): N0<string>;\n")
	files := map[string]string{
		"package.json": `{"name": "tangle", "types": "index.d.ts"}`,
		"index.d.ts":   b.String(),
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(pkg, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	saved := maxDecls
	maxDecls = 3
	defer func() { maxDecls = saved }()
	md, err := Load("tangle", dir)
	if err != nil || md == nil {
		t.Fatalf("Load: %v %v", md, err)
	}
	// What gode cannot read is an opaque value: start() returns unknown.
	if why := md.Opaque["start"]; !strings.Contains(why, "too large to read") {
		t.Errorf("opaque[start] = %q, want the declarations too large", why)
	}
	if len(md.Funcs) != 1 || md.Funcs[0].Result == nil || md.Funcs[0].Result.Name != "unknown" {
		t.Errorf("start should return unknown: %+v", md.Funcs)
	}
}

// Typed like dayjs and its plugins: the function's namespace is an object
// of functions, a plugin export a value of unknown type, and a plugin the
// program imports adds its members to the package's class.
func TestLoadPlugins(t *testing.T) {
	md, err := LoadAugmented("plugkit", nil, []string{"plugkit/plugin/ago.js"}, fixtures)
	if err != nil || md == nil {
		t.Fatalf("Load: %v %v", md, err)
	}
	ns := md.Namespaces["default"]
	if ns == nil {
		t.Fatalf("no namespace: %+v", md.Namespaces)
	}
	var got []string
	for _, f := range ns.Type.Fields {
		got = append(got, f.Name+": "+typeString(f.Type))
	}
	// typeof Stamp in the plugin's type is unknown; typeof plugkit as a
	// result, for chaining, is void.
	for _, m := range []string{"extend: (plugin: unknown, option?: T) => Stamp", "use: (opts?: Options, opts2?: Options, opts3?: Options, opts4?: Options) => void", "label: (s: Stamp) => string"} {
		if !contains(got, m) {
			t.Errorf("missing %s in %q", m, got)
		}
	}
	var members []string
	for _, td := range md.Types {
		if td.Name == "Stamp" {
			for _, f := range td.Type.Fields {
				members = append(members, f.Name)
			}
		}
	}
	for _, m := range []string{"format", "ago", "until"} {
		if !contains(members, m) {
			t.Errorf("Stamp lacks %s: %q", m, members)
		}
	}
	plain, _ := Load("plugkit", fixtures)
	for _, td := range plain.Types {
		for _, f := range td.Type.Fields {
			if td.Name == "Stamp" && f.Name == "ago" {
				t.Errorf("ago without the plugin imported")
			}
		}
	}
	plugin, err := Load("plugkit/plugin/ago.js", fixtures)
	if err != nil || plugin == nil || len(plugin.Consts) != 1 || plugin.Consts[0].Type.Name != "unknown" {
		t.Fatalf("plugin: %+v %v", plugin, err)
	}
}
