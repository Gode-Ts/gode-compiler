package check

import (
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// Classes as types: new (...args: any[]) => T, which a class of the
// program passes as, its instances passing as T; an object type of what
// only a class has ({ readonly prototype: object }, or a property keyed
// by a symbol, [key]?: M); and the intersection of either with an object
// type of such properties, as ProviderClass<T> & { readonly [key]?: M }.
// Go holds one as a *godeCtor: the class, and how new makes a T of it.

// classShaped reports whether an object type is a class's: it reads the
// prototype, or a property keyed by a symbol.
func classShaped(te *syntax.TypeExpr) bool {
	if te == nil || te.Kind != syntax.TypeObject {
		return false
	}
	for _, f := range te.Fields {
		if f.Computed || f.Name == "prototype" {
			return true
		}
	}
	return false
}

// SymbolKey is the name of the property [key] of an object type, key
// the const that holds the symbol: one for each const of the program.
func SymbolKey(name string) string { return "[" + name + "]" }

// IsSymbolKey reports whether a property name is a SymbolKey.
func IsSymbolKey(name string) bool { return strings.HasPrefix(name, "[") }

// symbolConst reports whether name is a const of the module that holds
// a symbol, Symbol(...) or Symbol.for(...), which [name] keys a property
// by.
func (c *Checker) symbolConst(name string) bool {
	top := c.topVars[name]
	if top == nil || !top.stmt.Const {
		return false
	}
	call, ok := top.stmt.Value.(*syntax.CallExpr)
	if !ok {
		return false
	}
	switch fn := call.Fn.(type) {
	case *syntax.Ident:
		return fn.Name == "Symbol"
	case *syntax.MemberExpr:
		id, ok := fn.X.(*syntax.Ident)
		return ok && id.Name == "Symbol" && fn.Name == "for"
	}
	return false
}

// ctorType resolves new (...) => T, and abstract new.
func (c *Checker) ctorType(te *syntax.TypeExpr) *Type {
	params := &syntax.TypeExpr{Pos: te.Pos, Kind: syntax.TypeFunc, Params: te.Params, Result: &syntax.TypeExpr{Pos: te.Pos, Kind: syntax.TypeName, Name: "void"}}
	saved := c.anyArgs
	c.anyArgs = true
	fn := c.resolveType(params)
	c.anyArgs = saved
	if fn.Kind != KFunc {
		return Invalid
	}
	if r := te.Result; r != nil && r.Kind == syntax.TypeName && r.Name == "any" && len(r.Args) == 0 {
		// new (...args: any[]) => any: a class whatever it makes, its
		// instance read as unknown.
		fn.Func.Result = Unknown
	} else {
		fn.Func.Result = c.resolveType(te.Result)
	}
	return &Type{Kind: KCtor, Func: fn.Func, Abstract: te.Name == "abstract", Struct: &Struct{}}
}

// classShape is the KCtor of a class-shaped object type.
func (c *Checker) classShape(te *syntax.TypeExpr) *Type {
	return &Type{Kind: KCtor, Struct: &Struct{Fields: c.fields(te)}}
}

// ctorIntersection is A & B of a class type and object types: one class
// type, of A's new and the properties of each.
func (c *Checker) ctorIntersection(te *syntax.TypeExpr) (*Type, bool) {
	parts := make([]*Type, len(te.Members))
	ctor := false
	for i, m := range te.Members {
		parts[i] = c.resolveType(m)
		if parts[i].Kind == KInvalid {
			return Invalid, true
		}
		ctor = ctor || parts[i].Kind == KCtor
	}
	if !ctor {
		return nil, false
	}
	out := &Type{Kind: KCtor, Struct: &Struct{}}
	for i, t := range parts {
		switch {
		case t.Kind == KCtor:
			if t.Func != nil {
				if out.Func != nil {
					c.errorf(te.Members[i].Pos, "GODE_TYPE_001", "an intersection of two new (...) signatures is not supported")
					return Invalid, true
				}
				out.Func, out.Abstract = t.Func, t.Abstract
			}
			out.Struct.Fields = mergeFields(out.Struct.Fields, t.Struct.Fields)
		case t.Kind == KStruct && !t.Struct.External && t.Struct.Class == nil:
			out.Struct.Fields = mergeFields(out.Struct.Fields, t.Struct.Fields)
		default:
			c.errorf(te.Members[i].Pos, "GODE_TYPE_001", "a class type intersects object types, not %s", t)
			return Invalid, true
		}
	}
	return out, true
}

// ctorString writes a class type as TypeScript does.
func ctorString(t *Type) string {
	var parts []string
	if t.Func != nil {
		fn := (&Type{Kind: KFunc, Func: t.Func}).String()
		if t.Abstract {
			fn = "abstract new " + fn
		} else {
			fn = "new " + fn
		}
		parts = append(parts, "("+fn+")")
	}
	if len(t.Struct.Fields) > 0 || t.Func == nil {
		parts = append(parts, (&Type{Kind: KStruct, Struct: t.Struct}).String())
	}
	return strings.Join(parts, " & ")
}

func identicalFuncs(a, b *Func) bool {
	return Identical(&Type{Kind: KFunc, Func: a}, &Type{Kind: KFunc, Func: b})
}

func identicalProps(a, b *Struct) bool {
	if len(a.Fields) != len(b.Fields) {
		return false
	}
	for i, f := range a.Fields {
		g := b.Fields[i]
		if f.Name != g.Name || f.Optional != g.Optional || !Identical(f.Type, g.Type) {
			return false
		}
	}
	return true
}

// anyArgs reports whether a new (...) takes any arguments, as
// (...args: any[]) does.
func anyArgs(fn *Func) bool {
	return fn.Rest && len(fn.Params) == 1 && fn.Params[0].Kind == KArray && fn.Params[0].Elem.Kind == KUnknown && len(fn.Params[0].Elem.Members) == 0
}

// newAssignable reports whether what src's new takes and makes passes as
// dst's.
func newAssignable(src, dst *Func) bool {
	if !Assignable(src.Result, dst.Result) {
		return false
	}
	if anyArgs(dst) || anyArgs(src) {
		return true
	}
	if src.Rest != dst.Rest || len(src.Params) < len(dst.Params) {
		return false
	}
	for i, p := range src.Params {
		if i >= len(dst.Params) {
			if !optionalParam(p) {
				return false
			}
			continue
		}
		if !Assignable(dst.Params[i], p) {
			return false
		}
	}
	return true
}

func optionalParam(t *Type) bool {
	return t.Kind == KNullable && t.Undef || t.Kind == KUnknown
}

// ClassNew is the new (...) of a class of the program: what its
// constructor takes, and its instances.
func ClassNew(ci *ClassInfo) *Func {
	fn := &Func{Result: ci.Type}
	if ci.Ctor != nil {
		fn.Params, fn.Names, fn.Rest = ci.Ctor.Type.Params, ci.Ctor.Type.Names, ci.Ctor.Type.Rest
	}
	return fn
}

// ctorAssignable reports whether src, a class or a class type, passes as
// the class type dst.
// IsClassList reports a KCtor of a list of classes, whose classes Go
// makes each other class type of as it is read as one.
func IsClassList(t *Type) bool {
	return t != nil && t.Kind == KCtor && len(t.Classes) > 0
}

func ctorAssignable(src, dst *Type) bool {
	switch src.Kind {
	case KClassRef:
		ci := src.Ref.Class
		if dst.Func != nil {
			if ci == nil || ci.Abstract && !dst.Abstract || !newAssignable(ClassNew(ci), dst.Func) {
				return false
			}
		}
		for _, f := range dst.Struct.Fields {
			switch {
			case f.Name == "name":
				if !Assignable(String, f.Type) {
					return false
				}
			case f.Name == "prototype" || f.Optional:
			case ci != nil && ci.Static(f.Name) != nil:
				// render: (props) => string, of a class with static
				// render(props): string.
				st := ci.Static(f.Name)
				if f.Type.Kind != KUnknown && !Assignable(&Type{Kind: KFunc, Func: st.Type}, f.Type) {
					return false
				}
			default:
				return false
			}
		}
		return true
	case KCtor:
		if len(src.Classes) > 0 && !Identical(src, dst) {
			// A class of a list: each class it may be passes as dst.
			for _, r := range src.Classes {
				if !ctorAssignable(&Type{Kind: KClassRef, Ref: r}, dst) {
					return false
				}
			}
			return true
		}
		if dst.Func != nil {
			if src.Func == nil || src.Abstract && !dst.Abstract || !newAssignable(src.Func, dst.Func) {
				return false
			}
		}
		for _, f := range dst.Struct.Fields {
			sf := fieldOf(src.Struct, f.Name)
			switch {
			case sf != nil:
				if sf.Optional && !f.Optional || !Assignable(sf.Type, f.Type) {
					return false
				}
			case f.Name == "name" || f.Name == "prototype" || f.Optional:
			default:
				return false
			}
		}
		return true
	}
	return false
}

// IsClassValue reports whether t is a class as a value: of a class type,
// or typeof C.
func IsClassValue(t *Type) bool { return t.Kind == KCtor || t.Kind == KClassRef }

// CtorField is the property name of the class type t reads.
func CtorField(t *Type, name string) *Field {
	if t.Kind != KCtor {
		return nil
	}
	return fieldOf(t.Struct, name)
}

// ctorMember types c.name of a class type.
func (c *Checker) ctorMember(e *syntax.MemberExpr, x *Type) *Type {
	if e.Name == "name" {
		c.Info.Members[e] = &MemberInfo{Builtin: "ctor.name"}
		return String
	}
	if f := fieldOf(x.Struct, e.Name); f != nil && e.Name != "prototype" {
		// page.render of a class type that names it: the class's
		// static method, read as the property's type.
		c.Info.Members[e] = &MemberInfo{Builtin: "ctor.static", Field: f}
		if f.Optional {
			return UndefOf(f.Type)
		}
		return f.Type
	}
	c.errorf(e.Pos, "GODE_SUBSET_001", "%s of a class type is not supported: a class as a value has its name, and its properties keyed by a symbol, c[key]", e.Name)
	return Invalid
}

// ctorIndex types c[key] of a class type, key a const of a symbol.
func (c *Checker) ctorIndex(e *syntax.IndexExpr, x *Type) *Type {
	id, ok := e.Index.(*syntax.Ident)
	if !ok || c.module.syms[id.Name] == nil || c.scope.lookup(id.Name) != c.module.syms[id.Name] || !c.symbolConst(id.Name) {
		c.errorf(e.Pos, "GODE_SUBSET_001", "a class type is read by a const of a symbol, as c[key]")
		return Invalid
	}
	c.expr(e.Index, nil)
	f := CtorField(x, SymbolKey(id.Name))
	if f == nil {
		c.errorf(e.Pos, "GODE_TYPE_001", "%s has no property [%s]", x, id.Name)
		return Invalid
	}
	if f.Optional {
		return UndefOf(f.Type)
	}
	return f.Type
}

// CtorNew is new c(...) of c a class type, or Reflect.construct(c,
// args): X reads c, Args are the arguments, the last one ...args, and
// Fn is what new calls, which may throw, as a constructor may.
type CtorNew struct {
	X    syntax.Expr
	Args []syntax.Expr
	Fn   *FuncInfo
	// Ref is the class X names, Reflect.construct(Repo, args), and As
	// the class type it passes as, of its constructor.
	Ref, As *Type
}

// newCtor types new c(...) of c a class type, or new config.Client(...)
// of a property of one.
func (c *Checker) newCtor(e *syntax.NewExpr) *Type {
	if len(e.TypeArgs) > 0 {
		c.errorf(e.Pos, "GODE_TYPE_002", "%s takes no type arguments", e.Name)
	}
	parts := strings.Split(e.Name, ".")
	var x syntax.Expr = &syntax.Ident{Pos: e.Pos, Name: parts[0]}
	for _, p := range parts[1:] {
		x = &syntax.MemberExpr{Pos: e.Pos, X: x, Name: p}
	}
	cn := &CtorNew{X: x, Args: e.Args}
	t := c.ctorNew(e.Pos, cn)
	if cn.Fn != nil {
		c.Info.CtorNews[e] = cn
	}
	return t
}

// reflectConstruct types Reflect.construct(c, args), new c(...args).
func (c *Checker) reflectConstruct(e *syntax.CallExpr) *Type {
	if len(e.Args) != 2 {
		c.errorf(e.Pos, "GODE_TYPE_002", "Reflect.construct takes the class and its arguments")
		c.args(e.Args)
		return Invalid
	}
	cn := &CtorNew{X: e.Args[0], Args: []syntax.Expr{&syntax.SpreadExpr{Pos: e.Args[1].ExprPos(), X: e.Args[1]}}}
	t := c.ctorNew(e.Pos, cn)
	if cn.Fn != nil {
		c.Info.CtorCalls[e] = cn
	}
	return t
}

// ctorNew types new of cn.X, a class type, on cn.Args.
func (c *Checker) ctorNew(pos syntax.Pos, cn *CtorNew) *Type {
	t := c.expr(cn.X, nil)
	fail := func(format string, args ...any) *Type {
		c.errorf(pos, "GODE_TYPE_002", format, args...)
		c.args(cn.Args)
		return Invalid
	}
	if t.Kind == KClassRef && t.Ref.Class != nil {
		// Reflect.construct(Repo, deps): new Repo(...deps), each read
		// as the constructor's parameter, as TypeScript types the
		// arguments any.
		ci := t.Ref.Class
		cn.Ref = t
		t = &Type{Kind: KCtor, Func: &Func{Params: []*Type{ArrayOf(Unknown)}, Names: []string{"args"}, Rest: true, Result: ci.Type}, Abstract: ci.Abstract, Struct: &Struct{}}
		cn.As = t
	}
	switch {
	case t.Kind == KInvalid:
		c.args(cn.Args)
		return Invalid
	case t.Kind == KNullable:
		return fail("%s may be undefined; check it first", describe(cn.X))
	case t.Kind != KCtor:
		return fail("new makes instances of classes, not of %s", t)
	case t.Func == nil:
		return fail("%s is not a class new can make: its type has no new (...)", describe(cn.X))
	case t.Abstract:
		return fail("cannot create an instance of an abstract class type")
	}
	fn := t.Func
	cn.Fn = &FuncInfo{Name: "new", Type: &Func{Params: fn.Params, Names: fn.Names, Rest: fn.Rest, Result: fn.Result, Throws: true}}
	c.noteCall(pos, cn.Fn)
	for i, a := range cn.Args {
		p := Unknown
		switch {
		case fn.Rest && i >= len(fn.Params)-1:
			p = fn.Params[len(fn.Params)-1].Elem
		case i < len(fn.Params):
			p = fn.Params[i]
		default:
			c.errorf(a.ExprPos(), "GODE_TYPE_002", "new takes %d argument(s)", len(fn.Params))
		}
		if sp, ok := a.(*syntax.SpreadExpr); ok {
			if i != len(cn.Args)-1 || !fn.Rest {
				c.errorf(a.ExprPos(), "GODE_SUBSET_001", "...args is the last argument of new of a class type of (...args) parameters")
			}
			at := c.expr(sp.X, ArrayOf(p))
			c.Info.Types[sp] = at
			if at.Kind != KArray && at.Kind != KInvalid {
				c.errorf(sp.Pos, "GODE_TYPE_002", "...%s spreads an array, not %s", describe(sp.X), at)
			} else if at.Kind == KArray && !Assignable(at.Elem, p) {
				c.errorf(sp.Pos, "GODE_TYPE_002", "expected %s[], got %s", p, at)
			}
			continue
		}
		c.want(a, c.expr(a, p), p)
	}
	return fn.Result
}

// definePropertyFn is what Object.defineProperty calls: it throws a
// TypeError for a property defined before, not configurable.
var definePropertyFn = &FuncInfo{Name: "defineProperty", GoName: "godeDefineProperty", Type: &Func{Result: Void, Throws: true}}

// defineProperty types Object.defineProperty(c, key, { value, ... }) of
// c a class: c[key] reads value then, key a symbol.
func (c *Checker) defineProperty(e *syntax.CallExpr) *Type {
	if len(e.Args) != 3 {
		c.errorf(e.Pos, "GODE_TYPE_002", "Object.defineProperty takes the object, the key and a descriptor")
		c.args(e.Args)
		return Invalid
	}
	t := c.expr(e.Args[0], nil)
	if t.Kind != KCtor && t.Kind != KClassRef {
		if t.Kind != KInvalid {
			c.errorf(e.Args[0].ExprPos(), "GODE_SUBSET_001", "Object.defineProperty is supported on classes, keyed by a symbol, not on %s", t)
		}
		c.args(e.Args[1:])
		return Invalid
	}
	if k := c.expr(e.Args[1], nil); k.Kind != KSymbol && k.Kind != KInvalid {
		c.errorf(e.Args[1].ExprPos(), "GODE_SUBSET_001", "Object.defineProperty of a class is keyed by a symbol, not %s", k)
	}
	c.noteCall(e.Pos, definePropertyFn)
	desc, ok := e.Args[2].(*syntax.ObjectLit)
	if !ok {
		c.errorf(e.Args[2].ExprPos(), "GODE_SUBSET_001", "Object.defineProperty takes its descriptor written out, as { value }")
		c.expr(e.Args[2], nil)
		return t
	}
	value := false
	for _, p := range desc.Props {
		switch {
		case p.Spread || p.KeyExpr != nil:
			c.errorf(p.Pos, "GODE_SUBSET_001", "a property descriptor names its properties: value, configurable, enumerable, writable")
			c.expr(p.Value, nil)
		case p.Key == "value":
			value = true
			c.expr(p.Value, nil)
		case p.Key == "configurable" || p.Key == "enumerable" || p.Key == "writable":
			c.want(p.Value, c.expr(p.Value, Bool), Bool)
		default:
			c.errorf(p.Pos, "GODE_SUBSET_001", "a property descriptor of %s is not supported: give its value", p.Key)
			c.expr(p.Value, nil)
		}
	}
	if !value {
		c.errorf(desc.Pos, "GODE_SUBSET_001", "a property descriptor gives the value")
	}
	return t
}

// classDecorators checks the @d of a class: each a function d takes the
// class with, called as JavaScript does once the class is made, the last
// one first; what d gives is not read.
func (c *Checker) classDecorators(cd *syntax.ClassDecl) {
	for _, f := range cd.Fields {
		if len(f.Decorators) > 0 {
			c.errorf(f.Pos, "GODE_SUBSET_001", "decorators of class properties are not supported, but the validation decorators of @zentra-os/decorators on a @ZentraCommand, @ZentraQuery or @ZentraEntity class")
		}
	}
	for _, m := range append([]*syntax.ClassMethod{cd.Ctor}, cd.Methods...) {
		if m != nil && len(m.Decorators) > 0 {
			c.errorf(m.Pos, "GODE_SUBSET_001", "decorators of methods are not supported, but @FactoryMethod of @zentra-os/decorators/validation")
		}
	}
	if len(cd.Decorators) == 0 {
		return
	}
	ref := c.classRef(cd.Name)
	if ref.Kind != KClassRef {
		return
	}
	savedScope, savedFn := c.scope, c.fn
	c.scope, c.fn = c.module, nil
	defer func() { c.scope, c.fn = savedScope, savedFn }()
	for _, d := range cd.Decorators {
		t := c.expr(d, nil)
		switch {
		case t.Kind == KInvalid:
			continue
		case t.Kind != KFunc:
			c.errorf(d.ExprPos(), "GODE_TYPE_001", "a decorator is a function that takes the class, not %s", t)
			continue
		}
		fn := t.Func
		switch {
		case len(fn.Params) == 0 || !Assignable(ref, fn.Params[0]):
			c.errorf(d.ExprPos(), "GODE_TYPE_001", "the decorator %s does not take the class %s", t, cd.Name)
			continue
		case len(fn.Params) > 1 && !optionalParam(fn.Params[1]):
			c.errorf(d.ExprPos(), "GODE_TYPE_001", "a class decorator takes the class alone, not %s", t)
			continue
		case fn.Async:
			c.errorf(d.ExprPos(), "GODE_SUBSET_001", "an async decorator is not supported")
			continue
		case fn.Result.Kind != KVoid:
			c.errorf(d.ExprPos(), "GODE_SUBSET_001", "a class decorator that returns a class is not supported yet: return nothing, as (target) => { ... }")
			continue
		}
		ref.Ref.Decorators = append(ref.Ref.Decorators, &Decorator{Expr: d, Type: fn})
	}
}

// ctorUnion is the union of class types ts as one class type: a class of
// any of them. A property all of them have, of one type, is as they
// have it; any other is optional (an object of the members' metadata
// keys). Their new (...) signatures, when they have them, are one. nil
// when ts are not all class types, or their properties of one name are
// of different types.
func ctorUnion(ts []*Type) *Type {
	out := &Type{Kind: KCtor, Struct: &Struct{}}
	for i, t := range ts {
		if t.Kind != KCtor {
			return nil
		}
		switch {
		case i == 0:
			out.Func, out.Abstract = t.Func, t.Abstract
		case out.Func == nil || t.Func == nil:
			out.Func = nil
		case !Identical(&Type{Kind: KFunc, Func: out.Func}, &Type{Kind: KFunc, Func: t.Func}):
			return nil
		default:
			out.Abstract = out.Abstract || t.Abstract
		}
	}
	if ts[0].Func != nil && out.Func == nil {
		return nil // some can be made with new, some not
	}
	for _, t := range ts {
		for _, f := range t.Struct.Fields {
			if old := fieldNamed(out.Struct, f.Name); old != nil {
				if !Identical(old.Type, f.Type) {
					return nil
				}
				continue
			}
			g := *f
			for _, u := range ts {
				if h := fieldNamed(u.Struct, f.Name); h == nil || h.Optional {
					g.Optional = true
				}
			}
			out.Struct.Fields = append(out.Struct.Fields, &g)
		}
	}
	return out
}
