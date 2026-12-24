package check

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// npmGeneric is a generic function of an npm package. Each call infers its
// type parameters from the arguments and gets a wrapper of its own.
type npmGeneric struct {
	module     *npmModule
	ref        *NPMRef
	goName     string
	pos        syntax.Pos
	name       string
	params     []*syntax.Param
	result     *syntax.TypeExpr
	async      bool
	typeParams []*syntax.TypeParam
	insts      map[string]*FuncInfo
}

// npmTemplate builds the FuncInfo of a generic npm function. Its type, with
// every type parameter unknown, only serves to choose among overloads.
func (c *Checker) npmTemplate(m *npmModule, ref *NPMRef, goName string, pos syntax.Pos, name string, params []*syntax.Param, result *syntax.TypeExpr, async bool, typeParams []*syntax.TypeParam) *FuncInfo {
	g := &npmGeneric{module: m, ref: ref, goName: goName, pos: pos, name: name, params: params, result: result, async: async, typeParams: typeParams, insts: map[string]*FuncInfo{}}
	fi := &FuncInfo{Name: name, GoName: goName, Declare: true, NPM: ref, path: m.path, checked: true, generic: g}
	m.bound[goName] = fi
	unknown := classArgs(ref, nil)
	if unknown == nil {
		unknown = map[string]*Type{}
	}
	for _, tp := range typeParams {
		unknown[tp.Name] = Unknown
	}
	c.inModule(m, unknown, func() {
		fi.Type = c.signature(pos, name, params, result, async, true)
	})
	fi.Type.Throws = true
	return fi
}

func (c *Checker) inModule(m *npmModule, typeArgs map[string]*Type, f func()) {
	saved, savedPath, savedArgs := c.typeModule, c.path, c.typeArgs
	c.typeModule, c.path, c.typeArgs = m.decl.Name, m.path, typeArgs
	defer func() { c.typeModule, c.path, c.typeArgs = saved, savedPath, savedArgs }()
	f()
}

// genericCall types a call of a generic npm function with args, inferring
// its type parameters, and returns the instance it calls and its result
// type. Arguments are typed once, here: first plain ones, then object and
// array literals, which may need the types inferred so far, then arrows,
// whose results may complete the inference.
func (c *Checker) genericCall(pos syntax.Pos, args []syntax.Expr, tmpl *FuncInfo, preset map[string]*Type) (*FuncInfo, *Type) {
	g := tmpl.generic
	bind := map[string]*Type{}
	vars := map[string]bool{}
	// The others are their defaults, their constraints or unknown.
	fill := func() {
		for _, tp := range g.typeParams {
			if bind[tp.Name] != nil {
				continue
			}
			bind[tp.Name] = Unknown
			for _, d := range []*syntax.TypeExpr{tp.Default, tp.Constraint} {
				if d != nil {
					c.inModule(g.module, classArgs(g.ref, bind), func() { bind[tp.Name] = c.resolveType(d) })
					break
				}
			}
		}
	}
	for _, tp := range g.typeParams {
		if t, ok := preset[tp.Name]; ok {
			bind[tp.Name] = t // given, not inferred
		} else if preset == nil {
			vars[tp.Name] = true
		}
	}
	if preset != nil {
		// As in TypeScript, type arguments that are written are not
		// inferred: those left out are their defaults.
		fill()
	}
	if len(args) > len(g.params) {
		c.errorf(pos, "GODE_TYPE_002", "expected %d argument(s), got %d", len(g.params), len(args))
		c.args(args)
		return nil, Invalid
	}
	savedIn := c.inferIn
	c.inferIn = g.module.decl.Name
	defer func() { c.inferIn = savedIn }()
	types := make([]*Type, len(args))
	// retype marks literals for a generic type of the package, as
	// unbox({ value: 2 }) for Box<T>: typed first only to infer T, they
	// are typed again as the instance.
	retype := make([]bool, len(args))
	phase := func(a syntax.Expr) int {
		switch a.(type) {
		case *syntax.ArrowFunc:
			return 2
		case *syntax.ObjectLit, *syntax.ArrayLit:
			return 1
		}
		return 0
	}
	for step := 0; step < 3; step++ {
		for i, a := range args {
			if phase(a) != step {
				continue
			}
			p := g.params[i]
			var expected *Type
			if step == 2 || !unbound(p.Type, vars, bind) {
				expected = c.expectedParam(g, p, bind, vars)
			}
			if _, obj := a.(*syntax.ObjectLit); expected == nil && step == 1 && obj && p.Type.Kind == syntax.TypeObject && hasArrow(a) {
				// { count: () => ..., findMany: (args) => ... } for a T
				// not inferred yet: typed as the type with T unknown and the
				// results that need it left to the bodies, to infer T from,
				// then typed again as the instance.
				mark := len(c.diags)
				types[i] = c.expr(a, c.openParam(g, p, bind, vars))
				c.diags = c.diags[:mark]
				c.inferFrom(p.Type, a, types[i], bind, vars)
				retype[i] = true
				continue
			}
			if expected == nil && step == 1 && (c.isGenericRef(g, p.Type) || mentionsTuple(p.Type)) && !hasArrow(a) {
				retype[i] = true
				mark := len(c.diags)
				types[i] = c.literalShape(a, p.Type)
				c.diags = c.diags[:mark]
			} else {
				types[i] = c.expr(a, expected)
			}
			if key, ok := c.literalKey(a); ok && types[i].Kind == KString && mentionsVar(p.Type, g.keyVars()) {
				// A property name, as K in K extends keyof T.
				types[i] = KeysOf(key)
				c.Info.Types[a] = types[i]
			}
			c.infer(pos, p.Type, types[i], bind, vars)
		}
	}
	fill()
	c.checkConstraints(args, g, bind)
	inst := c.instantiate(tmpl, bind)
	if n := requiredArgs(inst.Type); len(args) < n {
		c.errorf(pos, "GODE_TYPE_002", "expected %d argument(s), got %d", len(inst.Type.Params), len(args))
	}
	for i, a := range args {
		param := inst.Type.Params[i]
		if retype[i] {
			types[i] = c.expr(a, param)
		}
		if f := NonNull(param); f.Kind == KFunc && f.Func.NPMCallback {
			if !callbackFits(types[i], param) {
				c.errorf(a.ExprPos(), "GODE_TYPE_002", "%s cannot be passed as a callback of type %s", types[i], f)
			}
			continue
		}
		c.want(a, types[i], param)
	}
	return inst, inst.Type.Result
}

