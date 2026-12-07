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
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// Load finds the declarations of module (a package name, possibly with a
// subpath such as uuid/v4) in node_modules above one of dirs and lowers
// them. It returns nil and no error when the package or its types are not
// installed.
func Load(module string, dirs ...string) (*syntax.ModuleDecl, error) {
	entry := ""
	for _, dir := range dirs {
		if entry = findTypes(module, dir); entry != "" {
			break
		}
	}
	if entry == "" {
		return nil, nil
	}
	l := &loader{files: map[string]*fileScope{}, typeNames: map[*syntax.Decl]string{}, taken: map[string]bool{}}
	root, err := l.file(entry)
	if err != nil {
		return nil, err
	}
	out := &syntax.ModuleDecl{Name: module, ExportedConsts: map[string]bool{}, Skipped: map[string]string{}, Typings: entry}
	l.out = out
	exports := l.exports(root, map[*fileScope]bool{})
	names := make([]string, 0, len(exports))
	for name := range exports {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if err := l.export(name, exports[name]); err != nil {
			out.Skipped[name] = err.Error()
		}
	}
	return out, nil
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
	}
	tries = append(tries, base+".d.ts", base+".d.mts", base+".d.cts", filepath.Join(base, "index.d.ts"))
	for _, t := range tries {
		if info, err := os.Stat(t); err == nil && !info.IsDir() {
			return t
		}
	}
	return ""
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
	files     map[string]*fileScope
	out       *syntax.ModuleDecl
	typeNames map[*syntax.Decl]string
	taken     map[string]bool
	// added lists the declarations given a name, in order, so that a
	// failed type can take back the ones added while lowering it.
	added []*syntax.Decl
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
	return f, nil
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
			}
		case syntax.DeclNamespace:
			if d.Name == name {
				e.ns = l.namespace(s, d)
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
	for _, m := range d.Body {
		if m.Exported || m.Kind == syntax.DeclExport {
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

// ---- lowering ----

// export adds the export name, referring to e, to the module.
func (l *loader) export(name string, e *entity) error {
	if name == "default" {
		l.out.Default = "default"
	}
	if e.typ != nil && len(e.funcs) == 0 && e.vars == nil && e.ns == nil {
		if name == "default" {
			return errors.New("the default export is a type")
		}
		if e.typ.Kind != syntax.DeclType || e.typ.Err != "" {
			return errors.New(reason(e.typ))
		}
		if _, err := l.typeName(e.typ, e.scope, name); err != nil {
			return err
		}
		return nil
	}
	v, err := l.value(name, e, 0)
	if err != nil {
		return err
	}
	switch v := v.(type) {
	case *syntax.FuncDecl:
		v.Name, v.Exported = name, true
		l.out.Funcs = append(l.out.Funcs, v)
	case *syntax.VarStmt:
		v.Name, v.Exported = name, true
		l.out.Consts = append(l.out.Consts, v)
		l.out.ExportedConsts[name] = true
	}
	return nil
}

func reason(d *syntax.Decl) string {
	if d.Err != "" {
		return d.Err
	}
	return "its declaration is not supported"
}

// value lowers a value export: a function, or an object whose methods can
// be called (a namespace, or a const of object type).
func (l *loader) value(name string, e *entity, depth int) (any, error) {
	if depth > 8 {
		return nil, errors.New("its type refers to itself")
	}
	if len(e.funcs) > 0 {
		return l.overload(e.funcs, e.scope)
	}
	if e.vars != nil {
		d := e.vars
		if d.Err != "" {
			return nil, errors.New(d.Err)
		}
		t := d.Type
		switch t.Kind {
		case syntax.TypeQuery:
			target := l.member(e.scope, t.Name)
			if target == nil {
				return nil, fmt.Errorf("cannot resolve typeof %s", t.Name)
			}
			return l.value(name, target, depth+1)
		case syntax.TypeFunc:
			return l.funcType(name, t, e.scope)
		case syntax.TypeName:
			if te := l.member(e.scope, t.Name); te != nil && te.typ != nil && te.typ.TypeDecl != nil && te.typ.TypeDecl.Type.Kind == syntax.TypeObject {
				return l.object(name, te.typ.TypeDecl.Type.Fields, te.scope)
			}
		case syntax.TypeObject:
			return l.object(name, t.Fields, e.scope)
		}
		return nil, errors.New("it is a value that is not a function or an object with methods")
	}
	if e.ns != nil || e.module != nil {
		s := e.ns
		if s == nil {
			s = e.module
		}
		exports := l.exports(s, map[*fileScope]bool{})
		var fields []*syntax.Field
		names := make([]string, 0, len(exports))
		for n := range exports {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			v, err := l.value(n, exports[n], depth+1)
			if err != nil {
				continue
			}
			if fd, ok := v.(*syntax.FuncDecl); ok {
				fields = append(fields, &syntax.Field{Pos: fd.Pos, Name: n, Type: &syntax.TypeExpr{Pos: fd.Pos, Kind: syntax.TypeFunc, Params: fd.Params, Result: fd.Result}})
			}
		}
		if len(fields) == 0 {
			return nil, errors.New("it has no functions gode can call")
		}
		return &syntax.VarStmt{Const: true, Type: &syntax.TypeExpr{Kind: syntax.TypeObject, Fields: fields}}, nil
	}
	if e.typ != nil {
		return nil, errors.New(reason(e.typ))
	}
	return nil, errors.New("it is not declared")
}

// object lowers the methods of an object type; other properties are left
// out.
func (l *loader) object(name string, fields []*syntax.Field, s *fileScope) (any, error) {
	var out []*syntax.Field
	for _, f := range fields {
		if f.Type == nil || f.Type.Kind != syntax.TypeFunc {
			continue
		}
		fd, err := l.funcType(f.Name, f.Type, s)
		if err != nil {
			continue
		}
		out = append(out, &syntax.Field{Pos: f.Pos, Name: f.Name, Optional: f.Optional, Type: &syntax.TypeExpr{Pos: f.Pos, Kind: syntax.TypeFunc, Params: fd.Params, Result: fd.Result}})
	}
	if len(out) == 0 {
		return nil, errors.New("it has no methods gode can call")
	}
	return &syntax.VarStmt{Const: true, Type: &syntax.TypeExpr{Kind: syntax.TypeObject, Fields: out}}, nil
}

func (l *loader) funcType(name string, t *syntax.TypeExpr, s *fileScope) (*syntax.FuncDecl, error) {
	return l.overload([]*syntax.FuncDecl{{Pos: t.Pos, Name: name, Declare: true, Params: t.Params, Result: t.Result}}, s)
}

// overload picks the first overload gode can represent.
func (l *loader) overload(funcs []*syntax.FuncDecl, s *fileScope) (*syntax.FuncDecl, error) {
	var first error
	for _, fd := range funcs {
		out, err := l.function(fd, s)
		if err == nil {
			return out, nil
		}
		if first == nil {
			first = err
		}
	}
	return nil, first
}

// function lowers a signature. Type parameters become their constraints,
// and trailing optional parameters gode cannot represent are left out.
func (l *loader) function(fd *syntax.FuncDecl, s *fileScope) (*syntax.FuncDecl, error) {
	subst := map[string]*syntax.TypeExpr{}
	for _, tp := range fd.TypeParams {
		switch {
		case tp.Constraint != nil:
			subst[tp.Name] = tp.Constraint
		default:
			subst[tp.Name] = &syntax.TypeExpr{Kind: syntax.TypeName, Name: "unknown"}
		}
	}
	out := &syntax.FuncDecl{Pos: fd.Pos, Name: fd.Name, Declare: true}
	for i, p := range fd.Params {
		var t *syntax.TypeExpr
		var err error
		if p.Type == nil {
			err = fmt.Errorf("parameter %s has no type", p.Name)
		} else {
			t, err = l.lowerType(p.Type, s, subst, param)
		}
		if err == nil && isNullish(t) {
			err = fmt.Errorf("parameter %s is always undefined", p.Name)
		}
		if err != nil {
			if p.Optional && allOptional(fd.Params[i:]) {
				break
			}
			return nil, fmt.Errorf("parameter %s: %v", p.Name, err)
		}
		out.Params = append(out.Params, &syntax.Param{Pos: p.Pos, Name: p.Name, Type: t, Optional: p.Optional})
	}
	if fd.Result == nil {
		return nil, errors.New("it has no return type")
	}
	res, err := l.lowerType(fd.Result, s, subst, result)
	if err != nil {
		return nil, fmt.Errorf("its result: %v", err)
	}
	out.Result = res
	return out, nil
}

func allOptional(params []*syntax.Param) bool {
	for _, p := range params {
		if !p.Optional {
			return false
		}
	}
	return true
}

func isNullish(t *syntax.TypeExpr) bool {
	return t.Kind == syntax.TypeName && (t.Name == "undefined" || t.Name == "null" || t.Name == "void")
}

// mode says where a type is used. In a parameter, gode only sends values,
// so a union can be narrowed to the members gode can represent. Anywhere
// else (results, named types) values come back from JavaScript, and a
// narrowed type would drop data unnoticed, so it is an error.
type mode int

const (
	param  mode = iota // the type of a parameter, or part of one
	data               // a named type, or part of a result
	result             // a function result: Promise<T> is allowed
)

// lowerType rewrites a type of the package into the module's own terms.
func (l *loader) lowerType(t *syntax.TypeExpr, s *fileScope, subst map[string]*syntax.TypeExpr, m mode) (*syntax.TypeExpr, error) {
	inner := m
	if m == result {
		inner = data
	}
	switch t.Kind {
	case syntax.TypeName:
		if r, ok := subst[t.Name]; ok && len(t.Args) == 0 {
			return l.lowerType(r, s, nil, m)
		}
		switch t.Name {
		case "string", "number", "boolean", "void", "null", "undefined", "unknown":
			return t, nil
		case "any":
			// Values cross as JSON; the program narrows them like unknown.
			return &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeName, Name: "unknown"}, nil
		case "object", "Object", "Function", "never", "symbol", "bigint":
			return nil, fmt.Errorf("type %s is not supported", t.Name)
		case "Array", "ReadonlyArray", "Record", "Promise", "Readonly":
			args := make([]*syntax.TypeExpr, len(t.Args))
			for i, a := range t.Args {
				am := inner
				if t.Name == "Promise" {
					am = m
				}
				la, err := l.lowerType(a, s, subst, am)
				if err != nil {
					return nil, err
				}
				args[i] = la
			}
			switch {
			case t.Name == "Readonly" && len(args) == 1:
				return args[0], nil
			case t.Name == "ReadonlyArray":
				return &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeName, Name: "Array", Args: args}, nil
			case t.Name == "Promise" && m != result:
				return nil, errors.New("a Promise here is not supported")
			}
			return &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeName, Name: t.Name, Args: args}, nil
		}
		if len(t.Args) > 0 {
			return nil, fmt.Errorf("generic type %s is not supported", t.Name)
		}
		e := l.member(s, t.Name)
		if e == nil || e.typ == nil {
			return nil, fmt.Errorf("type %s is not supported", t.Name)
		}
		if e.typ.Kind != syntax.DeclType || e.typ.Err != "" {
			return nil, errors.New(reason(e.typ))
		}
		name, err := l.typeName(e.typ, e.scope, "")
		if err != nil {
			return nil, err
		}
		return &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeName, Name: name}, nil
	case syntax.TypeArray:
		elem, err := l.lowerType(t.Elem, s, subst, inner)
		if err != nil {
			return nil, err
		}
		return &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeArray, Elem: elem}, nil
	case syntax.TypeLiteral:
		return t, nil
	case syntax.TypeObject:
		out := &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeObject}
		for _, f := range t.Fields {
			if f.Type == nil {
				continue
			}
			ft, err := l.lowerType(f.Type, s, subst, inner)
			if err != nil {
				if f.Optional {
					// The program cannot set or read this field.
					continue
				}
				return nil, fmt.Errorf("property %s: %v", f.Name, err)
			}
			out.Fields = append(out.Fields, &syntax.Field{Pos: f.Pos, Name: f.Name, Optional: f.Optional, Type: ft})
		}
		return out, nil
	case syntax.TypeUnion:
		// In a parameter, members gode cannot represent are dropped and,
		// of members of different kinds, those of the first kind are kept.
		// Elsewhere every member must be kept.
		var kept []*syntax.TypeExpr
		var nullish []*syntax.TypeExpr
		var first error
		for _, member := range t.Members {
			lm, err := l.lowerType(member, s, subst, m)
			if err != nil {
				if m != param {
					return nil, err
				}
				if first == nil {
					first = err
				}
				continue
			}
			if isNullish(lm) && lm.Name != "void" {
				nullish = append(nullish, lm)
				continue
			}
			switch {
			case len(kept) == 0 || l.sameKind(kept[0], lm):
				kept = append(kept, lm)
			case m != param:
				return nil, errors.New("a union of different types is not supported")
			}
		}
		if len(kept) == 0 {
			if len(nullish) > 0 && first == nil {
				return nullish[0], nil
			}
			if first == nil {
				first = errors.New("empty union")
			}
			return nil, first
		}
		return &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeUnion, Members: append(kept, nullish...)}, nil
	case syntax.TypeFunc:
		return nil, errors.New("callbacks are not supported yet")
	case syntax.TypeQuery:
		return nil, fmt.Errorf("typeof %s is not supported", t.Name)
	}
	return nil, fmt.Errorf("type %s is not supported", t.Name)
}

