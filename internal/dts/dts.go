// Package dts reads the TypeScript declarations an npm package ships (its
// own .d.ts files, or @types/name) and lowers them to a declare module
// block in the subset gode can call: functions and objects with methods
// over primitives, arrays, records and plain objects.
//
// Real declaration files use much more of TypeScript. The reader keeps
// what it can and records, for each export it drops, the reason, which the
// checker reports only if the program imports that export.
package dts

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// Load finds the declarations of module (a package name, possibly with a
// subpath such as uuid/v4) in node_modules above one of dirs and lowers
// them. It returns nil and no error when the package or its types are not
// installed.
func Load(module string, dirs ...string) (*syntax.ModuleDecl, error) {
	return LoadNames(module, nil, dirs...)
}

// LoadNames is Load for only the exports named, or all when names is nil.
func LoadNames(module string, names []string, dirs ...string) (*syntax.ModuleDecl, error) {
	return LoadAugmented(module, names, nil, dirs...)
}

// LoadAugmented is LoadNames with the declarations of the packages
// augmenters read too, which may add to the module's (a dayjs plugin, with
// declare module 'dayjs' { interface Dayjs { fromNow(): string } }).
func LoadAugmented(module string, names, augmenters []string, dirs ...string) (*syntax.ModuleDecl, error) {
	want := map[string]bool{}
	for _, n := range names {
		want[n] = true
	}
	entry := ""
	for _, dir := range dirs {
		if entry = findTypes(module, dir); entry != "" {
			break
		}
	}
	if entry == "" {
		return nil, nil
	}
	l := &loader{files: map[string]*fileScope{}, typeNames: map[string]string{}, taken: map[string]bool{}, handles: map[string]bool{}, mergedDecls: map[string]*syntax.Decl{}, aliases: map[string]aliasResult{}, expanding: map[*syntax.Decl][]int{}, instantiating: map[*syntax.Decl]int{}}
	root, err := l.file(entry)
	if err != nil {
		return nil, err
	}
	for _, a := range augmenters {
		for _, dir := range dirs {
			if e := findTypes(a, dir); e != "" {
				l.file(e)
				break
			}
		}
	}
	out := &syntax.ModuleDecl{Name: module, ExportedConsts: map[string]bool{}, Skipped: map[string]string{}, Classes: map[string]string{}, Typings: entry}
	l.out = out
	exports := l.exports(root, map[*fileScope]bool{})
	all := make([]string, 0, len(exports))
	for name := range exports {
		if names == nil || want[name] {
			all = append(all, name)
		}
	}
	sort.Strings(all)
	for _, name := range all {
		if err := l.export(name, exports[name]); err != nil {
			out.Skipped[name] = err.Error()
		}
	}
	if _, ok := exports["default"]; !ok && (names == nil || want["default"]) && commonJS(module, dirs) {
		// Node gives a CommonJS package a default export, module.exports,
		// whose functions are the named exports.
		if v, err := l.value("default", &entity{module: root}, 0); err == nil {
			if obj, ok := v.(*syntax.VarStmt); ok {
				obj.Name, obj.Exported = "default", true
				out.Consts = append(out.Consts, obj)
				out.ExportedConsts["default"] = true
				out.Default = "default"
			}
		}
	}
	return out, nil
}

// commonJS reports whether the installed package is a CommonJS package.
func commonJS(module string, dirs []string) bool {
	pkg, _ := splitModule(module)
	for _, dir := range dirs {
		for d := dir; ; {
			data, err := os.ReadFile(filepath.Join(d, "node_modules", pkg, "package.json"))
			if err == nil {
				var p struct {
					Type string `json:"type"`
				}
				json.Unmarshal(data, &p)
				return p.Type != "module"
			}
			parent := filepath.Dir(d)
			if parent == d {
				break
			}
			d = parent
		}
	}
	return false
}

// ---- finding files ----

// findTypes returns the declaration file of module installed in
// node_modules above dir, or of @types/module.
func findTypes(module, dir string) string {
	pkg, sub := splitModule(module)
	for d := dir; ; {
		if path := packageTypes(filepath.Join(d, "node_modules", pkg), sub); path != "" {
			return path
		}
		typesPkg := "@types/" + strings.Replace(strings.TrimPrefix(pkg, "@"), "/", "__", 1)
		if path := packageTypes(filepath.Join(d, "node_modules", typesPkg), sub); path != "" {
			return path
		}
		parent := filepath.Dir(d)
		if parent == d {
			return ""
		}
		d = parent
	}
}

