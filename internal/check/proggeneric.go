package check

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// progGeneric is a generic function of the program. Each call infers its
// type parameters from the arguments, or takes them as written, and calls
// the instance for those types: a copy of the function, checked and
// written with the type parameters bound.
type progGeneric struct {
	decl  *syntax.FuncDecl
	insts map[string]*FuncInfo
	order []*FuncInfo
	// outer binds the type parameters of the generic class a generic
	// method is in.
	outer map[string]*Type
}

// maxInstanceDepth bounds how deep the types an instance of a generic
// function or class is made for nest, which a function calling itself
// with ever larger types, T[] of T, passes; maxInstances bounds the
// instances of one, which a program's hundreds of uses (a framework's
// handler runtime, for each handler) do not reach.
const (
	maxInstanceDepth = 32
	maxInstances     = 8192
)

// instanceKeyDepth is how deep the types of an instance's key nest.
func instanceKeyDepth(key string) int {
	depth, most := 0, 0
	for i := 0; i < len(key); i++ {
		switch key[i] {
		case '<', '[', '(', '{':
			depth++
			most = max(most, depth)
		case '>', ']', ')', '}':
			depth--
		}
	}
	return most
}

func (c *Checker) declareGeneric(fd *syntax.FuncDecl) {
	c.declareGenericAs(fd, c.funcGoName(fd.Name))
}

// declareGenericAs declares a generic function whose instances are named
// goName_N.
func (c *Checker) declareGenericAs(fd *syntax.FuncDecl, goName string) {
	if fd.Declare {
		c.errorf(fd.Pos, "GODE_SUBSET_001", "generic declare function is not supported")
		return
	}
	fi := &FuncInfo{Decl: fd, Name: fd.Name, GoName: goName, path: c.path, checked: true,
		progGeneric: &progGeneric{decl: fd, insts: map[string]*FuncInfo{}}}
	unknown := map[string]*Type{}
	for _, tp := range fd.TypeParams {
		unknown[tp.Name] = Unknown
	}
	c.withTypeArgs(unknown, func() {
		// The template's signature only guides inference: each instance
		// reads it again with its types, and reports what is wrong then,
		// so that a generic function that is never called is never
		// checked, as its body is not.
		mark := len(c.diags)
		c.inTemplate++
		fi.Type = c.signature(fd.Pos, fd.Name, fd.Params, fd.Result, fd.Async, false)
		c.inTemplate--
		c.diags = c.diags[:mark]
	})
	if fi.Type.Result == nil {
		fi.Type.Result = Unknown
	}
	c.funcs[fd.Name] = fi
	c.module.syms[fd.Name] = &Symbol{Name: fd.Name, GoName: fi.GoName, Kind: SymFunc, Type: &Type{Kind: KFunc, Func: fi.Type}, Const: true, Func: fi}
}

func (c *Checker) withTypeArgs(args map[string]*Type, f func()) {
	saved := c.typeArgs
	c.typeArgs = args
	defer func() { c.typeArgs = saved }()
	f()
}

