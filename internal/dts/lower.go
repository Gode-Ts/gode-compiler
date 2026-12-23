package dts

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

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

// binding is what a type parameter (or this) stands for: a type already
// lowered, or one to lower in the scope it was written in.
type binding struct {
	done  *syntax.TypeExpr
	raw   *syntax.TypeExpr
	scope *fileScope
}

type substs map[string]*binding

func (s substs) with(name string, b *binding) substs {
	out := substs{}
	for k, v := range s {
		out[k] = v
	}
	out[name] = b
	return out
}

func lowered(t *syntax.TypeExpr) *binding { return &binding{done: t} }

// export adds the export name, referring to e, to the module.
func (l *loader) export(name string, e *entity) error {
	l.opaqueWhy = nil
	defer func() {
		if len(l.opaqueWhy) > 0 {
			if l.out.Opaque == nil {
				l.out.Opaque = map[string]string{}
			}
			l.out.Opaque[name] = strings.Join(slices.Compact(l.opaqueWhy), "; ")
		}
	}()
	if l.component(e) {
		// A React component: a value a Next.js app renders in the
		// browser, which the program does not call.
		if l.out.Components == nil {
			l.out.Components = map[string]bool{}
		}
		l.out.Components[name] = true
		l.out.Consts = append(l.out.Consts, &syntax.VarStmt{Const: true, Name: name, Exported: true, Type: named("unknown")})
		l.out.ExportedConsts[name] = true
		if name == "default" {
			l.out.Default = "default"
		}
		return nil
	}
	// A class merged with a namespace is still the class: the namespace
	// holds types its members use, as LRUCache.Options.
	isClass := e.typ != nil && e.typ.Kind == syntax.DeclType && e.typ.TypeDecl != nil && e.typ.TypeDecl.Class
	if e.typ != nil && len(e.funcs) == 0 && e.vars == nil && (e.ns == nil || isClass) {
		d := e.typ
		if d.Kind != syntax.DeclType || d.Err != "" {
			return errors.New(reason(d))
		}
		want := name
		if name == "default" {
			if !d.TypeDecl.Class {
				return errors.New("the default export is a type")
			}
			want = d.Name
		}
		lower := l.typeName
		if needsArgs(d.TypeDecl) {
			lower = func(d *syntax.Decl, s *fileScope, want string, _ []*syntax.TypeExpr) (string, error) {
				return l.genericDecl(d, s, want)
			}
		}
		typeName, err := lower(d, e.scope, want, nil)
		if err != nil {
			if d.TypeDecl.Class || l.taken[want] {
				return err
			}
			// A type gode cannot represent, as a generic union of
			// objects: an opaque JavaScript value, unknown.
			l.taken[want] = true
			l.out.Types = append(l.out.Types, &syntax.TypeDecl{Pos: d.TypeDecl.Pos, Name: want, Exported: true, Type: named("unknown")})
			l.opaqueWhy = append(l.opaqueWhy, err.Error())
			return nil
		}
		if d.TypeDecl.Class {
			// An exported class is also a value: its constructor.
			l.out.Classes[name] = typeName
			if name == "default" {
				l.out.Default = "default"
			}
			l.statics(name, d.TypeDecl, e.scope)
		}
		return nil
	}
	v, err := l.value(name, e, 0)
	var dataType *syntax.TypeExpr
	if err != nil && !l.funcTyped(e) {
		dataType = l.dataConst(e)
	}
	if err != nil && l.funcTyped(e) {
		// A function gode cannot call, as a plugin, dayjs's PluginFunc:
		// a value the program gives other packages, as unknown.
		v, err = &syntax.VarStmt{Const: true, Type: named("unknown")}, nil
	} else if dataType != nil {
		// A const of data, as const empty: Result<JsonObject>: read as
		// its type.
		if l.out.Data == nil {
			l.out.Data = map[string]bool{}
		}
		l.out.Data[name] = true
		v, err = &syntax.VarStmt{Const: true, Type: dataType}, nil
	} else if err != nil && e.vars != nil && e.vars.Err == "" && len(e.funcs) == 0 {
		// A const of a type gode cannot represent: an opaque value.
		l.opaqueWhy = append(l.opaqueWhy, err.Error())
		v, err = &syntax.VarStmt{Const: true, Type: named("unknown")}, nil
	}
	if err != nil {
		return err
	}
	if name == "default" {
		l.out.Default = "default"
	}
	switch v := v.(type) {
	case []*syntax.FuncDecl:
		for _, fd := range v {
			fd.Name, fd.Exported = name, true
			l.out.Funcs = append(l.out.Funcs, fd)
		}
		if e.ns != nil {
			// dayjs and dayjs.extend: the function's namespace, whose
			// functions the program calls on it.
			if ns, err := l.value(name, &entity{ns: e.ns, scope: e.scope}, 1); err == nil {
				if obj, ok := ns.(*syntax.VarStmt); ok {
					obj.Name = name
					if l.out.Namespaces == nil {
						l.out.Namespaces = map[string]*syntax.VarStmt{}
					}
					l.out.Namespaces[name] = obj
				}
			}
		}
	case *syntax.VarStmt:
		v.Name, v.Exported = name, true
		l.out.Consts = append(l.out.Consts, v)
		l.out.ExportedConsts[name] = true
	}
	return nil
}

// componentTypes are React's types of components.
var componentTypes = map[string]bool{"FC": true, "FunctionComponent": true, "VFC": true, "ComponentType": true,
	"ForwardRefExoticComponent": true, "MemoExoticComponent": true, "NamedExoticComponent": true,
	"ExoticComponent": true, "LazyExoticComponent": true, "ComponentClass": true}

// component reports whether e is a React component: a const of one of
// React's types of components, also through aliases (LucideIcon), or of
// one and more (FC<P> & { displayName: string }).
func (l *loader) component(e *entity) bool {
	if e == nil || e.vars == nil || e.vars.Type == nil || len(e.funcs) > 0 {
		return false
	}
	return l.componentType(e.vars.Type, e.scope, 0)
}

func (l *loader) componentType(t *syntax.TypeExpr, s *fileScope, depth int) bool {
	if t == nil || depth > 6 {
		return false
	}
	switch t.Kind {
	case syntax.TypeIntersection:
		for _, m := range t.Members {
			if l.componentType(m, s, depth+1) {
				return true
			}
		}
		return false
	case syntax.TypeName:
		base := t.Name
		if i := strings.LastIndex(base, "."); i >= 0 {
			base = base[i+1:]
		}
		if componentTypes[base] {
			return true
		}
		if strings.Contains(t.Name, ".") {
			return false
		}
		if e := l.lookup(s, t.Name); e != nil && e.typ != nil && e.typ.TypeDecl != nil && !e.typ.TypeDecl.Class {
			return l.componentType(e.typ.TypeDecl.Type, e.scope, depth+1)
		}
	}
	return false
}

func reason(d *syntax.Decl) string {
	if d.Err != "" {
		return d.Err
	}
	return "its declaration is not supported"
}