// splitModule splits "@scope/pkg/sub" into "@scope/pkg" and "sub".
func splitModule(module string) (string, string) {
	parts := strings.Split(module, "/")
	n := 1
	if strings.HasPrefix(module, "@") && len(parts) > 1 {
		n = 2
	}
	if len(parts) < n {
		return module, ""
	}
	return strings.Join(parts[:n], "/"), strings.Join(parts[n:], "/")
}

func packageTypes(dir, sub string) string {
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return ""
	}
	var pkg struct {
		Types   string          `json:"types"`
		Typings string          `json:"typings"`
		Main    string          `json:"main"`
		Exports json.RawMessage `json:"exports"`
	}
	json.Unmarshal(data, &pkg)
	key := "."
	if sub != "" {
		key = "./" + sub
	}
	var candidates []string
	if len(pkg.Exports) > 0 {
		var exports any
		json.Unmarshal(pkg.Exports, &exports)
		if only, ok := exports.(string); ok && sub == "" {
			// "exports": "./src/index.ts"
			candidates = append(candidates, only)
		}
		if m, ok := exports.(map[string]any); ok {
			if _, conditional := m["."]; conditional || sub != "" {
				candidates = append(candidates, conditionTypes(m[key])...)
			} else if sub == "" {
				candidates = append(candidates, conditionTypes(m)...)
			}
		}
	}
	if sub == "" {
		candidates = append(candidates, pkg.Types, pkg.Typings)
		if pkg.Main != "" {
			candidates = append(candidates, pkg.Main)
		}
		candidates = append(candidates, "index.d.ts")
	} else {
		candidates = append(candidates, sub)
	}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if path := declFile(filepath.Join(dir, c)); path != "" {
			return path
		}
	}
	return ""
}

// conditionTypes returns the "types" entries of a package.json exports
// condition object, preferring import conditions.
func conditionTypes(v any) []string {
	switch v := v.(type) {
	case string:
		return []string{v}
	case map[string]any:
		var out []string
		if t, ok := v["types"].(string); ok {
			out = append(out, t)
		}
		for _, key := range []string{"import", "node", "default", "require"} {
			if inner, ok := v[key]; ok {
				out = append(out, conditionTypes(inner)...)
			}
		}
		return out
	}
	return nil
}

// declFile returns the declaration file for a module path, trying the
// extensions TypeScript would.
func declFile(path string) string {
	base := path
	for _, ext := range []string{".js", ".cjs", ".mjs"} {
		base = strings.TrimSuffix(base, ext)
	}
	var tries []string
	if strings.HasSuffix(path, ".d.ts") || strings.HasSuffix(path, ".d.mts") || strings.HasSuffix(path, ".d.cts") {
		tries = append(tries, path)
	} else {
		// export * from "./add.ts", as date-fns writes: its declarations
		// are add.d.ts.
		for _, ext := range []string{".ts", ".mts", ".cts"} {
			if strings.HasSuffix(path, ext) {
				base = strings.TrimSuffix(path, ext)
				tries = append(tries, base+".d"+ext)
			}
		}
	}
	tries = append(tries, base+".d.ts", base+".d.mts", base+".d.cts", filepath.Join(base, "index.d.ts"))
	// A package published as TypeScript sources, as Zentra's are
	// ("exports": "./src/index.ts"), has no declaration files: its
	// sources declare its types.
	if isSource(path) {
		tries = append(tries, path)
	}
	tries = append(tries, base+".ts", base+".tsx", base+".mts", filepath.Join(base, "index.ts"), filepath.Join(base, "index.tsx"))
	for _, t := range tries {
		if info, err := os.Stat(t); err == nil && !info.IsDir() {
			return t
		}
	}
	return ""
}

// isSource reports whether path is a TypeScript source, not a declaration
// file.
func isSource(path string) bool {
	for _, ext := range []string{".d.ts", ".d.mts", ".d.cts"} {
		if strings.HasSuffix(path, ext) {
			return false
		}
	}
	for _, ext := range []string{".ts", ".tsx", ".mts", ".cts"} {
		if strings.HasSuffix(path, ext) {
			return true
		}
	}
	return false
}

