package gen

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// A Result of neverthrow is a *godeResult: ok, and the value or the error
// as an any, read as the type the program reads it as (fromAny).

func (g *gen) resultType(t *check.Type) (string, bool) {
	switch t.Lib {
	case check.LibResult, check.LibResultAsync:
		g.helper("godeResult")
		return "*godeResult", true
	case check.LibNever:
		return "any", true
	}
	return "", false
}

// fromAny reads x, an any that holds a value of type t or nothing, as a
// t: nothing is t's zero value.
func (g *gen) fromAny(x string, t *check.Type) string {
	switch {
	case t.Kind == check.KUnknown || t.Kind == check.KLib && t.Lib == check.LibNever:
		return x
	case t.Kind == check.KNullable && !t.Elem.IsReference():
		// A *T, nil when there is nothing.
		v := g.temp()
		g.line("%s := %s", v, x)
		return fmt.Sprintf("func() %s {\nif %s == nil {\nreturn nil\n}\ne := %s\nreturn &e\n}()", g.goType(t), v, g.fromAny(v, t.Elem))
	case t.Kind == check.KNullable:
		return g.fromAny(x, t.Elem)
	}
	if ci := check.ClassOf(t); ci != nil && t.Kind == check.KStruct && ci.Hierarchy() {
		return g.asFromUnknown(x, t)
	}
	if t.Kind == check.KStruct && t.Struct.Class == nil && !t.Struct.External {
		if check.HasMethods(t) || slices.ContainsFunc(g.info.Classes, func(ci *check.ClassInfo) bool { return ci.Struct != nil && ci.Implements(t.Struct) }) {
			return g.interfaceFromAny(t.Struct) + "(" + x + ")"
		}
	}
	g.helper("godeAsOr")
	return "godeAsOr[" + g.goType(t) + "](" + x + ")"
}

// toAny is x, of type t, as the any a Result holds.
func (g *gen) toAny(x string, t *check.Type) string {
	if t.Kind == check.KUnknown || t.Kind == check.KLib && t.Lib == check.LibNever {
		return x
	}
	if t.Kind == check.KNullable && !t.Elem.IsReference() {
		// A *T: its value, or nothing.
		v := g.temp()
		g.line("%s := %s", v, x)
		return fmt.Sprintf("func() any {\nif %s == nil {\nreturn nil\n}\nreturn %s\n}()", v, g.toAny("(*"+v+")", t.Elem))
	}
	return g.convert(x, t, check.Unknown)
}

func (g *gen) resultMember(x string, e *syntax.MemberExpr, info *check.MemberInfo) string {
	r := g.typeOf(e.X)
	if info.Lib == "neverthrow.value" {
		return g.fromAny(paren(x)+".v", check.ResultValue(r))
	}
	return g.fromAny(paren(x)+".e", check.ResultError(r))
}