// value lowers a value export: a function's overloads, or an object whose
// methods can be called (a namespace, or a const of object type).
func (l *loader) value(name string, e *entity, depth int) (any, error) {
	if depth > 8 {
		return nil, errors.New("its type refers to itself")
	}
	if len(e.funcs) > 0 {
		return l.overloads(e.funcs, e.scope, nil)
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
			return l.overloads([]*syntax.FuncDecl{funcOf(name, t)}, e.scope, nil)
		case syntax.TypeName:
			if te := l.member(e.scope, t.Name); te != nil && te.typ != nil && te.typ.TypeDecl != nil {
				fields, err := l.members(te.typ.TypeDecl, te.scope, nil, 0)
				if err != nil {
					return nil, err
				}
				return l.object(fields)
			}
		case syntax.TypeObject:
			var fields []rawField
			for _, f := range t.Fields {
				fields = append(fields, rawField{f, e.scope, nil})
			}
			return l.object(fields)
		}
		return nil, errors.New("it is a value that is not a function or an object with methods")
	}
	if e.ns != nil || e.module != nil {
		s := e.ns
		if s == nil {
			s = e.module
		}
		exports := l.exports(s, map[*fileScope]bool{})
		names := make([]string, 0, len(exports))
		for n := range exports {
			names = append(names, n)
		}
		sort.Strings(names)
		var fields []*syntax.Field
		for _, n := range names {
			v, err := l.value(n, exports[n], depth+1)
			if err != nil {
				continue
			}
			if fds, ok := v.([]*syntax.FuncDecl); ok {
				for _, fd := range fds {
					fields = append(fields, &syntax.Field{Pos: fd.Pos, Name: n, Type: funcType(fd)})
				}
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

// funcTyped reports whether e is a const whose type is a function, or an
// alias of one.
func (l *loader) funcTyped(e *entity) bool {
	if e.vars == nil || e.vars.Type == nil {
		return false
	}
	t := e.vars.Type
	if t.Kind == syntax.TypeFunc {
		return true
	}
	if t.Kind == syntax.TypeName {
		if te := l.member(e.scope, t.Name); te != nil && te.typ != nil && te.typ.TypeDecl != nil && te.typ.TypeDecl.Type != nil {
			return te.typ.TypeDecl.Type.Kind == syntax.TypeFunc
		}
	}
	return false
}

// statics records the static methods of the exported class td, which
// the program calls on the class (RequiredText.create(input)), as the
// functions of an object named as the export. One gode cannot call is
// left out.
func (l *loader) statics(name string, td *syntax.TypeDecl, s *fileScope) {
	var fields []*syntax.Field
	for _, f := range td.Statics {
		if f.Type == nil || f.Type.Kind != syntax.TypeFunc {
			continue
		}
		fds, err := l.overloads([]*syntax.FuncDecl{funcOf(f.Name, f.Type)}, s, nil)
		if err != nil {
			continue
		}
		for _, fd := range fds {
			fields = append(fields, &syntax.Field{Pos: fd.Pos, Name: f.Name, Type: funcType(fd)})
		}
	}
	if len(fields) == 0 {
		return
	}
	if l.out.Namespaces == nil {
		l.out.Namespaces = map[string]*syntax.VarStmt{}
	}
	l.out.Namespaces[name] = &syntax.VarStmt{Name: name, Const: true, Type: &syntax.TypeExpr{Pos: td.Pos, Kind: syntax.TypeObject, Fields: fields}}
}

func funcOf(name string, t *syntax.TypeExpr) *syntax.FuncDecl {
	return &syntax.FuncDecl{Pos: t.Pos, Name: name, Declare: true, Params: t.Params, Result: t.Result, TypeParams: t.TypeParams}
}

// funcType is the type of a lowered function, as a method field.
func funcType(fd *syntax.FuncDecl) *syntax.TypeExpr {
	return &syntax.TypeExpr{Pos: fd.Pos, Kind: syntax.TypeFunc, Params: fd.Params, Result: fd.Result, TypeParams: fd.TypeParams}
}

// rawField is a member as written, with where to read its types.
type rawField struct {
	f      *syntax.Field
	scope  *fileScope
	substs substs
}

// object lowers the methods of an object; other properties are left out.
func (l *loader) object(fields []rawField) (any, error) {
	var out []*syntax.Field
	for _, rf := range fields {
		f := rf.f
		if f.Type == nil || f.Type.Kind != syntax.TypeFunc {
			continue
		}
		fds, err := l.overloads([]*syntax.FuncDecl{funcOf(f.Name, f.Type)}, rf.scope, rf.substs)
		if err != nil {
			continue
		}
		for _, fd := range fds {
			out = append(out, &syntax.Field{Pos: f.Pos, Name: f.Name, Optional: f.Optional, Type: funcType(fd)})
		}
	}
	if len(out) == 0 {
		return nil, errors.New("it has no methods gode can call")
	}
	return &syntax.VarStmt{Const: true, Type: &syntax.TypeExpr{Kind: syntax.TypeObject, Fields: out}}, nil
}

// overloads lowers every overload gode can represent, without duplicates,
// in order. It fails only when none can be.
func (l *loader) overloads(funcs []*syntax.FuncDecl, s *fileScope, sub substs) ([]*syntax.FuncDecl, error) {
	var out []*syntax.FuncDecl
	var first error
	seen := map[string]bool{}
	for _, fd := range funcs {
		lf, err := l.function(fd, s, sub)
		if err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		key := signatureKey(lf)
		if !seen[key] {
			seen[key] = true
			out = append(out, lf)
		}
	}
	if len(out) == 0 && !l.opaque {
		// No overload can be represented: take what gode cannot
		// represent, in parameters and results, as opaque JavaScript
		// values (unknown), which the program passes back to packages,
		// serializes or narrows.
		l.opaque = true
		mark := len(l.opaqueWhy)
		out, _ = l.overloads(funcs, s, sub)
		l.opaque = false
		if len(out) == 0 {
			l.opaqueWhy = l.opaqueWhy[:mark]
		}
	}
	if len(out) == 0 {
		return nil, first
	}
	return out, nil
}

func signatureKey(fd *syntax.FuncDecl) string {
	var b strings.Builder
	for _, p := range fd.Params {
		b.WriteString(p.Name)
		if p.Optional {
			b.WriteString("?")
		}
		b.WriteString(":" + typeKey(p.Type) + ",")
	}
	return b.String() + "=>" + typeKey(fd.Result)
}

// function lowers a signature. Type parameters become their defaults or
// constraints, and trailing optional parameters gode cannot represent are
// left out.
func (l *loader) function(fd *syntax.FuncDecl, s *fileScope, outer substs) (*syntax.FuncDecl, error) {
	fixed := func(sub substs, tp *syntax.TypeParam) substs {
		switch {
		case tp.Default != nil:
			return sub.with(tp.Name, &binding{raw: tp.Default, scope: s})
		case tp.Constraint != nil:
			return sub.with(tp.Name, &binding{raw: tp.Constraint, scope: s})
		}
		return sub.with(tp.Name, lowered(named("unknown")))
	}
	// Type parameters that parameters mention are kept, for each call to
	// infer from its arguments; if the signature cannot be lowered with
	// them, or for the others, they become their defaults or constraints.
	// So are those only the result mentions, as T of parse<T = any>(text:
	// string): T, which a call names (parse<Config>(text)) or leaves to
	// its default.
	var kept []*syntax.TypeParam
	for _, tp := range fd.TypeParams {
		if mentionsParams(fd.Params, tp.Name) || mentions(fd.Result, tp.Name) {
			kept = append(kept, tp)
		}
	}
	if len(kept) > 0 {
		sub := outer
		for _, tp := range fd.TypeParams {
			if containsParam(kept, tp) {
				sub = sub.with(tp.Name, lowered(&syntax.TypeExpr{Kind: syntax.TypeName, Name: tp.Name, TypeVar: true}))
			} else {
				sub = fixed(sub, tp)
			}
		}
		if out, err := l.signature(fd, s, sub); err == nil {
			for _, tp := range kept {
				lp := &syntax.TypeParam{Name: tp.Name}
				if tp.Default != nil {
					lp.Default, _ = l.lowerType(tp.Default, s, outer, data)
				}
				if tp.Constraint != nil {
					// K extends keyof T refers to T, which calls infer.
					lp.Constraint, _ = l.lowerType(tp.Constraint, s, sub, data)
					if lp.Constraint == nil && tp.Constraint.Kind == syntax.TypeFunc {
						// T extends (...args: any[]) => any: a function,
						// which picking an overload tells from data.
						lp.Constraint = &syntax.TypeExpr{Pos: tp.Constraint.Pos, Kind: syntax.TypeFunc, Result: named("unknown")}
					}
				}
				out.TypeParams = append(out.TypeParams, lp)
			}
			return out, nil
		}
	}
	sub := outer
	for _, tp := range fd.TypeParams {
		sub = fixed(sub, tp)
	}
	return l.signature(fd, s, sub)
}

func containsParam(list []*syntax.TypeParam, tp *syntax.TypeParam) bool {
	for _, x := range list {
		if x == tp {
			return true
		}
	}
	return false
}

// mentionsParams reports whether the type name appears in the parameters.
func mentionsParams(params []*syntax.Param, name string) bool {
	for _, p := range params {
		if p.Name != "this" && mentions(p.Type, name) {
			return true
		}
	}
	return false
}

func mentions(t *syntax.TypeExpr, name string) bool {
	if t == nil {
		return false
	}
	if t.Kind == syntax.TypeName && t.Name == name {
		return true
	}
	if mentions(t.Elem, name) || mentions(t.Result, name) || mentionsParams(t.Params, name) {
		return true
	}
	for _, x := range t.Args {
		if mentions(x, name) {
			return true
		}
	}
	for _, x := range t.Members {
		if mentions(x, name) {
			return true
		}
	}
	for _, f := range t.Fields {
		if mentions(f.Type, name) {
			return true
		}
	}
	return false
}

// containsTypeVar reports whether a lowered type refers to a kept type
// parameter.
func containsTypeVar(t *syntax.TypeExpr) bool {
	if t == nil {
		return false
	}
	if t.TypeVar {
		return true
	}
	if containsTypeVar(t.Elem) || containsTypeVar(t.Result) {
		return true
	}
	for _, p := range t.Params {
		if containsTypeVar(p.Type) {
			return true
		}
	}
	for _, x := range append(append([]*syntax.TypeExpr{}, t.Args...), t.Members...) {
		if containsTypeVar(x) {
			return true
		}
	}
	for _, f := range t.Fields {
		if containsTypeVar(f.Type) {
			return true
		}
	}
	return false
}

// signature lowers a signature with its type parameters bound by sub.
func (l *loader) signature(fd *syntax.FuncDecl, s *fileScope, sub substs) (*syntax.FuncDecl, error) {
	out := &syntax.FuncDecl{Pos: fd.Pos, Name: fd.Name, Declare: true}
	params := fd.Params
	if len(params) > 0 && params[0].Name == "this" {
		params = params[1:] // the type of this, not a parameter
	}
	if n := len(params); n > 0 && params[n-1].Rest {
		// ...items: T[] takes up to restArgs arguments of type T.
		rest := params[n-1]
		elem := restElem(rest.Type)
		params = params[: n-1 : n-1]
		if elem != nil {
			for i := 0; i < restArgs; i++ {
				name := rest.Name
				if i > 0 {
					name = fmt.Sprintf("%s%d", rest.Name, i+1)
				}
				params = append(params, &syntax.Param{Pos: rest.Pos, Name: name, Type: elem, Optional: true})
			}
		}
	}
	for i, p := range params {
		var t *syntax.TypeExpr
		var err error
		if p.Type == nil {
			err = fmt.Errorf("parameter %s has no type", p.Name)
		} else {
			// A parameter, like a property, may be a callback.
			t, err = l.lowerAt(paramFunc, p.Type, s, sub, param)
		}
		if err == nil && isNullish(t) {
			err = fmt.Errorf("parameter %s is always undefined", p.Name)
		}
		if err != nil {
			if p.Optional && allOptional(params[i:]) {
				break
			}
			if !l.opaque || p.Type == nil || p.Type.Kind == syntax.TypeFunc {
				return nil, fmt.Errorf("parameter %s: %v", p.Name, err)
			}
			l.opaqueWhy = append(l.opaqueWhy, fmt.Sprintf("parameter %s: %v", p.Name, err))
			t = named("unknown")
		}
		out.Params = append(out.Params, &syntax.Param{Pos: p.Pos, Name: p.Name, Type: t, Optional: p.Optional})
	}
	if fd.Result == nil {
		if !l.opaque {
			return nil, errors.New("it has no return type")
		}
		// A function of a package's TypeScript sources whose result
		// TypeScript infers from its body: an opaque value.
		l.opaqueWhy = append(l.opaqueWhy, "it has no return type")
		out.Result = named("unknown")
		return out, nil
	}
	if fd.Result.Kind == syntax.TypeName && fd.Result.Name == "never" {
		// It always throws.
		out.Result = named("void")
		return out, nil
	}
	res, err := l.lowerType(fd.Result, s, sub, result)
	if err != nil && l.opaque {
		l.opaqueWhy = append(l.opaqueWhy, fmt.Sprintf("its result: %v", err))
		res, err = named("unknown"), nil
	}
	if err != nil {
		return nil, fmt.Errorf("its result: %v", err)
	}
	out.Result = res
	return out, nil
}

// restArgs is how many arguments gode passes for a rest parameter.
const restArgs = 4

func restElem(t *syntax.TypeExpr) *syntax.TypeExpr {
	switch {
	case t == nil:
		return nil
	case t.Kind == syntax.TypeArray:
		return t.Elem
	case t.Kind == syntax.TypeName && (t.Name == "Array" || t.Name == "ReadonlyArray") && len(t.Args) == 1:
		return t.Args[0]
	}
	return nil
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

func named(name string, args ...*syntax.TypeExpr) *syntax.TypeExpr {
	return &syntax.TypeExpr{Kind: syntax.TypeName, Name: name, Args: args}
}

// lowerType rewrites a type of the package into the module's own terms.
func (l *loader) lowerType(t *syntax.TypeExpr, s *fileScope, sub substs, m mode) (*syntax.TypeExpr, error) {
	if t == nil {
		return nil, errors.New("missing type")
	}
	inner := m
	if m == result {
		inner = data
	}
	switch t.Kind {
	case syntax.TypePredicate:
		// x is T: a boolean that narrows x where it is true. this is T,
		// or a T gode cannot represent, is only a boolean.
		if t.Name != "this" {
			saved := l.funcField
			l.funcField = noFunc
			elem, err := l.lowerType(t.Elem, s, sub, data)
			l.funcField = saved
			if err == nil {
				return &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypePredicate, Name: t.Name, Elem: elem}, nil
			}
		}
		return &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeName, Name: "boolean"}, nil
	case syntax.TypeName:
		if t.Name == "infer" && len(t.Args) == 1 {
			// infer U in a conditional type's extends: bound by the
			// checker as it matches the type.
			return &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeName, Name: t.Args[0].Name, TypeVar: true}, nil
		}
		if b, ok := sub[t.Name]; ok && len(t.Args) == 0 {
			if b.done != nil {
				return b.done, nil
			}
			return l.lowerType(b.raw, b.scope, nil, m)
		}
		// args lowers the type arguments. Those of a generic type are
		// inside it, where a function is not a callback; an alias is
		// expanded in place, and its arguments keep the position.
		args := func(mode mode, alias bool) ([]*syntax.TypeExpr, error) {
			saved := l.funcField
			if !alias {
				l.funcField = noFunc
			}
			defer func() { l.funcField = saved }()
			out := make([]*syntax.TypeExpr, len(t.Args))
			for i, a := range t.Args {
				la, err := l.lowerType(a, s, sub, mode)
				if err != nil {
					return nil, err
				}
				out[i] = la
			}
			return out, nil
		}
		switch t.Name {
		case "string", "number", "boolean", "void", "null", "undefined", "unknown", "Date":
			return t, nil
		case "any":
			// Values cross as JSON; the program narrows them like unknown.
			return named("unknown"), nil
		case "this":
			return nil, errors.New("this outside a class is not supported")
		case "object", "Object", "Function", "never", "symbol", "bigint":
			return nil, fmt.Errorf("type %s is not supported", t.Name)
		case "Readonly", "NoInfer", "Awaited":
			if len(t.Args) == 1 {
				return l.lowerType(t.Args[0], s, sub, m)
			}
		case "Array", "ReadonlyArray", "ArrayLike", "Record":
			as, err := args(inner, false)
			if err != nil {
				return nil, err
			}
			name := t.Name
			if name == "ReadonlyArray" || name == "ArrayLike" {
				// gode passes arrays, which are array-like.
				name = "Array"
			}
			return named(name, as...), nil
		case "Promise":
			if m != result {
				return nil, errors.New("a Promise here is not supported")
			}
			as, err := args(result, false)
			if err != nil {
				return nil, err
			}
			return named("Promise", as...), nil
		case "Uppercase", "Lowercase", "Capitalize", "Uncapitalize":
			// Intrinsic string types: a string, whose letters gode does
			// not track.
			if len(t.Args) == 1 {
				return &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeName, Name: "string"}, nil
			}
		case "Exclude", "Extract":
			if len(t.Args) == 2 {
				return l.filterLiterals(t, s, sub)
			}
		case "ReturnType":
			if len(t.Args) == 1 {
				fn, fs, fsub, err := l.rawFunc(t.Args[0], s, sub, 0)
				if err != nil {
					return nil, err
				}
				if fn.Result == nil {
					return nil, errors.New("function without a return type")
				}
				return l.lowerType(fn.Result, fs, fsub, m)
			}
		case "Omit", "Pick", "Partial", "Required":
			if d, ok := l.deferred(t, s, sub); ok {
				return d, nil
			}
			if (t.Name == "Partial" || t.Name == "Required") && len(t.Args) == 1 && mentionsTypeVar(t.Args[0], sub) {
				// Partial<T> is { [P in keyof T]?: T[P] }, for each call.
				optional := 1
				if t.Name == "Required" {
					optional = -1
				}
				key := &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeName, Name: "P"}
				return l.deferredMapped(&syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeMapped, Name: "P", MapOptional: optional,
					Elem:   &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeName, Name: "keyof", Args: t.Args},
					Result: &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeIndex, Elem: t.Args[0], Args: []*syntax.TypeExpr{key}},
				}, s, sub)
			}
			fields, err := l.rawFields(t, s, sub)
			if err != nil {
				return nil, err
			}
			return l.objectOf(t.Pos, fields, inner)
		case "keyof":
			if d, ok := l.deferred(t, s, sub); ok {
				return d, nil
			}
			fields, err := l.rawFields(t.Args[0], s, sub)
			if err != nil {
				return nil, err
			}
			var keys []*syntax.TypeExpr
			for _, f := range fields {
				keys = append(keys, &syntax.TypeExpr{Kind: syntax.TypeLiteral, Name: fmt.Sprintf("%q", f.f.Name)})
			}
			return union(keys), nil
		}
		e := l.member(s, t.Name)
		if e == nil || e.typ == nil {
			return nil, fmt.Errorf("type %s is not supported", t.Name)
		}
		if e.typ.Kind != syntax.DeclType || e.typ.Err != "" {
			return nil, errors.New(reason(e.typ))
		}
		if td := e.typ.TypeDecl; !td.Class && isAlias(td) {
			// An alias of a non-object type, or an empty interface that
			// extends one type, is expanded where it is used, so a
			// parameter can narrow it. Its arguments are read as it is
			// used, and each expansion is done once.
			as, err := args(inner, true)
			if err != nil {
				return nil, err
			}
			key := fmt.Sprintf("%p/%d/%v", e.typ, m, l.funcField)
			for _, a := range as {
				key += "," + typeKey(a)
			}
			if r, ok := l.aliases[key]; ok {
				return r.t, r.err
			}
			if under := l.expanding[e.typ]; len(under) >= 2 || len(under) == 1 && under[0] == l.declDepth {
				// Once more is fine through a declaration begun since:
				// type ConfigType = string | Dayjs, with Dayjs's
				// methods taking a ConfigType, meets Dayjs already
				// named the second time.
				return nil, fmt.Errorf("type %s refers to itself", t.Name)
			}
			if td.Type != nil && td.Type.Kind == syntax.TypeUnion && len(td.Extends) == 0 && !l.inCallback && l.containsSelf(e.typ, e.scope) {
				// A union that contains itself, maybe through the types of
				// its members, as a JSON value (string | number | ... |
				// JsonObject | readonly Json[]): unknown, which the
				// program narrows with typeof.
				l.aliases[key] = aliasResult{named("unknown"), nil}
				return named("unknown"), nil
			}
			asub, err := typeSubsts(td, e.scope, as)
			if err != nil {
				return nil, err
			}
			l.expanding[e.typ] = append(l.expanding[e.typ], l.declDepth)
			var out *syntax.TypeExpr
			if len(td.Extends) == 1 {
				out, err = l.lowerType(td.Extends[0], e.scope, asub, m)
			} else {
				out, err = l.lowerType(td.Type, e.scope, asub, m)
			}
			l.expanding[e.typ] = l.expanding[e.typ][:len(l.expanding[e.typ])-1]
			l.aliases[key] = aliasResult{out, err}
			return out, err
		}
		as, err := args(data, false)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(as, containsTypeVar) {
			// Box<T> with T inferred by each call: the checker
			// instantiates the generic declaration.
			name, err := l.genericDecl(e.typ, e.scope, "")
			if err != nil {
				return nil, err
			}
			return &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeName, Name: name, Args: as}, nil
		}
		name, err := l.typeName(e.typ, e.scope, "", as)
		if err != nil {
			return nil, err
		}
		return named(name), nil
	case syntax.TypeArray:
		saved := l.funcField
		l.funcField = noFunc // an array of functions is not a callback
		elem, err := l.lowerType(t.Elem, s, sub, inner)
		l.funcField = saved
		if err == nil && l.holdsHandle(elem) {
			err = errors.New("JavaScript objects inside arrays are not supported")
		}
		if err != nil {
			return nil, err
		}
		return &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeArray, Elem: elem}, nil
	case syntax.TypeTuple:
		// [A, B?]: elements in Params, as the checker reads them.
		if len(t.Params) == 0 || len(t.Params) > 8 {
			return nil, errors.New("tuples of 1 to 8 elements are supported")
		}
		saved := l.funcField
		l.funcField = noFunc
		defer func() { l.funcField = saved }()
		out := &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeTuple}
		for _, p := range t.Params {
			et, err := l.lowerType(p.Type, s, sub, inner)
			if err == nil && l.holdsHandle(et) {
				err = errors.New("JavaScript objects inside tuples are not supported")
			}
			if err != nil {
				return nil, err
			}
			out.Params = append(out.Params, &syntax.Param{Pos: p.Pos, Name: p.Name, Optional: p.Optional, Type: et})
		}
		return out, nil
	case syntax.TypeLiteral:
		return t, nil
	case syntax.TypeIndex:
		// X["key"] is the type of that property; X[keyof X] the union of
		// all of them.
		if d, ok := l.deferred(t, s, sub); ok {
			return d, nil
		}
		fields, err := l.indexFields(t, s, sub)
		if err != nil {
			return nil, err
		}
		if len(fields) == 1 {
			f := fields[0]
			return l.lowerType(f.f.Type, f.scope, f.substs, m)
		}
		var members []*syntax.TypeExpr
		for _, f := range fields {
			members = append(members, f.f.Type)
		}
		return l.lowerType(union(members), fields[0].scope, fields[0].substs, m)
	case syntax.TypeMapped:
		if mentionsTypeVar(t.Elem, sub) {
			return l.deferredMapped(t, s, sub)
		}
		fields, err := l.rawFields(t, s, sub)
		if err != nil {
			return nil, err
		}
		return l.objectOf(t.Pos, fields, inner)
	case syntax.TypeIntersection:
		fields, err := l.rawFields(t, s, sub)
		if err != nil {
			return nil, err
		}
		if hasRequiredMethods(fields) {
			// A JavaScript object with the methods of several interfaces,
			// as lodash's CollectionChain<T> & ObjectChain<T>: not data.
			return nil, errors.New("an intersection of interfaces with methods is not supported")
		}
		return l.objectOf(t.Pos, fields, inner)
	case syntax.TypeObject:
		if why := signatures(t); why != "" {
			return nil, errors.New(why)
		}
		var fields []rawField
		for _, f := range t.Fields {
			fields = append(fields, rawField{f, s, sub})
		}
		return l.objectOf(t.Pos, fields, inner)
	case syntax.TypeUnion:
		objects := false
		if m == result {
			// T | Promise<T> is awaited like Promise<T>: a settled value
			// passes through.
			var plain []*syntax.TypeExpr
			promise := false
			for _, member := range t.Members {
				if member.Kind == syntax.TypeName && member.Name == "Promise" && len(member.Args) == 1 {
					promise = true
					plain = append(plain, member.Args[0])
				} else {
					plain = append(plain, member)
				}
			}
			if promise {
				lt, err := l.lowerType(union(plain), s, sub, data)
				if err == nil && lt.Kind == syntax.TypeUnion {
					lt = union(dedupe(lt.Members))
				}
				if err != nil {
					return nil, err
				}
				return named("Promise", lt), nil
			}
		}
		// In a parameter, members gode cannot represent are dropped and,
		// of members of different kinds, those of the first kind are kept;
		// in a callback's result, all of them. Elsewhere every member must
		// be kept.
		var kept, nullish []*syntax.TypeExpr
		var fn *syntax.TypeExpr
		var first error
		for _, member := range t.Members {
			lm, err := l.lowerType(member, s, sub, m)
			if err == nil && lm.Kind == syntax.TypeFunc && (l.funcField == propertyFunc || l.funcField == paramFunc) {
				// In a property or a parameter, a function may stand
				// beside the other types: the program passes one or the
				// other.
				if fn == nil {
					fn = lm
				}
				continue
			}
			if err != nil {
				// In a property, another member that a function stands
				// beside may be left out.
				if m != param && l.funcField != propertyFunc {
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
			if lm.Kind == syntax.TypeUnion && (l.funcField == paramFunc || l.funcField == resultPos) && m == param {
				// An alias of a union, as PropertyName in lodash's
				// iteratees: its members are this union's.
				for _, x := range lm.Members {
					if len(kept) == 0 || l.sameKind(kept[0], x) || passable(kept[0]) && passable(x) && (l.funcField == paramFunc || returnable(x)) {
						kept = append(kept, x)
					}
				}
				continue
			}
			switch {
			case len(kept) == 0 || l.sameKind(kept[0], lm):
				kept = append(kept, lm)
			case m == param && l.oneOrMany(kept, lm):
				// '400' | '500' | Array<'400' | '500'>, as next/font's
				// weight: one value, or an array of them; the program
				// passes either.
				kept = append(kept, lm)
			case m != param && isDate(lm) && allPrimitive(kept):
				// date-fns's DateArg, Date | number | string, in an
				// object: a Date, as JSON would make one a string. A
				// parameter takes any of them.
				kept = []*syntax.TypeExpr{lm}
			case m != param && isDate(kept[0]) && allPrimitive([]*syntax.TypeExpr{lm}):
			case m == param && containsTypeVar(kept[0]) && !deferredType(lm):
				// DateType | number | string in a parameter: the first
				// kind, as for other unions in parameters.
			case l.funcField == resultPos && returnable(kept[0]) && returnable(lm),
				l.funcField == paramFunc && m == param && passable(kept[0]) && passable(lm):
				// A callback returns one or the other; a parameter takes
				// one or the other.
				if lm.Kind == syntax.TypeUnion {
					kept = append(kept, lm.Members...)
				} else {
					kept = append(kept, lm)
				}
			case deferredType(kept[0]) || deferredType(lm):
				// T | TNullish: what it is depends on the call, which the
				// checker resolves.
				kept = append(kept, lm)
			case m != param && !l.inCallback && l.funcField == noFunc && l.objectType(kept[0]) && l.objectType(lm):
				// Objects, as { ok: true; data: T } | { ok: false; error:
				// E }: a union, if a property tells them apart (checked
				// once all are read).
				kept = append(kept, lm)
				objects = true
			case m == result && l.funcField != resultPos && !l.inCallback:
				// A function's result of different kinds, as validator's
				// normalizeEmail(): string | false: unknown, which the
				// program narrows with typeof or compares.
				return named("unknown"), nil
			case m != param:
				return nil, errors.New("a union of different types is not supported")
			}
		}
		if objects && !l.discriminated(kept) {
			return nil, errors.New("a union of object types without a property that tells them apart is not supported")
		}
		if fn != nil {
			return union(dedupe(append(append(kept, fn), nullish...))), nil
		}
		if first != nil && m != param {
			return nil, first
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
		return union(dedupe(append(kept, nullish...))), nil
	case syntax.TypeConditional:
		return l.conditional(t, s, sub, m)
	case syntax.TypeFunc:
		if l.funcField == noFunc || l.inCallback {
			return nil, errors.New("functions here are not supported yet; only callbacks passed as arguments or in options are")
		}
		return l.callback(t, s, sub)
	case syntax.TypeQuery:
		if m == result && !l.inCallback {
			// marked.use(...): typeof marked, the function itself, for
			// chaining: nothing the program reads.
			return named("void"), nil
		}
		return nil, fmt.Errorf("typeof %s is not supported", t.Name)
	}
	return nil, fmt.Errorf("type %s is not supported", t.Name)
}

func isDate(t *syntax.TypeExpr) bool {
	return t.Kind == syntax.TypeName && t.Name == "Date" && len(t.Args) == 0
}

// allPrimitive reports whether every type is a string, number or boolean.
func allPrimitive(ts []*syntax.TypeExpr) bool {
	for _, t := range ts {
		if t.Kind != syntax.TypeName || (t.Name != "string" && t.Name != "number" && t.Name != "boolean") {
			return false
		}
	}
	return true
}

// deferredType reports whether t depends on type parameters a call infers.
func deferredType(t *syntax.TypeExpr) bool {
	return t.Kind == syntax.TypeConditional || containsTypeVar(t)
}

// returnable reports whether a callback may return a lowered type as one
// member of a union of different kinds: not void, nor a promise.
func returnable(t *syntax.TypeExpr) bool {
	return !(t.Kind == syntax.TypeName && (t.Name == "void" || t.Name == "Promise"))
}

// deferred lowers keyof X, X[K], Pick<X, K> and Omit<X, K> whose operands
// are type parameters a call infers, as T[K] in
// prop<T, K extends keyof T>(obj: T, key: K): T[K]: the checker resolves
// them for each call. ok is false for other operands, which are resolved
// here.
func (l *loader) deferred(t *syntax.TypeExpr, s *fileScope, sub substs) (*syntax.TypeExpr, bool) {
	operands := t.Args
	if t.Kind == syntax.TypeIndex {
		operands = []*syntax.TypeExpr{t.Elem, t.Args[0]}
	}
	if t.Kind == syntax.TypeName && t.Name != "keyof" && len(operands) != 2 {
		return nil, false
	}
	vars := false
	for _, o := range operands {
		vars = vars || mentionsTypeVar(o, sub)
	}
	if !vars {
		return nil, false
	}
	lowered := make([]*syntax.TypeExpr, len(operands))
	for i, o := range operands {
		lo, err := l.lowerType(o, s, sub, data)
		if err != nil {
			return nil, false
		}
		lowered[i] = lo
	}
	if t.Kind == syntax.TypeIndex {
		return &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeIndex, Elem: lowered[0], Args: lowered[1:]}, true
	}
	return &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeName, Name: t.Name, Args: lowered}, true
}