// progGenericCall checks a call of a generic function of the program:
// first the arguments that are not arrows, from which it infers the type
// parameters, then the arrows, given the parameter types inferred so far,
// whose results may complete the inference.
func (c *Checker) progGenericCall(e *syntax.CallExpr, tmpl *FuncInfo, awaited bool) *Type {
	g := tmpl.progGeneric
	fd := g.decl
	vars := map[string]bool{}
	bind := map[string]*Type{}
	for name, t := range g.outer {
		bind[name] = t
	}
	for _, tp := range fd.TypeParams {
		vars[tp.Name] = true
	}
	if len(e.TypeArgs) > 0 {
		if len(e.TypeArgs) > len(fd.TypeParams) {
			c.errorf(e.Pos, "GODE_TYPE_002", "%s takes %d type argument(s)", fd.Name, len(fd.TypeParams))
		}
		for i, te := range e.TypeArgs {
			if i < len(fd.TypeParams) {
				bind[fd.TypeParams[i].Name] = c.resolveType(te)
				// Written, it is not inferred: create<OkContext>(...) of
				// a DiscriminatedOk<T> = T & { ok: true } parameter keeps
				// the T written, as TypeScript does.
				delete(vars, fd.TypeParams[i].Name)
			}
		}
	}
	restAt := -1
	if n := len(fd.Params); n > 0 && fd.Params[n-1].Rest {
		restAt = n - 1
	}
	if restAt < 0 && len(e.Args) > len(fd.Params) {
		c.errorf(e.Pos, "GODE_TYPE_002", "expected %d argument(s), got %d", len(fd.Params), len(e.Args))
		c.args(e.Args)
		return Invalid
	}
	// paramOf is the parameter argument i infers from, and the expression:
	// an argument of ...xs: T[] is a T, a spread one a T[].
	paramOf := func(i int) (*syntax.Param, syntax.Expr) {
		a := e.Args[i]
		if restAt < 0 || i < restAt {
			return fd.Params[i], a
		}
		rest := fd.Params[restAt]
		if sp, ok := a.(*syntax.SpreadExpr); ok {
			return rest, sp.X
		}
		var elem *syntax.TypeExpr
		if te := rest.Type; te != nil && te.Kind == syntax.TypeArray {
			elem = te.Elem
		} else if te != nil && te.Kind == syntax.TypeName && te.Name == "Array" && len(te.Args) == 1 {
			elem = te.Args[0]
		}
		return &syntax.Param{Pos: rest.Pos, Name: rest.Name, Type: elem}, a
	}
	types := make([]*Type, len(e.Args))
	// retype marks literals typed first only to infer from, as ["k", 2]
	// for [A, B]: they are typed again for the instance.
	retype := make([]bool, len(e.Args))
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
		if step == 1 {
			// freeze({ ...base(id), type }) where an ArchivedEvent is
			// returned, of freeze<T extends DocEvent>(event: T): T: T is
			// the type expected of the call, which the literal is checked
			// as, its literals kept.
			literal := map[string]bool{}
			for i := range e.Args {
				p, a := paramOf(i)
				if _, obj := a.(*syntax.ObjectLit); obj && p.Type != nil && p.Type.Kind == syntax.TypeName && len(p.Type.Args) == 0 && vars[p.Type.Name] && bind[p.Type.Name] == nil {
					literal[p.Type.Name] = true
				}
			}
			if len(literal) > 0 {
				c.hintLiteralsFromResult(e, fd, bind, literal)
			}
		}
		if step == 2 {
			c.hintFromResult(e, fd, bind, vars)
		}
		for i := range e.Args {
			p, a := paramOf(i)
			if phase(a) != step {
				continue
			}
			var expected *Type
			if p.Type != nil {
				expected = c.paramExpected(p, bind, vars)
			}
			ptype := p.Type
			if _, obj := a.(*syntax.ObjectLit); expected == nil && step == 1 && obj && ptype != nil && hasArrow(a) {
				// input: Input<C, U>, an interface of the program: as the
				// object type it stands for, for its arrows.
				ptype = c.programObjectType(ptype)
			}
			if _, obj := a.(*syntax.ObjectLit); expected == nil && step == 1 && obj && ptype != nil && ptype.Kind == syntax.TypeObject && hasArrow(a) {
				// { count: () => ..., findMany: (args) => ... } for a T not
				// inferred yet: typed as the type with T unknown and the
				// results that need it left to the bodies, to infer T
				// from, then typed again as the instance.
				const hole = "__godeOpenResult"
				open := map[string]*Type{hole: Invalid}
				for k, t := range bind {
					open[k] = t
				}
				for v := range vars {
					if bind[v] == nil {
						open[v] = Unknown
					}
				}
				var shape *Type
				mark := len(c.diags)
				c.inferPlainProps(ptype, a.(*syntax.ObjectLit), bind, vars)
				for v := range vars {
					if bind[v] != nil {
						open[v] = bind[v]
					}
				}
				c.withTypeArgs(open, func() { shape = c.resolveType(openAsyncResults(ptype, vars, bind, hole)) })
				types[i] = c.expr(a, shape)
				c.diags = c.diags[:mark]
				c.inferFrom(ptype, a, types[i], bind, vars)
				retype[i] = true
				continue
			}
			if expected == nil && step == 1 && p.Type != nil && !hasArrow(a) {
				retype[i] = true
				mark := len(c.diags)
				types[i] = c.literalShape(a, p.Type)
				c.diags = c.diags[:mark]
			} else {
				types[i] = c.expr(a, expected)
			}
			if p.Type != nil && p.Type.Kind == syntax.TypeName && vars[p.Type.Name] && bind[p.Type.Name] == nil && keyofParam(fd.TypeParams, p.Type.Name) {
				// K extends keyof T, given "name": K is that name.
				if key, ok := c.literalKey(a); ok {
					bind[p.Type.Name] = KeysOf(key)
					types[i] = KeysOf(key)
					continue
				}
			}
			if p.Type != nil {
				c.infer(a.ExprPos(), p.Type, types[i], bind, vars)
			}
		}
	}
	for i := range e.Args {
		// orFallback(save(id), null) of (p: Promise<T>, fallback: T): T is
		// Rec | null, as TypeScript joins the candidates.
		p, _ := paramOf(i)
		if p.Type == nil || p.Type.Kind != syntax.TypeName || !vars[p.Type.Name] || len(p.Type.Args) > 0 || types[i] == nil || types[i].Kind != KNull {
			continue
		}
		if prev := bind[p.Type.Name]; prev != nil && prev.Kind != KNullable && prev.Kind != KNull && prev.Kind != KUnknown && prev.Kind != KVoid {
			if types[i].Undef {
				bind[p.Type.Name] = UndefOf(prev)
			} else {
				bind[p.Type.Name] = NullableOf(prev)
			}
		}
	}
	exp := c.resultExpected[e]
	// await request.json().catch(...) as T: the call the catch follows is
	// read as awaited, for what it resolves to.
	resolves := awaited || c.promiseOK[e] && c.awaitExpected[e] != nil
	if resolves && c.awaitExpected[e] != nil {
		exp = c.awaitExpected[e]
	}
	if exp != nil && fd.Result != nil && (!fd.Async || resolves) {
		// What the call is expected to return infers the rest: of an
		// awaited async one (await request.json() as Body), what its
		// Promise resolves to.
		open := map[string]bool{}
		for name := range vars {
			if bind[name] == nil {
				open[name] = true
			}
		}
		if len(open) > 0 {
			mark := len(c.diags)
			res := fd.Result
			if res.Kind == syntax.TypeName && res.Name == "Promise" && len(res.Args) == 1 && resolves {
				// return reject(error) of a function returning
				// Promise<T>, in an async one: what it returns is T's.
				res = res.Args[0]
			}
			c.infer(e.Pos, res, NonNull(exp), bind, open)
			c.diags = c.diags[:mark]
		}
	}
	c.zodAsStandard(fd.TypeParams, bind)
	if t := fd.ThisType; t != nil && t.Kind == syntax.TypeName && len(t.Args) == 0 && vars[t.Name] && bind[t.Name] == nil {
		// Entity.create(...) of create<C>(this: C, ...): C is the class
		// it is called on.
		owner := fd.Name[:max(strings.LastIndex(fd.Name, "."), 0)]
		if m, ok := e.Fn.(*syntax.MemberExpr); ok {
			if id, ok := m.X.(*syntax.Ident); ok && c.classes[id.Name] != nil {
				owner = id.Name
			}
		}
		if ct := c.classRef(owner); owner != "" && ct.Kind != KInvalid {
			bind[t.Name] = ct
		}
	}
	for _, tp := range fd.TypeParams {
		if bind[tp.Name] != nil {
			continue
		}
		if bind[nullCandidate+tp.Name] != nil {
			// Of null alone: null.
			bind[tp.Name] = Null
			continue
		}
		switch {
		case tp.Default != nil:
			bind[tp.Name] = c.resolveType(tp.Default)
		case paramsName(fd, tp.Name) && len(e.Args) > 0:
			// The arguments tell nothing of it (getMetadata(target) of a
			// class type without its metadata): its constraint, or
			// unknown, as TypeScript infers.
			bind[tp.Name] = Unknown
			if tp.Constraint != nil {
				mark := len(c.diags)
				saved := c.path
				c.path = tmpl.path
				t := c.resolveType(tp.Constraint)
				c.path = saved
				if len(c.diags) > mark || t.Kind == KInvalid {
					c.diags = c.diags[:mark]
				} else {
					bind[tp.Name] = t
				}
			}
		default:
			c.errorf(e.Pos, "GODE_TYPE_001", "cannot infer the type parameter %s of %s; write it, as %s<...>(...)", tp.Name, fd.Name, fd.Name)
			bind[tp.Name] = Invalid
		}
	}
	inst := c.progInstance(e.Pos, tmpl, bind)
	if inst == nil {
		return Invalid
	}
	if n := requiredArgs(inst.Type); len(e.Args) < n {
		c.errorf(e.Pos, "GODE_TYPE_002", "expected %d argument(s), got %d", len(inst.Type.Params), len(e.Args))
	}
	for i, a := range e.Args {
		if restAt >= 0 && i >= restAt {
			continue
		}
		if retype[i] {
			types[i] = c.expr(a, inst.Type.Params[i])
		}
		c.want(a, types[i], inst.Type.Params[i])
	}
	if restAt >= 0 && len(e.Args) > restAt {
		// The arguments of the rest, as the array they make.
		lit := &syntax.ArrayLit{Pos: e.Args[restAt].ExprPos(), Elems: e.Args[restAt:]}
		c.want(lit, c.expr(lit, inst.Type.Params[restAt]), inst.Type.Params[restAt])
	}
	c.Info.Calls[e] = &CallInfo{Kind: CallUser, Func: inst}
	t := c.funcResult(inst)
	if inst.Type.Async {
		c.promiseCalls[e] = true
	}
	switch {
	case inst.Type.Async && !awaited && !c.promiseOK[e]:
		c.errorf(e.Pos, "GODE_TYPE_002", "async call %q must be awaited", inst.Name)
	case inst.Type.Async && !awaited:
		c.promiseCalls[e] = true
		c.markThrow(e.Pos)
	case !inst.Type.Async && awaited:
		c.notAwaitable(e, fmt.Sprintf("await target %q must return Promise<T>", inst.Name))
	}
	c.noteCall(e.Pos, inst)
	c.sendable(e.Args, inst)
	return t
}

