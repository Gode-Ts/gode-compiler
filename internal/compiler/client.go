package compiler

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/diagnostics"
	"github.com/Gode-Ts/gode-compiler/internal/npm"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// splitClient takes the "use client" files out of the Go program, with the
// files only they import, and puts in their place declarations of the
// components they export, with the types of their props. The components
// are numbered as FuncDecl.Client says.
func splitClient(files []*syntax.File, srcDir string) ([]*syntax.File, []npm.Component, diagnostics.List) {
	byPath := map[string]*syntax.File{}
	anyClient := false
	for _, f := range files {
		byPath[f.Path] = f
		anyClient = anyClient || f.Client
	}
	if !anyClient {
		return files, nil, nil
	}
	imports := func(f *syntax.File) []*syntax.File {
		var out []*syntax.File
		for _, imp := range f.Imports {
			if t := resolveImport(f.Path, imp.Source, srcDir, byPath); t != nil {
				out = append(out, t)
			}
		}
		return out
	}
	// Files the client files import, through any file. A "use server"
	// file stays on the server: the browser calls its actions there.
	clientReach := map[*syntax.File]bool{}
	var visitClient func(f *syntax.File)
	visitClient = func(f *syntax.File) {
		for _, t := range imports(f) {
			if !clientReach[t] && !t.Client && !actionFile(t) {
				clientReach[t] = true
				visitClient(t)
			}
		}
	}
	for _, f := range files {
		if f.Client {
			visitClient(f)
		}
	}
	// Files the server's import, not through client files.
	serverReach := map[*syntax.File]bool{}
	var visitServer func(f *syntax.File)
	visitServer = func(f *syntax.File) {
		for _, t := range imports(f) {
			if !serverReach[t] && !t.Client {
				serverReach[t] = true
				visitServer(t)
			}
		}
	}
	for _, f := range files {
		if !f.Client && !clientReach[f] {
			serverReach[f] = true
			visitServer(f)
		}
	}
	var kept []*syntax.File
	var comps []npm.Component
	var diags diagnostics.List
	// Client files that read the URL, through any file they import: their
	// components render on the server with the request's.
	location := map[*syntax.File]bool{}
	var reads func(f *syntax.File, seen map[*syntax.File]bool) bool
	reads = func(f *syntax.File, seen map[*syntax.File]bool) bool {
		if seen[f] {
			return false
		}
		seen[f] = true
		for _, imp := range f.Imports {
			if imp.Source == "next/navigation" && !imp.TypeOnly {
				for _, n := range imp.Names {
					if locationHooks[n] {
						return true
					}
				}
			}
			if !imp.TypeOnly && packageMayReadURL(imp.Source) {
				// A package's components, which gonext does not read: one
				// may read the URL, as a workspace package's navigation.
				return true
			}
		}
		for _, t := range imports(f) {
			if reads(t, seen) {
				return true
			}
		}
		return false
	}
	for _, f := range files {
		if f.Client {
			location[f] = reads(f, map[*syntax.File]bool{})
		}
	}
	for _, f := range files {
		switch {
		case f.Client:
			decl, found, ds := clientDecl(f, srcDir, byPath, serverReach, len(comps), location[f])
			comps = append(comps, found...)
			diags = append(diags, ds...)
			kept = append(kept, decl)
		case clientReach[f] && !serverReach[f]:
			// Only client code imports it: it runs in the browser.
		default:
			kept = append(kept, f)
		}
	}
	return kept, comps, diags
}

// actionFile reports whether f exports server actions, as a "use server"
// file does: a client component importing it calls them on the server.
func actionFile(f *syntax.File) bool {
	if f.Client {
		return false
	}
	for _, fd := range f.Funcs {
		if fd.ServerAction && fd.Exported {
			return true
		}
	}
	for _, s := range f.Stmts {
		if v, ok := s.(*syntax.VarStmt); ok && v.ServerAction {
			return true
		}
	}
	return false
}