// deferredMapped lowers { [P in keyof T]: ... } over a type parameter a
// call infers, which the checker expands for each call, a property per key.
func (l *loader) deferredMapped(t *syntax.TypeExpr, s *fileScope, sub substs) (*syntax.TypeExpr, error) {
	elem, err := l.lowerType(t.Elem, s, sub, data)
	if err != nil {
		return nil, err
	}
	key := &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeName, Name: t.Name, TypeVar: true}
	res, err := l.lowerType(t.Result, s, sub.with(t.Name, lowered(key)), data)
	if err != nil {
		return nil, err
	}
	return &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeMapped, Name: t.Name, Elem: elem, Result: res, MapOptional: t.MapOptional}, nil
}

// conditional lowers C extends E ? A : B for the checker, which picks the
// branch once it knows C. A branch gode cannot represent, as object, is
// never: an error only where it is picked, and in a mapped type a property
// left out.
func (l *loader) conditional(t *syntax.TypeExpr, s *fileScope, sub substs, m mode) (*syntax.TypeExpr, error) {
	// infer U in the extends type is a variable the consequence reads.
	var infers []*syntax.TypeParam
	// T extends U ? X : Y over a type parameter T distributes over T's
	// members, as TypeScript does: in X and Y, T is the member, which the
	// checker binds to gode_member.
	naked := t.Elem.Kind == syntax.TypeName && len(t.Elem.Args) == 0 && sub[t.Elem.Name] != nil
	elseSub := sub
	if naked {
		elseSub = sub.with(t.Elem.Name, lowered(&syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeName, Name: "gode_member", TypeVar: true}))
	}
	thenSub := elseSub
	for _, name := range inferNames(t.Args[0], nil) {
		infers = append(infers, &syntax.TypeParam{Name: name})
		thenSub = thenSub.with(name, lowered(&syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeName, Name: name, TypeVar: true}))
	}
	branch := func(b *syntax.TypeExpr, sub substs) *syntax.TypeExpr {
		lb, err := l.lowerType(b, s, sub, m)
		if err != nil {
			return named("never")
		}
		return lb
	}
	if isAnyTest(t) {
		// 0 extends 1 & T holds only when T is any, which gode's types
		// never are.
		return branch(t.Members[1], sub), nil
	}
	if naked && sub[t.Elem.Name].done == nil && sub[t.Elem.Name].raw == nil {
		naked = false
	}
	check, err := l.condOperand(t.Elem, s, sub)
	if err != nil {
		return nil, err
	}
	target := t.Args[0]
	ext, err := l.condOperand(target, s, sub)
	if err != nil {
		switch {
		case target.Kind == syntax.TypeFunc:
			ext = named("Function") // T extends (...args: any) => any
		case target.Kind == syntax.TypeName && len(target.Args) == 0 && (target.Name == "object" || target.Name == "Function"):
			ext = named(target.Name) // read by the checker
		default:
			return nil, err
		}
	}
	out := &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeConditional, Elem: check, Args: []*syntax.TypeExpr{ext},
		Members: []*syntax.TypeExpr{branch(t.Members[0], thenSub), branch(t.Members[1], elseSub)}, TypeParams: infers}
	if naked {
		out.Name = "distribute"
	}
	return out, nil
}