// paramExpected is the type an argument for p is checked against, given
// the type parameters inferred so far: nil while its type needs one that
// is not, except for a function, whose result may be the one missing.
func (c *Checker) paramExpected(p *syntax.Param, bind map[string]*Type, vars map[string]bool) *Type {
	te := p.Type
	if !unbound(te, vars, bind) {
		var t *Type
		c.withTypeArgs(bind, func() { t = c.resolveType(te) })
		if p.Optional || p.Default != nil {
			t = UndefOf(t)
		}
		return t
	}
	if te.Kind != syntax.TypeFunc || unbound(&syntax.TypeExpr{Kind: syntax.TypeTuple, Params: te.Params}, vars, bind) {
		return nil
	}
	fn := &Func{Result: Invalid} // inferred from the arrow
	if r := te.Result; r != nil && r.Kind == syntax.TypeName && r.Name == "Promise" && len(r.Args) == 1 {
		// (db) => Promise<T>: an async function, whose arrow awaits
		// db.findMany() and gives what it resolves to.
		fn.Async = true
	}
	c.withTypeArgs(bind, func() {
		for _, fp := range te.Params {
			pt := c.resolveType(fp.Type)
			if fp.Optional {
				pt = UndefOf(pt)
			}
			fn.Params = append(fn.Params, pt)
			fn.Names = append(fn.Names, fp.Name)
		}
	})
	return &Type{Kind: KFunc, Func: fn}
}

