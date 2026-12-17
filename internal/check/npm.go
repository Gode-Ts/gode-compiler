package check

import (
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/Gode-Ts/gode-compiler/internal/diagnostics"
	"github.com/Gode-Ts/gode-compiler/internal/names"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// NPMRef locates a value exported by an npm package: the package name and
// the property path from its module namespace, such as ["default"] for a
// default export or ["marked", "parse"] for marked.parse.
type NPMRef struct {
	Module string
	Path   []string
	// Class is set for a member of a JavaScript object: a method (called
	// with the object as this), a property read (Getter) or the
	// constructor (New). Member names the method or property.
	Class  *JSClass
	Member string
	Getter bool
	New    bool
}

// npmModule is a `declare module "name" { ... }` block.
type npmModule struct {
	decl   *syntax.ModuleDecl
	path   string
	funcs  map[string][]*syntax.FuncDecl // overloads, in order
	consts map[string]*syntax.VarStmt
	types  map[string]*syntax.TypeDecl
	// bound caches the FuncInfo of each exported function, by path.
	bound map[string]*FuncInfo
}

// npmImport is a value import waiting for the module's types.
type npmImport struct {
	imp    *syntax.Import
	module *npmModule
	name   string // imported name; "default" for the default import
	local  string
	path   string // the importing file
}

// npmTypeImport is a type imported from an npm package by name.
type npmTypeImport struct {
	pos          syntax.Pos
	local, key   string
	module, path string
}

// npmObject is a const exported by an npm package whose methods can be
// called, such as validator in validator.isEmail(s).
type npmObject struct {
	module  *npmModule
	path    []string
	fields  []*syntax.Field
	methods map[string][]*FuncInfo // overloads, in order
}

func npmTypeKey(module, name string) string { return "npm:" + module + ":" + name }

// collectModules registers every declare module block and its types.
func (c *Checker) collectModules(files []*syntax.File) {
	origins := map[string]*namedType{}
	for _, f := range files {
		for _, md := range f.Modules {
			if md.Name == "" {
				continue
			}
			if _, dup := c.modules[md.Name]; dup {
				c.path = f.Path
				c.errorf(md.Pos, "GODE_BIND_001", "module %q is declared twice", md.Name)
				continue
			}
			m := &npmModule{decl: md, path: f.Path, funcs: map[string][]*syntax.FuncDecl{}, consts: map[string]*syntax.VarStmt{}, types: map[string]*syntax.TypeDecl{}, bound: map[string]*FuncInfo{}}
			c.modules[md.Name] = m
			for _, td := range md.Types {
				m.types[td.Name] = td
				if nt := origins[td.Origin]; td.Origin != "" && nt != nil {
					// The type another package declares, as a package's
					// functions taking the Item type of the package it
					// imports: the same type.
					c.named[npmTypeKey(md.Name, td.Name)] = nt
					continue
				}
				nt := &namedType{decl: td, path: f.Path, module: md.Name, display: td.Name, goName: "Npm" + npmIdent(md.Name) + names.Exported(td.Name)}
				c.named[npmTypeKey(md.Name, td.Name)] = nt
				if td.Origin != "" {
					origins[td.Origin] = nt
				}
			}
			for _, fd := range md.Funcs {
				m.funcs[fd.Name] = append(m.funcs[fd.Name], fd)
			}
			for _, v := range md.Consts {
				m.consts[v.Name] = v
			}
		}
	}
}

// npmIdent turns a package name such as @scope/my-pkg into ScopeMyPkg.
func npmIdent(module string) string {
	var b strings.Builder
	upper := true
	for _, r := range module {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			upper = true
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

// bindNPMImport binds an import of a declared npm package. Types are bound
// now; values once the module's types can be resolved.
func (c *Checker) bindNPMImport(imp *syntax.Import, m *npmModule) {
	opaque := func(name, local string) {
		if why, ok := m.decl.Opaque[name]; ok {
			c.warnf(imp.Pos, "GODE_BIND_005", "%q from %q is used with opaque JavaScript values (unknown) where gode cannot represent its types: %s (read from %s); narrow them, pass them back to packages or serialize them, or declare the parts you use with declare module %q { ... } in a .d.ts file", local, m.decl.Name, why, m.decl.Typings, m.decl.Name)
		}
	}
	if imp.Default != "" {
		opaque("default", imp.Default)
	}
	for i, name := range imp.Names {
		local := name
		if i < len(imp.Locals) {
			local = imp.Locals[i]
		}
		opaque(name, local)
	}
	if imp.Default != "" {
		if why, ok := m.decl.Skipped["default"]; ok {
			c.errorf(imp.Pos, "GODE_BIND_004", "cannot use the default export of %q: %s (read from %s); declare the parts you use with declare module %q { ... } in a .d.ts file", m.decl.Name, why, m.decl.Typings, m.decl.Name)
			c.poison(imp.Default)
		} else if m.decl.Default == "" {
			c.errorf(imp.Pos, "GODE_BIND_002", "module %q has no default export", m.decl.Name)
		} else {
			if typeName, ok := m.decl.Classes["default"]; ok {
				if _, dup := c.named[imp.Default]; !dup {
					c.named[imp.Default] = c.named[npmTypeKey(m.decl.Name, typeName)]
				}
			}
			c.pendingNPM = append(c.pendingNPM, npmImport{imp: imp, module: m, name: "default", local: imp.Default, path: c.path})
		}
	}
	for i, name := range imp.Names {
		local := name
		if i < len(imp.Locals) {
			local = imp.Locals[i]
		}
		if why, ok := m.decl.Skipped[name]; ok && m.types[name] == nil && m.funcs[name] == nil && m.consts[name] == nil && m.decl.Classes[name] == "" {
			c.errorf(imp.Pos, "GODE_BIND_004", "cannot use %q from %q: %s (read from %s); declare the parts you use with declare module %q { ... } in a .d.ts file", name, m.decl.Name, why, m.decl.Typings, m.decl.Name)
			continue
		}
		if typeName, ok := m.decl.Classes[name]; ok {
			// A class is a type and a value: its constructor. Files of
			// the program that import it all name the one type.
			if have, dup := c.named[local]; dup && have != c.named[npmTypeKey(m.decl.Name, typeName)] {
				c.errorf(imp.Pos, "GODE_BIND_001", "duplicate type %q", local)
				continue
			}
			c.named[local] = c.named[npmTypeKey(m.decl.Name, typeName)]
			if !imp.TypeOnly {
				c.pendingNPM = append(c.pendingNPM, npmImport{imp: imp, module: m, name: name, local: local, path: c.path})
			}
			continue
		}
		if _, ok := m.types[name]; ok {
			if have, dup := c.named[local]; dup && have != c.named[npmTypeKey(m.decl.Name, name)] {
				c.errorf(imp.Pos, "GODE_BIND_001", "duplicate type %q", local)
				continue
			}
			c.named[local] = c.named[npmTypeKey(m.decl.Name, name)]
			if len(m.types[name].TypeParams) == 0 {
				c.pendingNPMTypes = append(c.pendingNPMTypes, npmTypeImport{pos: imp.Pos, local: local, key: npmTypeKey(m.decl.Name, name), module: m.decl.Name, path: c.path})
			}
			continue
		}
		c.pendingNPM = append(c.pendingNPM, npmImport{imp: imp, module: m, name: name, local: local, path: c.path})
	}
}

// bindNPMValues declares the values imported from npm packages.
func (c *Checker) bindNPMValues() {
	for _, p := range c.pendingNPMTypes {
		// A type whose values cannot cross as Go values, as a union of
		// objects, is what the package's functions give and take: an
		// opaque JavaScript value, unknown.
		t := c.resolveNamed(p.key, p.pos)
		if !objectUnion(t) {
			continue
		}
		c.path = p.path
		c.warnf(p.pos, "GODE_BIND_005", "type %q from %q is used as an opaque JavaScript value (unknown): %s cannot be represented as a Go value yet", p.local, p.module, t)
		c.named[p.local] = &namedType{decl: &syntax.TypeDecl{Pos: p.pos, Name: p.local, Type: &syntax.TypeExpr{Pos: p.pos, Kind: syntax.TypeName, Name: "unknown"}}, path: p.path, resolved: Unknown, display: p.local}
	}
	used := map[string]bool{}
	for _, p := range c.pendingNPM {
		c.path = p.module.path
		m := p.module
		export := p.name
		if p.name == "default" {
			export = m.decl.Default
		}
		exported := p.name == "default"
		var sym *Symbol
		if typeName, ok := m.decl.Classes[p.name]; ok {
			exported = true
			t := c.resolveNamed(npmTypeKey(m.decl.Name, typeName), p.imp.Pos)
			if t.Kind != KHandle {
				continue
			}
			if t.Class.Export == "" {
				t.Class.Export = p.name
			}
			sym = &Symbol{Name: p.local, Kind: SymNPMClass, Type: t, Const: true}
			if ns := m.decl.Namespaces[p.name]; ns != nil {
				// RequiredText.create(input): its static methods.
				sym.NPMObject = &npmObject{module: m, path: []string{p.name}, fields: ns.Type.Fields, methods: map[string][]*FuncInfo{}}
			}
		} else if fds, ok := m.funcs[export]; ok {
			// An overload gode cannot call, as lodash's identity(): undefined
			// beside identity<T>(value: T): T, is left out while another
			// remains.
			var overloads []*FuncInfo
			var firstErrs diagnostics.List
			for i, fd := range fds {
				exported = exported || fd.Exported
				mark, funcs := len(c.diags), len(c.Info.NPMFuncs)
				fi := c.npmFunc(m, fd, []string{p.name}, i)
				if len(fds) > 1 && len(c.diags) > mark {
					if i == 0 {
						firstErrs = append(firstErrs, c.diags[mark:]...)
					}
					c.diags = c.diags[:mark]
					c.Info.NPMFuncs = c.Info.NPMFuncs[:funcs]
					continue
				}
				overloads = append(overloads, fi)
			}
			if len(overloads) == 0 {
				c.diags = append(c.diags, firstErrs...)
				c.poison(p.local)
				continue
			}
			fi := overloads[0]
			sym = &Symbol{Name: p.local, GoName: fi.GoName, Kind: SymFunc, Type: &Type{Kind: KFunc, Func: fi.Type}, Const: true, Func: fi, Overloads: overloads}
			if ns := m.decl.Namespaces[export]; ns != nil {
				// dayjs.extend(...): the functions of its namespace.
				sym.NPMObject = &npmObject{module: m, path: []string{p.name}, fields: ns.Type.Fields, methods: map[string][]*FuncInfo{}}
			}
		} else if v, ok := m.consts[export]; ok && m.decl.Data[export] {
			// Data, as const empty: Result<JsonObject>: read once, as
			// its type.
			exported = exported || m.decl.ExportedConsts[export]
			var t *Type
			c.inModule(m, nil, func() { t = c.resolveType(v.Type) })
			if !c.npmCrosses(p.imp.Pos, t, true) {
				t = Unknown
			}
			sym = &Symbol{Name: p.local, GoName: npmGoName(m, []string{p.name}, 0) + "Value", Kind: SymModuleVar, Type: t, Const: true}
			c.Info.NPMValues = append(c.Info.NPMValues, &NPMValue{Sym: sym, Ref: &NPMRef{Module: m.decl.Name, Path: []string{p.name}}, Data: true})
		} else if v, ok := m.consts[export]; ok && v.Type != nil && v.Type.Kind == syntax.TypeName && v.Type.Name == "unknown" {
			// A value the program only gives other packages, as a dayjs
			// plugin: each JavaScript runtime's own.
			exported = exported || m.decl.ExportedConsts[export]
			sym = &Symbol{Name: p.local, GoName: npmGoName(m, []string{p.name}, 0) + "Value", Kind: SymModuleVar, Type: Unknown, Const: true}
			_, data := m.decl.Opaque[export]
			c.Info.NPMValues = append(c.Info.NPMValues, &NPMValue{Sym: sym, Ref: &NPMRef{Module: m.decl.Name, Path: []string{p.name}}, Data: data})
		} else if v, ok := m.consts[export]; ok {
			exported = exported || m.decl.ExportedConsts[export]
			obj := c.npmObjectOf(m, v, []string{p.name})
			if obj == nil {
				continue
			}
			sym = &Symbol{Name: p.local, Kind: SymNPMObject, Type: Invalid, Const: true, NPMObject: obj}
		}
		c.path = p.path
		if why, ok := m.decl.Skipped[p.name]; ok && sym == nil {
			c.errorf(p.imp.Pos, "GODE_BIND_004", "cannot use %q from %q: %s (read from %s); declare the parts you use with declare module %q { ... } in a .d.ts file", p.name, m.decl.Name, why, m.decl.Typings, m.decl.Name)
			c.poison(p.local)
			continue
		}
		if sym == nil || !exported {
			c.errorf(p.imp.Pos, "GODE_BIND_002", "module %q has no export %q", m.decl.Name, p.name)
			continue
		}
		key := m.decl.Name + "\x00" + p.name
		if prev := c.module.syms[p.local]; prev != nil {
			// Files of the program that import the same export under the
			// same name share it.
			if c.npmBound[p.local] != key {
				c.errorf(p.imp.Pos, "GODE_BIND_001", "duplicate symbol %q", p.local)
			}
			continue
		}
		if c.npmBound == nil {
			c.npmBound = map[string]string{}
		}
		c.npmBound[p.local] = key
		c.module.syms[p.local] = sym
		used[m.decl.Name] = true
	}
	for _, name := range c.npmEffects {
		used[name] = true
	}
	for name := range used {
		c.Info.NPMModules = append(c.Info.NPMModules, name)
	}
	sort.Strings(c.Info.NPMModules)
}

// poison declares a name whose import failed, so that its uses raise no
// further errors.
func (c *Checker) poison(name string) {
	if c.module.syms[name] == nil {
		c.module.syms[name] = &Symbol{Name: name, Kind: SymModuleVar, Type: Invalid, Const: true}
	}
}

// npmFunc returns the FuncInfo of overload i of a function exported by an
// npm package.
func (c *Checker) npmFunc(m *npmModule, fd *syntax.FuncDecl, path []string, overload int) *FuncInfo {
	return c.npmCallable(m, &NPMRef{Module: m.decl.Name, Path: path}, npmGoName(m, path, overload), fd.Pos, fd.Name, fd.Params, fd.Result, fd.Async, fd.TypeParams...)
}

func npmGoName(m *npmModule, path []string, overload int) string {
	goName := "npm" + npmIdent(m.decl.Name)
	for _, p := range path {
		if p != "default" {
			goName += names.Exported(npmIdent(p))
		}
	}
	return overloadName(goName, overload)
}

func overloadName(goName string, overload int) string {
	if overload > 0 {
		goName += strconv.Itoa(overload + 1)
	}
	return goName
}

// npmCallable returns the FuncInfo of the Go wrapper goName, which calls
// what ref locates with the given signature.
func (c *Checker) npmCallable(m *npmModule, ref *NPMRef, goName string, pos syntax.Pos, name string, params []*syntax.Param, result *syntax.TypeExpr, async bool, typeParams ...*syntax.TypeParam) *FuncInfo {
	if fi, ok := m.bound[goName]; ok {
		return fi
	}
	if len(typeParams) > 0 {
		return c.npmTemplate(m, ref, goName, pos, name, params, result, async, typeParams)
	}
	return c.npmInstance(m, ref, goName, pos, name, params, result, async, nil)
}

// npmInstance builds the FuncInfo of a wrapper, with type parameters bound
// by typeArgs.
func (c *Checker) npmInstance(m *npmModule, ref *NPMRef, goName string, pos syntax.Pos, name string, params []*syntax.Param, result *syntax.TypeExpr, async bool, typeArgs map[string]*Type) *FuncInfo {
	saved, savedPath, savedArgs := c.typeModule, c.path, c.typeArgs
	c.typeModule, c.path, c.typeArgs = m.decl.Name, m.path, classArgs(ref, typeArgs)
	defer func() { c.typeModule, c.path, c.typeArgs = saved, savedPath, savedArgs }()
	fi := &FuncInfo{Name: name, GoName: goName, Declare: true, NPM: ref, path: m.path, checked: true}
	m.bound[goName] = fi
	fi.Type = c.signature(pos, name, params, result, async, true)
	fi.Type.Throws = true // JavaScript can always throw
	if ref.Class != nil && !ref.New {
		// Methods and property reads take the object first.
		fi.Params = append(fi.Params, &Symbol{Name: "this", GoName: "this", Kind: SymParam, Type: &Type{Kind: KHandle, Class: ref.Class}})
	}
	for i, p := range params {
		if p.Name == "" {
			c.errorf(p.Pos, "GODE_SUBSET_001", "npm function parameters must be plain names")
		}
		pt := fi.Type.Params[i]
		markCallbacks(pt, map[*Struct]bool{})
		pt = c.npmOpaque(p.Pos, p.Name, pt, false)
		fi.Type.Params[i] = pt
		fi.Params = append(fi.Params, &Symbol{Name: p.Name, GoName: goLocal(p.Name), Kind: SymParam, Type: pt})
	}
	fi.Type.Result = c.npmOpaque(pos, "", fi.Type.Result, true)
	c.Info.NPMFuncs = append(c.Info.NPMFuncs, fi)
	return fi
}

// classArgs adds the type arguments of the class ref belongs to, as T of
// List<T> in its methods, to typeArgs, which win.
func classArgs(ref *NPMRef, typeArgs map[string]*Type) map[string]*Type {
	if ref == nil || ref.Class == nil || ref.Class.TypeArgs == nil {
		return typeArgs
	}
	out := map[string]*Type{}
	for k, v := range ref.Class.TypeArgs {
		out[k] = v
	}
	for k, v := range typeArgs {
		out[k] = v
	}
	return out
}

// npmObjectOf returns the callable view of `const x: { m(...): T }`.
func (c *Checker) npmObjectOf(m *npmModule, v *syntax.VarStmt, path []string) *npmObject {
	te := v.Type
	if te.Kind == syntax.TypeName {
		if td, ok := m.types[te.Name]; ok && td.Type != nil {
			te = td.Type
		}
	}
	if te.Kind != syntax.TypeObject {
		c.errorf(v.Pos, "GODE_SUBSET_001", "npm export %q must have an object type with methods; plain values are not supported yet", v.Name)
		return nil
	}
	return &npmObject{module: m, path: path, fields: te.Fields, methods: map[string][]*FuncInfo{}}
}

// npmMethod types obj.name(...).
func (c *Checker) npmMethod(e *syntax.CallExpr, obj *npmObject, name string, awaited bool) *Type {
	overloads, ok := obj.methods[name]
	if !ok {
		path := append(append([]string{}, obj.path...), name)
		for _, f := range obj.fields {
			if f.Name != name {
				continue
			}
			if f.Type == nil || f.Type.Kind != syntax.TypeFunc {
				c.errorf(e.Pos, "GODE_SUBSET_001", "%s is not a method; npm properties that are not methods are not supported yet", name)
				c.args(e.Args)
				return Invalid
			}
			i := len(overloads)
			overloads = append(overloads, c.npmCallable(obj.module, &NPMRef{Module: obj.module.decl.Name, Path: path}, npmGoName(obj.module, path, i), f.Pos, name, f.Type.Params, f.Type.Result, false, f.Type.TypeParams...))
		}
		obj.methods[name] = overloads
	}
	if len(overloads) == 0 {
		c.errorf(e.Pos, "GODE_TYPE_002", "module %q declares no method %s", obj.module.decl.Name, name)
		c.args(e.Args)
		return Invalid
	}
	fi := c.pickOverload(e.Pos, name, e.Args, overloads)
	if fi == nil {
		c.args(e.Args)
		return Invalid
	}
	return c.userCall(e, fi, awaited)
}

// npmBoundary checks that values of type t can cross between Go and
// JavaScript: primitives, and arrays, records and objects of them.
func (c *Checker) npmBoundary(pos syntax.Pos, t *Type, result bool) {
	if !c.npmCrosses(pos, t, result) {
		c.errorf(pos, "GODE_SUBSET_001", "%s cannot be passed to or from an npm package yet; use primitives, arrays, records and plain objects", t)
	}
}

// npmOpaque is npmBoundary for a parameter or result of an npm function:
// data that cannot cross as a Go value, as a union of objects, crosses as
// an opaque JavaScript value, unknown, which it returns instead.
func (c *Checker) npmOpaque(pos syntax.Pos, name string, t *Type, result bool) *Type {
	if f := NonNull(t); f.Kind == KFunc {
		// A function stays one: a callback, or an error.
		c.npmBoundary(pos, t, result)
		return t
	}
	if !objectUnion(t) && c.npmCrosses(pos, t, result) {
		return t
	}
	what := "its result"
	if !result {
		what = "parameter " + name
	}
	c.warnf(pos, "GODE_BIND_005", "%s of an npm function, %s, is used as an opaque JavaScript value (unknown): gode cannot represent it as a Go value yet", what, t)
	return Unknown
}

// objectUnion reports whether t is a union of objects that no property
// tells apart. The package's functions give and take such values as
// opaque JavaScript values, unknown, so that one a function returns can be
// passed to another. A union told apart, as { ok: true, data } | { ok:
// false, error }, crosses as a Go value of its member.
func objectUnion(t *Type) bool {
	t = NonNull(t)
	if t.Kind != KOneOf || len(t.Members) == 0 {
		return false
	}
	for _, m := range t.Members {
		if m.Kind != KStruct {
			return false
		}
	}
	// One a property tells apart crosses as a Go value.
	return Discriminant(t) == ""
}

// npmCrosses reports whether values of type t can cross as Go values;
// callbacks that cannot are reported here.
func (c *Checker) npmCrosses(pos syntax.Pos, t *Type, result bool) bool {
	var ok func(t *Type, seen map[*Struct]bool) bool
	top := func(t *Type) bool {
		// A JavaScript object crosses as itself, not inside data.
		if t.Kind == KNullable {
			t = t.Elem
		}
		return t.Kind == KHandle
	}
	if f := NonNull(t); f.Kind == KFunc && !result {
		// A callback: JavaScript sends its arguments and gets its result.
		fn := f.Func
		if fn.Async {
			c.errorf(pos, "GODE_SUBSET_001", "async callbacks cannot be passed to npm packages yet")
			return true
		}
		for _, p := range fn.Params {
			if NonNull(p).Kind == KFunc {
				c.errorf(pos, "GODE_SUBSET_001", "callbacks that take functions cannot be passed to npm packages yet")
				return true
			}
			c.npmBoundary(pos, p, true)
		}
		if fn.Result.Kind != KVoid {
			if NonNull(fn.Result).Kind == KFunc {
				c.errorf(pos, "GODE_SUBSET_001", "callbacks that return functions cannot be passed to npm packages yet")
				return true
			}
			c.npmBoundary(pos, fn.Result, false)
		}
		return true
	}
	depth := 0
	ok = func(t *Type, seen map[*Struct]bool) bool {
		if t.Kind == KStruct || t.Kind == KArray || t.Kind == KRecord || t.Kind == KTuple {
			depth++
			defer func() { depth-- }()
		}
		switch t.Kind {
		case KNumber, KString, KBool, KUnknown, KInvalid, KDate:
			return true
		case KNull:
			// An options parameter whose type defaults to undefined.
			return !result
		case KVoid:
			return result
		case KNullable, KArray, KRecord:
			return ok(t.Elem, seen)
		case KTuple:
			for _, m := range t.Members {
				if !ok(m, seen) {
					return false
				}
			}
			return true
		case KOneOf:
			if IsObjectUnion(t) && Discriminant(t) != "" && (!result || depth == 0) {
				// Objects told apart by a property: JavaScript's value is
				// the member its property names. Read back, it is one
				// the package returns, not one inside its data.
				depth++
				defer func() { depth-- }()
				for _, m := range t.Members {
					if !ok(m, seen) {
						return false
					}
				}
				return true
			}
			// One of several types, which the program sends: JavaScript's
			// value could not be told apart.
			if result {
				return false
			}
			for _, m := range t.Members {
				switch {
				case m.Kind == KFunc:
					c.npmBoundary(pos, m, false)
				case m.Kind == KHandle:
					// A JavaScript object crosses as itself.
				case !ok(m, seen):
					return false
				}
			}
			return true
		case KStruct:
			if seen[t.Struct] {
				return true
			}
			seen[t.Struct] = true
			for _, f := range t.Struct.Fields {
				if oneOf := NonNull(f.Type); oneOf.Kind == KOneOf && !IsObjectUnion(oneOf) {
					// A function or another value; read back, it is left
					// out.
					for _, m := range oneOf.Members {
						if m.Kind == KFunc {
							if !result {
								c.npmBoundary(pos, m, false)
							}
						} else if !ok(m, seen) {
							return false
						}
					}
					continue
				}
				if fn := NonNull(f.Type); fn.Kind == KFunc && fn.Func.NPMCallback {
					// A callback in an options object; read back, it is
					// left out.
					if !result {
						c.npmBoundary(pos, f.Type, false)
					}
					continue
				}
				if !ok(f.Type, seen) {
					return false
				}
			}
			return true
		}
		return false
	}
	return top(t) || ok(t, map[*Struct]bool{})
}

// pickOverload chooses, of an npm function's overloads, the first that
// takes the arguments: their number, and the shape of literals, arrows and
// names among them. Failing that, the first that takes their number.
func (c *Checker) pickOverload(pos syntax.Pos, name string, args []syntax.Expr, overloads []*FuncInfo) *FuncInfo {
	n := len(args)
	var byCount *FuncInfo
	for _, fi := range overloads {
		if requiredArgs(fi.Type) > n || n > len(fi.Type.Params) {
			continue
		}
		if byCount == nil {
			byCount = fi
		}
		fits := true
		for i, a := range args {
			fits = fits && c.shapeFits(a, c.shapeParam(fi, i))
		}
		if fits {
			return fi
		}
	}
	if byCount != nil {
		return byCount
	}
	var counts []string
	for _, fi := range overloads {
		counts = append(counts, strconv.Itoa(len(fi.Type.Params)))
	}
	c.errorf(pos, "GODE_TYPE_002", "no overload of %s takes %d argument(s) (they take %s)", name, n, strings.Join(counts, ", "))
	return nil
}

// shapeParam is the type parameter i of fi has for picking an overload: a
// type parameter is its constraint, as T of chain<T extends null |
// undefined>(value: T), which an array does not fit.
func (c *Checker) shapeParam(fi *FuncInfo, i int) *Type {
	t := fi.Type.Params[i]
	g := fi.generic
	if g == nil || i >= len(g.params) || g.params[i].Type == nil || !g.params[i].Type.TypeVar {
		return t
	}
	for _, tp := range g.typeParams {
		if tp.Name != g.params[i].Type.Name || tp.Constraint == nil {
			continue
		}
		if k := tp.Constraint; k.Kind == syntax.TypeName && k.Name == "keyof" {
			return String // K extends keyof T: a property name
		}
		if mentionsTypeVar(tp.Constraint) {
			continue
		}
		mark := len(c.diags)
		var ct *Type
		c.inModule(g.module, map[string]*Type{}, func() { ct = c.resolveType(tp.Constraint) })
		c.diags = c.diags[:mark]
		if ct.Kind != KInvalid {
			return ct
		}
		if tp.Constraint.Kind == syntax.TypeFunc {
			return &Type{Kind: KFunc, Func: &Func{Result: Unknown}} // a function of any shape
		}
	}
	return t
}

// mentionsTypeVar reports whether t refers to a type parameter.
func mentionsTypeVar(t *syntax.TypeExpr) bool {
	if t == nil {
		return false
	}
	if t.TypeVar || t.Kind == syntax.TypeName && t.Name == "keyof" {
		return true
	}
	if mentionsTypeVar(t.Elem) || slices.ContainsFunc(t.Args, mentionsTypeVar) || slices.ContainsFunc(t.Members, mentionsTypeVar) {
		return true
	}
	for _, p := range t.Params {
		if mentionsTypeVar(p.Type) {
			return true
		}
	}
	return false
}

// shapeFits reports whether argument a may have type t, judging by what it
// is without checking it: a literal, an arrow or a typed name.
func (c *Checker) shapeFits(a syntax.Expr, t *Type) bool {
	if t.Kind == KUnknown || t.Kind == KInvalid {
		return true
	}
	if _, ok := a.(*syntax.NullLit); ok {
		return t.Kind == KNullable
	}
	t = NonNull(t)
	if t.Kind == KOneOf {
		for _, m := range t.Members {
			if c.shapeFits(a, m) {
				return true
			}
		}
		return false
	}
	switch a := a.(type) {
	case *syntax.ArrowFunc:
		if t.Kind != KFunc || len(a.Params) > len(t.Func.Params) {
			return false
		}
		if t.Func.Guard != nil {
			// A type guard parameter takes only a guard: (x): x is S =>
			// ..., or a function that is one, as isString.
			if a.Ref != nil {
				sym := c.scope.lookup(a.Ref.Name)
				return sym != nil && sym.Func != nil && sym.Func.Type.Guard != nil
			}
			return a.Result != nil && a.Result.Kind == syntax.TypePredicate
		}
		return true
	case *syntax.ArrayLit:
		return t.Kind == KArray
	case *syntax.ObjectLit:
		return t.Kind == KStruct || t.Kind == KRecord
	case *syntax.StringLit, *syntax.TemplateLit:
		return t.Kind == KString
	case *syntax.NumberLit:
		return t.Kind == KNumber
	case *syntax.BoolLit:
		return t.Kind == KBool
	case *syntax.Ident:
		if sym := c.scope.lookup(a.Name); sym != nil && sym.Type != nil && sym.Kind != SymFunc {
			return shapeCompatible(sym.Type, t)
		}
		if sym := c.scope.lookup(a.Name); sym != nil && sym.Kind == SymFunc {
			return t.Kind == KFunc
		}
	}
	return true
}

// classMembers builds the methods, property reads and constructors of a
// JavaScript class once.
func (c *Checker) classMembers(cls *JSClass) *npmModule {
	m := c.modules[cls.Module]
	if cls.methods != nil {
		return m
	}
	cls.methods, cls.getters = map[string][]*FuncInfo{}, map[string]*FuncInfo{}
	base := "npm" + strings.TrimPrefix(cls.GoName, "Npm")
	counts := map[string]int{}
	generic := len(cls.decl.TypeParams) > 0
	if generic && cls.TypeArgs == nil {
		// The generic class only constructs instances, inferring its
		// type parameters from the constructor's arguments.
		var self []*syntax.TypeExpr
		for _, tp := range cls.decl.TypeParams {
			self = append(self, &syntax.TypeExpr{Pos: cls.decl.Pos, Kind: syntax.TypeName, Name: tp.Name, TypeVar: true})
		}
		for i, ctor := range cls.decl.Ctors {
			ref := &NPMRef{Module: cls.Module, Class: cls, New: true}
			result := &syntax.TypeExpr{Pos: ctor.Pos, Kind: syntax.TypeName, Name: cls.decl.Name, Args: self}
			cls.ctors = append(cls.ctors, c.npmCallable(m, ref, overloadName("npmNew"+strings.TrimPrefix(cls.GoName, "Npm"), i), ctor.Pos, "new "+cls.Name, ctor.Params, result, false, cls.decl.TypeParams...))
		}
		return m
	}
	for _, f := range cls.decl.Type.Fields {
		if f.Type == nil || f.Type.Kind != syntax.TypeFunc {
			continue
		}
		i := counts[f.Name]
		counts[f.Name]++
		ref := &NPMRef{Module: cls.Module, Class: cls, Member: f.Name}
		// A method whose values cannot cross, as lodash's chain().functions()
		// returning Record<string, () => unknown>, is left out: an error
		// only if the program calls it.
		mark, funcs := len(c.diags), len(c.Info.NPMFuncs)
		fi := c.npmCallable(m, ref, overloadName(base+names.Exported(npmIdent(f.Name)), i), f.Pos, f.Name, f.Type.Params, f.Type.Result, false, f.Type.TypeParams...)
		if len(c.diags) > mark {
			if cls.unusable == nil {
				cls.unusable = map[string]string{}
			}
			if _, ok := cls.unusable[f.Name]; !ok {
				cls.unusable[f.Name] = c.diags[mark].Message
			}
			c.diags = c.diags[:mark]
			c.Info.NPMFuncs = c.Info.NPMFuncs[:funcs]
			continue
		}
		cls.methods[f.Name] = append(cls.methods[f.Name], fi)
	}
	for i, ctor := range cls.decl.Ctors {
		if generic {
			break // an instance is constructed through its generic class
		}
		ref := &NPMRef{Module: cls.Module, Class: cls, New: true}
		result := &syntax.TypeExpr{Pos: ctor.Pos, Kind: syntax.TypeName, Name: cls.decl.Name}
		cls.ctors = append(cls.ctors, c.npmCallable(m, ref, overloadName("npmNew"+strings.TrimPrefix(cls.GoName, "Npm"), i), ctor.Pos, "new "+cls.Name, ctor.Params, result, false))
	}
	return m
}

// handleMethod types x.name(...) on a JavaScript object.
func (c *Checker) handleMethod(e *syntax.CallExpr, cls *JSClass, name string, awaited bool) *Type {
	c.classMembers(cls)
	overloads := cls.methods[name]
	if len(overloads) == 0 {
		c.errorf(e.Pos, "GODE_TYPE_002", "%s has no method %s%s", cls.Name, name, c.skippedWhy(cls, name))
		c.args(e.Args)
		return Invalid
	}
	fi := c.pickOverload(e.Pos, cls.Name+"."+name, e.Args, overloads)
	if fi == nil {
		c.args(e.Args)
		return Invalid
	}
	return c.userCall(e, fi, awaited)
}

func (c *Checker) skippedWhy(cls *JSClass, name string) string {
	if why, ok := cls.decl.Skipped[name]; ok {
		return " gode can use (" + why + ")"
	}
	if why, ok := cls.unusable[name]; ok {
		return " gode can use (" + why + ")"
	}
	return ""
}

// handleProperty types x.name, a property read of a JavaScript object.
func (c *Checker) handleProperty(e *syntax.MemberExpr, cls *JSClass) *Type {
	m := c.classMembers(cls)
	if len(cls.methods[e.Name]) > 0 {
		c.errorf(e.Pos, "GODE_SUBSET_001", "method %s of %s must be called", e.Name, cls.Name)
		return Invalid
	}
	fi, ok := cls.getters[e.Name]
	if !ok {
		for _, f := range cls.decl.Type.Fields {
			if f.Name == e.Name && f.Type != nil {
				ref := &NPMRef{Module: cls.Module, Class: cls, Member: f.Name, Getter: true}
				result := f.Type
				if f.Optional {
					result = &syntax.TypeExpr{Pos: f.Pos, Kind: syntax.TypeUnion, Members: []*syntax.TypeExpr{f.Type, {Pos: f.Pos, Kind: syntax.TypeName, Name: "undefined"}}}
				}
				fi = c.npmCallable(m, ref, "npm"+strings.TrimPrefix(cls.GoName, "Npm")+"Get"+names.Exported(npmIdent(f.Name)), f.Pos, f.Name, nil, result, false)
				break
			}
		}
		cls.getters[e.Name] = fi
	}
	if fi == nil {
		c.errorf(e.Pos, "GODE_TYPE_002", "%s has no property %s%s", cls.Name, e.Name, c.skippedWhy(cls, e.Name))
		return Invalid
	}
	c.Info.Members[e] = &MemberInfo{Getter: fi}
	c.noteCall(e.Pos, fi)
	return fi.Type.Result
}

// newHandle types new C(...) of an npm class.
func (c *Checker) newHandle(e *syntax.NewExpr, sym *Symbol, expected *Type) *Type {
	cls := sym.Type.Class
	c.classMembers(cls)
	if len(e.TypeArgs) > 0 && len(cls.decl.TypeParams) == 0 {
		c.errorf(e.Pos, "GODE_TYPE_002", "%s takes no type arguments", cls.Name)
	}
	if len(cls.ctors) == 0 {
		c.errorf(e.Pos, "GODE_TYPE_002", "gode cannot call the constructor of %s", cls.Name)
		c.args(e.Args)
		return Invalid
	}
	fi := c.pickOverload(e.Pos, "new "+cls.Name, e.Args, cls.ctors)
	if fi == nil {
		c.args(e.Args)
		return Invalid
	}
	if fi.generic != nil {
		preset := c.explicitArgs(e.Pos, fi.generic, e.TypeArgs)
		if preset == nil && expected != nil {
			// const q: Queue<string> = new Queue()
			if x := NonNull(expected); x.Kind == KHandle && x.Class.decl == cls.decl && x.Class.TypeArgs != nil {
				preset = x.Class.TypeArgs
			}
		}
		inst, t := c.genericCall(e.Pos, e.Args, fi, preset)
		if inst == nil {
			return t
		}
		c.Info.News[e] = inst
		c.noteCall(e.Pos, inst)
		c.sendable(e.Args, inst)
		return t
	}
	c.Info.News[e] = fi
	c.noteCall(e.Pos, fi)
	c.argsFor(e.Pos, e.Args, fi.Type)
	c.sendable(e.Args, fi)
	return sym.Type
}

// callbackFits reports whether a value of type src can be passed where an
// npm package expects the callback dst: it may take fewer parameters, and
// its result is ignored when dst returns nothing.
func callbackFits(src, dst *Type) bool {
	if src.Kind == KInvalid {
		return true
	}
	if src.Kind == KNull {
		return dst.Kind == KNullable
	}
	want := NonNull(dst).Func
	src = NonNull(src)
	if src.Kind != KFunc || src.Func.Async || len(src.Func.Params) > len(want.Params) {
		return false
	}
	for i, p := range src.Func.Params {
		if !Identical(p, want.Params[i]) {
			return false
		}
	}
	if want.Result.Kind == KVoid {
		return true
	}
	return src.Func.Result != nil && Assignable(src.Func.Result, want.Result)
}

// markCallbacks marks the functions a parameter type holds, itself or as
// properties of objects, as callbacks the program gives a package.
func markCallbacks(t *Type, seen map[*Struct]bool) {
	t = NonNull(t)
	switch t.Kind {
	case KFunc:
		t.Func.NPMCallback = true
	case KArray:
		markCallbacks(t.Elem, seen)
	case KOneOf:
		for _, m := range t.Members {
			markCallbacks(m, seen)
		}
	case KStruct:
		if seen[t.Struct] {
			return
		}
		seen[t.Struct] = true
		for _, f := range t.Struct.Fields {
			markCallbacks(f.Type, seen)
		}
	}
}

// SetOnly reports whether a property of type t can be set but not read:
// a callback for a package, or a union with one.
func SetOnly(t *Type) bool {
	t = NonNull(t)
	return t.Kind == KFunc && t.Func.NPMCallback || t.Kind == KOneOf && !IsObjectUnion(t) && !IsMixedUnion(t)
}

// incomplete reports whether values of t hold an incomplete struct.
func incomplete(t *Type, seen map[*Struct]bool) bool {
	t = NonNull(t)
	switch t.Kind {
	case KArray, KRecord:
		return incomplete(t.Elem, seen)
	case KStruct:
		if t.Struct.Incomplete {
			return true
		}
		if seen[t.Struct] {
			return false
		}
		seen[t.Struct] = true
		for _, f := range t.Struct.Fields {
			if incomplete(f.Type, seen) {
				return true
			}
		}
	}
	return false
}

// sendable reports values of incomplete types passed back to a package:
// they lack properties the package set.
func (c *Checker) sendable(args []syntax.Expr, fi *FuncInfo) {
	if fi.NPM == nil {
		return
	}
	for i, a := range args {
		if i >= len(fi.Type.Params) {
			break
		}
		if _, lit := a.(*syntax.ObjectLit); lit {
			continue // checked as it is built
		}
		if p := fi.Type.Params[i]; incomplete(p, map[*Struct]bool{}) {
			c.errorf(a.ExprPos(), "GODE_SUBSET_001", "%s came from the package without properties gode cannot represent, so it cannot be passed back", p)
		}
	}
}

// HasCallbacks reports whether values of a struct or array type hold
// callbacks, in their properties or in those of objects inside them.
func HasCallbacks(t *Type) bool {
	return hasCallbacks(NonNull(t), map[*Struct]bool{})
}

func hasCallbacks(t *Type, seen map[*Struct]bool) bool {
	if t.Kind == KArray {
		return hasCallbacks(NonNull(t.Elem), seen)
	}
	if t.Kind == KOneOf || t.Kind == KDate {
		// A Date crosses as a JavaScript Date, which JSON would make a
		// string.
		return true
	}
	if t.Kind != KStruct || seen[t.Struct] {
		return false
	}
	seen[t.Struct] = true
	for _, f := range t.Struct.Fields {
		ft := NonNull(f.Type)
		if ft.Kind == KFunc && ft.Func.NPMCallback || hasCallbacks(ft, seen) {
			return true
		}
	}
	return false
}

// shapeCompatible is Assignable where unknown, as in the type of a generic
// template, takes anything.
func shapeCompatible(src, dst *Type) bool {
	switch {
	case src.Kind == KInvalid || dst.Kind == KUnknown || dst.Kind == KInvalid:
		return true
	case dst.Kind == KNullable:
		return src.Kind == KNull || shapeCompatible(NonNull(src), dst.Elem)
	case (dst.Kind == KArray || dst.Kind == KRecord) && src.Kind == dst.Kind:
		return shapeCompatible(src.Elem, dst.Elem)
	case dst.Kind == KFunc:
		return src.Kind == KFunc
	}
	return Assignable(src, dst)
}
