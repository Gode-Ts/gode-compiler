package gen

import (
	"fmt"

	"github.com/Gode-Ts/gode-compiler/internal/check"
)

// promiseAll writes await Promise.all(...) read as an array: the calls,
// or the callback on each element, run at once in an errgroup, or one
// after another when they share state. It returns the array of results,
// or "" when they are void.
func (g *gen) promiseAll(pa *check.PromiseAllInfo) string {
	if pa.Settled != nil {
		return g.promiseAllSettled(pa)
	}
	void := pa.Result.Kind == check.KVoid
	res := ""
	if !void {
		res = g.temp()
	}
	shared := pa.Shared
	if pa.Arrow != nil {
		shared = shared || g.info.Arrows[pa.Arrow].UsesModuleState
	} else {
		for _, ec := range pa.Calls {
			ci := g.info.Calls[ec]
			if ci == nil || ci.Kind != check.CallUser || ci.Func == nil || ci.Func.Recv != nil || ci.Func.UsesModuleState || !ci.Func.Type.Async {
				shared = true
			}
		}
	}
	var group, gctx string
	saved := g.fn.ctx
	if !shared {
		g.use("golang.org/x/sync/errgroup")
		g.groups++
		group, gctx = "g", "gctx"
		if g.groups > 1 {
			group = fmt.Sprintf("g%d", g.groups)
			gctx = fmt.Sprintf("gctx%d", g.groups)
		}
	}
	if pa.Tuple != nil {
		return g.promiseAllTuple(pa, shared, group, gctx, saved)
	}
	if pa.Arrow == nil {
		if !void {
			g.line("%s := make(%s, %d)", res, g.goType(check.ArrayOf(pa.Result)), len(pa.Calls))
		}
		if shared {
			for i, ec := range pa.Calls {
				if void {
					g.exprStmt(ec)
				} else {
					g.line("%s[%d] = %s", res, i, g.valueAs(ec, pa.Result))
				}
			}
			return res
		}
		g.line("%s, %s := errgroup.WithContext(%s)", group, gctx, saved)
		parent := g.branchParent()
		if g.locking {
			g.helper("godeHeld")
			g.line("godeBranches(%s, %d)", saved, len(pa.Calls))
		}
		for i, ec := range pa.Calls {
			g.line("%s.Go(func() error {", group)
			g.branch(parent)
			g.branchHeld(gctx)
			g.fn.ctx = gctx
			call, args := g.callParts(ec)
			g.fn.ctx = saved
			if void {
				g.line("return %s(%s)", call, args)
			} else {
				g.line("var err error")
				g.line("%s[%d], err = %s(%s)", res, i, call, args)
				g.line("return err")
			}
			g.line("})")
		}
		g.groupWait(saved, group)
		return res
	}
	xs := g.temp()
	g.line("%s := %s", xs, g.expr(pa.Array))
	if !void {
		g.line("%s := make(%s, len(%s))", res, g.goType(check.ArrayOf(pa.Result)), xs)
	}
	ft := g.info.Arrows[pa.Arrow].Type
	hasErr := ft.Throws || ft.Async
	parent := ""
	if !shared {
		g.line("%s, %s := errgroup.WithContext(%s)", group, gctx, saved)
		g.line("_ = %s", gctx)
		g.fn.ctx = gctx
		parent = g.branchParent()
	}
	fv := g.temp()
	g.line("%s := %s", fv, g.arrow(pa.Arrow, &check.Func{Params: []*check.Type{pa.Elem, check.Number}, Result: pa.Result, Async: ft.Async, Throws: ft.Throws}))
	g.fn.ctx = saved
	i, x := g.temp(), g.temp()
	call := fmt.Sprintf("%s(%s, float64(%s))", fv, x, i)
	if ft.Async {
		branchCtx := gctx
		if shared {
			branchCtx = saved
		}
		call = fmt.Sprintf("%s(%s, %s, float64(%s))", fv, branchCtx, x, i)
	}
	g.line("for %s, %s := range %s {", i, x, xs)
	if !shared {
		if g.locking {
			g.helper("godeHeld")
			g.line("godeBranches(%s, 1)", saved)
		}
		g.line("%s.Go(func() error {", group)
		g.branch(parent)
		g.branchHeld(gctx)
	}
	switch {
	case hasErr && void:
		g.line("if err := %s; err != nil {", call)
	case hasErr:
		g.line("r, err := %s", call)
		g.line("%s[%s] = r", res, i)
		g.line("if err != nil {")
	case void:
		g.line("%s", call)
	default:
		g.line("%s[%s] = %s", res, i, call)
	}
	if hasErr {
		if shared {
			g.fail("err")
		} else {
			g.line("return err")
		}
		g.line("}")
	}
	if !shared {
		g.line("return nil")
		g.line("})")
	}
	g.line("}")
	if !shared {
		g.groupWait(saved, group)
	}
	return res
}