// progInstance returns the instance of a generic function for bind,
// making it the first time.
func (c *Checker) progInstance(pos syntax.Pos, tmpl *FuncInfo, bind map[string]*Type) *FuncInfo {
	g := tmpl.progGeneric
	var key []string
	for _, tp := range g.decl.TypeParams {
		key = append(key, typeID(bind[tp.Name]))
	}
	k := strings.Join(key, ";")
	if fi, ok := g.insts[k]; ok {
		return fi
	}
	if len(g.insts) >= maxInstances || instanceKeyDepth(k) > maxInstanceDepth {
		c.errorf(pos, "GODE_SUBSET_001", "%s has too many instances: does it call itself with ever larger types?", tmpl.Name)
		return nil
	}
	decl := syntax.Clone(g.decl)
	decl.TypeParams = nil
	goName := fmt.Sprintf("%s_%d", tmpl.GoName, len(g.insts)+1)
	if tmpl.Recv != nil {
		goName = fmt.Sprintf("%s_%d", tmpl.GoName, c.methodInstID(tmpl, k))
	}
	fi := &FuncInfo{Decl: decl, Name: tmpl.Name, GoName: goName, path: tmpl.path, TypeArgs: bind, typeParams: g.decl.TypeParams,
		Recv: tmpl.Recv, This: tmpl.This, Super: tmpl.Super, Owner: tmpl.Owner, Abstract: tmpl.Abstract, checked: tmpl.Abstract}
	saved := c.path
	c.path = tmpl.path
	c.withTypeArgs(bind, func() {
		fi.Type = c.signature(decl.Pos, decl.Name, decl.Params, decl.Result, decl.Async, false)
		c.params(fi, decl.Params)
	})
	c.path = saved
	fi.instOf, fi.instKey = g, k
	g.insts[k] = fi
	g.order = append(g.order, fi)
	c.Info.Funcs = append(c.Info.Funcs, fi)
	if tmpl.Recv != nil {
		c.overrideInstances(pos, tmpl, fi, bind)
	}
	return fi
}

