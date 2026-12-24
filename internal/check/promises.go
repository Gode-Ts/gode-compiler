package check

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// PromiseAllInfo is await Promise.all(...) read as an array: of the
// calls of async functions Calls, or of Array.map(Arrow), the callback
// run on each element. Go runs them at once in an errgroup, unless
// Shared: then the callback changes what it does not declare, or a call
// module state, and they run one after another, as JavaScript, which
// interleaves them, never runs two at the same time.
type PromiseAllInfo struct {
	Calls  []*syntax.CallExpr
	Array  syntax.Expr
	Arrow  *syntax.ArrowFunc
	Elem   *Type // of Array
	Result *Type // of each call
	// Tuple is the type of Promise.all([f(), g()]) of calls of results of
	// different types: a tuple of them, each call's result its own.
	Tuple  *Type
	Shared bool
	// Settled is Promise.allSettled's: each a PromiseSettledResult of its
	// call, of the union Settled names, run one after another.
	Settled *Type
}

// promiseAllSettled is await Promise.allSettled(...) of [f(), g()] or
// xs.map(...): an array of PromiseSettledResult<T>, { status:
// "fulfilled", value } or { status: "rejected", reason }, of each.
func (c *Checker) promiseAllSettled(call *syntax.CallExpr) *Type {
	t := c.promiseAllAs(call, false)
	info := c.Info.PromiseAll[call]
	if t.Kind == KInvalid || info == nil {
		return Invalid
	}
	if info.Tuple != nil {
		c.errorf(call.Pos, "GODE_SUBSET_001", "Promise.allSettled of results of different types is not supported")
		return Invalid
	}
	info.Shared = true
	info.Settled = c.settledType(info.Result)
	out := ArrayOf(info.Settled)
	c.Info.Types[call] = out
	return out
}

// settledType is PromiseSettledResult<T>: one union for each T.
func (c *Checker) settledType(t *Type) *Type {
	key := t.String()
	if c.settledTypes == nil {
		c.settledTypes = map[string]*Type{}
	}
	if u := c.settledTypes[key]; u != nil {
		return u
	}
	status := func(lit string) *Field {
		return &Field{Name: "status", GoName: "Status", Type: String, Literal: lit}
	}
	ful := &Struct{Fields: []*Field{status("fulfilled")}}
	if t.Kind != KVoid {
		ful.Fields = append(ful.Fields, &Field{Name: "value", GoName: "Value", Type: t})
	}
	rej := &Struct{Fields: []*Field{status("rejected"), {Name: "reason", GoName: "Reason", Type: ErrorT}}}
	saved := c.unionName
	c.unionName = "PromiseSettled"
	u := c.newUnion(syntax.Pos{}, []*Type{{Kind: KStruct, Struct: ful}, {Kind: KStruct, Struct: rej}})
	c.unionName = saved
	c.settledTypes[key] = u
	return u
}

func (c *Checker) promiseAll(call *syntax.CallExpr) *Type {
	return c.promiseAllAs(call, false)
}

func isSpreadElem(e syntax.Expr) bool {
	_, ok := e.(*syntax.SpreadExpr)
	return ok
}