// keepActionImports gives decl, the declaration standing for the client
// file f of a workspace package, an import of each "use server" file f
// imports: the program compiles their actions, which the browser calls.
func keepActionImports(f, decl *syntax.File) {
	seen := map[string]bool{f.Path: true}
	var walk func(from string, imports []*syntax.Import)
	walk = func(from string, imports []*syntax.Import) {
		for _, imp := range imports {
			if imp.TypeOnly || !relativeSource(imp.Source) {
				continue
			}
			path := sourcePath(filepath.Join(filepath.Dir(from), imp.Source))
			if path == "" || seen[path] {
				continue
			}
			seen[path] = true
			src, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			t, _ := syntax.Parse(path, src)
			switch {
			case t == nil:
			case actionFile(t):
				source := imp.Source
				if from != f.Path {
					rel, err := filepath.Rel(filepath.Dir(f.Path), path)
					if err != nil {
						continue
					}
					source = filepath.ToSlash(rel)
					if !strings.HasPrefix(source, "../") {
						source = "./" + source
					}
				}
				decl.Imports = append(decl.Imports, &syntax.Import{Pos: imp.Pos, Source: source})
			case t.Client:
				// A client component it renders, bundled with it: the
				// actions that one calls are compiled too.
				walk(path, t.Imports)
			}
		}
	}
	walk(f.Path, f.Imports)
}

// clientDecl is the declaration file standing for the client file f: its
// types, and a declaration for each component it exports.
//
// A component of a file reading the URL (usePathname, useSearchParams,
// useParams) is
// async: it renders with the request, which async functions have.
func clientDecl(f *syntax.File, srcDir string, byPath map[string]*syntax.File, server map[*syntax.File]bool, first int, location bool) (*syntax.File, []npm.Component, diagnostics.List) {
	decl := &syntax.File{Path: f.Path, Types: f.Types, DefaultExport: f.DefaultExport}
	// Type names the props and the file's types use, which a package's
	// import may bring (InboxItem from a workspace package).
	typeNames := map[string]bool{}
	var collect func(t *syntax.TypeExpr)
	collect = func(t *syntax.TypeExpr) {
		if t == nil {
			return
		}
		if t.Kind == syntax.TypeName {
			typeNames[t.Name] = true
		}
		collect(t.Elem)
		collect(t.Result)
		for _, x := range t.Args {
			collect(x)
		}
		for _, x := range t.Members {
			collect(x)
		}
		for _, fl := range t.Fields {
			collect(fl.Type)
		}
		for _, p := range t.Params {
			collect(p.Type)
		}
	}
	for _, td := range f.Types {
		collect(td.Type)
	}
	for _, fd := range f.Funcs {
		if len(fd.Params) > 0 {
			collect(fd.Params[0].Type)
		}
	}
	for _, imp := range f.Imports {
		// The types it imports, from the program's files.
		t := resolveImport(f.Path, imp.Source, srcDir, byPath)
		if t != nil && (server[t] || t.Client) {
			decl.Imports = append(decl.Imports, imp)
			continue
		}
		if t != nil || !bareImport(imp.Source) && byPath != nil {
			continue
		}
		// From a package, or from a file of the workspace package the
		// client file is in (byPath nil): the names of types the props
		// use, as types.
		types := &syntax.Import{Pos: imp.Pos, Source: imp.Source, TypeOnly: true}
		for i, n := range imp.Names {
			local := n
			if i < len(imp.Locals) {
				local = imp.Locals[i]
			}
			if typeNames[local] {
				types.Names = append(types.Names, n)
				types.Locals = append(types.Locals, local)
			}
		}
		if len(types.Names) > 0 {
			decl.Imports = append(decl.Imports, types)
		}
	}
	var comps []npm.Component
	var diags diagnostics.List
	for _, fd := range f.Funcs {
		isDefault := f.DefaultExport == fd.Name
		if !fd.Exported && !isDefault || fd.Name == "" || !(fd.Name[0] >= 'A' && fd.Name[0] <= 'Z') {
			continue
		}
		out := &syntax.FuncDecl{Pos: fd.Pos, Name: fd.Name, Exported: true, Declare: true, Result: fd.Result, Client: first + len(comps) + 1}
		if out.Result == nil {
			out.Result = &syntax.TypeExpr{Pos: fd.Pos, Kind: syntax.TypeName, Name: "React.ReactNode"}
		}
		if location {
			out.Async = true
			out.Result = promiseOf(out.Result)
		}
		if len(fd.Params) > 0 {
			p := fd.Params[0]
			if p.Type == nil {
				pos := diagnostics.Position{Line: fd.Pos.Line, Column: fd.Pos.Col}
				diags = append(diags, diagnostics.Errorf(f.Path, pos, "GODE_TYPE_001", "the props of the client component %s need a type", fd.Name))
				continue
			}
			out.Params = []*syntax.Param{{Pos: p.Pos, Name: "props", Type: p.Type, Optional: p.Optional}}
		}
		export := fd.Name
		if isDefault {
			export = "default"
		}
		decl.Funcs = append(decl.Funcs, out)
		comps = append(comps, npm.Component{File: f.Path, Export: export})
	}
	return decl, comps, diags
}

