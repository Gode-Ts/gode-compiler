package compiler

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/config"
	"github.com/Gode-Ts/gode-compiler/internal/diagnostics"
	"github.com/Gode-Ts/gode-compiler/internal/npm"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// Packages whose TypeScript sources are at hand, rather than installed,
// are compiled with the program, as Go, rather than run as JavaScript: a
// monorepo's own (pnpm's workspace:*, a package.json's workspaces) and
// those linked from another checkout (link:, file:). They may use
// gode:sqlite, go: packages and npm packages, and calls into them cost what
// a call of the program costs. A package is at hand when the link
// node_modules has for it leads to a directory outside any node_modules;
// packages from the registry, installed inside node_modules, stay npm
// packages. A package opts out with "gode": { "native": false } in its
// package.json. A linked package of another checkout that does not compile
// as Go runs in goja instead, with a warning (see compileTyped); the
// workspace's own packages are the program's, and their errors are errors.
//
// The files of a program share their names, so each package's top-level
// names get a suffix of the package's (InboxItem_contracts), and the files
// that import them use the names so suffixed; diagnostics show the names as
// written.

// usesZentra reports whether the package a file is of, by the nearest
// package.json, depends on @zentra-os/decorators.
func (w *workspace) usesZentra(path string) bool {
	if w.zentraDirs == nil {
		w.zentraDirs = map[string]bool{}
	}
	var seen []string
	uses := false
	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		if v, ok := w.zentraDirs[dir]; ok {
			uses = v
			break
		}
		seen = append(seen, dir)
		if data, err := os.ReadFile(filepath.Join(dir, "package.json")); err == nil {
			var pkg struct {
				Dependencies     map[string]string `json:"dependencies"`
				DevDependencies  map[string]string `json:"devDependencies"`
				PeerDependencies map[string]string `json:"peerDependencies"`
			}
			if json.Unmarshal(data, &pkg) == nil {
				_, a := pkg.Dependencies[zentraDecorators]
				_, b := pkg.DevDependencies[zentraDecorators]
				_, c := pkg.PeerDependencies[zentraDecorators]
				uses = a || b || c
			}
			break
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	for _, d := range seen {
		w.zentraDirs[d] = uses
	}
	return uses
}

// workspacePkg is a package of the monorepo compiled with the program.
type workspacePkg struct {
	name   string // as imported: @scope/pkg
	dir    string // its directory, symbolic links resolved
	suffix string
	// linked is set for a package of another checkout, outside the
	// workspace.
	linked bool
	files  []*syntax.File
	byPath map[string]*syntax.File // the files compiled, by path
	// parsed are the files read, by path: those compiled, and those only
	// re-exported (export { a } from "./a"), read for the names they
	// export, which are compiled once the program uses one of them.
	parsed map[string]*parsedFile
	// names are the package's top-level names, suffixed, by the names
	// written.
	names   map[string]string
	exports map[string]map[string]exportRef // by entry file
	// client stands for a "use client" file of the package the
	// declaration of its components, as the program reads it.
	client func(f *syntax.File) (*syntax.File, diagnostics.List)
	// woken are the dormant declarations woken in files renamed before,
	// to rename, with the files they are of.
	woken     []*dormantDecl
	wokenFrom map[*dormantDecl]string
	// clash are the names declared at the top level of more than one of
	// the package's files, each its own module: each file's has a name of
	// its own (see nameFor). tags are the files' numbers, and original
	// the names written, by the names given.
	clash    map[string]bool
	tags     map[string]int
	original map[string]string
	// fileMaps are the names each file was renamed with, by path.
	fileMaps map[string]map[string]string
}

// exportRef is what a package exports under a name: a name of the
// program, suffixed, declared in file, or a name of an npm package it
// passes on.
type exportRef struct {
	local     string
	file      string
	npmSource string
	npmName   string
	// dormant marks a declaration of the file that is compiled once used.
	dormant bool
}

// dormantDecl is a declaration of a package's file set apart until the
// program uses it, as a bundler leaves out what is not used: an exported
// const of names and literals, a function (with its overloads) or a type
// (with the declarations merged into it), and a const and a type of one
// name together.
type dormantDecl struct {
	name     string
	v        *syntax.VarStmt
	funcs    []*syntax.FuncDecl
	types    []*syntax.TypeDecl
	exported bool
}

// node is the declaration as a file of it alone, to read and rename.
func (d *dormantDecl) node() *syntax.File {
	f := &syntax.File{Funcs: d.funcs, Types: d.types}
	if d.v != nil {
		f.Stmts = []syntax.Stmt{d.v}
	}
	return f
}

// value reports whether the declaration is a value a module's object
// holds: a const, or a function that is not generic.
func (d *dormantDecl) value() bool {
	if d.v != nil {
		return true
	}
	for _, fd := range d.funcs {
		if fd.Body != nil && !fd.Declare {
			return len(fd.TypeParams) == 0
		}
	}
	return false
}

// parsedFile is a file of a package, read.
type parsedFile struct {
	f     *syntax.File
	diags diagnostics.List
	// dormant are the declarations of the file the rest of it does not
	// use: its exported consts of values made of names and literals, as
	// an index's export const all = { a, b }, its functions and its
	// types. Each is compiled once the program uses it, with the files of
	// the names it holds, as a bundler leaves out what is not used.
	// imports are the file's imports as written.
	dormant map[string]*dormantDecl
	// funcs and types are the file's functions and types as written, in
	// their order, which a woken one takes again (a type may refer to one
	// declared after it).
	funcs   []*syntax.FuncDecl
	types   []*syntax.TypeDecl
	imports []*syntax.Import
	used    map[string]bool // the names the file's compiled part reads
}

// parse reads the package's file path, once.
func (pkg *workspacePkg) parse(path string) *parsedFile {
	if pf := pkg.parsed[path]; pf != nil {
		return pf
	}
	if pkg.parsed == nil {
		pkg.parsed = map[string]*parsedFile{}
	}
	pf := &parsedFile{}
	pkg.parsed[path] = pf
	if pc := prismaVirtual(path); pc != nil {
		// gode's Prisma client.
		pf.f, pf.diags = parsePrismaClient(pc)
		return pf
	}
	src, err := os.ReadFile(path)
	if alt, ok := providedSource(pkg, path); ok {
		src, err = alt, nil
	}
	if err != nil {
		pf.diags = diagnostics.List{diagnostics.Errorf(path, diagnostics.Position{Line: 1, Column: 1}, "GODE_PARSE_001", "%s", err)}
		return pf
	}
	pf.f, pf.diags = syntax.Parse(path, src)
	if pf.f != nil {
		_, ds := prismaImports(pf.f)
		pf.diags = append(pf.diags, ds...)
	}
	if pf.f != nil && pkg.linked {
		pf.diags = leaveOutUnsupported(pkg, pf.f, pf.diags)
	}
	if pf.f != nil && pf.f.Client && pkg.client != nil && !pf.diags.HasErrors() {
		var ds diagnostics.List
		pf.f, ds = pkg.client(pf.f)
		pf.diags = append(pf.diags, ds...)
	}
	if pf.f != nil && !pf.diags.HasErrors() {
		pf.sleep()
	}
	return pf
}

// leaveOutUnsupported makes a function of f, a file of a package of
// another checkout, that holds what gode does not compile, one that
// throws: its errors become a warning, and the program, which may not
// call it, compiles. A package is written for Node: an app uses a part of
// it.
func leaveOutUnsupported(pkg *workspacePkg, f *syntax.File, diags diagnostics.List) diagnostics.List {
	drop := map[[3]any]bool{}
	for _, fd := range f.Funcs {
		if len(fd.Unsupported) == 0 || fd.Body == nil {
			continue
		}
		for _, u := range fd.Unsupported {
			drop[[3]any{u.Pos.Line, u.Pos.Col, u.Message}] = true
		}
		msg := fmt.Sprintf("gode does not compile %s of %s: %s", fd.Name, pkg.name, fd.Unsupported[0].Message)
		fd.Body = &syntax.Block{Pos: fd.Body.Pos, Stmts: []syntax.Stmt{&syntax.ThrowStmt{Pos: fd.Pos,
			Value: &syntax.NewExpr{Pos: fd.Pos, Name: "Error", Args: []syntax.Expr{&syntax.StringLit{Pos: fd.Pos, Value: msg}}}}}}
		diags = append(diags, diagnostics.Diagnostic{Code: "GODE_BIND_007", Severity: diagnostics.Warning, File: f.Path,
			Start:   diagnostics.Position{Line: fd.Pos.Line, Column: fd.Pos.Col},
			Message: fmt.Sprintf("%s of the package %s is left out, as gode does not compile it (%s): calling it throws", fd.Name, pkg.name, fd.Unsupported[0].Message)})
		fd.Unsupported = nil
	}
	if len(drop) == 0 {
		return diags
	}
	kept := diags[:0]
	for _, d := range diags {
		if !drop[[3]any{d.Start.Line, d.Start.Column, d.Message}] {
			kept = append(kept, d)
		}
	}
	return kept
}

// sleep sets apart the file's dormant declarations, and the names it
// imports only for its dormant consts.
func (pf *parsedFile) sleep() {
	f := pf.f
	var kept []syntax.Stmt
	dormant := map[string]*dormantDecl{}
	for _, s := range f.Stmts {
		if v, ok := s.(*syntax.VarStmt); ok && v.Exported && v.Const && v.Name != "" && pureValue(v.Value) {
			dormant[v.Name] = &dormantDecl{name: v.Name, v: v, exported: true}
			continue
		}
		kept = append(kept, s)
	}
	bare := map[string]bool{}
	for _, imp := range f.Imports {
		if !relativeSource(imp.Source) {
			for i, n := range imp.Names {
				if i < len(imp.Locals) {
					n = imp.Locals[i]
				}
				bare[n] = true
			}
			bare[imp.Default], bare[imp.Namespace] = true, true
		}
	}
	for n, d := range dormant {
		for k := range namesUsed(d.v) {
			if bare[k] {
				// It holds a name of a package: kept, as the file's
				// imports of packages are bound with the file.
				delete(dormant, n)
				kept = append(kept, d.v)
				break
			}
		}
	}
	funcs, types := f.Funcs, f.Types
	if declOnly := strings.HasSuffix(f.Path, ".d.ts"); !declOnly && !f.Client && len(f.Modules) == 0 {
		// The functions and types, by name, that may sleep: not a
		// default export, nor a name a class, an enum or a statement of
		// the file declares too.
		taken := map[string]bool{f.DefaultExport: true}
		for _, cd := range f.Classes {
			taken[cd.Name] = true
		}
		for _, ed := range f.Enums {
			taken[ed.Name] = true
		}
		for n := range topNames(&syntax.File{Stmts: kept}) {
			taken[n] = true
		}
		group := func(name string, exported bool) *dormantDecl {
			d := dormant[name]
			if d == nil {
				d = &dormantDecl{name: name}
				dormant[name] = d
			}
			d.exported = d.exported || exported
			return d
		}
		funcs, types = nil, nil
		for _, fd := range f.Funcs {
			if fd.Name == "" || strings.Contains(fd.Name, ".") || taken[fd.Name] || fd.Declare || fd.ServerAction {
				// A server action is an entry point: a client component,
				// bundled apart, may call it.
				funcs = append(funcs, fd)
				continue
			}
			d := group(fd.Name, fd.Exported)
			d.funcs = append(d.funcs, fd)
		}
		for _, td := range f.Types {
			if td.Name == "" || taken[td.Name] || td.Declare || td.Class {
				types = append(types, td)
				continue
			}
			d := group(td.Name, td.Exported)
			d.types = append(d.types, td)
		}
	}
	if len(dormant) == 0 {
		return
	}
	// A declaration the rest of the file reads stays.
	rest := &syntax.File{Stmts: kept, Funcs: funcs, Classes: f.Classes, Types: types, Enums: f.Enums, ReExports: f.ReExports}
	used := namesUsed(rest)
	if f.DefaultExport != "" {
		used[f.DefaultExport] = true
	}
	for changed := true; changed; {
		changed = false
		for n, d := range dormant {
			if used[n] {
				delete(dormant, n)
				if d.v != nil {
					kept = append(kept, d.v)
				}
				funcs = append(funcs, d.funcs...)
				types = append(types, d.types...)
				for k := range namesUsed(d.node()) {
					used[k] = true
				}
				changed = true
			}
		}
	}
	if len(dormant) == 0 {
		return
	}
	// A dormant function's or type's imports are bound with the file: it
	// is compiled as it was written once woken.
	for _, d := range dormant {
		if len(d.funcs) > 0 || len(d.types) > 0 {
			for k := range namesUsed(&syntax.File{Funcs: d.funcs, Types: d.types}) {
				used[k] = true
			}
		}
	}
	// Keep the declarations in their order.
	order := kept[:0:0]
	for _, s := range f.Stmts {
		if v, ok := s.(*syntax.VarStmt); ok && v.Name != "" && dormant[v.Name] != nil && dormant[v.Name].v == v {
			continue
		}
		order = append(order, s)
	}
	keepFuncs := f.Funcs[:0:0]
	for _, fd := range f.Funcs {
		if d := dormant[fd.Name]; d == nil || !containsFunc(d.funcs, fd) {
			keepFuncs = append(keepFuncs, fd)
		}
	}
	keepTypes := f.Types[:0:0]
	for _, td := range f.Types {
		if d := dormant[td.Name]; d == nil || !containsType(d.types, td) {
			keepTypes = append(keepTypes, td)
		}
	}
	pf.dormant, pf.imports, pf.used = dormant, f.Imports, used
	pf.funcs, pf.types = f.Funcs, f.Types
	f.Stmts, f.Funcs, f.Types = order, keepFuncs, keepTypes
	f.Imports = pf.importsUsed()
}

// inOrder is the declarations of now and those woken, in the order of
// written, the file's as it was read: those since added follow.
func inOrder[T comparable](written, now, woken []T) []T {
	in := make(map[T]bool, len(now)+len(woken))
	for _, x := range now {
		in[x] = true
	}
	for _, x := range woken {
		in[x] = true
	}
	out := make([]T, 0, len(in))
	for _, x := range written {
		if in[x] {
			out = append(out, x)
			delete(in, x)
		}
	}
	for _, x := range now {
		if in[x] {
			out = append(out, x)
			delete(in, x)
		}
	}
	for _, x := range woken {
		if in[x] {
			out = append(out, x)
			delete(in, x)
		}
	}
	return out
}

func containsFunc(xs []*syntax.FuncDecl, x *syntax.FuncDecl) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

func containsType(xs []*syntax.TypeDecl, x *syntax.TypeDecl) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// importsUsed are the file's imports of the names its compiled part
// reads.
func (pf *parsedFile) importsUsed() []*syntax.Import {
	used := pf.used
	var imports []*syntax.Import
	for _, imp := range pf.imports {
		if imp.Namespace != "" || imp.Default != "" || len(imp.Names) == 0 {
			imports = append(imports, imp)
			continue
		}
		cp := *imp
		cp.Names, cp.Locals = nil, nil
		for i, n := range imp.Names {
			as := n
			if i < len(imp.Locals) {
				as = imp.Locals[i]
			}
			if used[as] {
				cp.Names = append(cp.Names, n)
				cp.Locals = append(cp.Locals, as)
			}
		}
		if len(cp.Names) > 0 {
			imports = append(imports, &cp)
		}
	}
	return imports
}

// wake compiles the dormant declaration name of the file path: back
// among its declarations, with its imports, and the dormant ones of the
// file it uses. The files that declare what it imports are returned, to
// load.
func (pkg *workspacePkg) wake(path, name string) []string {
	pf := pkg.parse(path)
	d := pf.dormant[name]
	if d == nil {
		return nil
	}
	delete(pf.dormant, name)
	if d.v != nil {
		pf.f.Stmts = append(pf.f.Stmts, d.v)
	}
	pf.f.Funcs = inOrder(pf.funcs, pf.f.Funcs, d.funcs)
	pf.f.Types = inOrder(pf.types, pf.f.Types, d.types)
	reads := namesUsed(d.node())
	added := map[string]bool{}
	for k := range reads {
		if !pf.used[k] {
			pf.used[k] = true
			added[k] = true
		}
	}
	if len(added) > 0 {
		// A const's imports, bound now. A function's or a type's were
		// bound with the file, and may be renamed since.
		pf.f.Imports = pf.importsUsed()
	}
	if pkg.byPath[path] != nil {
		pkg.woken = append(pkg.woken, d)
		if pkg.wokenFrom == nil {
			pkg.wokenFrom = map[*dormantDecl]string{}
		}
		pkg.wokenFrom[d] = path
	}
	var targets []string
	for _, imp := range pf.imports {
		if !relativeSource(imp.Source) {
			continue
		}
		next := sourcePath(filepath.Join(filepath.Dir(path), imp.Source))
		if next == "" {
			continue
		}
		table := pkg.exportsOf(next, map[string]bool{})
		for i, n := range imp.Names {
			as := n
			if i < len(imp.Locals) {
				as = imp.Locals[i]
			}
			if !added[as] {
				continue
			}
			targets = append(targets, next)
			if ref, ok := table[n]; ok && ref.file != "" {
				if ref.dormant {
					targets = append(targets, pkg.wake(ref.file, pkg.writtenName(ref.local))...)
				}
				targets = append(targets, ref.file)
			}
		}
	}
	// The file's own dormant declarations it uses wake with it.
	for k := range reads {
		if pf.dormant[k] != nil {
			targets = append(targets, pkg.wake(path, k)...)
		}
	}
	pkg.exports = map[string]map[string]exportRef{}
	return targets
}

// pureValue reports whether making e does nothing but make it: an
// object or array literal of names, literals and such literals; or
// Object.assign(schema, { parseResult }) of a name and such objects, which
// sets properties of schema only the const it makes reads.
func pureValue(e syntax.Expr) bool {
	switch e := e.(type) {
	case *syntax.CallExpr:
		m, ok := e.Fn.(*syntax.MemberExpr)
		if !ok || m.Name != "assign" || len(e.Args) < 2 {
			return false
		}
		if id, ok := m.X.(*syntax.Ident); !ok || id.Name != "Object" {
			return false
		}
		if _, ok := e.Args[0].(*syntax.Ident); !ok {
			return false
		}
		for _, a := range e.Args[1:] {
			if _, ok := a.(*syntax.ObjectLit); !ok || !pureValue(a) {
				return false
			}
		}
		return true
	case *syntax.ObjectLit:
		for _, p := range e.Props {
			if p.KeyExpr != nil || !pureLeaf(p.Value) {
				return false
			}
		}
		return true
	case *syntax.ArrayLit:
		for _, x := range e.Elems {
			if !pureLeaf(x) {
				return false
			}
		}
		return true
	case *syntax.AssertExpr:
		return (e.Op == "as" || e.Op == "const" || e.Op == "satisfies") && pureValue(e.X)
	}
	return false
}

func pureLeaf(e syntax.Expr) bool {
	switch e := e.(type) {
	case *syntax.Ident, *syntax.StringLit, *syntax.NumberLit, *syntax.BoolLit, *syntax.NullLit:
		return true
	case *syntax.SpreadExpr:
		_, ok := e.X.(*syntax.Ident)
		return ok
	}
	return pureValue(e)
}

// namesUsed are the names n reads: of values and of types, and of
// export { a } of a file's own names.
func namesUsed(n any) map[string]bool {
	out := map[string]bool{}
	seen := map[uintptr]bool{}
	var walk func(v reflect.Value)
	walk = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Interface:
			if !v.IsNil() {
				walk(v.Elem())
			}
		case reflect.Pointer:
			if v.IsNil() || seen[v.Pointer()] {
				return
			}
			seen[v.Pointer()] = true
			switch x := v.Interface().(type) {
			case *syntax.Ident:
				out[x.Name] = true
			case *syntax.TypeExpr:
				switch x.Kind {
				case syntax.TypeName:
					out[x.Name] = true
				case syntax.TypeQuery:
					// typeof Class.member uses Class.
					head, _, _ := strings.Cut(x.Name, ".")
					out[head] = true
				}
			case *syntax.Field:
				if x.Computed {
					out[x.Name] = true
				}
			case *syntax.NewExpr:
				out[x.Name] = true
			case *syntax.JSXElement:
				out[x.Tag] = true
			case *syntax.ClassDecl:
				out[x.Extends] = true
			case *syntax.ReExport:
				if x.Source == "" {
					for _, n := range x.Names {
						out[n] = true
					}
				}
			}
			walk(v.Elem())
		case reflect.Struct:
			for i := 0; i < v.NumField(); i++ {
				if v.Type().Field(i).IsExported() {
					walk(v.Field(i))
				}
			}
		case reflect.Slice:
			for i := 0; i < v.Len(); i++ {
				walk(v.Index(i))
			}
		}
	}
	walk(reflect.ValueOf(n))
	return out
}