// condOperand lowers a side of a conditional type: [T] extends [never]
// wraps its sides in tuples, which may hold never.
func (l *loader) condOperand(t *syntax.TypeExpr, s *fileScope, sub substs) (*syntax.TypeExpr, error) {
	if t.Kind == syntax.TypeTuple && len(t.Params) == 1 {
		p := t.Params[0]
		var et *syntax.TypeExpr
		if p.Type.Kind == syntax.TypeName && p.Type.Name == "never" && len(p.Type.Args) == 0 {
			et = named("never")
		} else {
			var err error
			if et, err = l.lowerType(p.Type, s, sub, data); err != nil {
				return nil, err
			}
		}
		return &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeTuple, Params: []*syntax.Param{{Pos: p.Pos, Name: p.Name, Type: et}}}, nil
	}
	return l.lowerType(t, s, sub, data)
}

// isAnyTest reports whether t is 0 extends 1 & T ? ... : ..., the test
// for any.
func isAnyTest(t *syntax.TypeExpr) bool {
	ext := t.Args[0]
	if t.Elem.Kind != syntax.TypeLiteral || ext.Kind != syntax.TypeIntersection {
		return false
	}
	return slices.ContainsFunc(ext.Members, func(m *syntax.TypeExpr) bool { return m.Kind == syntax.TypeLiteral })
}

