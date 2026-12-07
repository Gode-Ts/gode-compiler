package dts

import (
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
	}{
		// export = a function merged with a namespace; a union parameter
		// narrowed to its object member; any becomes unknown.
		"textcase": {
			funcs:   []string{"default(s: string, options?: Options): string", "words(s: string): string[]", "count(s: string, opts?: {min}): Record<string, number>"},
			types:   []string{"Options"},
			skipped: map[string]string{"bad": "its result: type RegExp is not supported"},
		},
		// Re-exports across files, an overloaded generic, typeof through a
		// namespace import, an object with a method.
		"kit": {
			funcs:  []string{"pick(xs: string[], i?: number): string", "dist(a: Point, b: Point): number", "later(n: number): Promise<number>", "greet(name: string, punct?: \"!\" | \"?\"): string"},
			types:  []string{"Point"},
			consts: []string{"tools"},
		},
		// Types from @types.
		"legacy": {funcs: []string{"default(n: number): string"}},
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
			for name, why := range want.skipped {
				if !strings.Contains(md.Skipped[name], why) {
					t.Errorf("skipped[%s] = %q, want %q", name, md.Skipped[name], why)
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