// effects reports whether loading f does something: a statement that is
// not a declaration, or a class with decorators. Such a file is compiled
// when a file compiled re-exports it, as JavaScript runs it then.
func effects(f *syntax.File) bool {
	for _, s := range f.Stmts {
		if _, ok := s.(*syntax.VarStmt); !ok {
			return true
		}
	}
	for _, cd := range f.Classes {
		if len(cd.Decorators) > 0 {
			return true
		}
	}
	return false
}

func relativeSource(s string) bool {
	return strings.HasPrefix(s, "./") || strings.HasPrefix(s, "../")
}

type workspace struct {
	root     string
	cfg      config.Config
	srcDir   string
	byDir    map[string]*workspacePkg
	pkgs     []*workspacePkg
	used     map[string]bool
	original map[string]string // names suffixed → as written
	// zentraDirs are the directories whose package depends on
	// @zentra-os/decorators, or does not, as usesZentra read them.
	zentraDirs map[string]bool
	diags      diagnostics.List
	// npm are the directories of linked packages to run as npm packages;
	// asked, those imported.
	npm, asked map[string]bool
	// client are the client components of the packages' "use client"
	// files, numbered after the program's first ones; clientFirst is -1
	// where the program is not a Next.js app.
	client      []npm.Component
	clientFirst int
	// program are the program's own files, by path.
	program map[string]*syntax.File
}