// inferNames lists the variables infer U declares in t, in order.
func inferNames(t *syntax.TypeExpr, out []string) []string {
	if t == nil {
		return out
	}
	if t.Kind == syntax.TypeName && t.Name == "infer" && len(t.Args) == 1 {
		if !slices.Contains(out, t.Args[0].Name) {
			out = append(out, t.Args[0].Name)
		}
		return out
	}
	for _, x := range append(append([]*syntax.TypeExpr{t.Elem, t.Result}, t.Args...), t.Members...) {
		out = inferNames(x, out)
	}
	for _, p := range t.Params {
		out = inferNames(p.Type, out)
	}
	for _, f := range t.Fields {
		out = inferNames(f.Type, out)
	}
	return out
}

// mentionsTypeVar reports whether t names a type parameter that sub binds
// to one a call infers.
func mentionsTypeVar(t *syntax.TypeExpr, sub substs) bool {
	if t == nil {
		return false
	}
	if t.Kind == syntax.TypeName && len(t.Args) == 0 {
		if b, ok := sub[t.Name]; ok && b.done != nil && b.done.TypeVar {
			return true
		}
	}
	for _, x := range append(append([]*syntax.TypeExpr{t.Elem, t.Result}, t.Args...), t.Members...) {
		if mentionsTypeVar(x, sub) {
			return true
		}
	}
	return false
}

// passable reports whether a parameter may take a lowered type as one
// member of a union of different kinds: a value the program passes, which
// Go tells apart by its type. A bare type parameter is not, since the call
// could not tell which member infers it (T | T[]), nor unknown.
func passable(t *syntax.TypeExpr) bool {
	if t.TypeVar || t.Kind == syntax.TypeUnion {
		return false
	}
	return returnable(t) && !(t.Kind == syntax.TypeName && (t.Name == "unknown" || t.Name == "any"))
}

func dedupe(members []*syntax.TypeExpr) []*syntax.TypeExpr {
	seen := map[string]bool{}
	var out []*syntax.TypeExpr
	for _, m := range members {
		if k := typeKey(m); !seen[k] {
			seen[k] = true
			out = append(out, m)
		}
	}
	return out
}

// signatures says why an object type with call or construct signatures
// cannot be data.
func signatures(t *syntax.TypeExpr) string {
	for _, f := range t.Fields {
		switch f.Name {
		case "()":
			return "callbacks are not supported yet"
		case "new()":
			return "classes as values are not supported yet"
		}
	}
	return ""
}

// callSignatures returns the signatures of a property whose type is an
// object of call signatures only, as in parse: { (src: string): string }.
func callSignatures(t *syntax.TypeExpr) []*syntax.TypeExpr {
	if t == nil || t.Kind != syntax.TypeObject || len(t.Fields) == 0 {
		return nil
	}
	var out []*syntax.TypeExpr
	for _, f := range t.Fields {
		if f.Name != "()" {
			return nil
		}
		out = append(out, f.Type)
	}
	return out
}

// objectOf lowers properties, each read in its own scope, to an object
// type. One gode cannot represent is left out when it is optional.
func (l *loader) objectOf(pos syntax.Pos, fields []rawField, m mode) (*syntax.TypeExpr, error) {
	out := &syntax.TypeExpr{Pos: pos, Kind: syntax.TypeObject}
	seen := map[string]bool{}
	for _, rf := range fields {
		f := rf.f
		if f.Type == nil || seen[f.Name] || f.Name == "()" || f.Name == "new()" {
			continue
		}
		seen[f.Name] = true
		ft, err := l.fieldType(f.Type, rf.scope, rf.substs, m)
		if err == nil && l.holdsHandle(ft) {
			err = errors.New("JavaScript objects inside plain objects are not supported")
		}
		if err != nil {
			if f.Optional {
				// The program cannot set or read this field.
				continue
			}
			if m != param {
				// Values JavaScript sends can be read without it; the
				// program cannot build or send them.
				out.Incomplete = true
				continue
			}
			return nil, fmt.Errorf("property %s: %v", f.Name, err)
		}
		out.Fields = append(out.Fields, &syntax.Field{Pos: f.Pos, Name: f.Name, Optional: f.Optional, Type: ft})
	}
	return out, nil
}

