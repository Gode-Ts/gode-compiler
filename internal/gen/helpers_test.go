package gen

import (
	"go/ast"
	"go/parser"
	"go/token"
	"sort"
	"testing"
)

// TestHelperNamesUnique checks that no two helpers declare the same name,
// which a program using both would fail to compile with.
func TestHelperNamesUnique(t *testing.T) {
	names := make([]string, 0, len(helperDefs))
	for name := range helperDefs {
		names = append(names, name)
	}
	sort.Strings(names)
	declared := map[string]string{}
	for _, name := range names {
		f, err := parser.ParseFile(token.NewFileSet(), name, "package p\n"+helperDefs[name].code, 0)
		if err != nil {
			t.Errorf("helper %s does not parse: %v", name, err)
			continue
		}
		for _, d := range f.Decls {
			var ids []string
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Recv != nil {
					continue
				}
				ids = append(ids, d.Name.Name)
			case *ast.GenDecl:
				for _, s := range d.Specs {
					switch s := s.(type) {
					case *ast.ValueSpec:
						for _, n := range s.Names {
							if n.Name != "_" {
								ids = append(ids, n.Name)
							}
						}
					case *ast.TypeSpec:
						ids = append(ids, s.Name.Name)
					}
				}
			}
			for _, id := range ids {
				if prev, dup := declared[id]; dup && !alternatives(prev, name) {
					t.Errorf("%s is declared by helpers %s and %s", id, prev, name)
				}
				declared[id] = name
			}
		}
	}
}

// alternatives reports whether helpers a and b are of helperAlternatives:
// a program has one of them only.
func alternatives(a, b string) bool {
	for _, alt := range helperAlternatives {
		has := map[string]bool{}
		for _, h := range alt {
			has[h] = true
		}
		if has[a] && has[b] {
			return true
		}
	}
	return false
}