// nativePackages is what nativeWorkspace found: the files with the
// packages', the packages' directories (where their npm dependencies are
// found), the names suffixed by the names written, and the linked
// packages of other checkouts, by directory.
type nativePackages struct {
	files    []*syntax.File
	dirs     []string
	original map[string]string
	linked   map[string]string
	// npm are the directories of the linked packages imported that run as
	// npm packages.
	npm   map[string]bool
	diags diagnostics.List
	// client are the client components of the packages.
	client []npm.Component
}

// workspaceRoot is the directory above dir (dir too) with a
// pnpm-workspace.yaml or a package.json declaring workspaces, "" if none.
func workspaceRoot(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		abs = real
	}
	for d := abs; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "pnpm-workspace.yaml")); err == nil {
			return d
		}
		if data, err := os.ReadFile(filepath.Join(d, "package.json")); err == nil {
			var pkg struct {
				Workspaces json.RawMessage `json:"workspaces"`
			}
			if json.Unmarshal(data, &pkg) == nil && len(pkg.Workspaces) > 0 && string(pkg.Workspaces) != "null" {
				return d
			}
		}
		if filepath.Dir(d) == d {
			return ""
		}
	}
}

// nativeWorkspace adds to files the source packages they import, with
// their names suffixed, and writes the imports of them as the names they
// stand for. Linked packages in the directories npm stay npm packages.
func nativeWorkspace(files []*syntax.File, cfg config.Config, srcDir string, npm map[string]bool, clientFirst int) nativePackages {
	root := ""
	for _, d := range []string{srcDir, cfg.NPMRoot} {
		if d != "" {
			if root = workspaceRoot(d); root != "" {
				break
			}
		}
	}
	w := &workspace{root: root, cfg: cfg, srcDir: srcDir, byDir: map[string]*workspacePkg{}, used: map[string]bool{}, original: map[string]string{}, npm: npm, asked: map[string]bool{}, clientFirst: clientFirst}
	w.program = map[string]*syntax.File{}
	for _, f := range files {
		w.program[f.Path] = f
	}
	queue := append([]*syntax.File(nil), files...)
	handlers := map[string]bool{}
	var runs []zentraRunCall
	for len(queue) > 0 {
		f := queue[0]
		queue = queue[1:]
		w.diags = append(w.diags, zentraFields(f)...)
		w.diags = append(w.diags, zentraTransactional(f)...)
		prismaTxArrays(f)
		runs = append(runs, zentraHandlers(f, handlers, w.usesZentra(f.Path))...)
		queue = append(queue, w.moduleObjects(f)...)
		added := w.rewrite(f)
		queue = append(queue, added...)
	}
	zentraRunCalls(runs, handlers)
	out := nativePackages{files: files, diags: w.diags, npm: w.asked, client: w.client}
	if len(w.pkgs) == 0 {
		return out
	}
	out.original = w.original
	for _, p := range w.pkgs {
		for _, f := range p.files {
			// The names a file imports of the package's other files are
			// renamed in it to theirs (see rename): what it imports
			// renaming them, import { a as b }, is read by then.
			for _, imp := range f.Imports {
				if relativeSource(imp.Source) {
					imp.Locals = nil
				}
			}
		}
		out.files = append(out.files, p.files...)
		out.dirs = append(out.dirs, p.dir)
		if p.linked {
			if out.linked == nil {
				out.linked = map[string]string{}
			}
			out.linked[p.dir] = p.name
		}
	}
	libLocals(out.files, out.original)
	return out
}