// indexFields returns the properties X[K] selects: one for a literal key,
// all of them for keyof X.
func (l *loader) indexFields(t *syntax.TypeExpr, s *fileScope, sub substs) ([]rawField, error) {
	fields, err := l.rawFields(t.Elem, s, sub)
	if err != nil {
		return nil, err
	}
	index := t.Args[0]
	all := index.Kind == syntax.TypeName && index.Name == "keyof"
	var keys map[string]bool
	if !all {
		if keys, err = l.literalKeys(index, s, sub); err != nil {
			return nil, err
		}
	}
	var out []rawField
	for _, f := range fields {
		if all || keys[f.f.Name] {
			out = append(out, f)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("indexed access type is not supported")
	}
	return out, nil
}

// rawFunc finds the function type t names, unlowered, with the scope its
// types are read in: through aliases, type parameters and X["method"].
func (l *loader) rawFunc(t *syntax.TypeExpr, s *fileScope, sub substs, depth int) (*syntax.TypeExpr, *fileScope, substs, error) {
	if depth > 16 {
		return nil, nil, nil, errors.New("function type nests too deeply")
	}
	switch t.Kind {
	case syntax.TypeFunc:
		return t, s, sub, nil
	case syntax.TypeIndex:
		fields, err := l.indexFields(t, s, sub)
		if err != nil {
			return nil, nil, nil, err
		}
		f := fields[0]
		return l.rawFunc(f.f.Type, f.scope, f.substs, depth+1)
	case syntax.TypeObject:
		if sigs := callSignatures(t); len(sigs) > 0 {
			return sigs[0], s, sub, nil
		}
	case syntax.TypeName:
		if b, ok := sub[t.Name]; ok && len(t.Args) == 0 {
			if b.raw != nil {
				return l.rawFunc(b.raw, b.scope, nil, depth+1)
			}
			break
		}
		e := l.member(s, t.Name)
		if e == nil || e.typ == nil || e.typ.TypeDecl == nil || e.typ.TypeDecl.Type == nil {
			break
		}
		var args []*syntax.TypeExpr
		for _, a := range t.Args {
			la, err := l.lowerType(a, s, sub, data)
			if err != nil {
				return nil, nil, nil, err
			}
			args = append(args, la)
		}
		tsub, err := typeSubsts(e.typ.TypeDecl, e.scope, args)
		if err != nil {
			return nil, nil, nil, err
		}
		return l.rawFunc(e.typ.TypeDecl.Type, e.scope, tsub, depth+1)
	}
	return nil, nil, nil, errors.New("not a function type")
}

// restParams returns the parameters a rest parameter's type lists:
// Parameters<F> or a tuple.
func (l *loader) restParams(t *syntax.TypeExpr, s *fileScope, sub substs) ([]*syntax.Param, *fileScope, substs, error) {
	switch {
	case t.Kind == syntax.TypeTuple:
		return t.Params, s, sub, nil
	case t.Kind == syntax.TypeName && t.Name == "Parameters" && len(t.Args) == 1:
		fn, fs, fsub, err := l.rawFunc(t.Args[0], s, sub, 0)
		if err != nil {
			return nil, nil, nil, err
		}
		return fn.Params, fs, fsub, nil
	case t.Kind == syntax.TypeName:
		if b, ok := sub[t.Name]; ok && b.raw != nil && len(t.Args) == 0 {
			return l.restParams(b.raw, b.scope, nil)
		}
	}
	return nil, nil, nil, errors.New("rest parameter is not supported")
}

// literalKeys reads a union of string literals, as the keys of Omit<T, K>.
func (l *loader) literalKeys(t *syntax.TypeExpr, s *fileScope, sub substs) (map[string]bool, error) {
	lt, err := l.lowerType(t, s, sub, data)
	if err != nil {
		return nil, err
	}
	members := []*syntax.TypeExpr{lt}
	if lt.Kind == syntax.TypeUnion {
		members = lt.Members
	}
	keys := map[string]bool{}
	for _, m := range members {
		k, err := strconv.Unquote(m.Name)
		if m.Kind != syntax.TypeLiteral || err != nil {
			return nil, errors.New("keys other than string literals are not supported")
		}
		keys[k] = true
	}
	return keys, nil
}

// fieldType lowers the type of a parameter or of an object's property,
// where a function is a callback the program gives the package, as in
// options objects. Read back from JavaScript, such a property is left out.
func (l *loader) fieldType(t *syntax.TypeExpr, s *fileScope, sub substs, m mode) (*syntax.TypeExpr, error) {
	return l.lowerAt(propertyFunc, t, s, sub, m)
}

// funcPos says whether the type being lowered is where a function is a
// callback: a parameter, or a property, where it may also be one member of
// a union with other types. resultPos is the result of a callback: no
// function, but a union of members of different kinds, one of which the
// callback returns, as marked's string | false.
type funcPos int

const (
	noFunc funcPos = iota
	paramFunc
	propertyFunc
	resultPos
)

func (l *loader) lowerAt(pos funcPos, t *syntax.TypeExpr, s *fileScope, sub substs, m mode) (*syntax.TypeExpr, error) {
	saved := l.funcField
	l.funcField = pos
	defer func() { l.funcField = saved }()
	return l.lowerType(t, s, sub, m)
}

// callback lowers the type of a function the program passes to the
// package. Its parameters are values JavaScript sends, so they cannot be
// narrowed; those from the first one gode cannot represent on are left
// out, since a callback may take fewer parameters than it is given. Its
// result is a value the program sends.
func (l *loader) callback(t *syntax.TypeExpr, s *fileScope, sub substs) (*syntax.TypeExpr, error) {
	l.inCallback = true
	savedField := l.funcField
	l.funcField = noFunc
	defer func() { l.inCallback, l.funcField = false, savedField }()
	out := &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeFunc}
	params, ps, psub := t.Params, s, sub
	if n := len(params); n > 0 && params[n-1].Rest && params[n-1].Type != nil {
		// ...args: Parameters<F> or a tuple are the parameters they list.
		if rest, rs, rsub, err := l.restParams(params[n-1].Type, s, sub); err == nil {
			// Only when nothing but this comes before it.
			if n == 1 || n == 2 && params[0].Name == "this" {
				params, ps, psub = rest, rs, rsub
			}
		}
	}
	for i, p := range params {
		if p.Name == "this" {
			continue // the type of this, not a parameter
		}
		if p.Rest || p.Type == nil {
			break
		}
		pt, err := l.lowerType(p.Type, ps, psub, data)
		if err != nil {
			if p.Type.Kind == syntax.TypeQuery {
				// A plugin, given the package's classes (typeof Dayjs): a
				// value of another package, given as it is.
				return named("unknown"), nil
			}
			break
		}
		name := p.Name
		if name == "" {
			name = fmt.Sprintf("arg%d", i)
		}
		out.Params = append(out.Params, &syntax.Param{Pos: p.Pos, Name: name, Type: pt, Optional: p.Optional})
	}
	if t.Result == nil {
		return nil, errors.New("callback has no return type")
	}
	if r := t.Result; r.Kind == syntax.TypeName && r.Name == "Promise" && len(r.Args) == 1 {
		// An async callback: the program's async function, whose promise
		// the package awaits.
		res, err := l.lowerAt(resultPos, r.Args[0], s, sub, param)
		if err != nil {
			return nil, fmt.Errorf("callback result: %v", err)
		}
		if res.Kind == syntax.TypeName && res.Name == "undefined" {
			res = named("void")
		}
		out.Result = named("Promise", res)
		return out, nil
	}
	res, err := l.lowerAt(resultPos, t.Result, s, sub, param)
	if err != nil {
		return nil, fmt.Errorf("callback result: %v", err)
	}
	if res.Kind == syntax.TypeName && res.Name == "undefined" {
		res = named("void")
	}
	out.Result = res
	return out, nil
}

func isAlias(td *syntax.TypeDecl) bool {
	if td.Type == nil {
		return false
	}
	if len(td.Extends) == 0 {
		return td.Type.Kind != syntax.TypeObject
	}
	return len(td.Extends) == 1 && td.Type.Kind == syntax.TypeObject && len(td.Type.Fields) == 0
}

func union(members []*syntax.TypeExpr) *syntax.TypeExpr {
	if len(members) == 1 {
		return members[0]
	}
	return &syntax.TypeExpr{Kind: syntax.TypeUnion, Members: members}
}

// filterLiterals lowers Exclude<T, U> and Extract<T, U> over literal
// unions.
func (l *loader) filterLiterals(t *syntax.TypeExpr, s *fileScope, sub substs) (*syntax.TypeExpr, error) {
	from, err := l.lowerType(t.Args[0], s, sub, data)
	if err != nil {
		return nil, err
	}
	by, err := l.lowerType(t.Args[1], s, sub, data)
	if err != nil {
		return nil, err
	}
	if containsTypeVar(from) {
		// Over a type parameter a call infers, Exclude<T, U> is
		// T extends U ? never : T, and Extract<T, U> the other way round,
		// distributed over T's members: the checker binds gode_member
		// to each.
		member := &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeName, Name: "gode_member", TypeVar: true}
		branches := []*syntax.TypeExpr{named("never"), member}
		if t.Name == "Extract" {
			branches[0], branches[1] = member, named("never")
		}
		return &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeConditional, Name: "distribute", Elem: from, Args: []*syntax.TypeExpr{by}, Members: branches}, nil
	}
	all, ok1 := l.literals(from, 0)
	drop, ok2 := l.literals(by, 0)
	if !ok1 || !ok2 {
		return nil, fmt.Errorf("%s is only supported on literal types", t.Name)
	}
	in := map[string]bool{}
	for _, d := range drop {
		in[d.Name] = true
	}
	var out []*syntax.TypeExpr
	for _, a := range all {
		if in[a.Name] == (t.Name == "Extract") {
			out = append(out, a)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s leaves no members", t.Name)
	}
	return union(out), nil
}

// literals expands a lowered type into its literal members.
func (l *loader) literals(t *syntax.TypeExpr, depth int) ([]*syntax.TypeExpr, bool) {
	if depth > 16 {
		return nil, false
	}
	switch t.Kind {
	case syntax.TypeLiteral:
		return []*syntax.TypeExpr{t}, true
	case syntax.TypeUnion:
		var out []*syntax.TypeExpr
		for _, m := range t.Members {
			ms, ok := l.literals(m, depth+1)
			if !ok {
				return nil, false
			}
			out = append(out, ms...)
		}
		return out, true
	case syntax.TypeName:
		for _, td := range l.out.Types {
			if td.Name == t.Name && !td.Handle {
				return l.literals(td.Type, depth+1)
			}
		}
	}
	return nil, false
}

// rawFields returns the members of an object type as written, with the
// scopes to read them in.
func (l *loader) rawFields(t *syntax.TypeExpr, s *fileScope, sub substs) ([]rawField, error) {
	if t.Kind == syntax.TypeName {
		if b, ok := sub[t.Name]; ok && len(t.Args) == 0 && b.raw != nil {
			return l.rawFields(b.raw, b.scope, nil)
		}
		switch {
		case (t.Name == "Omit" || t.Name == "Pick") && len(t.Args) == 2:
			fields, err := l.rawFields(t.Args[0], s, sub)
			if err != nil {
				return nil, err
			}
			keys, err := l.literalKeys(t.Args[1], s, sub)
			if err != nil {
				return nil, err
			}
			var out []rawField
			for _, f := range fields {
				if keys[f.f.Name] == (t.Name == "Pick") {
					out = append(out, f)
				}
			}
			return out, nil
		case (t.Name == "Partial" || t.Name == "Required" || t.Name == "Readonly") && len(t.Args) == 1:
			fields, err := l.rawFields(t.Args[0], s, sub)
			if err != nil || t.Name == "Readonly" {
				return fields, err
			}
			out := make([]rawField, len(fields))
			for i, f := range fields {
				nf := *f.f
				nf.Optional = t.Name == "Partial"
				out[i] = rawField{&nf, f.scope, f.substs}
			}
			return out, nil
		}
	}
	switch t.Kind {
	case syntax.TypeMapped:
		// { [K in keyof X]?: T }: a property per key of X, or of a union
		// of literals, with K bound to the key.
		var keys []string
		optional := map[string]bool{}
		homomorphic := t.Elem.Kind == syntax.TypeName && t.Elem.Name == "keyof" && len(t.Elem.Args) == 1
		if homomorphic {
			base, err := l.rawFields(t.Elem.Args[0], s, sub)
			if err != nil {
				return nil, err
			}
			for _, f := range base {
				if _, ok := optional[f.f.Name]; ok || f.f.Name == "()" || f.f.Name == "new()" {
					continue
				}
				optional[f.f.Name] = f.f.Optional
				keys = append(keys, f.f.Name)
			}
		} else {
			ks, err := l.literalKeys(t.Elem, s, sub)
			if err != nil {
				return nil, err
			}
			for k := range ks {
				keys = append(keys, k)
			}
			sort.Strings(keys)
		}
		var out []rawField
		for _, k := range keys {
			opt := t.MapOptional == 1 || t.MapOptional == 0 && optional[k]
			key := &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeLiteral, Name: strconv.Quote(k)}
			out = append(out, rawField{&syntax.Field{Pos: t.Pos, Name: k, Optional: opt, Type: t.Result}, s, sub.with(t.Name, lowered(key))})
		}
		return out, nil
	case syntax.TypeIntersection:
		// The properties of every part gode can read.
		var out []rawField
		read := false
		for _, m := range t.Members {
			fields, err := l.rawFields(m, s, sub)
			if err != nil {
				continue
			}
			read = true
			out = append(out, fields...)
		}
		if !read {
			return nil, errors.New("intersection type is not supported")
		}
		return out, nil
	case syntax.TypeObject:
		var out []rawField
		for _, f := range t.Fields {
			out = append(out, rawField{f, s, sub})
		}
		return out, nil
	case syntax.TypeName:
		e := l.member(s, t.Name)
		if e == nil || e.typ == nil || e.typ.TypeDecl == nil {
			return nil, fmt.Errorf("type %s is not supported", t.Name)
		}
		var args []*syntax.TypeExpr
		for _, a := range t.Args {
			la, err := l.lowerType(a, s, sub, data)
			if err != nil {
				return nil, err
			}
			args = append(args, la)
		}
		tsub, err := typeSubsts(e.typ.TypeDecl, e.scope, args)
		if err != nil {
			return nil, err
		}
		return l.members(e.typ.TypeDecl, e.scope, tsub, 0)
	}
	return nil, errors.New("indexed access type is not supported")
}