func (g *gen) resultCall(e *syntax.CallExpr, ci *check.CallInfo) string {
	g.helper("godeResult")
	switch ci.Builtin {
	case "neverthrow.ok", "neverthrow.err":
		t := g.typeOf(e)
		a := e.Args[0]
		at := g.typeOf(a)
		v := g.expr(a)
		if at.Kind == check.KNull || at.Kind == check.KVoid {
			// ok(undefined): nothing.
			if !isSimple(v) {
				g.line("_ = %s", v)
			}
			if ci.Builtin == "neverthrow.ok" {
				return "&godeResult{ok: true}"
			}
			return "&godeResult{}"
		}
		if ci.Builtin == "neverthrow.ok" {
			if check.IsResultLike(t) && check.ResultValue(t).Kind != check.KLib {
				v = g.convert(v, at, check.ResultValue(t))
				at = check.ResultValue(t)
			}
			return "&godeResult{ok: true, v: " + g.toAny(v, at) + "}"
		}
		if check.IsResultLike(t) && check.ResultError(t).Kind != check.KLib {
			v = g.convert(v, at, check.ResultError(t))
			at = check.ResultError(t)
		}
		return "&godeResult{e: " + g.toAny(v, at) + "}"
	}
	method := strings.TrimPrefix(ci.Builtin, "neverthrow.result.")
	recvT := ci.Recv
	vt, et := check.ResultValue(recvT), check.ResultError(recvT)
	r := g.temp()
	g.line("%s := %s", r, g.expr(e.Fn.(*syntax.MemberExpr).X))
	// apply calls the callback argument i on x, of type p, and gives
	// what it returns, with its type.
	apply := func(i int, x string, p *check.Type) (string, *check.Type) {
		ft := g.typeOf(e.Args[i]).Func
		f := g.expr(e.Args[i])
		if !isSimple(f) {
			tmp := g.temp()
			g.line("%s := %s", tmp, f)
			f = tmp
		}
		arg := g.fromAny(x, p)
		var args []string
		if len(ft.Params) > 0 {
			args = append(args, g.convert(arg, p, ft.Params[0]))
		} else if !isSimple(arg) {
			g.line("_ = %s", arg)
		}
		// A callback that throws, as one that rejects, fails the call.
		call := g.callFunc(paren(f), ft, args)
		if ft.Result.Kind == check.KVoid {
			// It returns nothing: called for what it does.
			if call != "" {
				g.line("%s", call)
			}
			return "nil", check.Void
		}
		return call, ft.Result
	}
	switch method {
	case "isOk":
		return r + ".ok"
	case "isErr":
		return "!" + r + ".ok"
	case "_unsafeUnwrap":
		return g.fromAny(r+".v", vt)
	case "_unsafeUnwrapErr":
		return g.fromAny(r+".e", et)
	case "unwrapOr":
		t := g.typeOf(e)
		out := g.temp()
		g.line("var %s %s", out, g.goType(t))
		g.line("if %s.ok {", r)
		g.line("%s = %s", out, g.fromAny(r+".v", t))
		g.line("} else {")
		g.line("%s = %s", out, g.valueAs(e.Args[0], t))
		g.line("}")
		return out
	case "map", "mapErr", "andThen", "orElse":
		out := g.temp()
		g.line("%s := %s", out, r)
		cond, field, p := r+".ok", "v", vt
		if method == "mapErr" || method == "orElse" {
			cond, field, p = "!"+r+".ok", "e", et
		}
		g.line("if %s {", cond)
		v, ut := apply(0, r+"."+field, p)
		switch method {
		case "map":
			if ut.Kind == check.KVoid {
				g.line("%s = &godeResult{ok: true}", out)
				break
			}
			g.line("%s = &godeResult{ok: true, v: %s}", out, g.toAny(v, ut))
		case "mapErr":
			g.line("%s = &godeResult{e: %s}", out, g.toAny(v, ut))
		default:
			g.line("%s = %s", out, v)
		}
		g.line("}")
		return out
	case "match":
		t := g.typeOf(e)
		if t.Kind == check.KVoid {
			// Both return nothing: each is called for what it does.
			drop := func(v string, t *check.Type) {
				if t.Kind != check.KVoid && v != "" && v != "nil" {
					g.line("_ = %s", v) // a callback that raises: never
				}
			}
			g.line("if %s.ok {", r)
			drop(apply(0, r+".v", vt))
			g.line("} else {")
			drop(apply(1, r+".e", et))
			g.line("}")
			return ""
		}
		out := g.temp()
		g.line("var %s %s", out, g.goType(t))
		g.line("if %s.ok {", r)
		set := func(v string, vt *check.Type) {
			if vt.Kind == check.KNull && v != "nil" && v != "" {
				// () => null: called for what it does, then nothing.
				g.line("_ = %s", v)
				v = "nil"
			}
			g.line("%s = %s", out, g.convert(v, vt, t))
		}
		v, vtt := apply(0, r+".v", vt)
		set(v, vtt)
		g.line("} else {")
		w, wt := apply(1, r+".e", et)
		set(w, wt)
		g.line("}")
		return out
	}
	panic("gen: neverthrow method " + method)
}

// resultUnionAs is expr, of a union of Results and object types, as the
// object type to: a Result as an object of its members, an object a copy
// of to's properties.
func (g *gen) resultUnionAs(expr string, from, to *check.Type) string {
	var b strings.Builder
	fmt.Fprintf(&b, "func() %s {\nswitch x := any(%s).(type) {\n", g.goType(to), expr)
	result := false
	for _, m := range from.Members {
		if m.Kind == check.KLib {
			if !result {
				g.helper("godeResult")
				fmt.Fprintf(&b, "case *godeResult:\nreturn %s\n", g.resultObject("x", m, to))
				result = true
			}
			continue
		}
		saved := g.narrow
		g.narrow = true
		fmt.Fprintf(&b, "case %s:\nreturn %s\n", g.goType(m), g.convert("x", m, to))
		g.narrow = saved
	}
	fmt.Fprintf(&b, "}\nreturn nil\n}()")
	return b.String()
}

// resultObject is the Result expr as the object type to, which reads its
// members: value or error, the one it has, and isOk() and isErr().
func (g *gen) resultObject(expr string, from, to *check.Type) string {
	lit := strings.TrimPrefix(g.goType(to), "*")
	var b strings.Builder
	fmt.Fprintf(&b, "func() %s {\nr := %s\nif r == nil {\nreturn nil\n}\no := &%s{}\n", g.goType(to), expr, lit)
	for _, f := range to.Struct.Fields {
		slot := f.Type
		if f.Optional {
			slot = check.NullableOf(f.Type)
		}
		switch f.Name {
		case "value", "error":
			t, cond := check.ResultValue(from), "r.ok"
			if f.Name == "error" {
				t, cond = check.ResultError(from), "!r.ok"
			}
			if t.Kind == check.KVoid || t.Kind == check.KLib && t.Lib == check.LibNever {
				continue // undefined
			}
			field := "r.v"
			if f.Name == "error" {
				field = "r.e"
			}
			value := g.fromAny(field, t)
			if t.Kind == check.KNull {
				// A Result<null>: its value is null, nothing to read (a
				// statement convert writes would land outside this
				// function).
				value = "nil"
			}
			fmt.Fprintf(&b, "if %s {\no.%s = %s\n}\n", cond, f.GoName, g.convert(value, t, slot))
		case "isOk":
			fmt.Fprintf(&b, "o.%s = func() bool { return r.ok }\n", f.GoName)
		case "isErr":
			fmt.Fprintf(&b, "o.%s = func() bool { return !r.ok }\n", f.GoName)
		}
	}
	b.WriteString("return o\n}()")
	return b.String()
}