// promiseAllAs is promiseAll; with tuple, Promise.all([f(), g()]) is a
// tuple of their results also when they are of one type, as TypeScript
// reads it.
func (c *Checker) promiseAllAs(call *syntax.CallExpr, tuple bool) *Type {
	fail := func(msg string) *Type {
		c.errorf(call.Pos, "GODE_SUBSET_001", "%s", msg)
		c.args(call.Args)
		return Invalid
	}
	if len(call.Args) != 1 {
		return fail("Promise.all takes one array")
	}
	info := &PromiseAllInfo{}
	switch a := call.Args[0].(type) {
	case *syntax.ArrayLit:
		if len(a.Elems) == 0 {
			return fail("Promise.all needs calls of async functions")
		}
		var results []*Type
		differ := false
		for i, el := range a.Elems {
			ec, ok := el.(*syntax.CallExpr)
			if !ok && !isSpreadElem(el) {
				// params, searchParams ?? {} or ok ? load() :
				// Promise.resolve(null): what Promise.all resolves of
				// it, as await reads it, an async arrow called where
				// it is written.
				pos := el.ExprPos()
				ec = &syntax.CallExpr{Pos: pos, Fn: &syntax.ArrowFunc{Pos: pos, Async: true, Expr: syntax.AwaitOf(pos, el)}}
				a.Elems[i], ok = ec, true
			}
			if !ok {
				c.expr(el, nil)
				c.errorf(el.ExprPos(), "GODE_SUBSET_001", "Promise.all elements must be calls to async functions")
				continue
			}
			// A call of an async function, or one giving a ResultAsync,
			// as await reads it: its Result.
			t := c.awaitCall(ec)
			if _, set := c.Info.Types[ec]; !set {
				c.Info.Types[ec] = t
			}
			info.Calls = append(info.Calls, ec)
			results = append(results, t)
			switch {
			case info.Result == nil:
				info.Result = t
			case !Identical(t, info.Result) && t.Kind != KInvalid:
				differ = true
			}
		}
		if info.Result == nil {
			return Invalid
		}
		if differ || tuple && len(results) > 1 {
			// [rows, total]: a tuple of the results.
			for i, r := range results {
				if r.Kind == KVoid {
					c.errorf(info.Calls[i].Pos, "GODE_SUBSET_001", "Promise.all of results of different types needs calls that return values")
					return Invalid
				}
			}
			info.Tuple = TupleOf(results...)
			c.Info.PromiseAll[call] = info
			c.Info.Types[call] = info.Tuple
			return info.Tuple
		}
	case *syntax.CallExpr:
		m, ok := a.Fn.(*syntax.MemberExpr)
		if !ok || m.Name != "map" || len(a.Args) != 1 {
			return fail("Promise.all is supported over [f(), g()] or xs.map(...)")
		}
		if id, ok := a.Args[0].(*syntax.Ident); ok {
			// xs.map(f): the arrow that calls f.
			a.Args[0] = &syntax.ArrowFunc{Pos: id.Pos, Ref: id}
		}
		arrow, ok := a.Args[0].(*syntax.ArrowFunc)
		if !ok {
			return fail("Promise.all(xs.map(...)) needs a function")
		}
		xt := c.expr(m.X, nil)
		if xt.Kind == KInvalid {
			return Invalid
		}
		if xt.Kind != KArray {
			c.errorf(m.X.ExprPos(), "GODE_SUBSET_001", "Promise.all(xs.map(...)) needs an array, not %s", xt)
			return Invalid
		}
		c.awaitsBody = true
		want := &Type{Kind: KFunc, Func: &Func{Params: []*Type{xt.Elem, Number}, Names: []string{"x", "i"}}}
		ft := c.arrow(arrow, want, true)
		c.Info.Types[arrow] = ft
		c.Info.Types[a] = ArrayOf(ft.Func.Result)
		info.Array, info.Arrow, info.Elem, info.Result = m.X, arrow, xt.Elem, ft.Func.Result
		info.Shared = c.sharesState(arrow)
	default:
		return fail("Promise.all is supported over [f(), g()] or xs.map(...)")
	}
	c.Info.PromiseAll[call] = info
	t := ArrayOf(info.Result)
	if info.Result.Kind == KVoid {
		t = Void
	}
	c.Info.Types[call] = t
	return t
}

// awaitBody makes an arrow whose body calls an async function await
// it: (x) => f(x), with always, or async (x) => f(x), returns the promise
// f returns, as async (x) => await f(x). A non-async arrow that is
// new Promise((r) => setTimeout(r, ms)) becomes async () => { await ... }.
func (c *Checker) awaitBody(e *syntax.ArrowFunc, always bool) {
	if r := e.Result; !e.Async && r != nil && (r.Kind == syntax.TypeName && r.Name == "Promise" && len(r.Args) == 1 || maybePromise(r, nil) != nil) {
		// (): Promise<Api> => load(), not async: an async arrow, as a
		// function declared so is (it returns the promise it got). So is
		// a method of Promise<void> | void, a publisher's publish.
		e.Async, always = true, true
	}
	if e.Expr == nil && e.Body != nil && len(e.Body.Stmts) > 0 {
		// ({ skip, take }) => f(...), whose parameter was destructured
		// into a block: its expression is the return it became.
		if ret, ok := e.Body.Stmts[len(e.Body.Stmts)-1].(*syntax.ReturnStmt); ok && ret.Body {
			if call, ok := ret.Value.(*syntax.CallExpr); ok && (e.Async || always) && c.asyncCallee(call) {
				e.Async = true
				ret.Value = &syntax.AwaitExpr{Pos: call.Pos, X: call}
			}
		}
		return
	}
	switch body := e.Expr.(type) {
	case *syntax.CallExpr:
		if (e.Async || always) && c.asyncCallee(body) {
			e.Async = true
			e.Expr = &syntax.AwaitExpr{Pos: body.Pos, X: body}
		}
	case *syntax.CondExpr:
		// () => options.cleanup?.(input): the call awaited, where there
		// is a function.
		if cond, call := c.optionalAsyncCall(body); call != nil && (e.Async || always) {
			e.Async, e.Expr = true, nil
			e.Body = optionalAwait(cond, call, nil)
		}
	case *syntax.BinaryExpr:
		// () => f() ?? Promise.resolve(), also of f?.(input): the call
		// awaited, or, of no function, what Promise.resolve gives.
		res, isRes := body.Y.(*syntax.CallExpr)
		if body.Op != "??" || !isRes || !isPromiseResolve(res.Fn) || len(res.Args) > 1 || !(e.Async || always) {
			break
		}
		var other syntax.Expr
		if len(res.Args) == 1 {
			other = res.Args[0]
		}
		if call, ok := body.X.(*syntax.CallExpr); ok && c.asyncCallee(call) {
			e.Async = true
			if other == nil {
				e.Expr = &syntax.AwaitExpr{Pos: call.Pos, X: call}
				break
			}
			body.X = &syntax.AwaitExpr{Pos: call.Pos, X: call}
			body.Y = other
			break
		}
		if cx, ok := body.X.(*syntax.CondExpr); ok {
			if cond, call := c.optionalAsyncCall(cx); call != nil {
				e.Async, e.Expr = true, nil
				e.Body = optionalAwait(cond, call, other)
			}
		}
	case *syntax.NewExpr:
		if !e.Async && body.Name == "Promise" && sleepMs(body) != nil {
			e.Async = true
			e.Expr = nil
			e.Body = sleepBody(body)
		}
	}
}

