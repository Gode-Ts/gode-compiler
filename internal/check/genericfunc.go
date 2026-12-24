package check

import (
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// A generic method of an object type of the program, as a port's
//
//	run<T>(input: { work: (tx: Tx) => ResultAsync<T, Error> }): ResultAsync<T, Error>
//	$transaction<T>(work: (tx: Tx) => Promise<T>): Promise<T>
//
// is one Go function for every T, as TypeScript erases T: the method's
// type is it with them unknown, which values implementing it are checked
// against; each call infers them, or takes them as written, and is
// checked as the instance, whose arguments are converted to the method's
// and whose result, an any where T was, is read as the instance's.
type GenericFunc struct {
	decl  *syntax.TypeExpr // the syntax.TypeFunc
	outer map[string]*Type
	path  string
}

// genericFuncType resolves te, a function type with type parameters.
func (c *Checker) genericFuncType(te *syntax.TypeExpr) *Type {
	plain := *te
	plain.TypeParams = nil
	with := func(probe *Type) *Type {
		bind := map[string]*Type{}
		for name, t := range c.typeArgs {
			bind[name] = t
		}
		for _, tp := range te.TypeParams {
			bind[tp.Name] = probe
		}
		var t *Type
		c.withTypeArgs(bind, func() { t = c.resolveType(&plain) })
		return t
	}
	erased := with(Unknown)
	if erased.Kind != KFunc {
		return erased
	}
	fn := *erased.Func
	fn.Generic = &GenericFunc{decl: te, outer: c.typeArgs, path: c.path}
	return &Type{Kind: KFunc, Func: &fn}
}

// SameRepr reports whether Go holds values of a and b alike, as a call of
// a generic method passes them (sameRepr).
func SameRepr(a, b *Type) bool { return sameRepr(a, b) }

// sameRepr reports whether a and b have the same Go type, but for the
// values of Results, which Go keeps as any.
func sameRepr(a, b *Type) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if IsResultLike(a) && IsResultLike(b) {
		return IsResult(a) == IsResult(b)
	}
	if a.Kind != b.Kind {
		return false
	}
	switch a.Kind {
	case KFunc:
		x, y := a.Func, b.Func
		if len(x.Params) != len(y.Params) || x.Async != y.Async || x.Throws != y.Throws || x.Rest != y.Rest || !sameRepr(x.Result, y.Result) {
			return false
		}
		for i := range x.Params {
			if !sameRepr(x.Params[i], y.Params[i]) {
				return false
			}
		}
		return true
	case KArray, KRecord, KSet:
		return sameRepr(a.Elem, b.Elem)
	case KNullable:
		return a.Undef == b.Undef && sameRepr(a.Elem, b.Elem)
	case KMap:
		return sameRepr(a.Key, b.Key) && sameRepr(a.Elem, b.Elem)
	case KCtor:
		// A class, whatever its instances: Go's *godeCtor.
		return true
	case KStruct:
		if a.Struct == b.Struct {
			return true
		}
		if a.Struct == nil || b.Struct == nil || a.Struct.Class != nil || b.Struct.Class != nil || len(a.Struct.Fields) != len(b.Struct.Fields) {
			return false
		}
		for i, f := range a.Struct.Fields {
			g := b.Struct.Fields[i]
			if f.Name != g.Name || f.Optional != g.Optional || !sameRepr(f.Type, g.Type) {
				return false
			}
		}
		return true
	}
	return Identical(a, b)
}

// genericValueCall infers the type parameters of a call of a generic
// method, and returns the instance's type, which the call is checked as.
func (c *Checker) genericValueCall(e *syntax.CallExpr, g *GenericFunc) *Type {
	te := g.decl
	bind := map[string]*Type{}
	for name, t := range g.outer {
		bind[name] = t
	}
	vars := map[string]bool{}
	for _, tp := range te.TypeParams {
		vars[tp.Name] = true
	}
	saved := c.path
	c.path = g.path
	defer func() { c.path = saved }()
	for i, a := range e.TypeArgs {
		if i < len(te.TypeParams) {
			c.path = saved
			bind[te.TypeParams[i].Name] = c.resolveType(a)
			c.path = g.path
		}
	}
	if len(e.TypeArgs) == 0 {
		// Each argument is typed with what is not inferred yet left open,
		// the results of functions in it inferred from their bodies, then
		// inferred from.
		for i, a := range e.Args {
			if i >= len(te.Params) || te.Params[i].Type == nil || !unbound(te.Params[i].Type, vars, bind) {
				continue
			}
			p := te.Params[i]
			open := map[string]*Type{}
			for name, t := range bind {
				open[name] = t
			}
			var hole string
			for name := range vars {
				if bind[name] == nil {
					open[name], hole = Invalid, name
				}
			}
			var expected *Type
			c.withTypeArgs(open, func() { expected = c.resolveType(openResults(p.Type, vars, bind, hole)) })
			mark := len(c.diags)
			c.path = saved
			t := c.expr(a, expected)
			c.path = g.path
			c.diags = c.diags[:mark]
			c.inferFrom(p.Type, a, t, bind, vars)
		}
	}
	for _, tp := range te.TypeParams {
		if bind[tp.Name] == nil {
			bind[tp.Name] = Unknown
			if tp.Default != nil {
				c.withTypeArgs(bind, func() { bind[tp.Name] = c.resolveType(tp.Default) })
			}
		}
	}
	plain := *te
	plain.TypeParams = nil
	var inst *Type
	c.withTypeArgs(bind, func() { inst = c.resolveType(&plain) })
	c.path = saved
	if inst.Kind != KFunc {
		return &Type{Kind: KFunc, Func: &Func{Result: Invalid}}
	}
	return inst
}