// ---- scopes ----

// fileScope is a declaration file or a namespace in one.
type fileScope struct {
	path   string
	decls  []*syntax.Decl
	parent *fileScope
	// explicit is set when some member is marked export; otherwise every
	// member of a namespace is exported, as in ambient namespaces.
	explicit bool
	ns       bool
	exported map[string]*entity
}

// entity is what a name refers to; a function and a namespace can share a
// name.
type entity struct {
	funcs  []*syntax.FuncDecl
	scope  *fileScope // where funcs, varType and typ were declared
	vars   *syntax.Decl
	ns     *fileScope
	typ    *syntax.Decl
	module *fileScope // import * as x
}

func (e *entity) empty() bool {
	return e == nil || len(e.funcs) == 0 && e.vars == nil && e.ns == nil && e.typ == nil && e.module == nil
}

type loader struct {
	// work counts the types read, which maxDecls bounds.
	work  int
	files map[string]*fileScope
	out   *syntax.ModuleDecl
	// typeNames maps each type instantiation (declaration and type
	// arguments) to its name in the module.
	typeNames map[string]string
	taken     map[string]bool
	// added lists the instantiations given a name, in order, so that a
	// failed type can take back the ones added while lowering it.
	added []string
	depth int
	// inCallback is set while lowering a callback type: a callback that
	// takes or returns functions is not supported.
	inCallback bool
	// funcField is set while lowering the type of an object's property,
	// which may be a function the program gives the package.
	funcField funcPos
	// handles are the type names lowered as handles.
	handles map[string]bool
	// mergedDecls caches merged interfaces and namespaces.
	mergedDecls map[string]*syntax.Decl
	// aliases caches alias expansions; expanding holds those under way.
	aliases   map[string]aliasResult
	expanding map[*syntax.Decl][]int
	// declDepth counts the type declarations being lowered.
	declDepth int
	// instantiating counts the instantiations of each type under way.
	instantiating map[*syntax.Decl]int
	// opaque is set while lowering a function none of whose overloads
	// gode can represent: types it cannot represent become unknown, and
	// opaqueWhy collects why, for the export being read.
	opaque    bool
	opaqueWhy []string
}

func (l *loader) file(path string) (*fileScope, error) {
	if f, ok := l.files[path]; ok {
		return f, nil
	}
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	df := syntax.ParseDecls(path, src)
	f := &fileScope{path: path, decls: df.Decls}
	l.files[path] = f
	// Files named by /// <reference path="..." /> are part of the
	// package's declarations: they may augment this one.
	for _, m := range referencePath.FindAllSubmatch(src, -1) {
		l.file(declFile(filepath.Join(filepath.Dir(path), string(m[1]))))
	}
	for _, d := range f.decls {
		if d.Kind != syntax.DeclAugment {
			continue
		}
		if target, err := l.resolve(f, d.Source); err == nil {
			l.augment(target, d.Body)
		}
	}
	return f, nil
}

var referencePath = regexp.MustCompile(`(?m)^\s*///\s*<reference\s+path\s*=\s*["']([^"']+)["']`)

// augment adds decls to a module's declarations. A module that is
// export = x, with x merged with a namespace, gets them in the namespace.
func (l *loader) augment(target *fileScope, decls []*syntax.Decl) {
	for _, d := range target.decls {
		if d.Kind != syntax.DeclExportAssign {
			continue
		}
		for _, ns := range target.decls {
			if ns.Kind == syntax.DeclNamespace && ns.Name == d.Name {
				ns.Body = append(ns.Body, decls...)
				target.exported = nil
				return
			}
		}
	}
	target.decls = append(target.decls, decls...)
	target.exported = nil
}

