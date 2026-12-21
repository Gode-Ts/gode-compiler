package compiler

import (
	"fmt"
	"path/filepath"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/diagnostics"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// bindAuth gives the program gode's next-auth when a file imports one of
// its modules: the file AuthSource is, with the properties the program's
// declare module "next-auth" and "next-auth/jwt" blocks add to Session,
// User and JWT, and each import renamed to what AuthSource declares. It
// returns nil when no file imports next-auth.
func bindAuth(files []*syntax.File, srcDir string) (bound *syntax.File, original map[string]string, diags diagnostics.List) {
	used := false
	for _, f := range files {
		var kept []*syntax.Import
		names := map[string]string{}
		for _, imp := range f.Imports {
			exports, ok := check.AuthExports[imp.Source]
			if !ok {
				kept = append(kept, imp)
				continue
			}
			used = true
			pos := diagnostics.Position{Line: imp.Pos.Line, Column: imp.Pos.Col}
			if imp.Namespace != "" {
				diags = append(diags, diagnostics.Errorf(f.Path, pos, "GODE_SUBSET_001", "import %s by its names, as import NextAuth, { type Session } from \"next-auth\"", imp.Source))
				continue
			}
			bind := func(name, as string) {
				to, ok := exports[name]
				if !ok {
					diags = append(diags, diagnostics.Errorf(f.Path, pos, "GODE_BIND_003", "%s has no export %q gode supports", imp.Source, name))
					return
				}
				names[as] = to
				if original == nil {
					original = map[string]string{}
				}
				original[to] = as
			}
			if imp.Default != "" {
				bind("default", imp.Default)
			}
			for i, name := range imp.Names {
				as := name
				if i < len(imp.Locals) && imp.Locals[i] != "" {
					as = imp.Locals[i]
				}
				bind(name, as)
			}
		}
		if len(kept) != len(f.Imports) {
			f.Imports = kept
			renameWith(f, names)
		}
	}
	if !used {
		return nil, nil, diags
	}
	if original == nil {
		original = map[string]string{}
	}
	bound, parseDiags := syntax.Parse(filepath.Join(srcDir, check.AuthFile), []byte(check.AuthSource))
	if parseDiags.HasErrors() {
		panic(fmt.Sprintf("next-auth does not parse: %v", parseDiags))
	}
	decls := map[string]*syntax.TypeDecl{}
	for _, td := range bound.Types {
		decls[td.Name] = td
	}
	// declare module "next-auth" { interface Session { ... } }: the
	// properties it adds, or gives another type.
	for _, f := range files {
		var kept []*syntax.ModuleDecl
		for _, md := range f.Modules {
			augmented, ok := check.AuthAugmented[md.Name]
			if !ok {
				kept = append(kept, md)
				continue
			}
			for _, td := range md.Types {
				to, ok := augmented[td.Name]
				if !ok || td.Type == nil || td.Type.Kind != syntax.TypeObject {
					diags = append(diags, diagnostics.Errorf(f.Path, diagnostics.Position{Line: td.Pos.Line, Column: td.Pos.Col}, "GODE_SUBSET_001", "declare module %q adds properties to %s only", md.Name, augmentable(augmented)))
					continue
				}
				target := decls[to].Type
				for _, field := range td.Type.Fields {
					replaced := false
					for i, have := range target.Fields {
						if have.Name == field.Name {
							target.Fields[i] = field
							replaced = true
						}
					}
					if !replaced {
						target.Fields = append(target.Fields, field)
					}
				}
			}
		}
		f.Modules = kept
	}
	return bound, original, diags
}

func augmentable(m map[string]string) string {
	if _, ok := m["JWT"]; ok {
		return "JWT"
	}
	return "Session and User"
}