// sameKind reports whether two lowered union members can form one gode
// type: literals of one primitive with each other or that primitive.
func (l *loader) sameKind(a, b *syntax.TypeExpr) bool {
	return l.kindOf(a, 0) != "" && l.kindOf(a, 0) == l.kindOf(b, 0)
}

func (l *loader) kindOf(t *syntax.TypeExpr, depth int) string {
	if depth > 16 {
		return ""
	}
	switch t.Kind {
	case syntax.TypeUnion:
		kind := ""
		for _, m := range t.Members {
			if isNullish(m) {
				continue
			}
			k := l.kindOf(m, depth+1)
			if k == "" || kind != "" && k != kind {
				return ""
			}
			kind = k
		}
		return kind
	case syntax.TypeLiteral:
		switch {
		case t.Name == "true" || t.Name == "false":
			return "boolean"
		case strings.HasPrefix(t.Name, `"`):
			return "string"
		}
		return "number"
	case syntax.TypeName:
		if t.Name == "string" || t.Name == "number" || t.Name == "boolean" {
			return t.Name
		}
		for _, td := range l.out.Types {
			if td.Name == t.Name {
				return l.kindOf(td.Type, depth+1)
			}
		}
	}
	return ""
}

// typeName adds a declared type to the module, once, and returns its name
// there. want is the preferred name.
func (l *loader) typeName(d *syntax.Decl, s *fileScope, want string) (string, error) {
	if name, ok := l.typeNames[d]; ok {
		return name, nil
	}
	name := want
	if name == "" {
		name = d.Name
	}
	for i := 2; l.taken[name]; i++ {
		name = fmt.Sprintf("%s%d", d.Name, i)
	}
	l.taken[name] = true
	l.typeNames[d] = name
	mark, outMark := len(l.added), len(l.out.Types)
	l.added = append(l.added, d)
	t, err := l.lowerType(d.TypeDecl.Type, s, nil, data)
	if err != nil {
		// Types added meanwhile may refer to this one.
		for _, a := range l.added[mark:] {
			delete(l.taken, l.typeNames[a])
			delete(l.typeNames, a)
		}
		l.added = l.added[:mark]
		l.out.Types = l.out.Types[:outMark]
		return "", fmt.Errorf("type %s: %v", d.Name, err)
	}
	l.out.Types = append(l.out.Types, &syntax.TypeDecl{Pos: d.TypeDecl.Pos, Name: name, Exported: true, Type: t})
	return name, nil
}