// rewrite writes f's imports of workspace packages as the names they stand
// for, loading the packages first seen; it returns their files.
func (w *workspace) rewrite(f *syntax.File) []*syntax.File {
	var added []*syntax.File
	local := map[string]string{}
	kept := f.Imports[:0:0]
	// The imports to read: the file's, and those of the names a package
	// passes on from another, which may be the workspace's too.
	queue := append([]*syntax.Import(nil), f.Imports...)
	// from is where a passed-on import is looked up: in the package that
	// passes it on, whose dependency it is.
	from := map[*syntax.Import]string{}
	for qi := 0; qi < len(queue); qi++ {
		imp := queue[qi]
		if !bareImport(imp.Source) {
			kept = append(kept, imp)
			continue
		}
		at := f.Path
		if p, ok := from[imp]; ok {
			at = p
		}
		pkg, entry, isNew, ok := w.packageFor(at, imp)
		if !ok {
			kept = append(kept, imp)
			continue
		}
		if isNew {
			added = append(added, pkg.files...)
		}
		pos := diagnostics.Position{Line: imp.Pos.Line, Column: imp.Pos.Col}
		if imp.Namespace != "" {
			w.diags = append(w.diags, diagnostics.Errorf(f.Path, pos, "GODE_SUBSET_001", "import * as %s from %q is not supported for a package of the workspace; import its names", imp.Namespace, imp.Source))
			continue
		}
		table := pkg.exportsOf(entry, map[string]bool{})
		// The files that declare the names imported, compiled now if
		// they were only re-exported.
		var missing []string
		names := imp.Names
		if imp.Default != "" {
			names = append(append([]string(nil), names...), "default")
		}
		for _, n := range names {
			ref, ok := table[n]
			if ok && ref.dormant {
				missing = append(missing, pkg.wake(ref.file, pkg.writtenName(ref.local))...)
			}
			if ok && ref.file != "" && pkg.byPath[ref.file] == nil {
				missing = append(missing, ref.file)
			}
		}
		if len(pkg.woken) > 0 {
			w.rename(pkg, len(pkg.files))
		}
		if len(missing) > 0 {
			before := len(pkg.files)
			w.diags = append(w.diags, w.load(pkg, missing...)...)
			if len(pkg.files) > before {
				w.rename(pkg, before)
				added = append(added, pkg.files[before:]...)
			}
			table = pkg.exportsOf(entry, map[string]bool{})
		}
		bind := func(name, as string) {
			ref, ok := table[name]
			if !ok {
				if src := pkg.npmStar(entry, map[string]bool{}); src != "" {
					// export * from "an npm package": the name is the
					// package's.
					ref, ok = exportRef{npmSource: src, npmName: name}, true
				}
			}
			if !ok {
				w.diags = append(w.diags, diagnostics.Errorf(f.Path, pos, "GODE_BIND_003", "%s has no export %q", imp.Source, name))
				return
			}
			if ref.npmSource != "" {
				// A name the package passes on from another package: the
				// file imports it from there, a package of the workspace
				// or of npm.
				passed := &syntax.Import{Pos: imp.Pos, Names: []string{ref.npmName}, Locals: []string{as}, Source: ref.npmSource, TypeOnly: imp.TypeOnly}
				from[passed] = filepath.Join(pkg.dir, "package.json")
				queue = append(queue, passed)
				return
			}
			if as != ref.local {
				local[as] = ref.local
			}
		}
		if imp.Default != "" {
			bind("default", imp.Default)
		}
		for i, name := range imp.Names {
			as := name
			if i < len(imp.Locals) {
				as = imp.Locals[i]
			}
			bind(name, as)
		}
	}
	f.Imports = kept
	if len(local) > 0 {
		renameWith(f, local)
	}
	return added
}

// bareImport reports an import of a package, not of a file of the program
// nor of a module gode provides.
func bareImport(source string) bool {
	switch {
	case source == "", strings.HasPrefix(source, "."), strings.HasPrefix(source, "/"), strings.HasPrefix(source, "@/"),
		strings.HasSuffix(source, ".css"), check.IsGoImport(source), check.IsNextModule(source), check.IsReactModule(source),
		strings.HasPrefix(source, "gode:"), source == "gopress", source == "gonext", source == "zod", source == "zod/v3", source == "neverthrow", source == "node:crypto", source == "node:util", source == check.NodeURLModule, source == "url", source == "uuid", source == check.PinoModule, source == check.AsyncHooksModule, source == "async_hooks":
		return false
	}
	return true
}