// openResults is te with the results of the function types in it that
// need type parameters not inferred yet replaced by hole, a type
// parameter bound to Invalid: arrows given for them type their results
// from their bodies.
func openResults(te *syntax.TypeExpr, vars map[string]bool, bind map[string]*Type, hole string) *syntax.TypeExpr {
	if te == nil {
		return nil
	}
	cp := *te
	switch te.Kind {
	case syntax.TypeFunc:
		if r := te.Result; r != nil && unbound(r, vars, bind) {
			cp.Result = &syntax.TypeExpr{Pos: r.Pos, Kind: syntax.TypeName, Name: hole}
			if r.Kind == syntax.TypeName && r.Name == "Promise" && len(r.Args) == 1 {
				// Still async: its arrow awaits what it returns.
				cp.Result = &syntax.TypeExpr{Pos: r.Pos, Kind: syntax.TypeName, Name: "Promise", Args: []*syntax.TypeExpr{cp.Result}}
			}
		}
	case syntax.TypeObject:
		cp.Fields = nil
		for _, f := range te.Fields {
			nf := *f
			nf.Type = openResults(f.Type, vars, bind, hole)
			cp.Fields = append(cp.Fields, &nf)
		}
	}
	return &cp
}

// namedObject is te, Deps<T> of a generic interface or object alias of
// the program, as the object type it stands for, its type parameters
// replaced by te's arguments; or nil.
func (c *Checker) namedObject(te *syntax.TypeExpr) *syntax.TypeExpr {
	if te.Kind != syntax.TypeName || len(te.Args) == 0 || c.inferIn != "" {
		return nil
	}
	nt := c.named[te.Name]
	if nt == nil || nt.decl.Handle || nt.decl.Type == nil || nt.decl.Type.Kind != syntax.TypeObject || len(nt.decl.TypeParams) == 0 {
		return nil
	}
	sub := map[string]*syntax.TypeExpr{}
	for i, tp := range nt.decl.TypeParams {
		switch {
		case i < len(te.Args):
			sub[tp.Name] = te.Args[i]
		case tp.Default != nil:
			sub[tp.Name] = tp.Default
		}
	}
	return substTypeExpr(nt.decl.Type, sub)
}

// inferFrom infers from e, typed t against te: an object literal from its
// properties, and an arrow from the result its body gives, which the
// type of the literal, the one it was checked against, does not have.
func (c *Checker) inferFrom(te *syntax.TypeExpr, e syntax.Expr, t *Type, bind map[string]*Type, vars map[string]bool) {
	switch x := e.(type) {
	case *syntax.ObjectLit:
		if obj := c.namedObject(te); obj != nil {
			// { unitOfWork } of Deps<T>, an interface of the program: as
			// the object type it stands for, property by property.
			te = obj
		}
		if te.Kind == syntax.TypeObject {
			for _, prop := range x.Props {
				for _, f := range te.Fields {
					if !prop.Spread && prop.Key == f.Name && f.Type != nil {
						c.inferFrom(f.Type, prop.Value, c.Info.Types[prop.Value], bind, vars)
					}
				}
			}
			return
		}
	case *syntax.ArrowFunc:
		if info := c.Info.Arrows[x]; info != nil && te.Kind == syntax.TypeFunc && te.Result != nil {
			r := te.Result
			if info.Type.Async && r.Kind == syntax.TypeName && r.Name == "Promise" && len(r.Args) == 1 {
				r = r.Args[0]
			}
			c.infer(x.Pos, r, info.Type.Result, bind, vars)
			return
		}
	}
	c.infer(e.ExprPos(), te, t, bind, vars)
}
