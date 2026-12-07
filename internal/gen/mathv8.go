package gen

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"strings"
	"unicode"

	"github.com/Gode-Ts/gode-compiler/internal/v8math"
)

// The Math functions are V8's, so that results are bit for bit Node's:
// Go's math package rounds differently in hundreds of cases out of
// thousands. Each declaration of internal/v8math becomes a helper,
// godeM<Name>, with the declarations it uses as dependencies and the
// files' notices as one more, so a program carries only what it calls.

// mathHelper returns the helper of a v8math function, as godeMSin for Sin.
func mathHelper(name string) string { return "godeM" + name }

func init() {
	fset := token.NewFileSet()
	type unit struct {
		names []string
		decl  ast.Decl
		file  *ast.File
	}
	var units []*unit
	owner := map[string]*unit{}
	var notices []string
	for _, path := range []string{"fdlibm.go", "pow.go"} {
		src, err := v8math.Source.ReadFile(path)
		if err != nil {
			panic(err)
		}
		f, err := parser.ParseFile(fset, path, src, parser.ParseComments)
		if err != nil {
			panic(err)
		}
		// The notice is the comment before the package clause, up to the
		// package documentation.
		head := string(src[:fset.Position(f.Package).Offset])
		if f.Doc != nil {
			head = string(src[:fset.Position(f.Doc.Pos()).Offset])
		}
		notices = append(notices, strings.TrimSpace(head))
		for _, d := range f.Decls {
			u := &unit{decl: d, file: f}
			switch d := d.(type) {
			case *ast.FuncDecl:
				u.names = []string{d.Name.Name}
			case *ast.GenDecl:
				if d.Tok == token.IMPORT {
					continue
				}
				for _, s := range d.Specs {
					switch s := s.(type) {
					case *ast.ValueSpec:
						for _, n := range s.Names {
							u.names = append(u.names, n.Name)
						}
					case *ast.TypeSpec:
						u.names = append(u.names, s.Name.Name)
					}
				}
			}
			units = append(units, u)
			for _, n := range u.names {
				owner[n] = u
			}
		}
	}
	rename := func(n string) string {
		r := []rune(n)
		r[0] = unicode.ToUpper(r[0])
		return mathHelper(string(r))
	}
	notice := "godeM0Notice" // sorts before the others
	helperDefs[notice] = helperDef{code: "\n// The Math functions below are ported from V8 and Arm's optimized-routines.\n//\n" + strings.Join(notices, "\n//\n")}
	for _, u := range units {
		deps := map[string]bool{}
		usesMath := false
		// Field names, in struct types, selectors and keyed literals, are
		// not names of the file.
		fields := map[*ast.Ident]bool{}
		ast.Inspect(u.decl, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.SelectorExpr:
				fields[n.Sel] = true
			case *ast.Field:
				for _, name := range n.Names {
					fields[name] = true
				}
			case *ast.KeyValueExpr:
				if id, ok := n.Key.(*ast.Ident); ok {
					fields[id] = true
				}
			}
			return true
		})
		ast.Inspect(u.decl, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok || fields[id] {
				return true
			}
			if id.Name == "math" {
				usesMath = true
			}
			if o := owner[id.Name]; o != nil {
				if o != u {
					deps[rename(o.names[0])] = true
				}
				id.Name = rename(id.Name)
			}
			return true
		})
		var buf bytes.Buffer
		if err := printer.Fprint(&buf, fset, &printer.CommentedNode{Node: u.decl, Comments: u.file.Comments}); err != nil {
			panic(err)
		}
		def := helperDef{code: "\n" + buf.String(), deps: []string{notice}}
		for d := range deps {
			def.deps = append(def.deps, d)
		}
		if usesMath {
			def.imports = []string{"math"}
		}
		helperDefs[rename(u.names[0])] = def
	}
}