// isGenericRef reports whether te, a parameter's type, is a generic type
// of the package, as Box<T>, maybe or null or undefined.
func (c *Checker) isGenericRef(g *npmGeneric, te *syntax.TypeExpr) bool {
	if te.Kind == syntax.TypeUnion {
		var rest []*syntax.TypeExpr
		for _, m := range te.Members {
			if !(m.Kind == syntax.TypeName && (m.Name == "null" || m.Name == "undefined")) {
				rest = append(rest, m)
			}
		}
		if len(rest) != 1 {
			return false
		}
		te = rest[0]
	}
	if te.Kind != syntax.TypeName || len(te.Args) == 0 {
		return false
	}
	nt := c.named[npmTypeKey(g.module.decl.Name, te.Name)]
	return nt != nil && len(nt.decl.TypeParams) > 0
}

// mentionsTuple reports whether t has a tuple type in it.
func mentionsTuple(t *syntax.TypeExpr) bool {
	if t == nil {
		return false
	}
	if t.Kind == syntax.TypeTuple {
		return true
	}
	return mentionsTuple(t.Elem) || slices.ContainsFunc(t.Args, mentionsTuple) || slices.ContainsFunc(t.Members, mentionsTuple)
}

// literalShape types a literal argument as the parameter's written type
// shapes it, to infer type parameters from: [["x", true]] for
// [string, T][] is [string, boolean][].
func (c *Checker) literalShape(e syntax.Expr, te *syntax.TypeExpr) *Type {
	if te.Kind == syntax.TypeUnion {
		var rest []*syntax.TypeExpr
		for _, m := range te.Members {
			if !(m.Kind == syntax.TypeName && (m.Name == "null" || m.Name == "undefined")) {
				rest = append(rest, m)
			}
		}
		if len(rest) == 1 {
			te = rest[0]
		}
	}
	arr, ok := e.(*syntax.ArrayLit)
	if !ok {
		return c.expr(e, nil)
	}
	switch {
	case te.Kind == syntax.TypeTuple:
		var members []*Type
		for i, x := range arr.Elems {
			if i < len(te.Params) {
				members = append(members, c.literalShape(x, te.Params[i].Type))
			}
		}
		if len(members) == 0 {
			return Invalid
		}
		return TupleOf(members...)
	case te.Kind == syntax.TypeArray, te.Kind == syntax.TypeName && te.Name == "Array" && len(te.Args) == 1:
		elem := te.Elem
		if elem == nil {
			elem = te.Args[0]
		}
		if len(arr.Elems) == 0 {
			return Invalid
		}
		return ArrayOf(c.literalShape(arr.Elems[0], elem))
	}
	return c.expr(e, nil)
}

// hasArrow reports whether a literal holds a function, which typing it
// twice would declare twice.
func hasArrow(e syntax.Expr) bool {
	switch e := e.(type) {
	case *syntax.ArrowFunc:
		return true
	case *syntax.ObjectLit:
		return slices.ContainsFunc(e.Props, func(p *syntax.Prop) bool { return hasArrow(p.Value) })
	case *syntax.ArrayLit:
		return slices.ContainsFunc(e.Elems, hasArrow)
	}
	return false
}

