package gen

import (
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// A promise is what it resolves to, or the error it raises where it is
// made: gode runs async code in order, so nothing reads it before.

// callFunc calls f, a function value of type ft, on args, and returns
// its value: the error it returns, or panics with, fails the caller.
func (g *gen) callFunc(f string, ft *check.Func, args []string) string {
	for i := len(args); i < len(ft.Params) && !(ft.Rest && i == len(ft.Params)-1); i++ {
		// A parameter left out, optional: undefined.
		args = append(args, g.zero(ft.Params[i]))
	}
	if ft.Async {
		args = append([]string{g.ctx()}, args...)
	}
	call := f + "(" + strings.Join(args, ", ") + ")"
	if g.info.ValuesThrow && !ft.Async && !ft.Throws {
		g.helper("godeCallV")
		if ft.Result.Kind == check.KVoid {
			call = "godeCallV0(func() {\n" + call + "\n})"
		} else {
			call = "godeCallV(func() " + g.goType(ft.Result) + " {\nreturn " + call + "\n})"
		}
		return g.checkErr(call, &check.Func{Result: ft.Result, Throws: true})
	}
	return g.checkErr(call, ft)
}

// callback calls the function argument a on x, of type xt (none when
// xt is nil), and returns its value and type.
func (g *gen) callback(a syntax.Expr, x string, xt *check.Type) (string, *check.Type) {
	ft := g.valueFunc(a, g.typeOf(a).Func)
	f := g.expr(a)
	if !isSimple(f) {
		tmp := g.temp()
		g.line("%s := %s", tmp, f)
		f = tmp
	}
	var args []string
	if len(ft.Params) > 0 && xt != nil {
		args = append(args, g.convert(x, xt, ft.Params[0]))
	}
	return g.callFunc(f, ft, args), ft.Result
}

// caught evaluates x in a closure that returns the error it raises, and
// returns the closure's error and the variable that holds x's value
// ("" when x has none). Statements may go between the two.
func (g *gen) caught(x syntax.Expr) (errVar, val string) {
	t := g.typeOf(x)
	if t.Kind != check.KVoid && !(t.Kind == check.KLib && t.Lib == check.LibNever) {
		val = g.temp()
		g.line("var %s %s", val, g.goType(t))
	}
	errVar = g.temp()
	g.line("%s := func() error {", errVar)
	g.fn.tryDeep++
	v := g.expr(x)
	if val != "" {
		g.line("%s = %s", val, v)
	} else if v != "" && v != "nil" {
		g.line("_ = %s", v)
	}
	g.fn.tryDeep--
	g.line("return nil")
	g.line("}()")
	return errVar, val
}

// promiseCall is p.then(f), p.catch(f) or p.finally(f).
func (g *gen) promiseCall(e *syntax.CallExpr, ci *check.CallInfo) string {
	recv := e.Fn.(*syntax.MemberExpr).X
	rt := g.typeOf(recv)
	switch ci.Builtin {
	case "promise.then":
		x := g.expr(recv)
		if rt.Kind == check.KVoid {
			if x != "" {
				g.line("%s", x)
			}
			v, _ := g.callback(e.Args[0], "", nil)
			return v
		}
		if !isSimple(x) {
			tmp := g.temp()
			g.line("%s := %s", tmp, x)
			x = tmp
		}
		v, _ := g.callback(e.Args[0], x, rt)
		return v
	case "promise.catch":
		t := g.typeOf(e)
		errVar, val := g.caught(recv)
		out := ""
		if t.Kind != check.KVoid {
			out = g.temp()
			g.line("var %s %s", out, g.goType(t))
			if val != "" {
				g.line("%s = %s", out, g.convert(val, rt, t))
			}
		}
		g.line("if %s != nil {", errVar)
		v, vt := g.callback(e.Args[0], errVar, check.ErrorT)
		switch {
		case out != "":
			g.line("%s = %s", out, g.convert(v, vt, t))
		case v != "" && vt != nil && vt.Kind == check.KVoid:
			// A callback that returns nothing: its call.
			g.line("%s", v)
		case v != "":
			g.line("_ = %s", v)
		}
		g.line("}")
		return out
	case "promise.finally":
		errVar, val := g.caught(recv)
		if v, _ := g.callback(e.Args[0], "", nil); v != "" {
			g.line("_ = %s", v)
		}
		g.line("if %s != nil {", errVar)
		g.fail(errVar)
		g.line("}")
		return val
	}
	panic("gen: promise call " + ci.Builtin)
}

// resultAsyncStatic is ResultAsync.fromPromise(p, f) and
// ResultAsync.fromSafePromise(p).
func (g *gen) resultAsyncStatic(e *syntax.CallExpr, ci *check.CallInfo) string {
	g.helper("godeResult")
	if ci.Builtin == "neverthrow.ResultAsync.combine" {
		return g.resultCombine(e)
	}
	vt := g.typeOf(e.Args[0])
	errVar, val := g.caught(e.Args[0])
	out := g.temp()
	ok := "&godeResult{ok: true}"
	if val != "" {
		ok = "&godeResult{ok: true, v: " + g.toAny(val, vt) + "}"
	}
	g.line("%s := %s", out, ok)
	g.line("if %s != nil {", errVar)
	if ci.Builtin == "neverthrow.ResultAsync.fromSafePromise" {
		g.fail(errVar)
	} else {
		v, t := g.callback(e.Args[1], errVar, check.ErrorT)
		g.line("%s = &godeResult{e: %s}", out, g.toAny(v, t))
	}
	g.line("}")
	return out
}

// resultCombine is ResultAsync.combine([a, b]) and combine(rs): each
// Result in order, its promise's error raised, then the first error of
// them or the values.
func (g *gen) resultCombine(e *syntax.CallExpr) string {
	arg := e.Args[0]
	if a, ok := arg.(*syntax.AssertExpr); ok && a.Op == "const" {
		arg = a.X
	}
	vt := check.ResultValue(g.typeOf(e))
	out := g.temp()
	if lit, ok := arg.(*syntax.ArrayLit); ok {
		rs := make([]string, len(lit.Elems))
		for i, el := range lit.Elems {
			errVar, val := g.caught(el)
			g.line("if %s != nil {", errVar)
			g.fail(errVar)
			g.line("}")
			rs[i] = val
		}
		g.line("var %s *godeResult", out)
		g.line("switch {")
		for _, r := range rs {
			g.line("case !%s.ok:", r)
			g.line("%s = %s", out, r)
		}
		g.line("default:")
		elems := make([]string, len(rs))
		for i, r := range rs {
			elems[i] = g.fromAny(r+".v", vt.Members[i])
		}
		g.line("%s = &godeResult{ok: true, v: %s}", out, g.toAny(g.tupleLit(elems, vt), vt))
		g.line("}")
		return out
	}
	errVar, list := g.caught(arg)
	g.line("if %s != nil {", errVar)
	g.fail(errVar)
	g.line("}")
	g.line("%s := &godeResult{ok: true}", out)
	vals := g.temp()
	g.line("%s := %s{}", vals, g.goType(vt))
	r := g.temp()
	g.line("for _, %s := range %s {", r, list)
	g.line("if !%s.ok {", r)
	g.line("%s = %s", out, r)
	g.line("break")
	g.line("}")
	g.line("%s = append(%s, %s)", vals, vals, g.fromAny(r+".v", vt.Elem))
	g.line("}")
	g.line("if %s.ok {", out)
	g.line("%s.v = %s", out, g.toAny(vals, vt))
	g.line("}")
	return out
}

// promiseReject is Promise.reject(e): e raised where it is.
func (g *gen) promiseReject(e *syntax.CallExpr) string {
	g.fail(g.errorValue(e.Args[0]))
	return "nil"
}
