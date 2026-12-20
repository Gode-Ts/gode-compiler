package compiler

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/Gode-Ts/gode-compiler/internal/npm"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// npmComponentsFile declares the React components a Next.js app imports
// from npm packages.
const npmComponentsFile = "__gode_npm_components.tsx"

// npmComponents makes the React components the program imports from npm
// packages, as the icons of an icon library, client components: React
// renders them, on the server and in the browser, as it does the app's
// own. Each is declared, by a name of its own, in a file of declarations,
// and the files that import it read it by that name. first is the number
// of client components already declared.
func npmComponents(files, typings []*syntax.File, first int, srcDir string) (*syntax.File, []npm.Component) {
	modules := map[string]*syntax.ModuleDecl{}
	for _, t := range typings {
		for _, md := range t.Modules {
			if len(md.Components) > 0 {
				modules[md.Name] = md
			}
		}
	}
	if len(modules) == 0 {
		return nil, nil
	}
	decl := &syntax.File{Path: filepath.Join(srcDir, npmComponentsFile)}
	var comps []npm.Component
	declared := map[string]string{} // module and export: the name declared
	declare := func(md *syntax.ModuleDecl, export string) string {
		key := md.Name + "\x00" + export
		if n, ok := declared[key]; ok {
			return n
		}
		name := export
		if name == "default" {
			name = "Default"
		}
		name += "_" + identPart(md.Name)
		declared[key] = name
		pos := syntax.Pos{Line: 1, Col: 1}
		props := &syntax.TypeExpr{Pos: pos, Kind: syntax.TypeName, Name: "Record", Args: []*syntax.TypeExpr{
			{Pos: pos, Kind: syntax.TypeName, Name: "string"}, {Pos: pos, Kind: syntax.TypeName, Name: "unknown"}}}
		decl.Funcs = append(decl.Funcs, &syntax.FuncDecl{Pos: pos, Name: name, Exported: true, Declare: true, Client: first + len(comps) + 1,
			Params: []*syntax.Param{{Pos: pos, Name: "props", Type: props, Optional: true}},
			Result: &syntax.TypeExpr{Pos: pos, Kind: syntax.TypeName, Name: "React.ReactNode"}})
		comps = append(comps, npm.Component{File: packageEntry(md), Export: export})
		return name
	}
	for _, f := range files {
		names := map[string]string{}
		kept := f.Imports[:0]
		for _, imp := range f.Imports {
			md := modules[imp.Source]
			if md == nil || imp.TypeOnly {
				kept = append(kept, imp)
				continue
			}
			if imp.Default != "" && md.Components["default"] {
				names[imp.Default] = declare(md, "default")
				imp.Default = ""
			}
			var ns, locals []string
			for i, n := range imp.Names {
				local := n
				if i < len(imp.Locals) {
					local = imp.Locals[i]
				}
				if md.Components[n] {
					names[local] = declare(md, n)
					continue
				}
				ns, locals = append(ns, n), append(locals, local)
			}
			imp.Names, imp.Locals = ns, locals
			if imp.Default == "" && imp.Namespace == "" && len(imp.Names) == 0 {
				continue
			}
			kept = append(kept, imp)
		}
		f.Imports = kept
		if len(names) > 0 {
			renameWith(f, names)
		}
	}
	if len(comps) == 0 {
		return nil, nil
	}
	return decl, comps
}

// identPart is a package's name as part of an identifier: untitleduiIcons
// of @untitledui/icons.
func identPart(module string) string {
	var b strings.Builder
	upper := false
	for _, r := range module {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			upper = b.Len() > 0
			continue
		}
		if upper {
			r = unicode.ToUpper(r)
			upper = false
		}
		b.WriteRune(r)
	}
	return b.String()
}

// packageEntry is what the client bundle imports a package's components
// from: the package's directory, found from its typings, which a package
// installed for a workspace package only, and not for the app, also has;
// the package's name if it is not found.
func packageEntry(md *syntax.ModuleDecl) string {
	pkg := packageOf(md.Name)
	for dir := filepath.Dir(md.Typings); md.Typings != "" && dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		b, err := os.ReadFile(filepath.Join(dir, "package.json"))
		if err != nil {
			continue
		}
		var p struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(b, &p) == nil && p.Name == pkg {
			return filepath.Join(dir, strings.TrimPrefix(md.Name, pkg))
		}
	}
	return md.Name
}