// packageFor is the workspace package imp names, loaded, and its file
// imp's source is; isNew is set the first time the package is seen. ok is
// false for a package that is not the workspace's own.
func (w *workspace) packageFor(from string, imp *syntax.Import) (pkg *workspacePkg, entry string, isNew, ok bool) {
	name := packageOf(imp.Source)
	sub := strings.TrimPrefix(imp.Source, name)
	dir := w.locate(from, name)
	if dir == "" {
		return nil, "", false, false
	}
	pkg = w.byDir[dir]
	if pkg == nil {
		if w.npm[dir] {
			w.asked[dir] = true
			return nil, "", false, false
		}
		if !w.native(dir) {
			return nil, "", false, false
		}
		pkg = &workspacePkg{name: name, dir: dir, byPath: map[string]*syntax.File{}, exports: map[string]map[string]exportRef{}}
		if w.clientFirst >= 0 {
			// In a Next.js app, its components render as the app's own:
			// the program has their declarations, the browser the file.
			pkg.client = func(f *syntax.File) (*syntax.File, diagnostics.List) {
				decl, comps, ds := packageClientDecl(f, w.clientFirst+len(w.client))
				w.client = append(w.client, comps...)
				keepActionImports(f, decl)
				return decl, ds
			}
		} else {
			// In a program that is not a Next.js app (a job that imports
			// a module that registers its pages), a client component is
			// a function that throws when it renders.
			pkg.client = func(f *syntax.File) (*syntax.File, diagnostics.List) {
				return clientStubs(f, name)
			}
		}
		if w.root == "" {
			pkg.linked = true
		} else if rel, err := filepath.Rel(w.root, dir); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			pkg.linked = true
		}
		pkg.suffix = "_" + w.ident(name)
		w.byDir[dir] = pkg
		isNew = true
	}
	entry = sourceEntry(dir, sub)
	pos := diagnostics.Position{Line: imp.Pos.Line, Column: imp.Pos.Col}
	if entry == "" {
		w.diags = append(w.diags, diagnostics.Errorf(from, pos, "GODE_BIND_003", "%s: the workspace package %s has no TypeScript source for %q in its package.json exports", imp.Source, name, "."+sub))
		return pkg, "", isNew, true
	}
	loadedBefore := len(pkg.files)
	if pkg.byPath[entry] == nil {
		if diags := w.load(pkg, entry); len(diags) > 0 {
			w.diags = append(w.diags, diags...)
		}
	}
	if isNew {
		w.pkgs = append(w.pkgs, pkg)
		w.rename(pkg, 0)
		return pkg, entry, true, true
	}
	if len(pkg.files) > loadedBefore {
		// A subpath that brings files of its own: they get the
		// package's suffix too, and are rewritten as new files.
		w.rename(pkg, loadedBefore)
		return pkg, entry, true, true
	}
	return pkg, entry, false, true
}

// locate is the directory of the package name as node_modules above from
// (or the npm root) links it, symbolic links resolved; "" if none.
func (w *workspace) locate(from, name string) string {
	if dir := w.cfg.SourceDir(name); dir != "" {
		// The package's sources, which the config names.
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			if st, err := os.Stat(real); err == nil && st.IsDir() {
				return real
			}
		}
	}
	var starts []string
	if abs, err := filepath.Abs(filepath.Dir(from)); err == nil {
		starts = append(starts, abs)
	}
	for _, d := range []string{w.cfg.NPMRoot, w.srcDir} {
		if d == "" {
			continue
		}
		if abs, err := filepath.Abs(d); err == nil {
			starts = append(starts, abs)
		}
	}
	for _, start := range starts {
		for d := start; ; d = filepath.Dir(d) {
			candidate := filepath.Join(d, "node_modules", filepath.FromSlash(name))
			if real, err := filepath.EvalSymlinks(candidate); err == nil {
				if st, err := os.Stat(real); err == nil && st.IsDir() {
					return real
				}
			}
			if filepath.Dir(d) == d {
				break
			}
		}
	}
	return ""
}

// native reports whether the package in dir is compiled with the
// program: its sources are at hand, outside any node_modules, in the
// workspace or linked from elsewhere.
func (w *workspace) native(dir string) bool {
	if w.root != "" && dir == w.root {
		return false
	}
	for _, part := range strings.Split(filepath.ToSlash(dir), "/") {
		if part == "node_modules" {
			return false
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return false
	}
	var pkg struct {
		Gode struct {
			Native *bool `json:"native"`
		} `json:"gode"`
	}
	if json.Unmarshal(data, &pkg) != nil {
		return false
	}
	if pkg.Gode.Native != nil && !*pkg.Gode.Native {
		return false
	}
	if sourceEntry(dir, "") == "" {
		return false
	}
	// A package of client components is bundled for the browser, as
	// npm packages are.
	src, err := os.ReadFile(sourceEntry(dir, ""))
	return err == nil && !clientSource(src)
}

// clientSource reports a file that begins with "use client".
func clientSource(src []byte) bool {
	s := strings.TrimLeft(string(src), " \t\r\n\ufeff")
	for strings.HasPrefix(s, "//") {
		if i := strings.IndexByte(s, '\n'); i >= 0 {
			s = strings.TrimLeft(s[i+1:], " \t\r\n")
		} else {
			return false
		}
	}
	return strings.HasPrefix(s, `"use client"`) || strings.HasPrefix(s, `'use client'`)
}

// ident is a Go-friendly name for the package name, not used before:
// contracts for @zentra-tareas/contracts.
func (w *workspace) ident(name string) string {
	base := name
	if i := strings.LastIndexByte(base, '/'); i >= 0 {
		base = base[i+1:]
	}
	var b strings.Builder
	upper := false
	for _, r := range base {
		switch {
		case r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' && b.Len() > 0:
			if upper && b.Len() > 0 && r >= 'a' && r <= 'z' {
				r -= 'a' - 'A'
			}
			b.WriteRune(r)
			upper = false
		default:
			upper = true
		}
	}
	out := b.String()
	if out == "" {
		out = "pkg"
	}
	id := out
	for i := 2; w.used[id]; i++ {
		id = fmt.Sprintf("%s%d", out, i)
	}
	w.used[id] = true
	return id
}

// sourceEntry is the TypeScript file the package in dir exports at sub ("",
// "/x"), from its package.json's exports, main or types, or src/index.ts.
func sourceEntry(dir, sub string) string {
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return ""
	}
	var pkg struct {
		Exports json.RawMessage `json:"exports"`
		Main    string          `json:"main"`
		Module  string          `json:"module"`
		Types   string          `json:"types"`
	}
	if json.Unmarshal(data, &pkg) != nil {
		return ""
	}
	key := "." + sub
	isSource := func(p string) bool {
		return (strings.HasSuffix(p, ".ts") || strings.HasSuffix(p, ".tsx") || strings.HasSuffix(p, ".mts")) && !strings.HasSuffix(p, ".d.ts")
	}
	file := func(p string) string {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if st, err := os.Stat(full); err == nil && !st.IsDir() && isSource(p) {
			return full
		}
		return ""
	}
	if len(pkg.Exports) > 0 {
		var target json.RawMessage
		var asString string
		var byKey map[string]json.RawMessage
		switch {
		case json.Unmarshal(pkg.Exports, &asString) == nil:
			if sub == "" {
				target = pkg.Exports
			}
		case json.Unmarshal(pkg.Exports, &byKey) == nil:
			subpaths := false
			for k := range byKey {
				subpaths = subpaths || strings.HasPrefix(k, ".")
			}
			switch {
			case !subpaths && sub == "":
				target = pkg.Exports // conditions of "."
			case byKey[key] != nil:
				target = byKey[key]
			default:
				// "./*": "./src/*.ts"
				keys := make([]string, 0, len(byKey))
				for k := range byKey {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				for _, k := range keys {
					star := strings.IndexByte(k, '*')
					if star < 0 || !strings.HasPrefix(key, k[:star]) || !strings.HasSuffix(key, k[star+1:]) {
						continue
					}
					middle := key[star : len(key)-(len(k)-star-1)]
					for _, leaf := range leaves(byKey[k]) {
						if f := file(strings.Replace(leaf, "*", middle, 1)); f != "" {
							return f
						}
					}
				}
			}
		}
		for _, leaf := range leaves(target) {
			if f := file(leaf); f != "" {
				return f
			}
		}
		if target != nil || sub != "" {
			return ""
		}
	}
	if sub == "" {
		for _, p := range []string{pkg.Module, pkg.Main, pkg.Types, "src/index.ts", "src/index.tsx", "index.ts", "index.tsx"} {
			if p != "" {
				if f := file(p); f != "" {
					return f
				}
			}
		}
		return ""
	}
	for _, p := range []string{"src" + sub + ".ts", "src" + sub + ".tsx", "src" + sub + "/index.ts", strings.TrimPrefix(sub, "/") + ".ts"} {
		if f := file(p); f != "" {
			return f
		}
	}
	return ""
}

// leaves are the paths an exports target names: itself, or its
// conditions' paths, depth first.
func leaves(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return []string{s}
	}
	var arr []json.RawMessage
	if json.Unmarshal(raw, &arr) == nil {
		var out []string
		for _, a := range arr {
			out = append(out, leaves(a)...)
		}
		return out
	}
	// Conditions: Go's maps forget their order, so the decoder reads it.
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil
	}
	var out []string
	for dec.More() {
		if _, err := dec.Token(); err != nil {
			return out
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return out
		}
		out = append(out, leaves(v)...)
	}
	return out
}