// merged returns one declaration for several of the same name, as
// TypeScript merges interfaces and namespaces, built once.
func (l *loader) merged(ds []*syntax.Decl) *syntax.Decl {
	if len(ds) == 1 {
		return ds[0]
	}
	key := ""
	for _, d := range ds {
		key += fmt.Sprintf("%p,", d)
	}
	if m, ok := l.mergedDecls[key]; ok {
		return m
	}
	first := ds[0]
	m := *first
	switch first.Kind {
	case syntax.DeclNamespace:
		m.Body = nil
		for _, d := range ds {
			m.Body = append(m.Body, d.Body...)
		}
	case syntax.DeclType:
		td := *first.TypeDecl
		td.Type = &syntax.TypeExpr{Pos: td.Pos, Kind: syntax.TypeObject}
		td.Extends = nil
		for _, d := range ds {
			if d.TypeDecl.Type != nil {
				td.Type.Fields = append(td.Type.Fields, d.TypeDecl.Type.Fields...)
			}
			td.Extends = append(td.Extends, d.TypeDecl.Extends...)
		}
		m.TypeDecl = &td
	}
	l.mergedDecls[key] = &m
	return &m
}

func isInterface(d *syntax.Decl) bool {
	return d.Kind == syntax.DeclType && d.Err == "" && d.TypeDecl != nil && !d.TypeDecl.Class && d.TypeDecl.Type != nil && d.TypeDecl.Type.Kind == syntax.TypeObject
}

// resolve opens the file an import in scope s refers to.
func (l *loader) resolve(s *fileScope, source string) (*fileScope, error) {
	var path string
	if strings.HasPrefix(source, ".") {
		path = declFile(filepath.Join(filepath.Dir(s.path), source))
	} else {
		path = findTypes(source, filepath.Dir(s.path))
	}
	if path == "" {
		return nil, fmt.Errorf("cannot find the declarations of %q", source)
	}
	return l.file(path)
}

func (s *fileScope) root() *fileScope {
	for s.parent != nil {
		s = s.parent
	}
	return s
}

// lookup resolves a name declared in s or an enclosing scope.
func (l *loader) lookup(s *fileScope, name string) *entity {
	for sc := s; sc != nil; sc = sc.parent {
		if e := l.local(sc, name); !e.empty() {
			return e
		}
	}
	return nil
}

func (l *loader) local(s *fileScope, name string) *entity {
	e := &entity{scope: s}
	var interfaces, namespaces []*syntax.Decl
	var class *syntax.Decl
	defer func() {
		switch {
		case class != nil && len(interfaces) > 0:
			// A class and interfaces of its name, as a plugin's
			// declare module 'dayjs' { interface Dayjs { fromNow() } }:
			// the class, with their members too.
			e.typ = l.merged(append([]*syntax.Decl{class}, interfaces...))
		case len(interfaces) > 1:
			e.typ = l.merged(interfaces)
		}
		if len(namespaces) > 1 {
			e.ns = l.namespace(s, l.merged(namespaces))
		}
	}()
	for _, d := range s.decls {
		switch d.Kind {
		case syntax.DeclFunc:
			if d.Name == name && d.Err == "" {
				e.funcs = append(e.funcs, d.Func)
			} else if d.Name == name && e.typ == nil {
				e.typ = d // keeps the reason it cannot be used
			}
		case syntax.DeclVar:
			if d.Name == name {
				e.vars = d
			}
		case syntax.DeclType:
			if d.Name == name {
				e.typ = d
				if d.TypeDecl != nil && d.TypeDecl.Class && d.Err == "" && d.TypeDecl.Type != nil {
					class = d
				}
				if isInterface(d) {
					interfaces = append(interfaces, d)
				}
			}
		case syntax.DeclNamespace:
			if d.Name == name {
				e.ns = l.namespace(s, d)
				namespaces = append(namespaces, d)
			}
		case syntax.DeclImport:
			for _, spec := range d.Specs {
				if spec.Local != name {
					continue
				}
				target, err := l.resolve(s, d.Source)
				if err != nil {
					return e
				}
				if spec.Name == "=" {
					if imported := l.exports(target, map[*fileScope]bool{})["default"]; imported != nil {
						return imported
					}
					return &entity{module: target}
				}
				if spec.Name == "*" {
					return &entity{module: target}
				}
				if imported := l.exports(target, map[*fileScope]bool{})[spec.Name]; imported != nil {
					return imported
				}
			}
		}
	}
	return e
}