// methodName is the name of a method of a class, without the class's.
func methodName(fi *FuncInfo) string {
	return strings.TrimPrefix(fi.Name, fi.Owner.Name+".")
}

// methodInstID numbers the instance of the generic method tmpl for the
// type arguments key, the same in each class declaring it again.
func (c *Checker) methodInstID(tmpl *FuncInfo, key string) int {
	name := methodName(tmpl)
	root := tmpl.Owner
	for a := root.Parent; a != nil; a = a.Parent {
		if m := a.Methods[name]; m != nil && m.progGeneric != nil {
			root = a
		}
	}
	if c.methodInstIDs == nil {
		c.methodInstIDs = map[string]map[string]int{}
	}
	ids := c.methodInstIDs[root.GoName+"."+name]
	if ids == nil {
		ids = map[string]int{}
		c.methodInstIDs[root.GoName+"."+name] = ids
	}
	if ids[key] == 0 {
		ids[key] = len(ids) + 1
	}
	return ids[key]
}

// overrideInstances makes, for the instance fi of a generic method,
// the instances of the methods declaring it again in the classes under
// its class: a call through the instance may run any of them.
func (c *Checker) overrideInstances(pos syntax.Pos, tmpl, fi *FuncInfo, bind map[string]*Type) {
	name := methodName(tmpl)
	params := tmpl.progGeneric.decl.TypeParams
	for _, d := range c.Info.Classes {
		if d == tmpl.Owner || !d.IsA(tmpl.Owner) {
			continue
		}
		sub := d.Methods[name]
		if sub == nil || sub.progGeneric == nil || sub.Owner != d {
			continue
		}
		b := map[string]*Type{}
		for n, t := range sub.progGeneric.outer {
			b[n] = t
		}
		for i, tp := range sub.progGeneric.decl.TypeParams {
			if i < len(params) {
				b[tp.Name] = bind[params[i].Name]
			}
		}
		inst := c.progInstance(pos, sub, b)
		if inst == nil {
			continue
		}
		fi.calls = append(fi.calls, inst)
		fi.throwCalls = append(fi.throwCalls, inst)
		inst.calls = append(inst.calls, fi)
		inst.throwCalls = append(inst.throwCalls, fi)
	}
}

