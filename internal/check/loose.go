package check

import "github.com/Gode-Ts/gode-compiler/internal/syntax"

// LooseAdaptsTo reports whether an instance of a class, src, passes as dst,
// a port of the program, as client as unknown as Port makes it, which
// TypeScript does not check: each of dst's functions a method of the
// class taking no more arguments than the port's, each of dst's
// properties the class's, of which what one side gives and the other
// reads, of types that differ, is read through its data (an object of
// a port's Record<string, unknown> as a Prisma delegate's arguments, a
// row as the port's), an instance as a port in turn (the client a
// $transaction passes as the port's transaction), a function as the
// other's of such parameters and result. JavaScript passes the values
// as they are; Go makes the port's value of the instance, which reads
// each as the other's type.
func LooseAdaptsTo(src, dst *Type) bool { return looseAdaptsTo(src, dst, 0) }

func looseAdaptsTo(src, dst *Type, depth int) bool {
	ci := classOf(src)
	if depth > 12 || ci == nil || src.Kind != KStruct || dst.Kind != KStruct || dst.Struct.Class != nil || dst.Struct.External || len(dst.Struct.Fields) == 0 {
		return false
	}
	if dst.Struct.Implemented && ci.Implements(dst.Struct) {
		return false
	}
	for _, f := range dst.Struct.Fields {
		ft := NonNull(f.Type)
		if m := AdaptedMethod(ci, f.Name); m != nil {
			if m.progGeneric != nil && m.progGeneric.outer == nil {
				return false // a generic method not erased: none to call
			}
			if m.Type == nil || ft.Kind != KFunc || !looseMethod(m.Type, ft.Func, depth) {
				return false
			}
			continue
		}
		sf := ClassField(ci, f.Name)
		if sf == nil || sf.Private {
			if f.Optional {
				continue
			}
			return false
		}
		if !looseValue(sf.Type, f.Type, depth+1) {
			return false
		}
	}
	return true
}

// looseMethod reports whether a method of type m stands for the port's
// function f, looseAdaptsTo's: the arguments f gives, each read as the
// method's, and what it gives as f's.
func looseMethod(m, f *Func, depth int) bool {
	if f.Rest || m.Async && !f.Async || m.Generic != nil {
		return false
	}
	fixed := len(m.Params)
	if m.Rest {
		fixed-- // values ...unknown, of $queryRaw: none passed
	}
	if len(f.Params) > fixed {
		return false
	}
	for _, extra := range m.Params[len(f.Params):fixed] {
		if extra.Kind != KNullable {
			return false
		}
	}
	for i, p := range f.Params {
		if !looseValue(p, m.Params[i], depth+1) {
			return false
		}
	}
	return f.Result.Kind == KVoid || looseValue(m.Result, f.Result, depth+1)
}

// looseValue reports whether a value of type a may be read as one of type
// b, looseAdaptsTo's.
func looseValue(a, b *Type, depth int) bool {
	if depth > 16 {
		return false
	}
	if Assignable(a, b) || ShapeConverts(a, b) || CallbackAdapts(a, b) {
		return true
	}
	na, nb := NonNull(a), NonNull(b)
	if na.Kind == KFunc || nb.Kind == KFunc {
		if na.Kind != KFunc || nb.Kind != KFunc {
			return false
		}
		// The function given, g, called as t: what t's caller passes
		// read as g's, and what g gives as t's.
		g, t := na.Func, nb.Func
		if g.Rest || t.Rest || g.Generic != nil || t.Generic != nil || g.NPMCallback || t.NPMCallback || g.Async != t.Async || g.Throws != t.Throws || len(g.Params) > len(t.Params) {
			return false
		}
		for i := range g.Params {
			if !looseValue(t.Params[i], g.Params[i], depth+1) {
				return false
			}
		}
		return t.Result.Kind == KVoid || g.Result.Kind != KVoid && looseValue(g.Result, t.Result, depth+1)
	}
	if classOf(na) != nil {
		return looseAdaptsTo(na, nb, depth+1)
	}
	return looseData(na) && looseData(nb)
}

// looseData reports whether a value of type t is data, which Go reads as
// another type through its JSON: no function, instance or Result.
func looseData(t *Type) bool {
	if t.Kind == KFunc || t.Kind == KVoid || t.Kind == KInvalid || classOf(t) != nil || IsResultLike(t) || HasMethods(t) {
		return false
	}
	if t.Kind == KStruct {
		for _, f := range t.Struct.Fields {
			if f.Type != nil && NonNull(f.Type).Kind == KFunc {
				return false
			}
		}
	}
	return true
}

// eraseFitting erases the generic methods (eraseMethods) of each class
// that has every property port requires, which an unknown read as the
// port may hold: Go makes the port's value of such an instance
// (LooseAdaptsTo), calling its methods at unknown types.
func (c *Checker) eraseFitting(pos syntax.Pos, port *Type) {
	if port.Kind != KStruct || port.Struct.Class != nil || port.Struct.External {
		return
	}
	for _, ci := range c.Info.Classes {
		if ci.Struct == nil || ci.Implements(port.Struct) {
			continue
		}
		fits := true
		for _, f := range port.Struct.Fields {
			if !f.Optional && ci.Method(f.Name) == nil && ClassField(ci, f.Name) == nil {
				fits = false
				break
			}
		}
		if fits {
			c.eraseMethods(pos, &Type{Kind: KStruct, Struct: ci.Struct})
		}
	}
}

// PortLike reports whether t is an object type of the program holding
// functions, its own or those of an object it holds (a client of
// delegates, client.cursor.findUnique): a port, whose value an instance
// of a class may stand for.
func PortLike(t *Type) bool { return portLike(t, 0) }

func portLike(t *Type, depth int) bool {
	if depth > 4 || t.Kind != KStruct || t.Struct.Class != nil || t.Struct.External {
		return false
	}
	if HasMethods(t) {
		return true
	}
	for _, f := range t.Struct.Fields {
		if f.Type != nil && portLike(NonNull(f.Type), depth+1) {
			return true
		}
	}
	return false
}
