package check

import (
	"sort"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// AdaptsTo reports whether an instance of a class, src, passes as dst, an
// object type of the program that no class implements, by its shape, as
// TypeScript lets it: a port of properties holding functions, each a
// method of the class taking what the port passes (an object of the
// port's own type read as the method's), or of properties, each the
// class's, passing as the port's in turn. OutboxTransactionClient, of
// the one Prisma delegate a function upserts with, is one such of a
// transaction client. Go makes the port's value of the instance.
func AdaptsTo(src, dst *Type) bool {
	return adaptsTo(src, dst, 0)
}

func adaptsTo(src, dst *Type, depth int) bool {
	if portAdapts(src, dst, depth) {
		return true
	}
	ci := classOf(src)
	if depth > 4 || ci == nil || src.Kind != KStruct || dst.Kind != KStruct || dst.Struct.Class != nil || dst.Struct.External || len(dst.Struct.Fields) == 0 || Assignable(src, dst) {
		return false
	}
	if dst.Struct.Implemented && ci.Implements(dst.Struct) {
		// A port the class names in implements: its own value of it.
		return false
	}
	for _, f := range dst.Struct.Fields {
		ft := NonNull(f.Type)
		if m := AdaptedMethod(ci, f.Name); m != nil {
			if m.progGeneric != nil && m.progGeneric.outer == nil {
				// A generic method not erased (eraseMethods): none to call.
				return false
			}
			if m.Type == nil || ft.Kind != KFunc || !methodAdaptsAt(m.Type, ft.Func, depth) {
				return false
			}
			continue
		}
		sf := ClassField(ci, f.Name)
		switch {
		case sf == nil || sf.Private:
			if f.Optional {
				continue
			}
			return false
		case Assignable(sf.Type, f.Type):
		case sf.Type.Kind != KNullable && adaptsTo(sf.Type, ft, depth+1):
		default:
			return false
		}
	}
	return true
}

// AdaptedMethod is the method name of ci that a port's function calls:
// of a generic method, its instance of unknown types (eraseMethods).
func AdaptedMethod(ci *ClassInfo, name string) *FuncInfo {
	m := ci.Method(name)
	if m != nil && m.Erased != nil {
		return m.Erased
	}
	return m
}

// eraseMethods makes, for each generic method of the class of t and of
// those it extends, and of the classes of their properties (a client's
// delegates), its instance with the type parameters unknown, which a
// port's generic function calls, as $transaction<T> of a Prisma client
// read as a port's $transaction<TValue>: one function for every type.
func (c *Checker) eraseMethods(pos syntax.Pos, t *Type) {
	c.eraseMethodsAt(pos, t, map[*ClassInfo]bool{}, 0)
}

func (c *Checker) eraseMethodsAt(pos syntax.Pos, t *Type, seen map[*ClassInfo]bool, depth int) {
	if depth > 4 {
		return
	}
	for k := classOf(t); k != nil && !seen[k]; k = k.Parent {
		seen[k] = true
		if k.Struct != nil {
			for _, f := range k.Struct.Fields {
				if !f.Private && f.Type != nil && classOf(NonNull(f.Type)) != nil {
					c.eraseMethodsAt(pos, NonNull(f.Type), seen, depth+1)
				}
			}
		}
		names := make([]string, 0, len(k.Methods))
		for name := range k.Methods {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			m := k.Methods[name]
			if m.progGeneric == nil || m.Erased != nil {
				continue
			}
			bind := map[string]*Type{}
			for name, t := range m.progGeneric.outer {
				// Of an instance of a generic class, its type arguments.
				bind[name] = t
			}
			for _, tp := range m.progGeneric.decl.TypeParams {
				bind[tp.Name] = Unknown
			}
			mark, funcs := len(c.diags), len(c.Info.Funcs)
			inst := c.progInstance(pos, m, bind)
			if inst != nil {
				c.funcResult(inst)
			}
			if len(c.diags) > mark {
				// Its body does not check at unknown types: none of the
				// instances it made is written.
				c.diags = c.diags[:mark]
				c.dropInstances(funcs)
				continue
			}
			m.Erased = inst
		}
	}
}

// ClassField is the property name of an instance of ci, of its class or
// one it extends.
func ClassField(ci *ClassInfo, name string) *Field {
	for k := ci; k != nil; k = k.Parent {
		if k.Struct == nil {
			continue
		}
		if f := fieldOf(k.Struct, name); f != nil {
			return f
		}
	}
	return nil
}

// methodAdapts reports whether a method of type m may stand for the
// function f of a port: it takes no more arguments than f gives, each
// of f's read as the method's, and gives what f gives, or an instance
// of a class that passes as it (topic(name) of a client, whose topic is
// a port's in turn).
func methodAdapts(m, f *Func) bool {
	return methodAdaptsAt(m, f, 0)
}

func methodAdaptsAt(m, f *Func, depth int) bool {
	if m.Rest || f.Rest || m.Async && !f.Async {
		return false
	}
	for _, extra := range m.Params[min(len(f.Params), len(m.Params)):] {
		// $transaction(fn, options?) as a port's $transaction(work): the
		// options the port does not pass, undefined.
		if extra.Kind != KNullable {
			return false
		}
	}
	for i, mp := range m.Params[:min(len(f.Params), len(m.Params))] {
		if !Assignable(f.Params[i], mp) && !ShapeConverts(f.Params[i], mp) && !callbackAdapts(f.Params[i], mp, depth) {
			return false
		}
	}
	if f.Result.Kind == KVoid {
		return true
	}
	return Assignable(m.Result, f.Result) || ShapeConverts(m.Result, f.Result) || m.Result.Kind != KNullable && adaptsTo(m.Result, NonNull(f.Result), depth+1)
}

// CallbackAdapts reports whether given, a function a port's function is
// passed, stands for taken, the one the method takes: each argument the
// method calls it with passes as given's, an instance of a class as a
// port (work(tx) of $transaction, tx the client, given a port's
// transaction), and what it gives as taken's.
func CallbackAdapts(given, taken *Type) bool { return callbackAdapts(given, taken, 0) }

func callbackAdapts(given, taken *Type, depth int) bool {
	if given.Kind != KFunc || taken.Kind != KFunc || depth > 4 {
		return false
	}
	g, t := given.Func, taken.Func
	if g.Async != t.Async || g.Throws != t.Throws || g.Rest || t.Rest || g.NPMCallback || t.NPMCallback || g.Generic != nil || len(g.Params) > len(t.Params) {
		return false
	}
	for j, gp := range g.Params {
		tp := t.Params[j]
		if !Assignable(tp, gp) && !(tp.Kind != KNullable && adaptsTo(tp, NonNull(gp), depth+1)) {
			return false
		}
	}
	return t.Result.Kind == KVoid || Assignable(g.Result, t.Result) || ShapeConverts(g.Result, t.Result)
}

// ShapeConverts reports whether a value of the data type a is read as b
// through its properties: objects of each other's properties (one may
// leave out optional ones), arrays of such elements, or a Record and an
// object type of optional properties.
func ShapeConverts(a, b *Type) bool {
	return shapeConverts(a, b, 0)
}

func shapeConverts(a, b *Type, depth int) bool {
	if depth > 8 {
		return false
	}
	if Identical(a, b) || Assignable(a, b) {
		return true
	}
	if a.Kind == KNullable || b.Kind == KNullable {
		return b.Kind == KNullable && shapeConverts(NonNull(a), NonNull(b), depth+1)
	}
	plain := func(t *Type) bool {
		return t.Kind == KStruct && t.Struct.Class == nil && !t.Struct.External && !HasMethods(t)
	}
	switch {
	case a.Kind == KArray && b.Kind == KArray:
		return shapeConverts(a.Elem, b.Elem, depth+1)
	case IsResultLike(a) && IsResultLike(b) && a.Lib == b.Lib && a.Either == b.Either:
		// ResultAsync<Summary, Error> as ResultAsync<RuntimeResult, Error>,
		// of objects of the same properties: each side read as the other.
		return shapeConverts(a.Members[0], b.Members[0], depth+1) && shapeConverts(a.Members[1], b.Members[1], depth+1)
	case a.Kind == KRecord && plain(b):
		// update: Record<string, never> read as { payloadJson?: string }:
		// the entries it has, of the properties' types.
		if !allOptional(b.Struct) {
			return false
		}
		for _, f := range b.Struct.Fields {
			if !shapeConverts(a.Elem, NonNull(f.Type), depth+1) && a.Elem.Kind != KVoid {
				return false
			}
		}
		return true
	case plain(a) && plain(b):
		for _, f := range b.Struct.Fields {
			g := fieldOf(a.Struct, f.Name)
			if g == nil {
				if !f.Optional {
					return false
				}
				continue
			}
			ft := f.Type
			if f.Optional {
				ft = NullableOf(ft)
			}
			gt := g.Type
			if g.Optional {
				gt = NullableOf(gt)
			}
			if !shapeConverts(gt, ft, depth+1) {
				return false
			}
		}
		return true
	}
	return false
}

// ClassFieldOf is the property name of the object type st.
func ClassFieldOf(st *Struct, name string) *Field {
	return fieldOf(st, name)
}

// PortAdapts reports whether src, an object type of the program of
// functions (a port, not a class's), passes as dst, another port of some
// of its functions, as TypeScript lets it: each of dst's a function of
// src's taking what dst's passes and giving what it gives read as dst's
// (OutboxTransaction as DeadLetterTransaction, whose outbox.findUnique
// gives a row of fewer properties), or a property of the same type, or
// an object of functions passing so in turn. Go makes dst's value of src,
// of src's functions.
func PortAdapts(src, dst *Type) bool { return portAdapts(src, dst, 0) }

func portAdapts(src, dst *Type, depth int) bool {
	port := func(t *Type) bool {
		return t.Kind == KStruct && t.Struct.Class == nil && !t.Struct.External && len(t.Struct.Fields) > 0
	}
	if depth > 4 || !port(src) || !port(dst) || Identical(src, dst) || dst.Struct.Implemented || src.Struct.Implemented {
		return false
	}
	funcs := false
	for _, f := range dst.Struct.Fields {
		g := fieldOf(src.Struct, f.Name)
		if g == nil || g.Private {
			if f.Optional {
				continue
			}
			return false
		}
		if g.Optional && !f.Optional {
			return false
		}
		gt, ft := NonNull(g.Type), NonNull(f.Type)
		switch {
		case Identical(g.Type, f.Type):
		case g.Optional || g.Type.Kind == KNullable:
			// One that may be undefined: only as it is.
			return false
		case gt.Kind == KFunc && ft.Kind == KFunc && gt.Func.Generic == nil && ft.Func.Generic == nil && methodAdaptsAt(gt.Func, ft.Func, depth):
			funcs = true
		case portAdapts(gt, ft, depth+1):
			funcs = true
		default:
			return false
		}
	}
	return funcs
}