// keyofParam reports whether the type parameter name is constrained to
// property names, as K extends keyof T.
func keyofParam(params []*syntax.TypeParam, name string) bool {
	for _, tp := range params {
		if tp.Name == name {
			return tp.Constraint != nil && mentionsKeyof(tp.Constraint)
		}
	}
	return false
}

// Instances lists the instances of a generic function or method made so
// far; of another function, the function itself.
func (fi *FuncInfo) Instances() []*FuncInfo {
	if fi.progGeneric == nil {
		return []*FuncInfo{fi}
	}
	return fi.progGeneric.order
}

// genericValueOf is the instance of a generic function taken as a value:
// that of its type arguments, written as toStored<T>, or genericValue's.
func (c *Checker) genericValueOf(e *syntax.Ident, tmpl *FuncInfo) *FuncInfo {
	if len(e.TypeArgs) == 0 {
		return c.genericValue(e.Pos, tmpl)
	}
	g := tmpl.progGeneric
	if g.outer != nil || len(e.TypeArgs) > len(g.decl.TypeParams) {
		return nil
	}
	bind := map[string]*Type{}
	for i, tp := range g.decl.TypeParams {
		switch {
		case i < len(e.TypeArgs):
			bind[tp.Name] = c.resolveType(e.TypeArgs[i])
		case tp.Default != nil:
			bind[tp.Name] = c.resolveType(tp.Default)
		default:
			return nil
		}
	}
	inst := c.progInstance(e.Pos, tmpl, bind)
	if inst != nil {
		c.funcResult(inst)
	}
	return inst
}

// genericValue is the instance of a generic function taken as a value,
// as sortField in { sortField }: each type parameter its constraint, or
// nil if one has none.
func (c *Checker) genericValue(pos syntax.Pos, tmpl *FuncInfo) *FuncInfo {
	g := tmpl.progGeneric
	if g.outer != nil {
		return nil
	}
	bind := map[string]*Type{}
	for _, tp := range g.decl.TypeParams {
		switch {
		case tp.Default != nil:
			bind[tp.Name] = c.resolveType(tp.Default)
		case tp.Constraint != nil:
			mark := len(c.diags)
			t := c.resolveType(tp.Constraint)
			if len(c.diags) > mark || t.Kind == KInvalid {
				c.diags = c.diags[:mark]
				return nil
			}
			bind[tp.Name] = t
		default:
			// Nothing to tell it ({ getMetadata } of a generic
			// getMetadata<T>): unknown, as TypeScript erases it.
			bind[tp.Name] = Unknown
		}
	}
	mark := len(c.diags)
	inst := c.progInstance(pos, tmpl, bind)
	if inst != nil {
		c.funcResult(inst)
	}
	if len(c.diags) > mark {
		// Its body does not check at these types: it can only be called.
		c.diags = c.diags[:mark]
		return nil
	}
	return inst
}

// hintFromResult binds, before the arrows of a call are typed, the type
// parameters still open that the call's expected result tells, as
// TypeScript types an arrow's results by it: run(() => { ... return {
// status: "updated" } }) where a ResultAsync<Mutation, Error> is
// returned makes T Mutation, of which the literal is a member, not { status:
// string }.
func (c *Checker) hintFromResult(e *syntax.CallExpr, fd *syntax.FuncDecl, bind map[string]*Type, vars map[string]bool) {
	exp := c.resultExpected[e]
	if exp == nil || exp.Kind == KInvalid || fd.Result == nil || fd.Async {
		return
	}
	open := map[string]bool{}
	for name := range vars {
		if bind[name] == nil {
			open[name] = true
		}
	}
	if len(open) == 0 {
		return
	}
	hint := map[string]*Type{}
	mark := len(c.diags)
	c.infer(e.Pos, fd.Result, exp, hint, open)
	c.diags = c.diags[:mark]
	for name, t := range hint {
		if t != nil && t.Kind != KInvalid && t.Kind != KUnknown && contextual(t) {
			bind[name] = t
		}
	}
}