// optionalAsyncCall reads x, the a?.b(...) of an async b, as the parser
// writes it, a != null ? a.b(...) : undefined: the test and the call.
func (c *Checker) optionalAsyncCall(x *syntax.CondExpr) (syntax.Expr, *syntax.CallExpr) {
	call, ok := x.Then.(*syntax.CallExpr)
	if lit, isNull := x.Else.(*syntax.NullLit); !ok || !isNull || !lit.Undefined || !c.asyncCallee(call) {
		return nil, nil
	}
	return x.Cond, call
}

// optionalAwait is the body of an async arrow that awaits call where
// cond holds: { if (cond) return await call }, or, of other, the value
// of no call or of a call that gives null, { if (cond) return (await
// call) ?? other; return other }.
func optionalAwait(cond syntax.Expr, call *syntax.CallExpr, other syntax.Expr) *syntax.Block {
	pos := call.Pos
	var awaited syntax.Expr = &syntax.AwaitExpr{Pos: pos, X: call}
	if other != nil {
		awaited = &syntax.BinaryExpr{Pos: pos, Op: "??", X: awaited, Y: other}
	}
	ifs := &syntax.IfStmt{Pos: pos, Cond: cond, Then: &syntax.Block{Pos: pos, Stmts: []syntax.Stmt{
		&syntax.ReturnStmt{Pos: pos, Value: awaited, Body: true},
	}}}
	b := &syntax.Block{Pos: pos, Stmts: []syntax.Stmt{ifs}}
	if other != nil {
		b.Stmts = append(b.Stmts, &syntax.ReturnStmt{Pos: pos, Value: other, Body: true})
	}
	return b
}

// asyncCallee reports whether e calls an async function of the program.
func (c *Checker) asyncCallee(e *syntax.CallExpr) bool {
	if m, ok := e.Fn.(*syntax.MemberExpr); ok && !m.Optional && (m.Name == "then" || m.Name == "catch" || m.Name == "finally") {
		// db.findMany(...).then((rows) => ...): a promise of the async
		// call it follows.
		if x, ok := m.X.(*syntax.CallExpr); ok && c.asyncCallee(x) {
			return true
		}
	}
	if m, ok := e.Fn.(*syntax.MemberExpr); ok && !m.Optional {
		// this.renderPage(id), repo.load(id): an async method, or a
		// property holding an async function.
		t := c.pathType(m.X)
		if t == nil {
			return false
		}
		t = NonNull(t)
		if ci := ClassOf(t); ci != nil {
			if fi := ci.Method(m.Name); fi != nil {
				return fi.Type.Async
			}
		}
		if t.Kind == KStruct {
			if f := fieldNamed(t.Struct, m.Name); f != nil && NonNull(f.Type).Kind == KFunc {
				return NonNull(f.Type).Func.Async
			}
		}
		return false
	}
	id, ok := e.Fn.(*syntax.Ident)
	if !ok {
		return false
	}
	sym := c.scope.lookup(id.Name)
	if sym != nil && sym.Kind != SymFunc && sym.Type.Kind == KFunc {
		return sym.Type.Func.Async // an async arrow
	}
	return sym != nil && sym.Kind == SymFunc && sym.Func != nil && sym.Func.Type.Async
}

// maybeSyncCallee reports whether e calls a function that returns at once
// or a promise, void | Promise<void> (an object's start(controller)): a
// call void drops runs at once, as of a function that returns at once.
func (c *Checker) maybeSyncCallee(e *syntax.CallExpr) bool {
	var t *Type
	switch fn := e.Fn.(type) {
	case *syntax.MemberExpr:
		x := c.pathType(fn.X)
		if x == nil {
			return false
		}
		x = NonNull(x)
		if ci := ClassOf(x); ci != nil {
			if fi := ci.Method(fn.Name); fi != nil {
				return fi.Type.MaybeSync
			}
		}
		if x.Kind == KStruct {
			if f := fieldNamed(x.Struct, fn.Name); f != nil {
				t = f.Type
			}
		}
	case *syntax.Ident:
		if sym := c.scope.lookup(fn.Name); sym != nil {
			t = sym.Type
		}
	}
	return t != nil && NonNull(t).Kind == KFunc && NonNull(t).Func.MaybeSync
}