// load parses entry and the files of the package it reaches by relative
// imports and re-exports.
func (w *workspace) load(pkg *workspacePkg, entries ...string) diagnostics.List {
	var diags diagnostics.List
	queue := append([]string(nil), entries...)
	var loaded []*syntax.File
	for len(queue) > 0 {
		path := queue[0]
		queue = queue[1:]
		if pkg.byPath[path] != nil {
			continue
		}
		pf := pkg.parse(path)
		diags = append(diags, pf.diags...)
		f := pf.f
		if f == nil {
			continue
		}
		if f.Client && pkg.client == nil {
			diags = append(diags, diagnostics.Errorf(path, diagnostics.Position{Line: 1, Column: 1}, "GODE_SUBSET_001", "a \"use client\" file in the workspace package %s, which only a Next.js app renders", pkg.name))
		}
		pkg.byPath[path] = f
		pkg.files = append(pkg.files, f)
		loaded = append(loaded, f)
		// What the file imports is compiled: the file, and those that
		// declare the names it imports from it. What it only re-exports
		// is read, and compiled once a name of it is used.
		for _, imp := range f.Imports {
			if !relativeSource(imp.Source) {
				continue
			}
			next := sourcePath(filepath.Join(filepath.Dir(path), imp.Source))
			if next == "" {
				diags = append(diags, diagnostics.Errorf(path, diagnostics.Position{Line: 1, Column: 1}, "GODE_BIND_003", "cannot find %q, imported by %s", imp.Source, path))
				continue
			}
			queue = append(queue, next)
			if imp.Namespace != "" {
				queue = append(queue, pkg.reExported(next, map[string]bool{})...)
				continue
			}
			names := imp.Names
			if imp.Default != "" {
				names = append(append([]string(nil), names...), "default")
			}
			table := pkg.exportsOf(next, map[string]bool{})
			for _, n := range names {
				if ref, ok := table[n]; ok && ref.file != "" {
					if ref.dormant {
						queue = append(queue, pkg.wake(ref.file, pkg.writtenName(ref.local))...)
					}
					queue = append(queue, ref.file)
				}
			}
		}
		for _, re := range f.ReExports {
			if !relativeSource(re.Source) {
				continue
			}
			next := sourcePath(filepath.Join(filepath.Dir(path), re.Source))
			if next == "" {
				diags = append(diags, diagnostics.Errorf(path, diagnostics.Position{Line: 1, Column: 1}, "GODE_BIND_003", "cannot find %q, imported by %s", re.Source, path))
				continue
			}
			if t := pkg.parse(next); t.f == nil || effects(t.f) {
				queue = append(queue, next)
			}
		}
	}
	// The tables of names read before the files were compiled are read
	// again.
	pkg.exports = map[string]map[string]exportRef{}
	if d := defaultImports(loaded, pkg.dir); len(d) > 0 {
		diags = append(diags, d...)
	}
	diags = append(diags, programReExports(loaded, true)...)
	return diags
}

// sourcePath is the TypeScript file base names, trying the extensions
// TypeScript does (./label, ./label.js for label.ts, ./dir for its index).
func sourcePath(base string) string {
	try := []string{base, base + ".ts", base + ".tsx", filepath.Join(base, "index.ts"), filepath.Join(base, "index.tsx")}
	for _, js := range []string{".js", ".mjs", ".jsx"} {
		if strings.HasSuffix(base, js) {
			stem := strings.TrimSuffix(base, js)
			try = append(try, stem+".ts", stem+".tsx", stem+".mts")
		}
	}
	for _, p := range try {
		if st, err := os.Stat(p); err == nil && !st.IsDir() && (strings.HasSuffix(p, ".ts") || strings.HasSuffix(p, ".tsx") || strings.HasSuffix(p, ".mts")) {
			return p
		}
		if prismaVirtual(p) != nil {
			return p
		}
	}
	return ""
}