// explicitArgs resolves the type arguments written in a call of the
// generic g, as f<number>(x); nil when there are none.
func (c *Checker) explicitArgs(pos syntax.Pos, g *npmGeneric, tes []*syntax.TypeExpr) map[string]*Type {
	if len(tes) == 0 {
		return nil
	}
	if len(tes) > len(g.typeParams) {
		c.errorf(pos, "GODE_TYPE_002", "%s takes %d type argument(s), got %d", g.name, len(g.typeParams), len(tes))
		return nil
	}
	out := map[string]*Type{}
	for i, te := range tes {
		out[g.typeParams[i].Name] = c.resolveType(te)
	}
	return out
}

// expectedParam resolves the type of parameter p for typing its argument:
// type parameters not inferred yet are unknown, except in a callback's
// result, which the callback then infers.
func (c *Checker) expectedParam(g *npmGeneric, p *syntax.Param, bind map[string]*Type, vars map[string]bool) *Type {
	args := classArgs(g.ref, map[string]*Type{})
	for k, t := range bind {
		args[k] = t
	}
	for v := range vars {
		args[v] = Unknown
		if bind[v] != nil {
			args[v] = bind[v]
		}
	}
	var t *Type
	c.inModule(g.module, args, func() {
		te := p.Type
		nullable := p.Optional
		if te.Kind == syntax.TypeUnion {
			var rest []*syntax.TypeExpr
			for _, m := range te.Members {
				if m.Kind == syntax.TypeName && (m.Name == "null" || m.Name == "undefined") {
					nullable = true
				} else {
					rest = append(rest, m)
				}
			}
			if len(rest) == 1 {
				te = rest[0]
			}
		}
		if te.Kind == syntax.TypeFunc {
			fn := &Func{NPMCallback: true}
			for _, fp := range te.Params {
				pt := c.resolveType(fp.Type)
				if fp.Optional {
					pt = NullableOf(pt)
				}
				fn.Params = append(fn.Params, pt)
				fn.Names = append(fn.Names, fp.Name)
			}
			fn.Result = Invalid // inferred from the callback
			fn.NilUndefined = nilUndefined(te.Result)
			r := te.Result
			if r.Kind == syntax.TypeName && r.Name == "Promise" && len(r.Args) == 1 {
				// An async callback.
				fn.Async, r = true, r.Args[0]
			}
			if !unbound(r, vars, bind) {
				fn.Result = c.resolveType(r)
			}
			t = &Type{Kind: KFunc, Func: fn}
		} else {
			t = c.resolveType(te)
			markCallbacks(t, map[*Struct]bool{})
		}
		if nullable {
			t = NullableOf(t)
		}
	})
	return t
}

// openParam is the type of p, an object type, for an object literal of
// functions given before p's type parameters are inferred: those not
// inferred yet unknown, and the results of its functions that need them
// typed by the functions' bodies (a Promise<T[]> an async result so).
func (c *Checker) openParam(g *npmGeneric, p *syntax.Param, bind map[string]*Type, vars map[string]bool) *Type {
	const hole = "__godeOpenResult"
	args := classArgs(g.ref, map[string]*Type{})
	for k, t := range bind {
		args[k] = t
	}
	for v := range vars {
		if bind[v] == nil {
			args[v] = Unknown
		}
	}
	args[hole] = Invalid
	var t *Type
	c.inModule(g.module, args, func() { t = c.resolveType(openAsyncResults(p.Type, vars, bind, hole)) })
	return t
}

// openAsyncResults is openResults keeping a Promise: the result of a
// function type that needs type parameters not inferred yet is hole, or
// Promise<hole> for a Promise.
func openAsyncResults(te *syntax.TypeExpr, vars map[string]bool, bind map[string]*Type, hole string) *syntax.TypeExpr {
	if te == nil {
		return nil
	}
	cp := *te
	switch te.Kind {
	case syntax.TypeFunc:
		if r := te.Result; r != nil && unbound(r, vars, bind) {
			h := &syntax.TypeExpr{Pos: r.Pos, Kind: syntax.TypeName, Name: hole}
			if r.Kind == syntax.TypeName && r.Name == "Promise" && len(r.Args) == 1 {
				h = &syntax.TypeExpr{Pos: r.Pos, Kind: syntax.TypeName, Name: "Promise", Args: []*syntax.TypeExpr{h}}
			}
			cp.Result = h
		}
	case syntax.TypeObject:
		cp.Fields = nil
		for _, f := range te.Fields {
			nf := *f
			nf.Type = openAsyncResults(f.Type, vars, bind, hole)
			cp.Fields = append(cp.Fields, &nf)
		}
	}
	return &cp
}

func unbound(t *syntax.TypeExpr, vars map[string]bool, bind map[string]*Type) bool {
	for v := range vars {
		if bind[v] == nil && mentionsVar(t, map[string]bool{v: true}) {
			return true
		}
	}
	return false
}