// hintLiteralsFromResult binds each of vars, a type parameter that is the
// type of an object literal argument, to what the type expected of the
// call makes of it, when that is an object type or a union of them.
func (c *Checker) hintLiteralsFromResult(e *syntax.CallExpr, fd *syntax.FuncDecl, bind map[string]*Type, vars map[string]bool) {
	exp := c.resultExpected[e]
	if exp == nil || exp.Kind == KInvalid || fd.Result == nil || fd.Async {
		return
	}
	hint := map[string]*Type{}
	mark := len(c.diags)
	c.infer(e.Pos, fd.Result, exp, hint, vars)
	c.diags = c.diags[:mark]
	for name, t := range hint {
		if t != nil && (t.Kind == KStruct && t.Struct.Class == nil || IsObjectUnion(t)) {
			bind[name] = t
		}
	}
}

// contextual reports a type an arrow's results need from their context
// to be typed as it: a union of object types, or one with null, which a
// literal or null alone does not make, or an interface of data, or an
// array of them, which a literal makes only of its own type
// (rows.map((row) => ({ ... })) where EarningView[] is returned).
func contextual(t *Type) bool {
	if t.Kind == KArray {
		t = t.Elem
	}
	return IsObjectUnion(t) || IsMixedUnion(t) || t.Kind == KNullable ||
		t.Kind == KStruct && t.Struct.Name != "" && plainData(t.Struct)
}

// paramsName reports whether a parameter type of fd names the type
// parameter name.
func paramsName(fd *syntax.FuncDecl, name string) bool {
	found := false
	for _, p := range fd.Params {
		if p.Type != nil && typeNames(p.Type, name) {
			found = true
		}
	}
	return found
}

// typeNames reports whether te names name.
func typeNames(te *syntax.TypeExpr, name string) bool {
	if te == nil {
		return false
	}
	if (te.Kind == syntax.TypeName || te.Kind == syntax.TypeQuery) && te.Name == name {
		return true
	}
	for _, list := range [][]*syntax.TypeExpr{te.Args, te.Members} {
		for _, a := range list {
			if typeNames(a, name) {
				return true
			}
		}
	}
	for _, f := range te.Fields {
		if typeNames(f.Type, name) {
			return true
		}
	}
	for _, p := range te.Params {
		if typeNames(p.Type, name) {
			return true
		}
	}
	return typeNames(te.Elem, name) || typeNames(te.Result, name)
}

// programObjectType is te, a generic interface or object alias of the
// program, as the object type it stands for with its type arguments, or
// te.
func (c *Checker) programObjectType(te *syntax.TypeExpr) *syntax.TypeExpr {
	if te.Kind != syntax.TypeName || len(te.Args) == 0 || c.inferIn != "" {
		return te
	}
	nt := c.named[te.Name]
	if nt == nil || nt.decl.Handle || nt.decl.Class || len(nt.decl.Extends) > 0 || nt.decl.Type == nil || nt.decl.Type.Kind != syntax.TypeObject || len(nt.decl.TypeParams) != len(te.Args) {
		return te
	}
	sub := map[string]*syntax.TypeExpr{}
	for i, tp := range nt.decl.TypeParams {
		sub[tp.Name] = te.Args[i]
	}
	return substTypeExpr(nt.decl.Type, sub)
}

// inferPlainProps infers from the properties of an object literal that
// are not functions, as { schema: credentialsSchema, authorize: (c) =>
// ... }: the schema gives the arrow's parameter its type.
func (c *Checker) inferPlainProps(te *syntax.TypeExpr, x *syntax.ObjectLit, bind map[string]*Type, vars map[string]bool) {
	for _, prop := range x.Props {
		if prop.Spread || hasArrow(prop.Value) {
			continue
		}
		if _, ok := prop.Value.(*syntax.Ident); !ok {
			continue
		}
		for _, f := range te.Fields {
			if prop.Key == f.Name && f.Type != nil && unbound(f.Type, vars, bind) {
				mark := len(c.diags)
				t := c.expr(prop.Value, nil)
				c.diags = c.diags[:mark]
				c.infer(prop.Value.ExprPos(), f.Type, t, bind, vars)
			}
		}
	}
}