// packageClientDecl is the declaration standing for f, a "use client"
// file of a workspace package, its components numbered from first: the
// program renders them as it renders its own, and the browser's bundle
// has the file.
// clientStubs are the components f exports, a "use client" file of the
// package pkg in a program that is not a Next.js app: functions that throw
// when they render, as the program renders no page.
func clientStubs(f *syntax.File, pkg string) (*syntax.File, diagnostics.List) {
	decl, _, diags := looseClientDecl(f, 0, false)
	for _, fd := range decl.Funcs {
		fd.Declare, fd.Client = false, 0
		msg := fmt.Sprintf("%s is a client component of %s: it renders only in a Next.js app", fd.Name, pkg)
		fd.Body = &syntax.Block{Pos: fd.Pos, Stmts: []syntax.Stmt{&syntax.ThrowStmt{Pos: fd.Pos, Value: &syntax.NewExpr{Pos: fd.Pos, Name: "Error", Args: []syntax.Expr{&syntax.StringLit{Pos: fd.Pos, Value: msg}}}}}}
	}
	return decl, diags
}

func packageClientDecl(f *syntax.File, first int) (*syntax.File, []npm.Component, diagnostics.List) {
	location := false
	for _, imp := range f.Imports {
		if imp.Source == "next/navigation" && !imp.TypeOnly {
			for _, n := range imp.Names {
				location = location || locationHooks[n]
			}
		}
	}
	decl, comps, diags := looseClientDecl(f, first, location)
	clientTypes(decl, f)
	return decl, comps, diags
}

// clientTypes adds to decl, the declaration standing for the "use client"
// file f of a package, f's types, which a server file may import as it
// imports the component (type ConsoleProps, read as
// ConsoleProps["messages"]), and the imports of the names they use. They
// are resolved where they are used: a type no one uses, of a UI
// library's types gode does not read, is no error.
func clientTypes(decl, f *syntax.File) {
	if len(f.Types) == 0 {
		return
	}
	used := map[string]bool{}
	var collect func(t *syntax.TypeExpr)
	collect = func(t *syntax.TypeExpr) {
		if t == nil {
			return
		}
		if t.Kind == syntax.TypeName || t.Kind == syntax.TypeQuery {
			name, _, _ := strings.Cut(t.Name, ".")
			used[name] = true
		}
		collect(t.Elem)
		collect(t.Result)
		for _, list := range [][]*syntax.TypeExpr{t.Args, t.Members} {
			for _, x := range list {
				collect(x)
			}
		}
		for _, fl := range t.Fields {
			collect(fl.Type)
		}
		for _, p := range t.Params {
			collect(p.Type)
		}
	}
	for _, td := range f.Types {
		cp := *td
		cp.Lazy = true
		decl.Types = append(decl.Types, &cp)
		collect(td.Type)
		for _, x := range td.Extends {
			collect(x)
		}
		for _, tp := range td.TypeParams {
			collect(tp.Constraint)
			collect(tp.Default)
		}
	}
	for _, imp := range f.Imports {
		if imp.Namespace != "" {
			if used[imp.Namespace] {
				decl.Imports = append(decl.Imports, imp)
			}
			continue
		}
		kept := &syntax.Import{Pos: imp.Pos, Source: imp.Source, TypeOnly: imp.TypeOnly}
		if imp.Default != "" && used[imp.Default] {
			kept.Default = imp.Default
		}
		for i, n := range imp.Names {
			local := n
			if i < len(imp.Locals) {
				local = imp.Locals[i]
			}
			if used[local] {
				kept.Names = append(kept.Names, n)
				kept.Locals = append(kept.Locals, local)
			}
		}
		if len(kept.Names) > 0 || kept.Default != "" {
			decl.Imports = append(decl.Imports, kept)
		}
	}
}