func (l *loader) namespace(parent *fileScope, d *syntax.Decl) *fileScope {
	ns := &fileScope{path: parent.path, decls: d.Body, parent: parent, ns: true}
	// Every member of an ambient namespace is visible, unless the body
	// lists its exports with export { ... }.
	for _, m := range d.Body {
		if m.Kind == syntax.DeclExport {
			ns.explicit = true
		}
	}
	return ns
}

// exports returns the exported names of a file or namespace.
func (l *loader) exports(s *fileScope, visiting map[*fileScope]bool) map[string]*entity {
	if s.exported != nil {
		return s.exported
	}
	if visiting[s] {
		return nil
	}
	visiting[s] = true
	out := map[string]*entity{}
	set := func(name string, e *entity) {
		if !e.empty() {
			out[name] = e
		}
	}
	for _, d := range s.decls {
		exported := d.Exported || s.ns && !s.explicit
		switch d.Kind {
		case syntax.DeclFunc, syntax.DeclVar, syntax.DeclType, syntax.DeclNamespace:
			if d.Default {
				set("default", l.local(s, d.Name))
			} else if exported && d.Name != "" {
				set(d.Name, l.local(s, d.Name))
			}
		case syntax.DeclOther:
			if exported && d.Name != "" {
				set(d.Name, &entity{typ: d, scope: s})
			}
		case syntax.DeclExport:
			for _, spec := range d.Specs {
				if d.Source == "" {
					set(spec.Local, l.lookup(s, spec.Name))
					continue
				}
				target, err := l.resolve(s, d.Source)
				if err != nil {
					continue
				}
				if spec.Name == "*" {
					set(spec.Local, &entity{module: target})
				} else {
					set(spec.Local, l.exports(target, visiting)[spec.Name])
				}
			}
		case syntax.DeclExportAll:
			target, err := l.resolve(s, d.Source)
			if err != nil {
				continue
			}
			for name, e := range l.exports(target, visiting) {
				if _, ok := out[name]; !ok && name != "default" {
					out[name] = e
				}
			}
		case syntax.DeclExportDefault:
			set("default", l.lookup(s, d.Name))
		case syntax.DeclExportAssign:
			// export = x: x is the default import, and the members of a
			// namespace merged with it are named imports.
			e := l.lookup(s, d.Name)
			set("default", e)
			if e != nil && e.ns != nil {
				for name, member := range l.exports(e.ns, visiting) {
					if _, ok := out[name]; !ok && name != "default" {
						out[name] = member
					}
				}
			}
			// export = x, with x a const of an interface type: its methods
			// are named imports too, as lodash's import { times }.
			for name, member := range l.methodExports(e) {
				if _, ok := out[name]; !ok {
					out[name] = member
				}
			}
		}
	}
	s.exported = out
	return out
}

// member resolves a dotted name such as ns.default or ns.Options.
func (l *loader) member(s *fileScope, dotted string) *entity {
	parts := strings.Split(dotted, ".")
	e := l.lookup(s, parts[0])
	for _, p := range parts[1:] {
		if e == nil {
			return nil
		}
		switch {
		case e.module != nil:
			e = l.exports(e.module, map[*fileScope]bool{})[p]
		case e.ns != nil:
			e = l.exports(e.ns, map[*fileScope]bool{})[p]
		default:
			return nil
		}
	}
	return e
}

// methodExports returns the methods of a const's interface type as
// entities, by name.
func (l *loader) methodExports(e *entity) map[string]*entity {
	if e == nil || e.vars == nil || e.vars.Type == nil || e.vars.Type.Kind != syntax.TypeName {
		return nil
	}
	te := l.member(e.scope, e.vars.Type.Name)
	if te == nil || te.typ == nil || te.typ.TypeDecl == nil || te.typ.TypeDecl.Class {
		return nil
	}
	fields, err := l.members(te.typ.TypeDecl, te.scope, nil, 0)
	if err != nil {
		return nil
	}
	out := map[string]*entity{}
	for _, rf := range fields {
		f := rf.f
		if f.Type == nil || f.Type.Kind != syntax.TypeFunc || f.Name == "()" || f.Name == "new()" {
			continue
		}
		m := out[f.Name]
		if m == nil {
			m = &entity{scope: rf.scope}
			out[f.Name] = m
		}
		m.funcs = append(m.funcs, funcOf(f.Name, f.Type))
	}
	return out
}