// awaitPromiseArgs reads, in an async function, a call of an async
// function passed where a parameter declared Promise<T> is expected
// (renderPage(loadContext(input), render)) as awaited where it is made:
// gode runs async code in order, and the parameter is T.
func (c *Checker) awaitPromiseArgs(e *syntax.CallExpr, fi *FuncInfo) {
	if c.fn == nil || !c.fn.async || fi.Decl == nil {
		return
	}
	for i, p := range fi.Decl.Params {
		if i >= len(e.Args) || p.Rest || p.Type == nil || p.Type.Kind != syntax.TypeName || p.Type.Name != "Promise" && p.Type.Name != "PromiseLike" {
			continue
		}
		if call, ok := e.Args[i].(*syntax.CallExpr); ok && c.asyncCallee(call) {
			e.Args[i] = &syntax.AwaitExpr{Pos: call.Pos, X: call}
		}
	}
}

// pathType is the type of a name or of properties read from it
// (this.registries.pages), as declared, without checking it; nil when it
// is not one.
func (c *Checker) pathType(x syntax.Expr) *Type {
	switch x := x.(type) {
	case *syntax.Ident:
		if sym := c.scope.lookup(x.Name); sym != nil {
			return sym.Type
		}
	case *syntax.MemberExpr:
		if x.Optional {
			return nil
		}
		t := c.pathType(x.X)
		if t == nil {
			return nil
		}
		t = NonNull(t)
		if t.Kind == KStruct {
			if f := fieldNamed(t.Struct, x.Name); f != nil {
				return f.Type
			}
		}
		if IsResultLike(t) {
			// client.value.order.count(...) of a Result of a client:
			// what the Result holds.
			switch x.Name {
			case "value":
				return ResultValue(t)
			case "error":
				return ResultError(t)
			}
		}
	}
	return nil
}

var mutators = map[string]bool{
	"push": true, "pop": true, "shift": true, "unshift": true, "splice": true, "sort": true, "reverse": true, "fill": true,
	"set": true, "delete": true, "clear": true, "add": true,
}

// sharesState reports whether the arrow may change what it does not
// declare: assigning it, calling a method that changes it, a method of
// a class or a function value, or passing an object to a function.
func (c *Checker) sharesState(arrow *syntax.ArrowFunc) bool {
	own := map[*Symbol]bool{}
	if ai := c.Info.Arrows[arrow]; ai != nil {
		for _, p := range ai.Params {
			own[p] = true
		}
		for _, d := range ai.Defaults {
			own[d.Local] = true
		}
	}
	syntax.Walk(arrow, func(n any) bool {
		switch n := n.(type) {
		case syntax.Stmt:
			for _, sym := range c.Info.Defs[n] {
				own[sym] = true
			}
		case *syntax.ArrowFunc:
			if ai := c.Info.Arrows[n]; ai != nil {
				for _, p := range ai.Params {
					own[p] = true
				}
			}
		}
		return true
	})
	var outer func(e syntax.Expr) bool
	outer = func(e syntax.Expr) bool {
		for {
			switch x := e.(type) {
			case *syntax.MemberExpr:
				e = x.X
				continue
			case *syntax.IndexExpr:
				e = x.X
				continue
			case *syntax.AssertExpr:
				e = x.X
				continue
			case *syntax.Ident:
				sym := c.Info.Uses[x]
				for sym != nil && sym.NarrowedFrom != nil {
					sym = sym.NarrowedFrom
				}
				return sym != nil && !own[sym] && sym.Kind != SymFunc
			case *syntax.CondExpr:
				return outer(x.Then) || outer(x.Else)
			case *syntax.BinaryExpr:
				// a ?? b, a || b: either may be what is changed.
				return (x.Op == "??" || x.Op == "||" || x.Op == "&&") && (outer(x.X) || outer(x.Y))
			}
			// A call, await, new or literal makes a value of its own.
			return false
		}
	}
	shared := false
	syntax.Walk(arrow, func(n any) bool {
		if shared {
			return false
		}
		switch n := n.(type) {
		case *syntax.AssignStmt:
			shared = outer(n.Target)
		case *syntax.AssignExpr:
			shared = outer(n.Assign.Target)
		case *syntax.CallExpr:
			ci := c.Info.Calls[n]
			if ci == nil {
				return true
			}
			switch ci.Kind {
			case CallValue:
				shared = true
			case CallBuiltin:
				if m, ok := n.Fn.(*syntax.MemberExpr); ok && mutators[m.Name] && !strings.HasPrefix(ci.Builtin, "string.") {
					shared = outer(m.X)
				}
			case CallUser:
				if ci.Func != nil && ci.Func.Recv != nil {
					shared = true
					return false
				}
				for _, a := range n.Args {
					if t := c.Info.Types[a]; t != nil && NonNull(t).IsReference() && outer(a) {
						shared = true
					}
				}
			}
		}
		return !shared
	})
	return shared
}