// typeSubsts binds a generic type's parameters to args, or their defaults.
func typeSubsts(td *syntax.TypeDecl, s *fileScope, args []*syntax.TypeExpr) (substs, error) {
	sub := substs{}
	for i, tp := range td.TypeParams {
		switch {
		case i < len(args):
			sub[tp.Name] = lowered(args[i])
		case tp.Default != nil:
			sub[tp.Name] = &binding{raw: tp.Default, scope: s}
		default:
			return nil, fmt.Errorf("generic type %s is not supported", td.Name)
		}
	}
	return sub, nil
}

// members returns the members of an interface or class, inherited ones
// included; a member declared again replaces the inherited one.
func (l *loader) members(td *syntax.TypeDecl, s *fileScope, sub substs, depth int) ([]rawField, error) {
	if depth > 8 {
		return nil, errors.New("its base types nest too deeply")
	}
	var out []rawField
	own := map[string]bool{}
	if td.Type != nil && td.Type.Kind == syntax.TypeObject {
		for _, f := range td.Type.Fields {
			out = append(out, rawField{f, s, sub})
			own[f.Name] = true
		}
	} else if td.Type != nil && !td.Class {
		// type X = A & B, or Omit<A, "k">.
		fields, err := l.rawFields(td.Type, s, sub)
		if err != nil {
			return nil, err
		}
		for _, f := range fields {
			out = append(out, f)
			own[f.f.Name] = true
		}
	}
	for _, ext := range td.Extends {
		base, err := l.rawFields(ext, s, sub)
		if err != nil && ext.Kind == syntax.TypeName && ext.Name == "Error" && len(ext.Args) == 0 {
			// class DomainError extends Error: an Error's properties,
			// which the package does not declare.
			str := &syntax.TypeExpr{Pos: ext.Pos, Kind: syntax.TypeName, Name: "string"}
			base, err = []rawField{
				{&syntax.Field{Pos: ext.Pos, Name: "name", Type: str}, s, sub},
				{&syntax.Field{Pos: ext.Pos, Name: "message", Type: str}, s, sub},
				{&syntax.Field{Pos: ext.Pos, Name: "stack", Optional: true, Type: str}, s, sub},
			}, nil
		}
		if err != nil {
			continue // members of a base gode cannot read are left out
		}
		for _, f := range base {
			if !own[f.f.Name] {
				out = append(out, f)
			}
		}
	}
	return out, nil
}

// holdsHandle reports whether a lowered type is, or may be, a handle.
func (l *loader) holdsHandle(t *syntax.TypeExpr) bool {
	switch t.Kind {
	case syntax.TypeName:
		if l.handles[t.Name] {
			return true
		}
		for _, a := range t.Args {
			if l.holdsHandle(a) {
				return true
			}
		}
	case syntax.TypeUnion:
		for _, m := range t.Members {
			if l.holdsHandle(m) {
				return true
			}
		}
	case syntax.TypeTuple:
		for _, p := range t.Params {
			if l.holdsHandle(p.Type) {
				return true
			}
		}
	}
	return false
}

func hasRequiredMethods(fields []rawField) bool {
	for _, f := range fields {
		if f.f.Type != nil && f.f.Type.Kind == syntax.TypeFunc && !f.f.Optional {
			return true
		}
	}
	return false
}

func hasMethods(fields []rawField) bool {
	for _, f := range fields {
		if f.f.Type != nil && f.f.Type.Kind == syntax.TypeFunc {
			return true
		}
	}
	return false
}

// sameKind reports whether two lowered union members can form one gode
// type: literals of one primitive with each other or that primitive.
// oneOrMany reports whether arr, beside the members kept, is an array of
// their kind of primitive, and none is an array yet: T | T[].
func (l *loader) oneOrMany(kept []*syntax.TypeExpr, arr *syntax.TypeExpr) bool {
	var elem *syntax.TypeExpr
	switch {
	case arr.Kind == syntax.TypeArray:
		elem = arr.Elem
	case arr.Kind == syntax.TypeName && (arr.Name == "Array" || arr.Name == "ReadonlyArray") && len(arr.Args) == 1:
		elem = arr.Args[0]
	}
	if elem == nil || len(kept) == 0 {
		return false
	}
	kind := l.kindOf(kept[0], 0)
	if kind != "string" && kind != "number" && kind != "boolean" || l.kindOf(elem, 0) != kind {
		return false
	}
	for _, k := range kept {
		if l.kindOf(k, 0) != kind {
			return false
		}
	}
	return true
}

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
			if td.Name == t.Name && !td.Handle {
				return l.kindOf(td.Type, depth+1)
			}
		}
	}
	return ""
}

type aliasResult struct {
	t   *syntax.TypeExpr
	err error
}

// typeKey spells a lowered type, to tell instantiations apart.
func typeKey(t *syntax.TypeExpr) string {
	if t == nil {
		return ""
	}
	if t.TypeVar {
		return "$" + t.Name
	}
	switch t.Kind {
	case syntax.TypeArray:
		return typeKey(t.Elem) + "[]"
	case syntax.TypeTuple:
		var m []string
		for _, p := range t.Params {
			k := typeKey(p.Type)
			if p.Optional {
				k += "?"
			}
			m = append(m, k)
		}
		return "[" + strings.Join(m, ",") + "]"
	case syntax.TypeName:
		if t.Name == "Array" && len(t.Args) == 1 {
			return typeKey(t.Args[0]) + "[]" // the same type as T[]
		}
	case syntax.TypeUnion:
		var m []string
		for _, x := range t.Members {
			m = append(m, typeKey(x))
		}
		return "(" + strings.Join(m, "|") + ")"
	case syntax.TypeObject:
		var f []string
		for _, x := range t.Fields {
			f = append(f, x.Name+":"+typeKey(x.Type))
		}
		return "{" + strings.Join(f, ",") + "}"
	case syntax.TypeFunc:
		return "fn"
	}
	var a []string
	for _, x := range t.Args {
		a = append(a, typeKey(x))
	}
	if len(a) > 0 {
		return t.Name + "<" + strings.Join(a, ",") + ">"
	}
	return t.Name
}

// maxDecls bounds the types read for a module's imports: zod's generic
// classes would otherwise be read without end (lodash's chain reads about
// 2000).
var maxDecls = 20000

// typeName adds a declared type, instantiated with args, to the module
// once, and returns its name there. want is the preferred name.
func (l *loader) typeName(d *syntax.Decl, s *fileScope, want string, args []*syntax.TypeExpr) (string, error) {
	td := d.TypeDecl
	key := fmt.Sprintf("%p", d)
	for _, a := range args {
		key += "," + typeKey(a)
	}
	if name, ok := l.typeNames[key]; ok {
		return name, nil
	}
	if l.work++; l.work > maxDecls {
		return "", fmt.Errorf("type %s: the declarations are too large to read (over %d types)", d.Name, maxDecls)
	}
	sub, err := typeSubsts(td, s, args)
	if err != nil {
		return "", err
	}
	name := want
	if name == "" {
		name = d.Name
	}
	for i := 2; l.taken[name]; i++ {
		name = fmt.Sprintf("%s%d", d.Name, i)
	}
	if l.instantiating[d] >= 2 {
		// Wrapper<T> whose methods return Wrapper<T[]>, and so on.
		return "", fmt.Errorf("type %s nests itself too deeply", d.Name)
	}
	l.taken[name] = true
	l.typeNames[key] = name
	mark, outMark := len(l.added), len(l.out.Types)
	l.added = append(l.added, key)
	l.instantiating[d]++
	savedField := l.funcField
	l.funcField = noFunc
	l.declDepth++
	out, err := l.lowerDecl(td, s, sub, name)
	if err != nil && td.Type != nil && td.Type.Kind == syntax.TypeUnion && !td.Class && len(td.Extends) == 0 && l.containsSelf(d, s) {
		// type Json = string | ... | readonly Json[], declared: unknown,
		// as where it is used.
		out, err = &syntax.TypeDecl{Pos: td.Pos, Name: name, Exported: true, Type: named("unknown")}, nil
	}
	l.declDepth--
	l.funcField = savedField
	l.instantiating[d]--
	if err != nil {
		// Types added meanwhile may refer to this one.
		for _, k := range l.added[mark:] {
			delete(l.taken, l.typeNames[k])
			delete(l.typeNames, k)
		}
		l.added = l.added[:mark]
		l.out.Types = l.out.Types[:outMark]
		return "", fmt.Errorf("type %s: %v", d.Name, err)
	}
	if isGeneric(td, sub) {
		for _, tp := range td.TypeParams {
			lp := &syntax.TypeParam{Name: tp.Name}
			if tp.Default != nil {
				lp.Default, _ = l.lowerType(tp.Default, s, sub, data)
			}
			if tp.Constraint != nil {
				lp.Constraint, _ = l.lowerType(tp.Constraint, s, sub, data)
			}
			out.TypeParams = append(out.TypeParams, lp)
		}
	}
	if !out.Handle && !td.Class && (len(args) == 0 || isGeneric(td, sub)) {
		out.Origin = origin(s, td)
	}
	l.out.Types = append(l.out.Types, out)
	return name, nil
}