// rename gives the top-level names of the package's files from the from-th
// on its suffix, everywhere in the package. A name more than one file
// declares has a name of each file's (see nameFor): a file reads its own,
// or that of the file it imports it from.
func (w *workspace) rename(pkg *workspacePkg, from int) {
	if pkg.names == nil {
		pkg.names = map[string]string{}
	}
	pkg.scanClashes()
	given := func(n, g string) {
		w.original[g] = n
		pkg.original[g] = n
	}
	fresh := map[string]string{}
	maps := make([]map[string]string, len(pkg.files))
	for i, f := range pkg.files[from:] {
		own := map[string]string{}
		for n := range topNames(f) {
			g := pkg.nameFor(f.Path, n)
			given(n, g)
			own[n] = g
			if pkg.clash[n] {
				continue
			}
			if _, ok := pkg.names[n]; !ok {
				pkg.names[n] = g
				fresh[n] = g
			}
		}
		maps[from+i] = own
	}
	for i, f := range pkg.files[from:] {
		// What the file imports of the package's other files: the names
		// of the files that declare them.
		own := maps[from+i]
		mine := make(map[string]bool, len(own))
		for n := range own {
			mine[n] = true
		}
		var passedOn []*syntax.Import
		for _, imp := range f.Imports {
			if !relativeSource(imp.Source) || imp.Namespace != "" {
				continue
			}
			target := sourcePath(filepath.Join(filepath.Dir(f.Path), imp.Source))
			if target == "" {
				continue
			}
			table := pkg.exportsOf(target, map[string]bool{})
			bind := func(n, as string) bool {
				ref, ok := table[n]
				if ok && ref.npmSource != "" && !mine[as] {
					// A name the file re-exports from another package (a
					// port's names for a framework's types): the file
					// imports it from there.
					passedOn = append(passedOn, &syntax.Import{Pos: imp.Pos, Names: []string{ref.npmName}, Locals: []string{as}, Source: ref.npmSource, TypeOnly: imp.TypeOnly})
					return false
				}
				if ok && ref.local != "" && !mine[as] {
					own[as] = ref.local
				}
				return true
			}
			if imp.Default != "" && !bind("default", imp.Default) {
				imp.Default = ""
			}
			var names, locals []string
			for k, n := range imp.Names {
				as := n
				if k < len(imp.Locals) {
					as = imp.Locals[k]
				}
				if bind(n, as) {
					names, locals = append(names, n), append(locals, as)
				}
			}
			imp.Names, imp.Locals = names, locals
		}
		f.Imports = append(f.Imports, passedOn...)
	}
	for _, d := range pkg.woken {
		// A declaration woken in a file renamed before: its name, and
		// the names it reads.
		path := pkg.wokenFrom[d]
		g := pkg.nameFor(path, d.name)
		given(d.name, g)
		if _, ok := pkg.names[d.name]; !ok && !pkg.clash[d.name] {
			pkg.names[d.name] = g
			fresh[d.name] = g
		}
	}
	woken := pkg.woken
	pkg.woken = nil
	defer func() {
		for _, d := range woken {
			path := pkg.wokenFrom[d]
			names := pkg.fileNames(pkg.fileMaps[path])
			// Its own name, and those of the file's others woken with it,
			// which another file of the package may declare too: the
			// file's (once: the files renamed above may have renamed it).
			for _, o := range woken {
				if pkg.wokenFrom[o] != path {
					continue
				}
				if n := pkg.writtenName(o.name); n == o.name {
					names[n] = pkg.nameFor(path, n)
				}
			}
			renameWith(d.node(), names)
		}
	}()
	// Files loaded before see the new names too (a subpath's file may
	// declare what an earlier one only re-exported).
	for i, f := range pkg.files {
		if i < from {
			if len(fresh) > 0 {
				renameWith(f, fresh)
			}
			continue
		}
		if pkg.fileMaps == nil {
			pkg.fileMaps = map[string]map[string]string{}
		}
		pkg.fileMaps[f.Path] = maps[i]
		renameWith(f, pkg.fileNames(maps[i]))
	}
	pkg.exports = map[string]map[string]exportRef{}
}

// fileNames are the names a file of the package reads: the package's,
// and own, those it declares or imports of the package's other files.
func (pkg *workspacePkg) fileNames(own map[string]string) map[string]string {
	names := make(map[string]string, len(pkg.names)+len(own))
	for n, g := range pkg.names {
		names[n] = g
	}
	for n, g := range own {
		names[n] = g
	}
	return names
}

// nameFor is the name in the program of n, declared at the top level of
// the package's file path: n with the package's suffix, and, if another
// file declares n too, the file's number.
func (pkg *workspacePkg) nameFor(path, n string) string {
	g := n + pkg.suffix
	if pkg.clash[n] {
		if tag, ok := pkg.tags[path]; ok {
			g = fmt.Sprintf("%s%s_%d", n, pkg.suffix, tag)
		}
	}
	if pkg.original != nil {
		pkg.original[g] = n
	}
	return g
}

// writtenName is n, a name of a declaration of the package, as written.
func (pkg *workspacePkg) writtenName(n string) string {
	if o, ok := pkg.original[n]; ok {
		return o
	}
	return strings.TrimSuffix(n, pkg.suffix)
}

// scanClashes reads the top-level names of each of the package's source
// files, once, for the names more than one of them declares.
func (pkg *workspacePkg) scanClashes() {
	if pkg.clash != nil {
		return
	}
	pkg.clash, pkg.tags = map[string]bool{}, map[string]int{}
	if pkg.original == nil {
		pkg.original = map[string]string{}
	}
	var paths []string
	_ = filepath.WalkDir(pkg.dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if path != pkg.dir && (name == "node_modules" || strings.HasPrefix(name, ".") || name == "dist" || name == "__tests__") {
				return filepath.SkipDir
			}
			return nil
		}
		if !(strings.HasSuffix(name, ".ts") || strings.HasSuffix(name, ".tsx") || strings.HasSuffix(name, ".mts")) || strings.HasSuffix(name, ".d.ts") {
			return nil
		}
		paths = append(paths, path)
		return nil
	})
	sort.Strings(paths)
	seen := map[string]int{}
	for i, path := range paths {
		pkg.tags[path] = i + 1
		for n := range pkg.declared(path) {
			seen[n]++
		}
	}
	for n, k := range seen {
		if k > 1 {
			pkg.clash[n] = true
		}
	}
}

// declared are the top-level names of the package's file path, as
// written.
func (pkg *workspacePkg) declared(path string) map[string]bool {
	if pf := pkg.parsed[path]; pf != nil {
		if pf.f == nil {
			return nil
		}
		out := map[string]bool{}
		for n := range topNames(pf.f) {
			out[pkg.writtenName(n)] = true
		}
		for n := range pf.dormant {
			out[n] = true
		}
		return out
	}
	src, err := os.ReadFile(path)
	if alt, ok := providedSource(pkg, path); ok {
		src, err = alt, nil
	}
	if err != nil {
		return nil
	}
	f, _ := syntax.Parse(path, src)
	if f == nil {
		return nil
	}
	return topNames(f)
}

// exportsOf is what the package's file path exports, by name.
func (pkg *workspacePkg) exportsOf(path string, seen map[string]bool) map[string]exportRef {
	if t, ok := pkg.exports[path]; ok {
		return t
	}
	out := map[string]exportRef{}
	var f *syntax.File
	if path != "" {
		f = pkg.parse(path).f
	}
	if f == nil || seen[path] {
		return out
	}
	seen[path] = true
	pkg.scanClashes()
	// The names in the program of what the file declares, whether it is
	// renamed by now or not: see nameFor.
	suffixed := func(n string) string { return pkg.nameFor(path, n) }
	declare := func(n string) {
		w := pkg.writtenName(n)
		out[w] = exportRef{local: pkg.nameFor(path, w), file: path}
	}
	for _, fd := range f.Funcs {
		if fd.Exported && !strings.Contains(fd.Name, ".") {
			declare(fd.Name)
		}
	}
	for _, td := range f.Types {
		if td.Exported {
			declare(td.Name)
		}
	}
	for _, cd := range f.Classes {
		if cd.Exported {
			declare(cd.Name)
		}
	}
	for _, ed := range f.Enums {
		if ed.Exported {
			declare(ed.Name)
		}
	}
	for _, s := range f.Stmts {
		if v, ok := s.(*syntax.VarStmt); ok && v.Exported {
			if v.Name != "" {
				declare(v.Name)
			}
			for _, n := range v.Names {
				if n != "" {
					declare(n)
				}
			}
		}
	}
	for n, d := range pkg.parse(path).dormant {
		if d.exported {
			out[n] = exportRef{local: pkg.nameFor(path, n), file: path, dormant: true}
		}
	}
	if f.DefaultExport != "" {
		out["default"] = exportRef{local: pkg.nameFor(path, pkg.writtenName(f.DefaultExport)), file: path}
	}
	imported := map[string]exportRef{}
	for _, imp := range f.Imports {
		if bareImport(imp.Source) {
			for i, n := range imp.Names {
				as := n
				if i < len(imp.Locals) {
					as = imp.Locals[i]
				}
				imported[as] = exportRef{npmSource: imp.Source, npmName: n}
			}
		} else if relativeSource(imp.Source) {
			// import { a } from "./a"; export { a }: a is a's.
			target := sourcePath(filepath.Join(filepath.Dir(path), imp.Source))
			table := pkg.exportsOf(target, seen)
			for i, n := range imp.Names {
				as := n
				if i < len(imp.Locals) {
					as = imp.Locals[i]
				}
				if ref, ok := table[n]; ok {
					imported[as] = ref
				}
			}
		}
	}
	for _, re := range f.ReExports {
		switch {
		case re.Source == "":
			// export { a, b as c } of names the file has.
			for i, n := range re.Names {
				ref, ok := imported[n]
				if !ok {
					ref = exportRef{local: suffixed(n), file: path}
				}
				out[re.As[i]] = ref
			}
		case strings.HasPrefix(re.Source, "./") || strings.HasPrefix(re.Source, "../"):
			target := sourcePath(filepath.Join(filepath.Dir(path), re.Source))
			table := pkg.exportsOf(target, seen)
			if re.All {
				for k, v := range table {
					if k != "default" {
						if _, ok := out[k]; !ok {
							out[k] = v
						}
					}
				}
				continue
			}
			for i, n := range re.Names {
				if v, ok := table[n]; ok {
					out[re.As[i]] = v
				} else {
					out[re.As[i]] = exportRef{local: pkg.nameFor(target, n), file: target}
				}
			}
		default:
			// export { x } from "an npm package".
			for i, n := range re.Names {
				out[re.As[i]] = exportRef{npmSource: re.Source, npmName: n}
			}
		}
	}
	pkg.exports[path] = out
	return out
}