// looseClientDecl declares the components f exports, a "use client" file of
// a package: functions, and consts of arrows, of forwardRef(...) and
// memo(...), of another component (const TableBody = AriaTableBody, also
// with as) and of an object of components (const TableCard = { Root,
// Header }), named with a capital letter, exported as declared or in an
// export { ... } list. The members of a component, Table.Cell of
// Table.Cell = TableCell, and those of an object of components, are
// components named so, which JSX names as <Table.Cell>. A package's
// components are typed by React's and other libraries' types, which gode
// does not read: their props are a Record<string, unknown> that takes any
// attribute, as JSON; JSX given to them is shown as is.
func looseClientDecl(f *syntax.File, first int, location bool) (*syntax.File, []npm.Component, diagnostics.List) {
	decl := &syntax.File{Path: f.Path, DefaultExport: f.DefaultExport}
	var comps []npm.Component
	declared := map[string]bool{}
	add := func(pos syntax.Pos, name, export string) {
		if declared[name] {
			return
		}
		declared[name] = true
		props := &syntax.TypeExpr{Pos: pos, Kind: syntax.TypeName, Name: "Record", Args: []*syntax.TypeExpr{
			{Pos: pos, Kind: syntax.TypeName, Name: "string"}, {Pos: pos, Kind: syntax.TypeName, Name: "unknown"}}}
		out := &syntax.FuncDecl{Pos: pos, Name: name, Exported: true, Declare: true, Client: first + len(comps) + 1,
			Params: []*syntax.Param{{Pos: pos, Name: "props", Type: props, Optional: true}},
			Result: &syntax.TypeExpr{Pos: pos, Kind: syntax.TypeName, Name: "React.ReactNode"}}
		if location {
			out.Async = true
			out.Result = promiseOf(out.Result)
		}
		decl.Funcs = append(decl.Funcs, out)
		comps = append(comps, npm.Component{File: f.Path, Export: export})
	}
	component := func(name string) bool { return name != "" && name[0] >= 'A' && name[0] <= 'Z' }
	// What the file exports, by the names it declares: as declared, or
	// in an export { a, b as c } list.
	exported := map[string][]string{}
	for _, re := range f.ReExports {
		if re.Source != "" || re.TypeOnly {
			continue
		}
		for i, n := range re.Names {
			exported[n] = append(exported[n], re.As[i])
		}
	}
	exportsOf := func(name string, declaredExported bool) []string {
		var out []string
		if declaredExported {
			out = append(out, name)
		}
		if f.DefaultExport == name {
			out = append(out, "default")
		}
		return append(out, exported[name]...)
	}
	// The members of components: Table.Cell = TableCell.
	members := map[string][]string{}
	for _, st := range f.Stmts {
		if a, ok := st.(*syntax.AssignStmt); ok && a.Op == "=" {
			if m, ok := a.Target.(*syntax.MemberExpr); ok && component(m.Name) {
				if id, ok := m.X.(*syntax.Ident); ok {
					members[id.Name] = append(members[id.Name], m.Name)
				}
			}
		}
	}
	declare := func(pos syntax.Pos, name string, names []string, own bool, objMembers []string) {
		for _, as := range names {
			if !component(as) && as != "default" {
				continue
			}
			local := as
			if as == "default" {
				local = name
			}
			if own {
				add(pos, local, as)
			}
			for _, m := range append(append([]string(nil), objMembers...), members[name]...) {
				add(pos, local+"."+m, as+"."+m)
			}
		}
	}
	for _, fd := range f.Funcs {
		if component(fd.Name) {
			declare(fd.Pos, fd.Name, exportsOf(fd.Name, fd.Exported), true, nil)
		}
	}
	for _, st := range f.Stmts {
		v, ok := st.(*syntax.VarStmt)
		if !ok || !component(v.Name) {
			continue
		}
		names := exportsOf(v.Name, v.Exported)
		if len(names) == 0 {
			continue
		}
		value := v.Value
		if a, ok := value.(*syntax.AssertExpr); ok {
			// const Table = TableRoot as typeof TableRoot & { Body: ... }.
			value = a.X
		}
		switch x := value.(type) {
		case *syntax.ArrowFunc, *syntax.Ident:
			declare(v.Pos, v.Name, names, true, nil)
		case *syntax.CallExpr:
			name := ""
			switch fn := x.Fn.(type) {
			case *syntax.Ident:
				name = fn.Name
			case *syntax.MemberExpr:
				name = fn.Name
			}
			if name == "forwardRef" || name == "memo" {
				declare(v.Pos, v.Name, names, true, nil)
			}
		case *syntax.ObjectLit:
			// An object of components, as TableCard = { Root, Header }:
			// its members are.
			var keys []string
			for _, p := range x.Props {
				if !p.Spread && component(p.Key) {
					keys = append(keys, p.Key)
				}
			}
			if len(keys) > 0 {
				declare(v.Pos, v.Name, names, false, keys)
				for _, as := range names {
					// The object's name, which an import binds.
					if component(as) && !declared[as] {
						declared[as] = true
						decl.Stmts = append(decl.Stmts, &syntax.VarStmt{Pos: v.Pos, Const: true, Exported: true, Name: as,
							Type: &syntax.TypeExpr{Pos: v.Pos, Kind: syntax.TypeName, Name: "unknown"}, Value: &syntax.NullLit{Pos: v.Pos}})
					}
				}
			}
		}
	}
	return decl, comps, nil
}