// sleep checks await new Promise((resolve) => setTimeout(resolve, ms)),
// which Go writes as a wait for ms milliseconds that the context can
// cancel.
func (c *Checker) sleep(e *syntax.AwaitExpr, n *syntax.NewExpr) *Type {
	if c.fn == nil || !c.fn.async {
		c.errorf(e.Pos, "GODE_SUBSET_001", "await is only valid inside async functions")
	}
	if ms := sleepMs(n); ms != nil {
		c.want(ms, c.expr(ms, Number), Number)
		c.Info.Sleeps[n] = ms
		c.Info.Types[n] = Void
		return Void
	}
	t := c.expr(n, nil)
	if !IsPromiseValue(t) {
		return Invalid
	}
	return c.awaitPromise(e, t)
}

// awaitPromise is await p of a promise the program holds: what it
// resolves to, or the error it rejects with, raised.
func (c *Checker) awaitPromise(e *syntax.AwaitExpr, t *Type) *Type {
	c.Info.AwaitPromises[e] = true
	if c.fn != nil && c.fn.async {
		c.markThrow(e.Pos)
	}
	c.Info.Types[e] = t.Elem
	return t.Elem
}

// newPromise is new Promise<T>((resolve, reject) => ...), kept as a
// value: the executor runs at once, and the promise settles when it, or
// code it leaves (a timer's callback), calls resolve(value) or
// reject(error); an error the executor throws rejects it. Of no type
// argument it is of unknown, as TypeScript reads it.
func (c *Checker) newPromise(e *syntax.NewExpr) *Type {
	elem := Unknown
	switch len(e.TypeArgs) {
	case 0:
	case 1:
		elem = c.resolveType(e.TypeArgs[0])
	default:
		c.errorf(e.Pos, "GODE_TYPE_002", "Promise takes one type argument")
	}
	if len(e.Args) != 1 {
		c.errorf(e.Pos, "GODE_TYPE_002", "new Promise takes an executor, (resolve, reject) => ...")
		c.args(e.Args)
		return Invalid
	}
	resolve := &Func{Result: Void}
	if elem.Kind != KVoid && !isNeverT(elem) {
		resolve.Params, resolve.Names = []*Type{elem}, []string{"value"}
	}
	reject := &Func{Params: []*Type{ErrorT}, Names: []string{"reason"}, Result: Void}
	want := &Type{Kind: KFunc, Func: &Func{
		Params: []*Type{{Kind: KFunc, Func: resolve}, {Kind: KFunc, Func: reject}},
		Names:  []string{"resolve", "reject"},
		Result: Void,
	}}
	if a, ok := e.Args[0].(*syntax.ArrowFunc); ok && a.Async {
		c.errorf(a.Pos, "GODE_SUBSET_001", "a Promise's executor cannot be async")
	}
	c.want(e.Args[0], c.expr(e.Args[0], want), want)
	c.Info.NewPromises[e] = elem
	t := PromiseOf(elem)
	c.Info.Types[e] = t
	return t
}

// PromiseRaceInfo is await Promise.race([...]): of calls of async
// functions, each started as a promise, and promises the program holds.
type PromiseRaceInfo struct {
	Elems []syntax.Expr
	// Calls tells the elements that are calls, started where the race
	// is, from the promises.
	Calls  []bool
	Result *Type
}

// promiseRace is await Promise.race([f(), p]): what the first of them to
// settle resolves to, or the error it rejects with. The others go on, as
// in JavaScript. A promise of never (one that only rejects, as a timeout)
// takes the type of the others.
func (c *Checker) promiseRace(call *syntax.CallExpr) *Type {
	arr, ok := call.Args[0].(*syntax.ArrayLit)
	if len(call.Args) != 1 || !ok || len(arr.Elems) == 0 {
		c.errorf(call.Pos, "GODE_SUBSET_001", "Promise.race is supported over [f(), p], of calls of async functions and promises")
		c.args(call.Args)
		return Invalid
	}
	info := &PromiseRaceInfo{}
	var result *Type
	for _, el := range arr.Elems {
		var t *Type
		isCall := false
		if ec, ok := el.(*syntax.CallExpr); ok && c.asyncCallee(ec) {
			// f(): started as void f() is, by an async arrow that awaits
			// it, whose result settles the promise.
			arrow := &syntax.ArrowFunc{Pos: ec.Pos, Async: true, Expr: &syntax.AwaitExpr{Pos: ec.Pos, X: ec}}
			ft := c.expr(arrow, nil)
			if ft.Kind != KFunc {
				return Invalid
			}
			el, t, isCall = arrow, ft.Func.Result, true
		} else {
			pt := c.expr(el, nil)
			if !IsPromiseValue(pt) {
				if pt.Kind != KInvalid {
					c.errorf(el.ExprPos(), "GODE_SUBSET_001", "Promise.race elements must be calls of async functions or promises, not %s", pt)
				}
				return Invalid
			}
			t = pt.Elem
		}
		info.Elems = append(info.Elems, el)
		info.Calls = append(info.Calls, isCall)
		switch {
		case t.Kind == KInvalid || isNeverT(t):
		case result == nil:
			result = t
		case !Identical(t, result):
			c.errorf(el.ExprPos(), "GODE_SUBSET_001", "Promise.race of results of different types is not supported: %s and %s", result, t)
			return Invalid
		}
	}
	if result == nil {
		result = Never
	}
	info.Result = result
	c.Info.PromiseRaces[call] = info
	c.markThrow(call.Pos)
	c.Info.Types[call] = result
	return result
}

