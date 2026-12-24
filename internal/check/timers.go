package check

import "github.com/Gode-Ts/gode-compiler/internal/syntax"

// timerFuncs are JavaScript's timers: setTimeout and setInterval call a
// function later, on its own, holding the lock module state needs, and
// give an id clearTimeout and clearInterval cancel it by.
var timerFuncs = []string{"setTimeout", "setInterval", "clearTimeout", "clearInterval", DetachFunc}

// DetachFunc is what void f() of an async f is written as: it starts f
// and goes on once f first waits, as a timer's callback, f runs on its own.
const DetachFunc = "__godeDetach"

// StartFunc is what const p = f() of an async f, awaited later, is
// written as: f runs there, as gode runs async code in order, and p is
// the promise its result or error settles, which await p gives.
const StartFunc = "__godeStart"

// IsTimerFunc reports whether name is one of timerFuncs.
func IsTimerFunc(name string) bool {
	for _, f := range timerFuncs {
		if f == name {
			return true
		}
	}
	return false
}

// TimerType is the type of a timer function: typeof setTimeout, whose
// ReturnType is the id, a number.
func TimerType(name string) *Type {
	switch name {
	case DetachFunc:
		cb := &Type{Kind: KFunc, Func: &Func{Async: true, Result: Void}}
		return &Type{Kind: KFunc, Func: &Func{Params: []*Type{cb}, Names: []string{"callback"}, Result: Void}}
	case "setTimeout", "setInterval":
		cb := &Type{Kind: KFunc, Func: &Func{Result: Void}}
		return &Type{Kind: KFunc, Func: &Func{Params: []*Type{cb, UndefOf(Number)}, Names: []string{"callback", "ms"}, Result: Number}}
	}
	return &Type{Kind: KFunc, Func: &Func{Params: []*Type{UndefOf(Number)}, Names: []string{"id"}, Result: Void}}
}

func (c *Checker) timerCall(e *syntax.CallExpr, name string) *Type {
	ft := TimerType(name).Func
	if len(e.Args) > len(ft.Params) || name[:3] != "cle" && len(e.Args) == 0 {
		c.errorf(e.Pos, "GODE_SUBSET_001", "%s takes a function and the milliseconds; arguments for the function are not supported", name)
		c.args(e.Args)
		return ft.Result
	}
	for i, a := range e.Args {
		want := ft.Params[i]
		if i == 0 && name[:3] == "set" && asyncCallback(a) {
			// setTimeout(async () => { await save() }, ms): it runs in
			// its own context, letting go of the lock while it waits.
			want = &Type{Kind: KFunc, Func: &Func{Async: true, Result: Void}}
		}
		c.want(a, c.expr(a, want), want)
	}
	c.Info.UsesTimers = true
	if c.fn != nil {
		// Its callback runs holding the lock, as functions that touch
		// module state do.
		if c.fn.info != nil {
			c.fn.info.UsesModuleState = true
		}
		if c.fn.arrow != nil {
			c.fn.arrow.UsesModuleState = true
		}
	}
	return ft.Result
}

// asyncCallback reports whether e is an async arrow.
func asyncCallback(e syntax.Expr) bool {
	x, ok := e.(*syntax.ArrowFunc)
	return ok && x.Async
}