// packageMayReadURL reports whether a client file's import of source, a
// package, may bring a component that reads the URL: any package but
// React's and the next modules that do not.
func packageMayReadURL(source string) bool {
	if relativeSource(source) || strings.HasPrefix(source, "@/") {
		return false
	}
	switch source {
	case "react", "react-dom", "react/jsx-runtime", "next/link", "next/image", "next/navigation", "next/font/google", "next/dynamic", "next/script", "next/head":
		return false
	}
	return true
}

// locationHooks are the hooks of next/navigation that read the URL.
var locationHooks = map[string]bool{"usePathname": true, "useSearchParams": true, "useParams": true}

// resolveImport is the program file a relative or "@/" import names, or
// nil.
func resolveImport(from, source, srcDir string, byPath map[string]*syntax.File) *syntax.File {
	var base string
	switch {
	case strings.HasPrefix(source, "./"), strings.HasPrefix(source, "../"):
		base = filepath.Join(filepath.Dir(from), source)
	case strings.HasPrefix(source, "@/"):
		base = filepath.Join(srcDir, source[2:])
	default:
		return nil
	}
	for _, ext := range []string{"", ".ts", ".tsx", "/index.ts", "/index.tsx"} {
		if f := byPath[base+ext]; f != nil {
			if ext == "" {
				if st, err := os.Stat(base); err == nil && st.IsDir() {
					continue
				}
			}
			return f
		}
	}
	return nil
}

// defaultImports lets a file import the default export of another by its
// name, as import Counter from "./Counter": the files of a program share
// their names, so that import names it already.
func defaultImports(files []*syntax.File, srcDir string) diagnostics.List {
	byPath := map[string]*syntax.File{}
	for _, f := range files {
		byPath[f.Path] = f
	}
	var diags diagnostics.List
	for _, f := range files {
		for _, imp := range f.Imports {
			if imp.Default == "" {
				continue
			}
			t := resolveImport(f.Path, imp.Source, srcDir, byPath)
			if t == nil {
				continue
			}
			pos := diagnostics.Position{Line: imp.Pos.Line, Column: imp.Pos.Col}
			switch t.DefaultExport {
			case imp.Default:
				imp.Default = ""
			case "":
				diags = append(diags, diagnostics.Errorf(f.Path, pos, "GODE_BIND_003", "%s has no default export", imp.Source))
			default:
				diags = append(diags, diagnostics.Errorf(f.Path, pos, "GODE_SUBSET_001", "import the default export of %s by its name, %s: the files of a program share their names", imp.Source, t.DefaultExport))
			}
		}
	}
	return diags
}