// mentionsVar reports whether t refers to one of the type parameters.
func mentionsVar(t *syntax.TypeExpr, vars map[string]bool) bool {
	if t == nil {
		return false
	}
	if t.Kind == syntax.TypeName && vars[t.Name] && len(t.Args) == 0 {
		return true
	}
	if mentionsVar(t.Elem, vars) || mentionsVar(t.Result, vars) {
		return true
	}
	for _, p := range t.Params {
		if mentionsVar(p.Type, vars) {
			return true
		}
	}
	for _, x := range append(append([]*syntax.TypeExpr{}, t.Args...), t.Members...) {
		if mentionsVar(x, vars) {
			return true
		}
	}
	for _, f := range t.Fields {
		if mentionsVar(f.Type, vars) {
			return true
		}
	}
	return false
}

// infer binds the type parameters in te, the declared type of a
// parameter, from t, the type of its argument.
// nullCandidate prefixes, in the bindings of an inference, the type
// parameters only null was seen for.
const nullCandidate = "\x00null:"

func (c *Checker) infer(pos syntax.Pos, te *syntax.TypeExpr, t *Type, bind map[string]*Type, vars map[string]bool) {
	if t != nil && t.Kind == KNull && te != nil && te.Kind == syntax.TypeName && vars[te.Name] && len(te.Args) == 0 && bind[te.Name] == nil {
		// T against null: T is null only if nothing else tells it, as
		// ResultAsync<null, E> of a handler of no result.
		bind[nullCandidate+te.Name] = Null
	}
	if te == nil || t == nil || t.Kind == KInvalid || t.Kind == KNull || t == emptyElem || !mentionsVar(te, vars) {
		return
	}
	switch te.Kind {
	case syntax.TypeName:
		if vars[te.Name] && len(te.Args) == 0 {
			prev := bind[te.Name]
			switch {
			case prev != nil && prev.Kind == KString && t.Kind == KString && prev.Keys != nil && t.Keys != nil:
				// pick(o, "a", "b"): K is "a" | "b".
				keys := slices.Clone(prev.Keys)
				for _, k := range t.Keys {
					if !slices.Contains(keys, k) {
						keys = append(keys, k)
					}
				}
				bind[te.Name] = KeysOf(keys...)
			case prev == nil || Assignable(prev, t):
				bind[te.Name] = t
			case Assignable(t, prev):
			default:
				c.errorf(pos, "GODE_TYPE_002", "cannot infer %s: it is both %s and %s", te.Name, prev, t)
			}
			return
		}
		switch {
		case (c.zodTypes[te.Name] == "ZodType" || c.zodTypes[te.Name] == "ZodSchema" || c.zodQualified(te.Name, "ZodType", "ZodSchema")) && len(te.Args) >= 1 && IsZodSchema(t):
			// ZodType<T> against a schema: T is what it reads.
			c.infer(pos, te.Args[0], t.Zod.Out, bind, vars)
		case te.Name == "Array" && len(te.Args) == 1 && t.Kind == KArray:
			c.infer(pos, te.Args[0], t.Elem, bind, vars)
		case iterName(te.Name) && len(te.Args) >= 1 && (t.Kind == KIter || t.Kind == KArray || t.Kind == KSet):
			c.infer(pos, te.Args[0], t.Elem, bind, vars)
		case te.Name == "Record" && len(te.Args) == 2 && t.Kind == KRecord:
			c.infer(pos, te.Args[1], t.Elem, bind, vars)
		case te.Name == "Promise" && len(te.Args) == 1:
			// Promise<T> against what it resolves to.
			c.infer(pos, te.Args[0], t, bind, vars)
		case c.resultTypes[te.Name] != "" && len(te.Args) == 2 && IsResultLike(t):
			// Result<T, E> or ResultAsync<T, E> against one: T and E; never
			// (of okAsync(1), E) gives way to what another argument says.
			for i, a := range te.Args {
				c.infer(pos, a, t.Members[i], bind, vars)
			}
		case len(te.Args) > 0 && c.genericClasses[te.Name] != nil:
			// Box<U> against an instance of the generic class Box.
			if ci := classOf(t); ci != nil && ci.generic == c.genericClasses[te.Name] {
				for i, a := range te.Args {
					if i < len(ci.TypeArgs) {
						c.infer(pos, a, ci.TypeArgs[i], bind, vars)
					}
				}
			}
		case len(te.Args) > 0:
			c.inferGeneric(pos, te, t, bind, vars)
		}
	case syntax.TypeArray:
		if t.Kind == KArray {
			c.infer(pos, te.Elem, t.Elem, bind, vars)
		}
	case syntax.TypeTuple:
		if t.Kind == KTuple {
			for i, p := range te.Params {
				if i < len(t.Members) {
					c.infer(pos, p.Type, NonNullIf(t.Members[i], p.Optional), bind, vars)
				}
			}
		}
	case syntax.TypeUnion:
		t = NonNull(t)
		candidates := c.unionCandidates(te, 0)
		if IsMixedUnion(t) || IsObjectUnion(t) {
			// A union against a union, as TypeScript infers: each member
			// of the argument against the member of the parameter that
			// takes it; the rest are a bare type parameter, T of
			// ResultLike<T> | T against { isErr(): boolean } | Task.
			var rest []*Type
			for _, m := range t.Members {
				if mt := c.unionTaker(candidates, m, vars); mt != nil {
					c.infer(pos, mt, m, bind, vars)
				} else {
					rest = append(rest, m)
				}
			}
			if len(rest) == 0 {
				return
			}
			for _, m := range candidates {
				if m.Kind == syntax.TypeName && vars[m.Name] && len(m.Args) == 0 {
					switch {
					case len(rest) == 1:
						c.infer(pos, m, rest[0], bind, vars)
					case len(rest) == len(t.Members):
						c.infer(pos, m, t, bind, vars)
					default:
						for _, r := range rest {
							c.infer(pos, m, r, bind, vars)
						}
					}
					return
				}
			}
			return
		}
		if IsResultLike(t) {
			for _, m := range candidates {
				if m.Kind == syntax.TypeName && c.resultTypes[m.Name] != "" && len(m.Args) == 2 {
					c.infer(pos, m, t, bind, vars)
					return
				}
			}
		}
		// The member whose shape matches the argument, else a bare type
		// parameter. An object type matches an object only if the object
		// has each property it needs.
		for _, m := range candidates {
			if shapeOf(m) != "" && shapeOf(m) == kindShape(t) && hasRequired(m, t) {
				c.infer(pos, m, t, bind, vars)
				return
			}
		}
		for _, m := range candidates {
			if m.Kind == syntax.TypeName && vars[m.Name] {
				c.infer(pos, m, t, bind, vars)
				return
			}
		}
	case syntax.TypeFunc:
		if te.Result != nil && te.Result.Kind == syntax.TypePredicate {
			// (x: T) => x is S: S is what the callback's own guard says.
			if t.Kind == KFunc && t.Func.Guard != nil {
				c.infer(pos, te.Result.Elem, t.Func.Guard.Type, bind, vars)
			}
			return
		}
		if t.Kind == KFunc && t.Func.Result != nil && t.Func.Result.Kind != KVoid {
			c.infer(pos, te.Result, t.Func.Result, bind, vars)
		} else if t.Kind == KFunc && t.Func.Result != nil && te.Result != nil {
			// A callback that returns nothing, as tx => { ... } of
			// (tx) => Promise<R>: R is void.
			r := te.Result
			if r.Kind == syntax.TypeName && r.Name == "Promise" && len(r.Args) == 1 {
				r = r.Args[0]
			}
			if r.Kind == syntax.TypeName && vars[r.Name] && bind[r.Name] == nil {
				bind[r.Name] = Void
			}
		}
		if n := len(te.Params); t.Kind == KFunc && n > 0 && !t.Func.Rest {
			// (...args: A) => R of a function of fixed parameters: A is
			// the tuple of those from there on.
			last := te.Params[n-1]
			if last.Rest && last.Type != nil && last.Type.Kind == syntax.TypeName && vars[last.Type.Name] && bind[last.Type.Name] == nil && len(t.Func.Params) >= n-1 && len(t.Func.Params)-(n-1) <= MaxTuple {
				bind[last.Type.Name] = TupleOf(t.Func.Params[n-1:]...)
			}
		}
	case syntax.TypeObject:
		if t.Kind == KStruct {
			for _, f := range te.Fields {
				for _, sf := range t.Struct.Fields {
					if sf.Name == f.Name {
						c.infer(pos, f.Type, sf.Type, bind, vars)
					}
				}
			}
		}
	case syntax.TypeIntersection:
		// { ok: true } & TCtx against an object: the object types'
		// properties, and TCtx the object of the others.
		if t.Kind != KStruct {
			return
		}
		named := map[string]bool{}
		var bare *syntax.TypeExpr
		for _, m := range te.Members {
			switch {
			case m.Kind == syntax.TypeObject:
				c.infer(pos, m, t, bind, vars)
				for _, f := range m.Fields {
					named[f.Name] = true
				}
			case m.Kind == syntax.TypeName && vars[m.Name] && len(m.Args) == 0 && bare == nil:
				bare = m
			default:
				return
			}
		}
		if bare != nil {
			rest := &Struct{}
			for _, f := range t.Struct.Fields {
				if !named[f.Name] {
					rest.Fields = append(rest.Fields, f)
				}
			}
			c.infer(pos, bare, &Type{Kind: KStruct, Struct: rest}, bind, vars)
		}
	}
}