// objectType reports whether t, lowered, is an object type of data.
func (l *loader) objectType(t *syntax.TypeExpr) bool {
	return l.objectFields(t) != nil
}

// objectFields returns the properties of t, lowered, if it is an object
// type of data, resolving the names of the module's types.
func (l *loader) objectFields(t *syntax.TypeExpr) []*syntax.Field {
	for depth := 0; t != nil && depth < 8; depth++ {
		switch t.Kind {
		case syntax.TypeObject:
			if t.Fields == nil {
				return []*syntax.Field{}
			}
			return t.Fields
		case syntax.TypeName:
			var next *syntax.TypeExpr
			for _, td := range l.out.Types {
				if td.Name == t.Name && !td.Handle && !td.Class && len(td.TypeParams) == 0 {
					next = td.Type
				}
			}
			t = next
			continue
		}
		return nil
	}
	return nil
}

// discriminated reports whether a required property of each of members,
// object types, has a literal type (a string or true or false) with a
// different value in each: the property that tells them apart.
func (l *loader) discriminated(members []*syntax.TypeExpr) bool {
	literal := func(fs []*syntax.Field, name string) string {
		for _, f := range fs {
			if f.Name == name && !f.Optional && f.Type != nil && f.Type.Kind == syntax.TypeLiteral {
				return f.Type.Name
			}
		}
		return ""
	}
	first := l.objectFields(members[0])
	for _, f := range first {
		seen := map[string]bool{}
		ok := true
		for _, m := range members {
			v := literal(l.objectFields(m), f.Name)
			if v == "" || seen[v] {
				ok = false
				break
			}
			seen[v] = true
		}
		if ok {
			return true
		}
	}
	return false
}

// dataConst is the type of the const e, lowered, if e is data gode can
// read, with no methods to call: nil otherwise.
func (l *loader) dataConst(e *entity) *syntax.TypeExpr {
	if e.vars == nil || e.vars.Err != "" || len(e.funcs) > 0 || e.ns != nil || e.module != nil {
		return nil
	}
	t, err := l.lowerType(e.vars.Type, e.scope, nil, data)
	if err != nil || t.Kind == syntax.TypeName && t.Name == "unknown" {
		return nil
	}
	return t
}

// containsSelf reports whether the declaration d of scope s holds itself
// as data, through the types its type names: type Json = string |
// JsonObject | readonly Json[], with interface JsonObject { [key: string]:
// Json }. Methods, function types, do not count.
func (l *loader) containsSelf(d *syntax.Decl, s *fileScope) bool {
	type at struct {
		t *syntax.TypeExpr
		s *fileScope
	}
	seen := map[*syntax.Decl]bool{}
	var walk func(t *syntax.TypeExpr, s *fileScope, depth int) bool
	walk = func(t *syntax.TypeExpr, s *fileScope, depth int) bool {
		if t == nil || depth > 64 || t.Kind == syntax.TypeFunc {
			// Through a method, as Moment's diff(other: MomentInput), a
			// type does not hold itself as data.
			return false
		}
		if t.Kind == syntax.TypeName {
			if e := l.member(s, t.Name); e != nil && e.typ != nil && e.typ.TypeDecl != nil {
				if e.typ == d {
					return true
				}
				if !seen[e.typ] {
					seen[e.typ] = true
					if walk(e.typ.TypeDecl.Type, e.scope, depth+1) {
						return true
					}
					for _, x := range e.typ.TypeDecl.Extends {
						if walk(x, e.scope, depth+1) {
							return true
						}
					}
				}
			}
		}
		next := []at{{t.Elem, s}}
		for _, x := range t.Args {
			next = append(next, at{x, s})
		}
		for _, x := range t.Members {
			next = append(next, at{x, s})
		}
		for _, f := range t.Fields {
			next = append(next, at{f.Type, s})
		}
		for _, n := range next {
			if walk(n.t, n.s, depth+1) {
				return true
			}
		}
		return false
	}
	seen[d] = true
	return walk(d.TypeDecl.Type, s, 0)
}

// origin identifies the declaration td of scope s across packages: its
// file, with symbolic links resolved (pnpm links a workspace package into
// each consumer's node_modules), and its position there.
func origin(s *fileScope, td *syntax.TypeDecl) string {
	path := s.path
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	return fmt.Sprintf("%s:%d:%d:%s", path, td.Pos.Line, td.Pos.Col, td.Name)
}

// genericDecl adds a generic interface or class to the module with its
// type parameters kept, for the checker to instantiate with the type
// arguments of each use, and returns its name there.
func (l *loader) genericDecl(d *syntax.Decl, s *fileScope, want string) (string, error) {
	var args []*syntax.TypeExpr
	for _, tp := range d.TypeDecl.TypeParams {
		args = append(args, &syntax.TypeExpr{Pos: d.TypeDecl.Pos, Kind: syntax.TypeName, Name: tp.Name, TypeVar: true})
	}
	return l.typeName(d, s, want, args)
}

// isGeneric reports whether sub keeps the type parameters of td, as
// genericDecl lowers it.
func isGeneric(td *syntax.TypeDecl, sub substs) bool {
	for _, tp := range td.TypeParams {
		b := sub[tp.Name]
		if b == nil || b.done == nil || !b.done.TypeVar || b.done.Name != tp.Name {
			return false
		}
	}
	return len(td.TypeParams) > 0
}

// needsArgs reports whether a type parameter of td has no default.
func needsArgs(td *syntax.TypeDecl) bool {
	for _, tp := range td.TypeParams {
		if tp.Default == nil {
			return true
		}
	}
	return false
}

// lowerDecl lowers a type declaration. Classes and interfaces with methods
// become handles: their values stay JavaScript objects whose methods the
// program calls. Other types are data.
func (l *loader) lowerDecl(td *syntax.TypeDecl, s *fileScope, sub substs, name string) (*syntax.TypeDecl, error) {
	out := &syntax.TypeDecl{Pos: td.Pos, Name: name, Exported: true}
	if td.Type == nil || td.Type.Kind != syntax.TypeObject || len(td.Extends) == 0 && !td.Class && !hasMethods(rawOf(td.Type, s, sub)) {
		t, err := l.lowerType(td.Type, s, sub, data)
		if err != nil {
			return nil, err
		}
		out.Type = t
		return out, nil
	}
	fields, err := l.members(td, s, sub, 0)
	if err != nil {
		return nil, err
	}
	if !td.Class && !hasRequiredMethods(fields) {
		// Data: an interface whose methods are all optional is an options
		// object, whose methods are callbacks the program may set.
		obj, err := l.objectOf(td.Pos, fields, data)
		if err != nil {
			return nil, err
		}
		out.Type = obj
		return out, nil
	}
	selfType := named(name)
	if isGeneric(td, sub) {
		// this is List<T>.
		for _, tp := range td.TypeParams {
			selfType.Args = append(selfType.Args, sub[tp.Name].done)
		}
	}
	self := lowered(selfType)
	out.Handle, out.Class = true, td.Class
	l.handles[name] = true
	out.Type = &syntax.TypeExpr{Pos: td.Pos, Kind: syntax.TypeObject}
	out.Skipped = map[string]string{}
	kept := map[string]bool{}
	var expanded []rawField
	for _, rf := range fields {
		if sigs := callSignatures(rf.f.Type); sigs != nil {
			for _, sig := range sigs {
				expanded = append(expanded, rawField{&syntax.Field{Pos: rf.f.Pos, Name: rf.f.Name, Optional: rf.f.Optional, Type: sig}, rf.scope, rf.substs})
			}
			continue
		}
		expanded = append(expanded, rf)
	}
	for _, rf := range expanded {
		f := rf.f
		fsub := rf.substs.with("this", self)
		if f.Type != nil && f.Type.Kind == syntax.TypeFunc {
			lf, err := l.function(funcOf(f.Name, f.Type), rf.scope, fsub)
			if err != nil {
				if !kept[f.Name] {
					out.Skipped[f.Name] = err.Error()
				}
				continue
			}
			delete(out.Skipped, f.Name)
			kept[f.Name] = true
			out.Type.Fields = append(out.Type.Fields, &syntax.Field{Pos: f.Pos, Name: f.Name, Optional: f.Optional, Type: funcType(lf)})
			continue
		}
		ft, err := l.lowerType(f.Type, rf.scope, fsub, data)
		if err != nil {
			out.Skipped[f.Name] = err.Error()
			continue
		}
		kept[f.Name] = true
		out.Type.Fields = append(out.Type.Fields, &syntax.Field{Pos: f.Pos, Name: f.Name, Optional: f.Optional, Type: ft})
	}
	for _, ctor := range td.Ctors {
		c := *ctor
		c.Result = named("this")
		lf, err := l.function(funcOf("constructor", &c), s, sub.with("this", self))
		if err != nil {
			continue
		}
		out.Ctors = append(out.Ctors, &syntax.TypeExpr{Pos: ctor.Pos, Kind: syntax.TypeFunc, Params: lf.Params, Result: lf.Result})
	}
	if td.Class && len(td.Ctors) == 0 {
		// A class without a declared constructor takes no arguments.
		out.Ctors = append(out.Ctors, &syntax.TypeExpr{Pos: td.Pos, Kind: syntax.TypeFunc, Result: named(name)})
	}
	return out, nil
}

func rawOf(t *syntax.TypeExpr, s *fileScope, sub substs) []rawField {
	var out []rawField
	for _, f := range t.Fields {
		out = append(out, rawField{f, s, sub})
	}
	return out
}