// sleepMs is the ms of new Promise((r) => setTimeout(r, ms)), also
// written setTimeout(() => r(), ms) or with a block, or nil.
func sleepMs(n *syntax.NewExpr) syntax.Expr {
	if len(n.Args) != 1 {
		return nil
	}
	a, ok := n.Args[0].(*syntax.ArrowFunc)
	if !ok || len(a.Params) != 1 || a.Async {
		return nil
	}
	resolve := a.Params[0].Name
	body := a.Expr
	if body == nil && a.Body != nil && len(a.Body.Stmts) == 1 {
		if s, ok := a.Body.Stmts[0].(*syntax.ExprStmt); ok {
			body = s.X
		}
	}
	call, ok := body.(*syntax.CallExpr)
	if !ok || len(call.Args) != 2 {
		return nil
	}
	if id, ok := call.Fn.(*syntax.Ident); !ok || id.Name != "setTimeout" {
		return nil
	}
	switch f := call.Args[0].(type) {
	case *syntax.Ident:
		if f.Name != resolve {
			return nil
		}
	case *syntax.ArrowFunc:
		inner, ok := f.Expr.(*syntax.CallExpr)
		if !ok || len(f.Params) != 0 || len(inner.Args) > 1 {
			return nil
		}
		if id, ok := inner.Fn.(*syntax.Ident); !ok || id.Name != resolve {
			return nil
		}
	default:
		return nil
	}
	return call.Args[1]
}

// sleepValue is v of new Promise((r) => setTimeout(() => r(v), ms)), or
// nil.
func sleepValue(n *syntax.NewExpr) syntax.Expr {
	if sleepMs(n) == nil {
		return nil
	}
	a := n.Args[0].(*syntax.ArrowFunc)
	body := a.Expr
	if body == nil {
		body = a.Body.Stmts[0].(*syntax.ExprStmt).X
	}
	if f, ok := body.(*syntax.CallExpr).Args[0].(*syntax.ArrowFunc); ok {
		if inner := f.Expr.(*syntax.CallExpr); len(inner.Args) == 1 {
			return inner.Args[0]
		}
	}
	return nil
}

// sleepBody is the body of an async function that is the promise n
// of a timer: await the time, then return the value it resolves to.
func sleepBody(n *syntax.NewExpr) *syntax.Block {
	b := &syntax.Block{Pos: n.Pos, Stmts: []syntax.Stmt{&syntax.ExprStmt{Pos: n.Pos, X: &syntax.AwaitExpr{Pos: n.Pos, X: n}}}}
	if v := sleepValue(n); v != nil {
		b.Stmts = append(b.Stmts, &syntax.ReturnStmt{Pos: v.ExprPos(), Value: v})
	}
	return b
}

// asyncArrowFuncs makes each top-level const f = async (...) => ... a
// function declaration, as function f would be: an async function value
// needs the context of a call, which a module variable has none of. So
// does const sleep = (ms) => new Promise((r) => setTimeout(r, ms)).
func asyncArrowFuncs(files []*syntax.File) {
	for _, f := range files {
		kept := f.Stmts[:0]
		for _, s := range f.Stmts {
			if fd := asyncArrowFunc(s); fd != nil {
				f.Funcs = append(f.Funcs, fd)
				continue
			}
			kept = append(kept, s)
		}
		f.Stmts = kept
	}
}

func asyncArrowFunc(s syntax.Stmt) *syntax.FuncDecl {
	v, ok := s.(*syntax.VarStmt)
	if !ok || !v.Const || v.Names != nil || v.Type != nil {
		return nil
	}
	a, ok := v.Value.(*syntax.ArrowFunc)
	if !ok || a.Ref != nil {
		return nil
	}
	for _, p := range a.Params {
		if p.Type == nil && p.Default == nil {
			return nil
		}
	}
	body := a.Body
	switch {
	case a.Async && a.Expr != nil:
		body = &syntax.Block{Pos: a.Pos, Stmts: []syntax.Stmt{&syntax.ReturnStmt{Pos: a.Expr.ExprPos(), Value: a.Expr}}}
	case a.Async:
	default:
		n, ok := a.Expr.(*syntax.NewExpr)
		if !ok || n.Name != "Promise" || sleepMs(n) == nil {
			return nil
		}
		body = sleepBody(n)
	}
	return &syntax.FuncDecl{Pos: v.Pos, Name: v.Name, Exported: v.Exported, Async: true, Params: a.Params, Result: a.Result, Body: body}
}