// genericParameters is Parameters<typeof f> of a generic function of the
// program, as TypeScript reads it: of f with each type parameter its
// constraint (its default, or unknown, when it has none), as
// `client as Parameters<typeof createTenantSafetyNetClient>[0]` gives
// the client the type f takes. Nil when f is not one.
func (c *Checker) genericParameters(te *syntax.TypeExpr) *Type {
	q := te.Args[0]
	if te.Name != "Parameters" || q.Kind != syntax.TypeQuery || len(q.Args) > 0 || strings.Contains(q.Name, ".") || c.inTemplate > 0 {
		return nil
	}
	if sym := c.scope.lookup(q.Name); sym != nil && sym.Kind != SymFunc {
		return nil
	}
	c.declareEarly(q.Name)
	fi := c.funcs[q.Name]
	if fi == nil || fi.progGeneric == nil {
		return nil
	}
	fd := fi.progGeneric.decl
	if len(fd.Params) == 0 || len(fd.Params) > MaxTuple {
		return nil
	}
	bind := map[string]*Type{}
	for name, t := range fi.progGeneric.outer {
		bind[name] = t
	}
	var params []*Type
	c.withTypeArgs(bind, func() {
		for _, tp := range fd.TypeParams {
			switch {
			case tp.Constraint != nil:
				bind[tp.Name] = c.resolveType(tp.Constraint)
			case tp.Default != nil:
				bind[tp.Name] = c.resolveType(tp.Default)
			default:
				bind[tp.Name] = Unknown
			}
		}
		for _, p := range fd.Params {
			t := Unknown
			if p.Type != nil {
				t = c.resolveType(p.Type)
			}
			if p.Optional || p.Default != nil {
				t = NullableOf(t)
			}
			params = append(params, t)
		}
	})
	return TupleOf(params...)
}

// constraintOptional is, in an instance of a generic function, the
// optional property name of the constraint of a type parameter whose type
// argument is x, a plain object that has it not: TypeScript reads it as
// undefined.
func (c *Checker) constraintOptional(x *Type, name string) *Field {
	fn := c.fn
	for fn != nil && fn.info == nil {
		fn = fn.outer
	}
	if fn == nil || fn.info.TypeArgs == nil || x.Kind != KStruct || fieldOf(x.Struct, name) != nil {
		return nil
	}
	fi := fn.info
	for _, tp := range fi.typeParams {
		if tp.Constraint == nil || !Identical(fi.TypeArgs[tp.Name], x) {
			continue
		}
		var ct *Type
		mark := len(c.diags)
		c.withTypeArgs(fi.TypeArgs, func() { ct = c.resolveType(tp.Constraint) })
		if len(c.diags) > mark {
			c.diags = c.diags[:mark]
			continue
		}
		if ct == nil || ct.Kind != KStruct {
			continue
		}
		if f := fieldOf(ct.Struct, name); f != nil && f.Optional {
			return f
		}
	}
	return nil
}

// dropInstances takes back the instances of generic functions made since
// c.Info.Funcs held mark of them, of a body that did not check (an
// erased method's, eraseMethods): Go writes none of them, and another
// call of the same type arguments makes its own.
func (c *Checker) dropInstances(mark int) {
	kept := c.Info.Funcs[:mark]
	for _, fi := range c.Info.Funcs[mark:] {
		if g := fi.instOf; g != nil {
			if g.insts[fi.instKey] == fi {
				delete(g.insts, fi.instKey)
			}
			g.order = slices.DeleteFunc(g.order, func(o *FuncInfo) bool { return o == fi })
			continue
		}
		kept = append(kept, fi)
	}
	c.Info.Funcs = kept
}