// inferGeneric infers from t the type arguments of te, a generic type of
// the package, as T in Box<T>: from an instance of it, its own type
// arguments; from another struct, its properties.
func (c *Checker) inferGeneric(pos syntax.Pos, te *syntax.TypeExpr, t *Type, bind map[string]*Type, vars map[string]bool) {
	nt := c.named[npmTypeKey(c.inferIn, te.Name)]
	if c.inferIn == "" {
		// A generic type of the program.
		nt = c.named[te.Name]
	}
	if nt == nil || len(nt.decl.TypeParams) == 0 {
		return
	}
	var of *namedType
	var args []*Type
	switch t.Kind {
	case KHandle:
		of, args = t.Class.Of, t.Class.Args
	case KStruct:
		of, args = t.Struct.Of, t.Struct.Args
		// An instance of a class that implements I<X>.
		for ci := classOf(t); ci != nil && of != nt; ci = ci.Parent {
			for _, st := range ci.Interfaces {
				if st.Of == nt {
					of, args = st.Of, st.Args
					break
				}
			}
		}
	}
	if of == nt {
		for i, a := range te.Args {
			if i < len(args) {
				c.infer(pos, a, args[i], bind, vars)
			}
		}
		return
	}
	decl := nt.decl.Type
	if decl != nil && decl.Kind == syntax.TypeUnion && !nt.decl.Handle && c.inferDepth <= 8 {
		// An alias of a union, HandlerResult<T>: as the union it stands for.
		c.inferDepth++
		defer func() { c.inferDepth-- }()
		c.infer(pos, &syntax.TypeExpr{Pos: te.Pos, Kind: syntax.TypeUnion, Members: c.unionCandidates(&syntax.TypeExpr{Kind: syntax.TypeUnion, Members: []*syntax.TypeExpr{te}}, 0)}, t, bind, vars)
		return
	}
	// An alias of an object type, of a function type (ContextResolver<TCtx>
	// of (formData) => Promise<Ctx<TCtx>>), of an intersection, or of
	// another generic type (type DeadLetterSqlDialect<TSql> =
	// ZentraSqlDialect<TSql>): as the type it stands for.
	expands := decl != nil && (decl.Kind == syntax.TypeObject && t.Kind == KStruct || decl.Kind == syntax.TypeFunc && t.Kind == KFunc || decl.Kind == syntax.TypeIntersection && t.Kind == KStruct ||
		decl.Kind == syntax.TypeName && len(decl.Args) > 0 && decl.Name != te.Name)
	if !expands || nt.decl.Handle || c.inferDepth > 8 {
		return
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
	c.inferDepth++
	defer func() { c.inferDepth-- }()
	c.infer(pos, substTypeExpr(decl, sub), t, bind, vars)
}

// substTypeExpr returns t with the type names in sub replaced.
func substTypeExpr(t *syntax.TypeExpr, sub map[string]*syntax.TypeExpr) *syntax.TypeExpr {
	if t == nil {
		return nil
	}
	if t.Kind == syntax.TypeName && len(t.Args) == 0 {
		if r, ok := sub[t.Name]; ok {
			return r
		}
	}
	out := *t
	out.Elem, out.Result = substTypeExpr(t.Elem, sub), substTypeExpr(t.Result, sub)
	out.Args, out.Members = substList(t.Args, sub), substList(t.Members, sub)
	if t.Params != nil {
		out.Params = make([]*syntax.Param, len(t.Params))
		for i, p := range t.Params {
			q := *p
			q.Type = substTypeExpr(p.Type, sub)
			out.Params[i] = &q
		}
	}
	if t.Fields != nil {
		out.Fields = make([]*syntax.Field, len(t.Fields))
		for i, f := range t.Fields {
			g := *f
			g.Type = substTypeExpr(f.Type, sub)
			out.Fields[i] = &g
		}
	}
	return &out
}

func substList(ts []*syntax.TypeExpr, sub map[string]*syntax.TypeExpr) []*syntax.TypeExpr {
	if ts == nil {
		return nil
	}
	out := make([]*syntax.TypeExpr, len(ts))
	for i, t := range ts {
		out[i] = substTypeExpr(t, sub)
	}
	return out
}

// unionCandidates are the members of the union te an argument may match,
// null and undefined left out: those of a Promise<A | B> of it, and of a
// generic alias of a union (ResultLike<T>), with its arguments.
func (c *Checker) unionCandidates(te *syntax.TypeExpr, depth int) []*syntax.TypeExpr {
	var out []*syntax.TypeExpr
	for _, m := range te.Members {
		switch {
		case m.Kind == syntax.TypeName && (m.Name == "null" || m.Name == "undefined"):
			continue
		case depth < 4 && m.Kind == syntax.TypeName && m.Name == "Promise" && len(m.Args) == 1:
			arg := m.Args[0]
			if arg.Kind == syntax.TypeUnion {
				out = append(out, c.unionCandidates(arg, depth+1)...)
			} else {
				out = append(out, arg)
			}
			continue
		case depth < 4 && m.Kind == syntax.TypeName && len(m.Args) > 0 && c.inferIn == "":
			if nt := c.named[m.Name]; nt != nil && nt.decl.Type != nil && nt.decl.Type.Kind == syntax.TypeUnion && len(nt.decl.TypeParams) >= len(m.Args) {
				sub := map[string]*syntax.TypeExpr{}
				for i, tp := range nt.decl.TypeParams {
					switch {
					case i < len(m.Args):
						sub[tp.Name] = m.Args[i]
					case tp.Default != nil:
						sub[tp.Name] = tp.Default
					}
				}
				out = append(out, c.unionCandidates(substTypeExpr(nt.decl.Type, sub), depth+1)...)
				continue
			}
			if nt := c.named[m.Name]; nt != nil && nt.decl.Type != nil && nt.decl.Type.Kind == syntax.TypeIntersection && len(nt.decl.TypeParams) >= len(m.Args) {
				// Ok<TCtx> = { ok: true } & TCtx: the intersection, of
				// the arguments.
				sub := map[string]*syntax.TypeExpr{}
				for i, tp := range nt.decl.TypeParams {
					switch {
					case i < len(m.Args):
						sub[tp.Name] = m.Args[i]
					case tp.Default != nil:
						sub[tp.Name] = tp.Default
					}
				}
				out = append(out, substTypeExpr(nt.decl.Type, sub))
				continue
			}
		}
		out = append(out, m)
	}
	return out
}

// unionTaker is the member of a union parameter, not a bare type
// parameter, that the argument member t matches: a Result for a Result, an
// object type for an object that has what it requires, a shape for a
// shape. nil for none.
func (c *Checker) unionTaker(candidates []*syntax.TypeExpr, t *Type, vars map[string]bool) *syntax.TypeExpr {
	for _, m := range candidates {
		switch {
		case m.Kind == syntax.TypeName && vars[m.Name] && len(m.Args) == 0:
			continue
		case IsResultLike(t):
			if m.Kind == syntax.TypeName && c.resultTypes[m.Name] != "" && len(m.Args) == 2 {
				return m
			}
		case shapeOf(m) != "" && shapeOf(m) == kindShape(t) && hasRequired(m, t):
			if m.Kind == syntax.TypeObject && t.Kind == KStruct && !hasAll(t, m) {
				continue // Task against { isErr(): boolean }: not that
			}
			return m
		}
	}
	return nil
}

// hasAll reports whether t, an object, has a property of each name the
// object type te lists, optional ones too: { error?, isErr(), value? } is
// taken by an object of those, not by any object.
func hasAll(t *Type, te *syntax.TypeExpr) bool {
	for _, f := range t.Struct.Fields {
		if !slices.ContainsFunc(te.Fields, func(g *syntax.Field) bool { return g.Name == f.Name }) {
			return false
		}
	}
	return true
}

// hasRequired reports whether t, an object, has the properties the object
// type te requires; other shapes match by shape alone.
func hasRequired(te *syntax.TypeExpr, t *Type) bool {
	if te.Kind == syntax.TypeIntersection {
		for _, m := range te.Members {
			if !hasRequired(m, t) {
				return false
			}
		}
		return true
	}
	if te.Kind != syntax.TypeObject || t.Kind != KStruct {
		return true
	}
	for _, f := range te.Fields {
		sf := fieldOf(t.Struct, f.Name)
		if !f.Optional && sf == nil {
			return false
		}
		if sf != nil && f.Type != nil && (f.Type.Kind == syntax.TypeLiteral || f.Type.Kind == syntax.TypeName && (f.Type.Name == "true" || f.Type.Name == "false")) {
			// ok: true does not take an object of ok: false.
			if lit := fieldLit(sf); lit != "" && lit != strings.Trim(f.Type.Name, `"'`) {
				return false
			}
		}
	}
	return true
}

func shapeOf(te *syntax.TypeExpr) string {
	switch {
	case te.Kind == syntax.TypeArray, te.Kind == syntax.TypeName && te.Name == "Array", te.Kind == syntax.TypeTuple:
		return "array"
	case te.Kind == syntax.TypeFunc:
		return "func"
	case te.Kind == syntax.TypeName && te.Name == "Record", te.Kind == syntax.TypeObject:
		return "object"
	case te.Kind == syntax.TypeIntersection && slices.ContainsFunc(te.Members, func(m *syntax.TypeExpr) bool { return m.Kind == syntax.TypeObject }):
		// { ok: true } & TCtx
		return "object"
	}
	return ""
}

func kindShape(t *Type) string {
	switch t.Kind {
	case KArray, KTuple:
		return "array"
	case KFunc:
		return "func"
	case KRecord, KStruct:
		return "object"
	}
	return ""
}

// instantiate returns the wrapper of a generic npm function for the type
// arguments bind, built once per distinct set.
func (c *Checker) instantiate(tmpl *FuncInfo, bind map[string]*Type) *FuncInfo {
	g := tmpl.generic
	var key []string
	for _, tp := range g.typeParams {
		key = append(key, typeID(bind[tp.Name]))
	}
	k := strings.Join(key, ";")
	if fi, ok := g.insts[k]; ok {
		return fi
	}
	goName := fmt.Sprintf("%s_%d", g.goName, len(g.insts)+1)
	fi := c.npmInstance(g.module, g.ref, goName, g.pos, g.name, g.params, g.result, g.async, bind)
	g.insts[k] = fi
	return fi
}

// typeID spells a type so that different types differ: structs by
// identity.
func typeID(t *Type) string {
	switch t.Kind {
	case KStruct:
		return fmt.Sprintf("struct%p", t.Struct)
	case KArray, KNullable, KRecord:
		return fmt.Sprintf("%d(%s)", t.Kind, typeID(t.Elem))
	case KFunc:
		var p []string
		for _, x := range t.Func.Params {
			p = append(p, typeID(x))
		}
		r := ""
		if t.Func.Result != nil {
			r = typeID(t.Func.Result)
		}
		return "func(" + strings.Join(p, ",") + ")" + r
	case KHandle:
		return fmt.Sprintf("handle%p", t.Class)
	case KLib:
		if t.Zod != nil {
			// A schema, by what it reads.
			return "zod(" + typeID(t.Zod.Out) + "," + typeID(orUnknown(t.Zod.In)) + ")"
		}
		if IsResultLike(t) {
			return t.Lib + "(" + typeID(t.Members[0]) + "," + typeID(t.Members[1]) + ")"
		}
	case KTuple:
		var m []string
		for _, x := range t.Members {
			m = append(m, typeID(x))
		}
		return "tuple(" + strings.Join(m, ",") + ")"
	}
	return t.String()
}

// keyVars are the type parameters constrained to property names, as K in
// K extends keyof T.
func (g *npmGeneric) keyVars() map[string]bool {
	out := map[string]bool{}
	for _, tp := range g.typeParams {
		if tp.Constraint != nil && mentionsKeyof(tp.Constraint) {
			out[tp.Name] = true
		}
	}
	return out
}

func mentionsKeyof(t *syntax.TypeExpr) bool {
	if t == nil {
		return false
	}
	if t.Kind == syntax.TypeName && t.Name == "keyof" {
		return true
	}
	for _, x := range append(append([]*syntax.TypeExpr{t.Elem}, t.Args...), t.Members...) {
		if mentionsKeyof(x) {
			return true
		}
	}
	return false
}

// literalKey returns the string a property name argument spells: a string
// literal, or a const initialized with one.
func (c *Checker) literalKey(e syntax.Expr) (string, bool) {
	switch e := e.(type) {
	case *syntax.StringLit:
		return e.Value, true
	case *syntax.Ident:
		if sym := c.scope.lookup(e.Name); sym != nil && sym.Key != "" {
			return sym.Key, true
		}
	}
	return "", false
}

// checkConstraints reports type arguments outside their constraint where
// it is keys, as K extends keyof T bound to a name T does not have.
func (c *Checker) checkConstraints(args []syntax.Expr, g *npmGeneric, bind map[string]*Type) {
	for _, tp := range g.typeParams {
		got := bind[tp.Name]
		if tp.Constraint == nil || got == nil || !mentionsKeyof(tp.Constraint) {
			continue
		}
		var want *Type
		c.inModule(g.module, classArgs(g.ref, bind), func() { want = c.resolveType(tp.Constraint) })
		if want.Kind != KString || want.Keys == nil || Assignable(got, want) {
			continue
		}
		pos := g.pos
		for i, a := range args {
			if i < len(g.params) && mentionsVar(g.params[i].Type, map[string]bool{tp.Name: true}) {
				pos = a.ExprPos()
				break
			}
		}
		if got.Keys == nil {
			c.errorf(pos, "GODE_TYPE_002", "expected a property name, %s, got %s; write the name as a string literal", want, got)
		} else {
			c.errorf(pos, "GODE_TYPE_002", "%s is not a property: expected %s", got, want)
		}
	}
}

// iterName tells the names of the iterator types: Iterable<T> and the
// others an iterator is.
func iterName(name string) bool {
	switch name {
	case "Generator", "IterableIterator", "Iterable", "Iterator", "IteratorObject":
		return true
	}
	return false
}

func orUnknown(t *Type) *Type {
	if t == nil {
		return Unknown
	}
	return t
}