// branchParent writes, in a program that uses npm packages, the goroutine
// about to start branches, which keep to its JavaScript runtime
// (godeJSBranch): the objects they make meet the others in their calls.
func (g *gen) branchParent() string {
	if len(g.info.NPMModules) == 0 {
		return ""
	}
	g.helper("godeJS")
	p := g.temp()
	g.line("%s := godeJSParent()", p)
	return p
}

// branch starts a branch of parent, if any.
func (g *gen) branch(parent string) {
	if parent != "" {
		g.line("defer godeJSBranch(%s)()", parent)
	}
}

// promiseAllTuple is Promise.all([f(), g()]) of calls of results of
// different types: each in its own branch, or one after another when they
// share state, the first error raised; a tuple of their results.
func (g *gen) promiseAllTuple(pa *check.PromiseAllInfo, shared bool, group, gctx, saved string) string {
	vals := make([]string, len(pa.Calls))
	for i := range pa.Calls {
		vals[i] = g.temp()
		g.line("var %s %s", vals[i], g.goType(pa.Tuple.Members[i]))
	}
	if shared {
		for i, ec := range pa.Calls {
			g.line("%s = %s", vals[i], g.valueAs(ec, pa.Tuple.Members[i]))
		}
	} else {
		g.line("%s, %s := errgroup.WithContext(%s)", group, gctx, saved)
		parent := g.branchParent()
		if g.locking {
			g.helper("godeHeld")
			g.line("godeBranches(%s, %d)", saved, len(pa.Calls))
		}
		for i, ec := range pa.Calls {
			g.line("%s.Go(func() error {", group)
			g.branch(parent)
			g.branchHeld(gctx)
			g.fn.ctx = gctx
			call, args := g.callParts(ec)
			g.fn.ctx = saved
			g.line("var err error")
			g.line("%s, err = %s(%s)", vals[i], call, args)
			g.line("return err")
			g.line("})")
		}
		g.groupWait(saved, group)
	}
	res := g.temp()
	g.line("%s := %s", res, g.tupleLit(vals, pa.Tuple))
	return res
}

// promiseAllSettled writes await Promise.allSettled(...): the calls, or
// the callback on each element, one after another, each giving its
// { status: "fulfilled", value } or { status: "rejected", reason }.
func (g *gen) promiseAllSettled(pa *check.PromiseAllInfo) string {
	void := pa.Result.Kind == check.KVoid
	ful, rej := pa.Settled.Members[0], pa.Settled.Members[1]
	res := g.temp()
	settle := func(v string) {
		// v is the call's value, "" when it gives none.
		g.line("if err != nil {")
		g.line("%s = append(%s, &%s{Status: \"rejected\", Reason: err})", res, res, rej.Struct.GoName)
		g.line("} else {")
		if v == "" {
			g.line("%s = append(%s, &%s{Status: \"fulfilled\"})", res, res, ful.Struct.GoName)
		} else {
			g.line("%s = append(%s, &%s{Status: \"fulfilled\", Value: %s})", res, res, ful.Struct.GoName, v)
		}
		g.line("}")
	}
	g.line("%s := %s{}", res, g.goType(check.ArrayOf(pa.Settled)))
	if pa.Arrow == nil {
		for _, ec := range pa.Calls {
			call, args := g.callParts(ec)
			g.line("{")
			if void {
				g.line("err := %s(%s)", call, args)
				settle("")
			} else {
				g.line("v, err := %s(%s)", call, args)
				settle("v")
			}
			g.line("}")
		}
		return res
	}
	xs := g.temp()
	g.line("%s := %s", xs, g.expr(pa.Array))
	ft := g.info.Arrows[pa.Arrow].Type
	fv := g.temp()
	g.line("%s := %s", fv, g.arrow(pa.Arrow, &check.Func{Params: []*check.Type{pa.Elem, check.Number}, Result: pa.Result, Async: ft.Async, Throws: ft.Throws}))
	i, x := g.temp(), g.temp()
	call := fmt.Sprintf("%s(%s, float64(%s))", fv, x, i)
	if ft.Async {
		call = fmt.Sprintf("%s(%s, %s, float64(%s))", fv, g.fn.ctx, x, i)
	}
	g.line("for %s, %s := range %s {", i, x, xs)
	switch {
	case !ft.Async && !ft.Throws && void:
		g.line("%s", call)
		g.line("var err error")
		settle("")
	case !ft.Async && !ft.Throws:
		g.line("v := %s", call)
		g.line("var err error")
		settle("v")
	case void:
		g.line("err := %s", call)
		settle("")
	default:
		g.line("v, err := %s", call)
		settle("v")
	}
	g.line("}")
	return res
}
