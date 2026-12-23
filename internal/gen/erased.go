package gen

import (
	"fmt"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// A generic method of an object type, $transaction<T>(work: (tx: Tx) =>
// Promise<T>): Promise<T>, is one Go function, its type parameters any
// (check.CallInfo.Erased): a call passes its arguments, of the instance's
// types, as the method's, and reads what it gives as the instance's.

// eraseIn is x, of the instance's type inst, as er, the method's type
// there: a function made one of the method's types, a value an any.
func (g *gen) eraseIn(x string, inst, er *check.Type) string {
	if check.SameRepr(inst, er) {
		return x
	}
	if inst.Kind == check.KFunc && er.Kind == check.KFunc {
		return g.erasedFunc(x, inst.Func, er.Func, true)
	}
	return g.convert(x, inst, er)
}

// eraseOut is x, of the method's type er, as the instance's, inst: an any
// read as the type the call has where the method has a type parameter.
func (g *gen) eraseOut(x string, er, inst *check.Type) string {
	if check.SameRepr(er, inst) {
		return x
	}
	if inst.Kind == check.KFunc && er.Kind == check.KFunc {
		return g.erasedFunc(x, er.Func, inst.Func, false)
	}
	if g.goType(er) == "any" {
		return g.asFromUnknown(x, inst)
	}
	return g.asFromUnknown("any("+x+")", inst)
}

// erasedFunc is the function f, of type from, as one of type to, which
// differ where one has a type parameter and the other the type it is
// (toErased: to is the method's): each argument read as from's, the
// result as to's.
func (g *gen) erasedFunc(f string, from, to *check.Func, toErased bool) string {
	if from.Async != to.Async || from.Throws != to.Throws || from.Rest || to.Rest || from.NPMCallback || to.NPMCallback || len(from.Params) > len(to.Params) {
		return f
	}
	var params, args []string
	if to.Async {
		g.use("context")
		params, args = append(params, "ctx context.Context"), append(args, "ctx")
	}
	for i, p := range to.Params {
		name := fmt.Sprintf("p%d", i)
		params = append(params, name+" "+g.goType(p))
		if i >= len(from.Params) {
			continue
		}
		if toErased {
			args = append(args, g.eraseOut(name, p, from.Params[i]))
		} else {
			args = append(args, g.eraseIn(name, p, from.Params[i]))
		}
	}
	call := "f(" + strings.Join(args, ", ") + ")"
	result := func(r string) string {
		if toErased {
			return g.eraseIn(r, from.Result, to.Result)
		}
		return g.eraseOut(r, from.Result, to.Result)
	}
	var body string
	switch {
	case to.Result.Kind == check.KVoid && from.Result.Kind == check.KVoid:
		body = "return " + call
		if !to.Async {
			body = call
		}
	case to.Result.Kind == check.KVoid:
		body = "_ = " + call
		if to.Async {
			body = "_, err := " + call + "\nreturn err"
		}
	case from.Result.Kind == check.KVoid:
		// async (tx) => { ... } for work: (tx) => Promise<TValue>, of a
		// TValue void: undefined, which an any holds as nil.
		body = fmt.Sprintf("%s\nreturn %s", call, g.zero(to.Result))
		if to.Async {
			body = fmt.Sprintf("if err := %s; err != nil {\nreturn %s, err\n}\nreturn %s, nil", call, g.zero(to.Result), g.zero(to.Result))
		}
	case to.Async:
		body = fmt.Sprintf("r, err := %s\nif err != nil {\nreturn %s, err\n}\nreturn %s, nil", call, g.zero(to.Result), result("r"))
	default:
		body = fmt.Sprintf("r := %s\nreturn %s", call, result("r"))
	}
	return fmt.Sprintf("func(f %s) %s {\nif f == nil {\nreturn nil\n}\nreturn func(%s)%s {\n%s\n}\n}(%s)", g.goType(&check.Type{Kind: check.KFunc, Func: from}), g.goType(&check.Type{Kind: check.KFunc, Func: to}), strings.Join(params, ", "), g.funcValueResult(to), body, f)
}

// erasedCall writes a call of a generic method of an object type whose
// instance Go holds otherwise: the arguments as the method's, and what it
// gives as the instance's.
func (g *gen) erasedCall(e *syntax.CallExpr, ci *check.CallInfo) string {
	ft := g.valueFunc(e.Fn, ci.Erased)
	f := g.expr(e.Fn)
	args := g.seq(len(ci.Erased.Params), func(i int) string {
		if i >= len(e.Args) || i >= len(ci.Instance.Params) {
			return "nil"
		}
		return g.eraseIn(g.valueAs(e.Args[i], ci.Instance.Params[i]), ci.Instance.Params[i], ci.Erased.Params[i])
	})
	if ft.Async {
		args = append([]string{g.ctx()}, args...)
	}
	call := g.checkErr(f+"("+strings.Join(args, ", ")+")", ft)
	if ci.Instance.Result.Kind == check.KVoid && ft.Result.Kind != check.KVoid {
		// $transaction(async (tx) => { ... }): its TValue void, the
		// undefined the method gives is dropped.
		if call != "" {
			g.line("_ = %s", call)
		}
		return ""
	}
	if ci.Instance.Result.Kind == check.KVoid || ft.Result.Kind == check.KVoid {
		return call
	}
	return g.eraseOut(call, ft.Result, ci.Instance.Result)
}