// promiseMethod checks p.then(f), p.catch(f) and p.finally(f) of a promise
// p, which gode holds as what it resolves to, or as the error it raises.
// then(f) is f of the value, which may give a promise, read as what it
// resolves to; catch(f) is f of the error, if any; finally(f) runs f.
func (c *Checker) promiseMethod(e *syntax.CallExpr, m *syntax.MemberExpr, recv *Type) *Type {
	c.promiseCalls[e] = true
	if len(e.Args) != 1 {
		c.errorf(e.Pos, "GODE_SUBSET_001", "%s takes one function in gode", m.Name)
		c.args(e.Args)
		return Invalid
	}
	var param *Type
	switch m.Name {
	case "then":
		param = recv
	case "catch":
		param = Unknown
	}
	want := &Type{Kind: KFunc, Func: &Func{Result: nil}}
	if param != nil && param.Kind != KVoid {
		want.Func.Params = []*Type{param}
		want.Func.Names = []string{"v"}
	}
	if a, ok := e.Args[0].(*syntax.ArrowFunc); ok {
		if call, ok := a.Expr.(*syntax.CallExpr); ok {
			// () => g(): the promise g gives, read as what it resolves to.
			c.promiseOK[call] = true
		}
	}
	ft := c.expr(e.Args[0], want)
	c.Info.Calls[e] = &CallInfo{Kind: CallBuiltin, Builtin: "promise." + m.Name, Recv: recv}
	if ft.Kind != KFunc {
		if ft.Kind != KInvalid {
			c.errorf(e.Args[0].ExprPos(), "GODE_TYPE_002", "%s needs a function, got %s", m.Name, ft)
		}
		return Invalid
	}
	if ft.Func.Async && (c.fn == nil || !c.fn.async) && !c.inResultAsyncPromise(e) {
		c.errorf(e.Args[0].ExprPos(), "GODE_SUBSET_001", "an async callback of %s is supported in async functions", m.Name)
	}
	// The promise may have raised its error, and f may raise one.
	c.markThrow(e.Pos)
	res := ft.Func.Result
	if res == nil {
		res = Void
	}
	switch m.Name {
	case "then":
		return res
	case "catch":
		if j, ok := joinResultTypes(recv, res); ok {
			return j
		}
		if recv.Kind == KVoid && res.Kind == KNull && res.Undef {
			// audit(...).catch(() => undefined): nothing either way.
			return Void
		}
		c.errorf(e.Pos, "GODE_TYPE_002", "catch: the value %s and what the function gives, %s, have no type in common", recv, res)
		return Invalid
	}
	return recv
}

