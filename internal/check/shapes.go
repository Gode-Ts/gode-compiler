package check

import (
	"slices"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// shapeUnion is the element type of an array literal of no type whose
// objects are of different shapes, as a module's providers ({ provide,
// useClass: Clock }, { provide, useFactory: (ids: unknown) => ... }):
// as TypeScript reads it, the union of their shapes, each property of a
// literal widened, with the members of the spreads of such lists
// (...(ok ? [{ ... }] : []), ...moreProviders()). It is nil when an
// element is not such an object, or when they are of one shape.
func (c *Checker) shapeUnion(elems []syntax.Expr) *Type {
	mark := len(c.diags)
	defer func() { c.diags = c.diags[:mark] }()
	var members []*Type
	add := func(t *Type) {
		for i, m := range members {
			if Identical(m, t) {
				return
			}
			if j := joinClasses(m, t); j != nil {
				// { useClass: Clock } and { useClass: Ids }: one shape,
				// of a class type of both.
				members[i] = j
				return
			}
		}
		members = append(members, t)
	}
	objects := 0
	var leaf func(x syntax.Expr) bool
	var spread func(x syntax.Expr) bool
	leaf = func(x syntax.Expr) bool {
		switch x := x.(type) {
		case *syntax.ObjectLit:
			s := c.objectShape(x)
			if s == nil {
				return false
			}
			add(s)
			objects++
			return true
		case *syntax.SpreadExpr:
			return spread(x.X)
		}
		return false
	}
	spread = func(x syntax.Expr) bool {
		switch x := x.(type) {
		case *syntax.ArrayLit:
			for _, el := range x.Elems {
				if !leaf(el) {
					return false
				}
			}
			return true
		case *syntax.CondExpr:
			return spread(x.Then) && spread(x.Else)
		}
		if hasFunc(x) {
			return false
		}
		t := c.expr(x, nil)
		if t.Kind != KArray {
			return false
		}
		switch el := t.Elem; {
		case anonStruct(el):
			add(el)
		case IsObjectUnion(el):
			for _, m := range el.Members {
				if !anonStruct(m) {
					return false
				}
				add(m)
			}
		default:
			return false
		}
		return true
	}
	for _, x := range elems {
		if !leaf(x) {
			return nil
		}
	}
	if objects == 0 || len(members) < 2 {
		return nil
	}
	return &Type{Kind: KOneOf, Members: members}
}

// objectShape is the type of the object literal o as an element of a
// list of objects of different shapes: its properties, those of literals
// widened, an arrow's of the types its parameters are written with. It
// is nil of one with spreads, getters, computed keys, or a function
// whose parameters have no types.
func (c *Checker) objectShape(o *syntax.ObjectLit) *Type {
	st := &Struct{}
	seen := map[string]bool{}
	for _, p := range o.Props {
		if p.Spread || p.Getter || p.KeyExpr != nil || p.Value == nil || seen[p.Key] {
			return nil
		}
		seen[p.Key] = true
		var t *Type
		switch v := p.Value.(type) {
		case *syntax.ArrowFunc:
			t = c.arrowShape(v)
		case *syntax.ObjectLit:
			t = c.objectShape(v)
		default:
			if hasFunc(v) {
				return nil
			}
			t = c.expr(v, nil)
		}
		if t == nil || t.Kind == KInvalid || t.Kind == KVoid || t.Kind == KNull {
			return nil
		}
		st.Fields = append(st.Fields, &Field{Name: p.Key, GoName: exportedField(p.Key), Type: widenLiteral(t)})
	}
	return &Type{Kind: KStruct, Struct: st}
}

// arrowShape is the type of an arrow written with the types of its
// parameters, of a result of its written type or unknown; nil of one
// whose parameters have no types.
func (c *Checker) arrowShape(a *syntax.ArrowFunc) *Type {
	if len(a.TypeParams) > 0 {
		return nil
	}
	f := &Func{Async: a.Async, Result: Unknown}
	for _, p := range a.Params {
		if p.Type == nil || p.Rest || p.Default != nil || len(p.Destructure) > 0 {
			return nil
		}
		f.Params = append(f.Params, c.resolveType(p.Type))
	}
	if a.Result != nil {
		f.Result = c.resolveType(a.Result)
	}
	return &Type{Kind: KFunc, Func: f}
}

// widenLiteral is the type a literal is kept as in a mutable list: "a"
// a string.
func widenLiteral(t *Type) *Type {
	if t.Kind == KString && t.Keys != nil {
		return String
	}
	return t
}

// joinClasses is the shape of objects a and b whose properties are the
// same but for classes, Clock in one and Ids in the other: those of a
// class type of them all. It is nil of other shapes.
func joinClasses(a, b *Type) *Type {
	if !anonStruct(a) || !anonStruct(b) || len(a.Struct.Fields) != len(b.Struct.Fields) {
		return nil
	}
	classes := func(t *Type) []*ClassRef {
		switch {
		case t.Kind == KClassRef && t.Ref != nil:
			return []*ClassRef{t.Ref}
		case t.Kind == KCtor && len(t.Classes) > 0:
			return t.Classes
		}
		return nil
	}
	st := &Struct{}
	joined := false
	for i, f := range a.Struct.Fields {
		g := b.Struct.Fields[i]
		if f.Name != g.Name || f.Optional != g.Optional {
			return nil
		}
		nf := *f
		if !Identical(f.Type, g.Type) {
			ca, cb := classes(f.Type), classes(g.Type)
			if ca == nil || cb == nil {
				return nil
			}
			all := append([]*ClassRef{}, ca...)
			for _, k := range cb {
				if !slices.Contains(all, k) {
					all = append(all, k)
				}
			}
			nf.Type = &Type{Kind: KCtor, Struct: &Struct{}, Classes: all}
			joined = true
		}
		st.Fields = append(st.Fields, &nf)
	}
	if !joined {
		return nil
	}
	return &Type{Kind: KStruct, Struct: st}
}