// npmStar is the npm package the package's file path re-exports all of,
// export * from "@untitledui/icons", itself or through the files it
// re-exports all of; "" if none.
func (pkg *workspacePkg) npmStar(path string, seen map[string]bool) string {
	f := pkg.parse(path).f
	if f == nil || seen[path] {
		return ""
	}
	seen[path] = true
	for _, re := range f.ReExports {
		if !re.All {
			continue
		}
		if bareImport(re.Source) {
			return re.Source
		}
		if relativeSource(re.Source) {
			if t := sourcePath(filepath.Join(filepath.Dir(path), re.Source)); t != "" {
				if s := pkg.npmStar(t, seen); s != "" {
					return s
				}
			}
		}
	}
	return ""
}

// reExported are the files path re-exports, and those they do, for
// import * as ns, which reads them all.
func (pkg *workspacePkg) reExported(path string, seen map[string]bool) []string {
	f := pkg.parse(path).f
	if f == nil || seen[path] {
		return nil
	}
	seen[path] = true
	var out []string
	for _, re := range f.ReExports {
		if relativeSource(re.Source) {
			if t := sourcePath(filepath.Join(filepath.Dir(path), re.Source)); t != "" {
				out = append(append(out, t), pkg.reExported(t, seen)...)
			}
		}
	}
	return out
}

// topNames are the names f declares at its top level.
func topNames(f *syntax.File) map[string]bool {
	names := map[string]bool{}
	add := func(n string) {
		if n != "" {
			names[n] = true
		}
	}
	for _, fd := range f.Funcs {
		if !strings.Contains(fd.Name, ".") {
			// Not Table.Cell, a member of Table.
			add(fd.Name)
		}
	}
	for _, td := range f.Types {
		add(td.Name)
	}
	for _, cd := range f.Classes {
		add(cd.Name)
	}
	for _, ed := range f.Enums {
		add(ed.Name)
	}
	for _, s := range f.Stmts {
		if v, ok := s.(*syntax.VarStmt); ok {
			add(v.Name)
			for _, n := range v.Names {
				add(n)
			}
		}
	}
	return names
}

// programReExports checks the re-exports of the program's files, which
// share their names: export { a } marks a declared there as exported, and
// a re-export may not rename. The files of a workspace package (pkg) may:
// what they export is looked up by the names they export.
func programReExports(files []*syntax.File, pkg bool) diagnostics.List {
	var diags diagnostics.List
	for _, f := range files {
		for _, re := range f.ReExports {
			pos := diagnostics.Position{Line: re.Pos.Line, Column: re.Pos.Col}
			if re.All && !strings.HasPrefix(re.Source, ".") && !pkg {
				diags = append(diags, diagnostics.Errorf(f.Path, pos, "GODE_SUBSET_001", "export * from %q: name the exports, as export { a, b } from %q", re.Source, re.Source))
				continue
			}
			for i, n := range re.Names {
				as := re.As[i]
				if as == "default" && re.Source == "" {
					f.DefaultExport = n
					continue
				}
				if as != n && !pkg {
					if _, ok := topNames(f)[n]; ok || re.Source != "" {
						diags = append(diags, diagnostics.Errorf(f.Path, pos, "GODE_SUBSET_001", "export { %s as %s }: renaming on export is not supported, as the files of a program share their names", n, as))
					}
				}
			}
			if re.Source == "" {
				markExported(f, re.Names)
			}
		}
	}
	return diags
}

// markExported marks the declarations of names in f as exported.
func markExported(f *syntax.File, names []string) {
	want := map[string]bool{}
	for _, n := range names {
		want[n] = true
	}
	for _, fd := range f.Funcs {
		fd.Exported = fd.Exported || want[fd.Name]
	}
	for _, td := range f.Types {
		td.Exported = td.Exported || want[td.Name]
	}
	for _, cd := range f.Classes {
		cd.Exported = cd.Exported || want[cd.Name]
	}
	for _, ed := range f.Enums {
		ed.Exported = ed.Exported || want[ed.Name]
	}
	for _, s := range f.Stmts {
		if v, ok := s.(*syntax.VarStmt); ok && want[v.Name] {
			v.Exported = true
		}
	}
}

// libLocals names apart a local name that files import from different
// modules gode provides, as z from "zod" in the program and from
// "zod/v3" in a package: the names of the program are one namespace, so
// the files of the later module call theirs z__2, which messages show as
// z.
func libLocals(files []*syntax.File, original map[string]string) {
	first := map[string]string{} // local name -> the module it is from
	for _, f := range files {
		renames := map[string]string{}
		for _, imp := range f.Imports {
			if !libraryImport(imp) {
				continue
			}
			locals := append([]string{imp.Default, imp.Namespace}, imp.Locals...)
			for _, l := range locals {
				if l == "" {
					continue
				}
				src, seen := first[l]
				if !seen {
					first[l] = imp.Source
					continue
				}
				if src == imp.Source {
					continue
				}
				// The same module keeps one name across files.
				key := l + "\x00" + imp.Source
				n, ok := first[key]
				if !ok {
					n = fmt.Sprintf("%s__%d", l, len(first))
					first[key] = n
					if original != nil {
						original[n] = l
					}
				}
				renames[l] = n
			}
		}
		if len(renames) == 0 {
			continue
		}
		for _, imp := range f.Imports {
			if !libraryImport(imp) {
				continue
			}
			for _, p := range []*string{&imp.Default, &imp.Namespace} {
				if n, ok := renames[*p]; ok && first[*p+"\x00"+imp.Source] == n {
					*p = n
				}
			}
			for i, l := range imp.Locals {
				if n, ok := renames[l]; ok && first[l+"\x00"+imp.Source] == n {
					imp.Locals[i] = n
				}
			}
		}
		renameWith(f, renames)
	}
}

// libraryImport reports an import of a module gode provides, as "zod" or
// "node:util": not of a file of the program, nor of a package.
func libraryImport(imp *syntax.Import) bool {
	return !imp.TypeOnly && !bareImport(imp.Source) && !strings.HasPrefix(imp.Source, ".") && !strings.HasPrefix(imp.Source, "/")
}