// asyncForwarders first reads ...args: Parameters<typeof f> passed on to
// f as f's parameters (tupleRest). It makes async the functions and
// methods that only return
// a call of an async function of the program, as static render(...args:
// Parameters<typeof View>) { return View(...args) } of an async View:
// they return its promise, which TypeScript reads as Promise<T>, so the
// caller awaits them. Their call is awaited. A function written with a
// result type other than Promise<T> is left as it is.
func asyncForwarders(files []*syntax.File, topFuncs map[string]topFunc) {
	async := map[string]bool{}
	for name, tf := range topFuncs {
		if tf.decl.Async {
			async[name] = true
		}
	}
	// The classes of the program by name, one of each name, and the
	// class a property holds: of its type, or of the new C() it is.
	classes := map[string]*syntax.ClassDecl{}
	twice := map[string]bool{}
	for _, f := range files {
		for _, cd := range f.Classes {
			if classes[cd.Name] != nil {
				twice[cd.Name] = true
			}
			classes[cd.Name] = cd
		}
	}
	for name := range twice {
		delete(classes, name)
	}
	fieldClass := func(cd *syntax.ClassDecl, name string) *syntax.ClassDecl {
		for _, fd := range cd.Fields {
			if fd.Name != name {
				continue
			}
			if t := fd.Type; t != nil && t.Kind == syntax.TypeName && len(t.Args) == 0 {
				return classes[t.Name]
			}
			if n, ok := fd.Value.(*syntax.NewExpr); ok && fd.Type == nil {
				return classes[n.Name]
			}
		}
		return nil
	}
	asyncMethod := func(cd *syntax.ClassDecl, name string) bool {
		for cd != nil {
			for _, m := range cd.Methods {
				if m.Name == name && m.Kind == "method" {
					return m.Async
				}
			}
			if cd.Extends == "" {
				return false
			}
			cd = classes[cd.Extends]
		}
		return false
	}
	// owner is the class of the method being read, for this.p.m().
	var owner *syntax.ClassDecl
	forwards := func(isAsync bool, result *syntax.TypeExpr, body *syntax.Block) (*syntax.ReturnStmt, bool) {
		if isAsync || body == nil || len(body.Stmts) != 1 {
			return nil, false
		}
		if result != nil && !(result.Kind == syntax.TypeName && result.Name == "Promise") {
			return nil, false
		}
		ret, ok := body.Stmts[0].(*syntax.ReturnStmt)
		if !ok {
			return nil, false
		}
		call, ok := ret.Value.(*syntax.CallExpr)
		if !ok {
			return nil, false
		}
		if m, ok := call.Fn.(*syntax.MemberExpr); ok && owner != nil && !m.Optional {
			// return this.rest.summary(), of a property holding an
			// instance of a class whose summary is async; or of this.
			switch x := m.X.(type) {
			case *syntax.Ident:
				if x.Name == "this" {
					return ret, asyncMethod(owner, m.Name)
				}
			case *syntax.MemberExpr:
				if id, ok := x.X.(*syntax.Ident); ok && id.Name == "this" && !x.Optional {
					return ret, asyncMethod(fieldClass(owner, x.Name), m.Name)
				}
			}
			return nil, false
		}
		id, ok := call.Fn.(*syntax.Ident)
		return ret, ok && async[id.Name]
	}
	await := func(ret *syntax.ReturnStmt) {
		call := ret.Value.(*syntax.CallExpr)
		ret.Value = &syntax.AwaitExpr{Pos: call.Pos, X: call}
	}
	for _, f := range files {
		for _, fd := range f.Funcs {
			tupleRest(&fd.Params, fd.Body, topFuncs)
		}
		for _, cd := range f.Classes {
			for _, m := range cd.Methods {
				tupleRest(&m.Params, m.Body, topFuncs)
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for _, f := range files {
			owner = nil
			for _, fd := range f.Funcs {
				if fd.Generator {
					continue
				}
				if ret, ok := forwards(fd.Async, fd.Result, fd.Body); ok {
					fd.Async = true
					await(ret)
					if tf, top := topFuncs[fd.Name]; top && tf.decl == fd {
						async[fd.Name] = true
					}
					changed = true
				}
			}
			for _, cd := range f.Classes {
				owner = cd
				for _, m := range cd.Methods {
					if m.Kind != "method" || m.Generator || m.Abstract {
						continue
					}
					if ret, ok := forwards(m.Async, m.Result, m.Body); ok {
						m.Async = true
						await(ret)
						changed = true
					}
				}
			}
		}
	}
}

// tupleRest rewrites ...args: Parameters<typeof f> of a function of the
// program f, whose body only passes it on as f(...args) does: a parameter
// for each of f's, of type Parameters<typeof f>[i], passed on in its
// place. It reports whether it did.
func tupleRest(params *[]*syntax.Param, body *syntax.Block, topFuncs map[string]topFunc) bool {
	ps := *params
	if len(ps) == 0 || body == nil {
		return false
	}
	rest := ps[len(ps)-1]
	te := rest.Type
	if !rest.Rest || te == nil || te.Kind != syntax.TypeName || te.Name != "Parameters" || len(te.Args) != 1 ||
		te.Args[0].Kind != syntax.TypeQuery || len(te.Args[0].Args) != 0 {
		return false
	}
	tf, ok := topFuncs[te.Args[0].Name]
	if !ok || len(tf.decl.TypeParams) > 0 {
		return false
	}
	for _, p := range tf.decl.Params {
		if p.Rest {
			return false
		}
	}
	// Every use of args is ...args as an argument.
	uses, spreads := 0, 0
	syntax.Walk(body, func(n any) bool {
		switch x := n.(type) {
		case *syntax.Ident:
			if x.Name == rest.Name {
				uses++
			}
		case *syntax.CallExpr:
			for _, a := range x.Args {
				if s, ok := a.(*syntax.SpreadExpr); ok {
					if id, ok := s.X.(*syntax.Ident); ok && id.Name == rest.Name {
						spreads++
					}
				}
			}
		}
		return true
	})
	if uses == 0 || uses != spreads {
		return false
	}
	var fixed []*syntax.Param
	var names []string
	for i, p := range tf.decl.Params {
		name := fmt.Sprintf("__godeArg%d", i)
		names = append(names, name)
		fixed = append(fixed, &syntax.Param{Pos: rest.Pos, Name: name, Optional: p.Optional || p.Default != nil, Type: &syntax.TypeExpr{
			Pos: te.Pos, Kind: syntax.TypeIndex, Elem: te,
			Args: []*syntax.TypeExpr{{Pos: te.Pos, Kind: syntax.TypeLiteral, Name: strconv.Itoa(i)}},
		}})
	}
	syntax.Walk(body, func(n any) bool {
		call, ok := n.(*syntax.CallExpr)
		if !ok {
			return true
		}
		var args []syntax.Expr
		for _, a := range call.Args {
			if s, ok := a.(*syntax.SpreadExpr); ok {
				if id, ok := s.X.(*syntax.Ident); ok && id.Name == rest.Name {
					for _, name := range names {
						args = append(args, &syntax.Ident{Pos: id.Pos, Name: name})
					}
					continue
				}
			}
			args = append(args, a)
		}
		call.Args = args
		return true
	})
	*params = append(ps[:len(ps)-1:len(ps)-1], fixed...)
	return true
}

// inResultAsyncPromise reports a promise method call e that is, or is
// under, the promise ResultAsync.fromPromise(p, f) reads: p runs as the
// function that returns the ResultAsync is called, awaited.
func (c *Checker) inResultAsyncPromise(e *syntax.CallExpr) bool {
	return c.fromPromiseArgs[e]
}
