package gen

import (
	"fmt"
	"go/token"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

func (g *gen) call(e *syntax.CallExpr) string {
	if dc := g.info.DynCalls[e]; dc != nil {
		return g.dynCall(e, dc, false)
	}
	if pa := g.info.PromiseAll[e]; pa != nil {
		return g.promiseAll(pa)
	}
	if pr := g.info.PromiseRaces[e]; pr != nil {
		return g.promiseRace(pr)
	}
	if g.info.ErrorSupers[e] {
		// super(message) of a class that extends Error.
		msg := `""`
		if len(e.Args) >= 1 {
			if t := g.typeOf(e.Args[0]); t.Kind == check.KNullable {
				g.helper("godeDeref")
				msg = "godeDeref(" + g.expr(e.Args[0]) + ")"
			} else {
				msg = g.str(e.Args[0])
			}
		}
		g.line("this.Message = %s", msg)
		g.line(`this.Name = "Error"`)
		if len(e.Args) == 2 {
			// super(message, options): options.cause, if it has one.
			opts := g.temp()
			g.line("%s := %s", opts, g.expr(e.Args[1]))
			if st := check.NonNull(g.typeOf(e.Args[1])); st.Kind == check.KStruct {
				for _, f := range st.Struct.Fields {
					if f.Name == "cause" {
						ft := f.Type
						if f.Optional {
							ft = check.NullableOf(ft)
						}
						g.line("if %s != nil {\nthis.Cause = %s\n}", opts, g.convert(opts+"."+f.GoName, ft, check.Unknown))
					}
				}
			}
		}
		return ""
	}
	if p := g.info.Supers[e]; p != nil {
		// super(...): the parent's constructor, on this instance.
		args := g.argsOf(e.Args, p.Type)
		return g.checkErr("this.godeInit"+p.Recv.GoName+"("+strings.Join(args, ", ")+")", &check.Func{Result: check.Void, Throws: p.Type.Throws})
	}
	if id, ok := e.Fn.(*syntax.Ident); ok && id.Name == check.StartFunc && len(e.Args) == 1 {
		// const p = f(), awaited later: f run, and the promise it settles.
		g.helper("godePromise")
		if ft := g.typeOf(e.Args[0]); ft.Kind == check.KFunc && promiseVoid(ft.Func.Result) {
			return fmt.Sprintf("godeRunPromise0(%s, %s)", g.ctx(), g.expr(e.Args[0]))
		}
		return fmt.Sprintf("godeRunPromise(%s, %s)", g.ctx(), g.expr(e.Args[0]))
	}
	ci := g.info.Calls[e]
	if ci == nil {
		panic(fmt.Sprintf("gen: unresolved call at %v", e.Pos))
	}
	if ci.OptRecv != nil {
		return g.optionalCall(e, ci)
	}
	switch ci.Kind {
	case check.CallUser:
		fn, args := g.callParts(e)
		return g.checkErr(fn+"("+args+")", ci.Func.Type)
	case check.CallValue:
		if ci.Erased != nil && !ci.Erased.Rest && !ci.Instance.Rest {
			return g.erasedCall(e, ci)
		}
		ft := g.valueFunc(e.Fn, g.typeOf(e.Fn).Func)
		f := g.expr(e.Fn)
		args := g.argsOf(e.Args, ft)
		if ft.Async {
			args = append([]string{g.ctx()}, args...)
		}
		call := f + "(" + strings.Join(args, ", ") + ")"
		if g.info.ValuesThrow && !ft.Async && !ft.Throws {
			// The function may throw as a panic: recover it as an error.
			g.helper("godeCallV")
			if ft.Result.Kind == check.KVoid {
				call = "godeCallV0(func() {\n" + call + "\n})"
			} else {
				call = "godeCallV(func() " + g.goType(ft.Result) + " {\nreturn " + call + "\n})"
			}
			return g.checkErr(call, &check.Func{Result: ft.Result, Throws: true})
		}
		return g.checkErr(call, ft)
	case check.CallBuiltin:
		return g.builtin(e, ci)
	case check.CallLib:
		return g.libCall(e, ci)
	case check.CallGo:
		return g.goCall(e, ci)
	}
	panic("gen: unknown call kind")
}

// callParts returns the Go function name and arguments of a call to a
// top-level function.
func (g *gen) callParts(e *syntax.CallExpr) (string, string) {
	fi := g.info.Calls[e].Func
	name := fi.GoName
	if impl, ok := g.impl[fi]; ok {
		name = impl
	}
	if fi.NPM != nil {
		name = g.npmName(fi)
		g.markNPMCallbacks(e.Args, fi)
	}
	var recv string
	if fi.Recv != nil {
		// A method of a class: recv.Method(args).
		x := e.Fn.(*syntax.MemberExpr).X
		name = g.classRecv(g.expr(x), x, fi) + "." + name
	}
	if fi.NPM != nil && fi.NPM.Class != nil {
		// A method of a JavaScript object takes the object first.
		recv = g.expr(e.Fn.(*syntax.MemberExpr).X)
	}
	args := g.argsOf(e.Args, fi.Type)
	if recv != "" {
		args = append([]string{recv}, args...)
	}
	if fi.Type.Async {
		args = append([]string{g.ctx()}, args...)
	}
	return name, strings.Join(args, ", ")
}

// npmName is the wrapper to call for the npm function fi here.
func (g *gen) npmName(fi *check.FuncInfo) string {
	// In a callback the package called, the wrapper finds the runtime
	// the goroutine holds.
	return fi.GoName
}

// markNPMCallbacks records the arrows among args that fi takes as
// callbacks.
func (g *gen) markNPMCallbacks(args []syntax.Expr, fi *check.FuncInfo) {
	for i, a := range args {
		arrow, ok := a.(*syntax.ArrowFunc)
		if !ok || i >= len(fi.Type.Params) {
			continue
		}
		if check.SetOnly(fi.Type.Params[i]) {
			// A callback, or a function among other types.
			g.npmCallbacks[arrow] = true
		}
	}
	for i, a := range args {
		if i < len(fi.Type.Params) {
			g.markOptionCallbacks(a, fi.Type.Params[i])
		}
	}
}

// markOptionCallbacks records the arrows set as callbacks in an options
// object literal.
func (g *gen) markOptionCallbacks(e syntax.Expr, t *check.Type) {
	t = check.NonNull(t)
	if arr, ok := e.(*syntax.ArrayLit); ok && t.Kind == check.KArray {
		for _, x := range arr.Elems {
			g.markOptionCallbacks(x, t.Elem)
		}
		return
	}
	obj, ok := e.(*syntax.ObjectLit)
	if !ok || t.Kind != check.KStruct {
		return
	}
	for _, p := range obj.Props {
		for _, f := range t.Struct.Fields {
			if f.Name != p.Key || p.Spread {
				continue
			}
			if check.SetOnly(f.Type) {
				if arrow, ok := p.Value.(*syntax.ArrowFunc); ok {
					g.npmCallbacks[arrow] = true
				}
			} else {
				g.markOptionCallbacks(p.Value, f.Type)
			}
		}
	}
}

func (g *gen) ctx() string {
	if g.fn != nil && g.fn.ctx != "" {
		return g.fn.ctx
	}
	g.use("context")
	return "context.Background()"
}

// argsOf writes the arguments of a call of fn: those of a rest parameter
// one by one, or as a new slice when spread.
func (g *gen) argsOf(args []syntax.Expr, fn *check.Func) []string {
	if !fn.Rest {
		return g.args(args, fn.Params)
	}
	n := len(fn.Params) - 1
	elem := fn.Params[n].Elem
	if len(args) <= n || !hasSpread(args[n:]) {
		return g.seq(len(args), func(i int) string {
			if i < n {
				return g.valueAs(args[i], fn.Params[i])
			}
			return g.valueAs(args[i], elem)
		})
	}
	head := g.args(args[:n], fn.Params[:n])
	list := g.elemList(args[n:], elem)
	if len(args) == n+1 {
		// f(...xs): the callee gets its own array, as in JavaScript.
		g.use("slices")
		list = "slices.Clone(" + list + ")"
	}
	return append(head, list+"...")
}

func (g *gen) args(args []syntax.Expr, params []*check.Type) []string {
	return g.seq(len(params), func(i int) string {
		if i < len(args) {
			return g.valueAs(args[i], params[i])
		}
		return "nil" // omitted optional parameter
	})
}

// panics reports whether a callback of the built-in call e can throw.
func panics(info *check.Info, e *syntax.CallExpr) bool {
	for _, a := range e.Args {
		if arrow, ok := a.(*syntax.ArrowFunc); ok {
			if ai := info.Arrows[arrow]; ai != nil && ai.Panics {
				return true
			}
		}
	}
	return false
}

// checkErr writes the error check of a call to a function that can fail
// and returns the expression for its result.
func (g *gen) checkErr(call string, fn *check.Func) string {
	if !fn.Async && !fn.Throws {
		return call
	}
	if fn.Result.Kind == check.KVoid {
		g.line("if err := %s; err != nil {", call)
		g.fail("err")
		g.line("}")
		return ""
	}
	tmp := g.temp()
	g.line("%s, err := %s", tmp, call)
	g.line("if err != nil {")
	g.fail("err")
	g.line("}")
	return tmp
}

// callStmt writes calls whose statement form differs from their value.
func (g *gen) callStmt(e *syntax.CallExpr) bool {
	ci := g.info.Calls[e]
	if ci == nil || ci.Builtin != "array.push" {
		return false
	}
	g.push(e, false)
	return true
}

// push appends to the array; used says whether its new length is read.
func (g *gen) push(e *syntax.CallExpr, used bool) string {
	m := e.Fn.(*syntax.MemberExpr)
	elem := check.NonNull(g.typeOf(m.X)).Elem
	var n string
	g.arrayPlace(m.X, func(target string) {
		if hasSpread(e.Args) {
			list := g.elemList(e.Args, elem)
			g.line("%s = append(%s, %s...)", target, target, list)
		} else {
			vals := make([]string, len(e.Args))
			for i, a := range e.Args {
				vals[i] = g.valueAs(a, elem)
			}
			g.line("%s = append(%s, %s)", target, target, strings.Join(vals, ", "))
		}
		if used {
			n = g.temp()
			g.line("%s := float64(len(%s))", n, target)
		}
	})
	return n
}

// arrayPlace runs f with the Go place that holds the array x, which f
// may change: for m.get(k), a copy of the entry written back after.
func (g *gen) arrayPlace(x syntax.Expr, f func(target string)) {
	call, ok := check.MapEntry(x, g.info)
	if !ok {
		f(g.lvalue(x))
		return
	}
	mt := g.typeOf(call.Fn.(*syntax.MemberExpr).X)
	recv := g.expr(call.Fn.(*syntax.MemberExpr).X)
	if !isSimple(recv) {
		tmp := g.temp()
		g.line("%s := %s", tmp, recv)
		recv = tmp
	}
	key := g.typedConst(g.valueAs(call.Args[0], mt.Key), mt.Key)
	if !isSimple(key) {
		tmp := g.temp()
		g.line("%s := %s", tmp, key)
		key = tmp
	}
	entry := g.temp()
	g.line("%s, _ := %s.Get(%s)", entry, paren(recv), key)
	f(entry)
	g.line("%s.Set(%s, %s)", paren(recv), key, entry)
}

func (g *gen) builtin(e *syntax.CallExpr, ci *check.CallInfo) string {
	name := ci.Builtin
	switch {
	case name == "string.at":
		v := g.seq(2, func(i int) string { return g.expr([]syntax.Expr{e.Fn.(*syntax.MemberExpr).X, e.Args[0]}[i]) })
		return g.atMethod(v[0], v[1], check.String, g.typeOf(e))
	case name == "symbol.toString", name == "bigint.toString":
		return paren(g.expr(e.Fn.(*syntax.MemberExpr).X)) + ".String()"
	case name == "iter.self":
		return g.expr(e.Fn.(*syntax.IndexExpr).X)
	case name == "iter.next":
		it := g.expr(e.Fn.(*syntax.MemberExpr).X)
		st := strings.TrimPrefix(g.goType(g.typeOf(e)), "*")
		return fmt.Sprintf("func() *%s { v, ok := %s(); return &%s{Value: v, Done: !ok} }()", st, paren(it), st)
	case strings.HasPrefix(name, "regexp."), strings.HasPrefix(name, "rx."), strings.HasPrefix(name, "string.replace"):
		return g.regexCall(e, name)
	case strings.HasPrefix(name, "string."):
		return g.stringMethod(e, strings.TrimPrefix(name, "string."))
	case strings.HasPrefix(name, "date."):
		return g.dateMethod(e, strings.TrimPrefix(name, "date."))
	case strings.HasPrefix(name, "number."):
		return g.numberMethod(e, strings.TrimPrefix(name, "number."))
	case strings.HasPrefix(name, "array."), strings.HasPrefix(name, "map."), strings.HasPrefix(name, "set."):
		kind, method, _ := strings.Cut(name, ".")
		write := func() string {
			if kind == "array" {
				return g.arrayMethod(e, ci.Recv, method)
			}
			return g.collectionMethod(e, ci.Recv, method)
		}
		if panics(g.info, e) {
			// A call in the callback can throw: it panics with the
			// error, which the method's call recovers.
			var x string
			t := g.typeOf(e)
			g.helper("godeCatch")
			if t.Kind == check.KVoid {
				g.line("if err := godeCatch(func() {")
				g.line("%s", write())
			} else {
				x = g.temp()
				g.line("var %s %s", x, g.goType(t))
				g.line("if err := godeCatch(func() {")
				g.line("%s = %s", x, write())
			}
			g.line("}); err != nil {")
			g.fail("err")
			g.line("}")
			return x
		}
		return write()
	}
	arg := func(i int) string { return g.expr(e.Args[i]) }
	numbers := func() string {
		return strings.Join(g.seq(len(e.Args), arg), ", ")
	}
	mathCall := func(fn string) string {
		g.use("math")
		return fmt.Sprintf("math.%s(%s)", fn, numbers())
	}
	v8Call := func(fn string) string {
		// V8's own Math function, bit for bit.
		g.helper(mathHelper(fn))
		return fmt.Sprintf("%s(%s)", mathHelper(fn), numbers())
	}
	helperCall := func(fn string) string {
		g.helper(fn)
		if hasSpread(e.Args) {
			// Math.max(...xs): the numbers as one slice.
			return fmt.Sprintf("%s(%s...)", fn, g.elemList(e.Args, check.Number))
		}
		return fmt.Sprintf("%s(%s)", fn, numbers())
	}
	if check.IsNextIntrinsic(name) {
		return g.nextCall(e, name)
	}
	if check.IsTimerFunc(name) {
		g.helper("godeTimers")
		args := g.seq(len(e.Args), func(i int) string {
			return g.convert(g.expr(e.Args[i]), g.typeOf(e.Args[i]), check.TimerType(name).Func.Params[i])
		})
		switch name {
		case check.DetachFunc:
			return fmt.Sprintf("godeDetach(%s, %s)", g.ctx(), g.expr(e.Args[0]))
		case "setTimeout", "setInterval":
			ms := "nil"
			if len(args) > 1 {
				ms = args[1]
			}
			if ft := g.typeOf(e.Args[0]); ft.Kind == check.KFunc && ft.Func.Async {
				g.helper("godeHeld")
				return fmt.Sprintf("godeSetTimerAsync(%s, %s, %t)", g.expr(e.Args[0]), ms, name == "setInterval")
			}
			return fmt.Sprintf("godeSetTimer(%s, %s, %t)", args[0], ms, name == "setInterval")
		}
		if len(args) == 0 {
			return ""
		}
		return "godeClearTimer(" + args[0] + ")"
	}
	if check.IsPubSubIntrinsic(name) {
		// @google-cloud/pubsub's runtime: Pub/Sub's REST API.
		g.helper("godePubSub")
		args := g.seq(len(e.Args), func(i int) string { return g.expr(e.Args[i]) })
		call := fmt.Sprintf("godePubSubPublish(%s, %s)", g.fn.ctx, strings.Join(args, ", "))
		return g.checkErr(call, &check.Func{Result: check.String, Throws: true})
	}
	if check.IsAuthIntrinsic(name) {
		// next-auth's runtime: Auth.js's session tokens and CSRF hashes.
		g.helper("godeAuthJS")
		args := g.seq(len(e.Args), func(i int) string { return g.expr(e.Args[i]) })
		return strings.Replace(name, "__godeAuth", "godeAuth", 1) + "(" + strings.Join(args, ", ") + ")"
	}
	switch name {
	case "Symbol":
		g.helper("godeSymbol")
		if len(e.Args) == 0 {
			return "godeSymbolNew(\"\", false)"
		}
		return "godeSymbolNew(" + arg(0) + ", true)"
	case "Symbol.for":
		g.helper("godeSymbol")
		return "godeSymbolFor(" + arg(0) + ")"
	case "Symbol.keyFor":
		g.helper("godeSymbol")
		return paren(arg(0)) + ".KeyFor()"
	case "String":
		return g.str(e.Args[0])
	case "BigInt":
		g.helper("godeBig")
		at := g.typeOf(e.Args[0])
		switch at.Kind {
		case check.KBigInt:
			return arg(0)
		case check.KBool:
			g.helper("godeBoolNum")
			return "godeBigOfInt(int64(godeBoolNum(" + arg(0) + ")))"
		case check.KString:
			return g.checkErr("godeBigParse("+arg(0)+")", &check.Func{Result: check.BigIntT, Throws: true})
		}
		return g.checkErr("godeBigOf("+arg(0)+")", &check.Func{Result: check.BigIntT, Throws: true})
	case "Number":
		if at := g.typeOf(e.Args[0]); check.IsBigInt(check.NonNull(at)) {
			g.helper("godeBig")
			return "godeBigNum(" + arg(0) + ")"
		}
		x := arg(0)
		if at := g.typeOf(e.Args[0]); at.Kind == check.KNullable {
			// Missing: NaN when undefined, 0 when null.
			missing := "0"
			if at.Undef {
				g.use("math")
				missing = "math.NaN()"
			}
			conv := "*v"
			switch at.Elem.Kind {
			case check.KString:
				g.helper("godeToNumber")
				conv = "godeToNumber(*v)"
			case check.KBool:
				g.helper("godeBoolNum")
				conv = "godeBoolNum(*v)"
			}
			return fmt.Sprintf("func(v *%s) float64 { if v == nil { return %s }; return %s }(%s)", g.goType(at.Elem), missing, conv, x)
		}
		switch g.typeOf(e.Args[0]).Kind {
		case check.KUnknown:
			g.helper("godeAnyNum")
			return "godeAnyNum(" + g.toAny(x, g.typeOf(e.Args[0])) + ")"
		case check.KString:
			g.helper("godeToNumber")
			return "godeToNumber(" + x + ")"
		case check.KBool:
			g.helper("godeBoolNum")
			return "godeBoolNum(" + x + ")"
		}
		return x
	case "Boolean":
		return g.cond(e.Args[0])
	case "encodeURIComponent":
		g.helper("godeEncodeURI")
		return fmt.Sprintf("godeEncodeURI(%s, %q)", arg(0), "-_.!~*'()")
	case "encodeURI":
		g.helper("godeEncodeURI")
		return fmt.Sprintf("godeEncodeURI(%s, %q)", arg(0), "-_.!~*'();/?:@&=+$,#")
	case "decodeURIComponent", "decodeURI":
		g.helper("godeDecodeURI")
		reserved := ""
		if name == "decodeURI" {
			reserved = "#$&+,/:;=?@"
		}
		return g.checkErr(fmt.Sprintf("godeDecodeURI(%s, %q)", arg(0), reserved), &check.Func{Result: check.String, Throws: true})
	case "parseInt":
		return helperCall("godeParseInt")
	case "parseFloat":
		return helperCall("godeParseFloat")
	case "isNaN":
		return mathCall("IsNaN")
	case "Math.floor":
		return mathCall("Floor")
	case "Math.cbrt", "Math.log2", "Math.log10", "Math.log1p", "Math.expm1", "Math.sin", "Math.cos", "Math.tan",
		"Math.asin", "Math.acos", "Math.atan", "Math.sinh", "Math.cosh", "Math.tanh", "Math.asinh", "Math.acosh", "Math.atanh":
		m := strings.TrimPrefix(name, "Math.")
		return v8Call(strings.ToUpper(m[:1]) + m[1:])
	case "Math.ceil":
		return mathCall("Ceil")
	case "Math.trunc":
		return mathCall("Trunc")
	case "Math.abs":
		return mathCall("Abs")
	case "Math.sqrt":
		return mathCall("Sqrt")
	case "Math.log":
		return v8Call("Log")
	case "Math.exp":
		return v8Call("Exp")
	case "Math.pow":
		return v8Call("Pow")
	case "Math.round":
		return helperCall("godeRound")
	case "Math.sign":
		return helperCall("godeSign")
	case "Math.min":
		return helperCall("godeMin")
	case "Math.max":
		return helperCall("godeMax")
	case "Math.random":
		g.helper("godeMathRandom")
		return "godeMathRandom()"
	case "Date.now":
		return helperCall("godeNow")
	case "Date.parse", "Date.UTC":
		g.helper("godeDate")
		return "godeDate" + strings.TrimPrefix(name, "Date.") + "(" + numbers() + ")"
	case "performance.now":
		return helperCall("godePerfNow")
	case "JSON.parse":
		g.helper("godeJSONParse")
		t := g.typeOf(e)
		return g.checkErr("godeJSONParse["+g.goType(t)+"]("+arg(0)+")", &check.Func{Result: t, Throws: true})
	case "JSON.stringify":
		if len(e.Args) > 2 {
			// The value as it is, then indented.
			if r := g.expr(e.Args[1]); r != "nil" && !isSimple(r) {
				g.line("_ = %s", r)
			}
			one := &syntax.CallExpr{Pos: e.Pos, Fn: e.Fn, Args: e.Args[:1]}
			g.info.Calls[one] = ci
			g.info.Types[one] = check.String
			s := g.temp()
			g.line("%s := %s", s, g.builtin(one, ci))
			space := g.expr(e.Args[2])
			if g.typeOf(e.Args[2]).Kind == check.KNumber {
				g.helper("godeJSONSpace")
				space = "godeJSONSpace(" + space + ")"
			} else {
				g.use("strings")
				space = "string([]rune(" + space + ")[:min(10, len([]rune(" + space + ")))])"
			}
			g.helper("godeJSONIndent")
			return "godeJSONIndent(" + s + ", " + space + ")"
		}
		if len(e.Args) == 2 {
			if r := g.expr(e.Args[1]); r != "nil" && !isSimple(r) {
				g.line("_ = %s", r)
			}
		}
		v := arg(0)
		if t := g.typeOf(e.Args[0]); t.Kind == check.KUnknown || t.Kind == check.KNull && t.Undef {
			// JSON.stringify of an unknown that is undefined is undefined.
			g.helper("godeJSON")
			tmp := g.temp()
			g.line("%s := %s", tmp, g.convert(v, t, check.Unknown))
			return fmt.Sprintf("func() string {\nif %s == nil {\nreturn \"undefined\"\n}\nreturn godeJSON(%s)\n}()", tmp, tmp)
		}
		if t := g.typeOf(e.Args[0]); t.Kind == check.KNullable && t.Undef {
			// JSON.stringify(undefined) is undefined.
			tmp := g.temp()
			g.line("%s := %s", tmp, v)
			g.helper("godeNullStr")
			inner := "godeJSON(" + tmp + ")"
			if enc := g.jsonBytes(tmp, t, 64); enc != "" {
				inner = "string(" + enc + ")"
			} else {
				g.helper("godeJSON")
			}
			return "godeNullStr(" + tmp + ` != nil, "undefined", func() string { return ` + inner + " })"
		}
		if enc := g.jsonBytes(v, g.typeOf(e.Args[0]), 64); enc != "" {
			return "string(" + enc + ")"
		}
		g.helper("godeJSON")
		return "godeJSON(" + v + ")"
	case "console.log", "console.info", "console.warn", "console.error":
		g.helper("godeLog")
		parts := []string{"false"}
		if name == "console.warn" || name == "console.error" {
			parts[0] = "true"
		}
		// Node formats the values once all the arguments are evaluated:
		// an object a later argument changes is written as it is then.
		deferred := false
		for i, a := range e.Args {
			if !inspectsAsText(g.typeOf(a)) && i < len(e.Args)-1 {
				deferred = true
			}
		}
		if !deferred {
			parts = append(parts, g.seq(len(e.Args), func(i int) string { return g.logStr(e.Args[i]) })...)
			return "godeLog(" + strings.Join(parts, ", ") + ")"
		}
		vals := g.seq(len(e.Args), func(i int) string { return g.expr(e.Args[i]) })
		for i, v := range vals {
			if !isSimple(v) {
				tmp := g.temp()
				g.line("%s := %s", tmp, v)
				vals[i] = tmp
			}
			parts = append(parts, g.logStrOf(vals[i], g.typeOf(e.Args[i])))
		}
		return "godeLog(" + strings.Join(parts, ", ") + ")"
	case "Math.hypot":
		return helperCall("godeHypot")
	case "Math.atan2":
		return v8Call("Atan2")
	case "Number.isInteger", "Number.isSafeInteger", "Number.isFinite", "Number.isNaN":
		if at := g.typeOf(e.Args[0]); at.Kind == check.KUnknown || at.Kind == check.KNullable {
			// Of a value that may be no number: false then.
			g.helper("godeNumChecks")
			g.use("math")
			test := map[string]string{"Number.isInteger": "godeIsInteger(n)", "Number.isSafeInteger": "godeIsSafeInteger(n)", "Number.isFinite": "godeIsFinite(n)", "Number.isNaN": "math.IsNaN(n)"}[name]
			if at.Kind == check.KNullable {
				return fmt.Sprintf("func(v *float64) bool { if v == nil { return false }; n := *v; return %s }(%s)", test, arg(0))
			}
			return fmt.Sprintf("func(v any) bool { n, ok := v.(float64); return ok && %s }(%s)", test, g.toAny(arg(0), at))
		}
		switch name {
		case "Number.isFinite":
			g.helper("godeNumChecks")
			return "godeIsFinite(" + arg(0) + ")"
		case "Number.isNaN":
			return mathCall("IsNaN")
		}
		g.helper("godeNumChecks")
		return "godeIs" + strings.TrimPrefix(name, "Number.is") + "(" + arg(0) + ")"
	case "isFinite":
		g.helper("godeNumChecks")
		return "godeIsFinite(" + arg(0) + ")"
	case "Array.isArray":
		x := arg(0)
		at := g.typeOf(e.Args[0])
		if at.Kind == check.KNullable && (at.Elem.Kind == check.KOneOf || at.Elem.Kind == check.KUnknown) {
			// An optional property of a union: nil where missing.
			at = at.Elem
		}
		switch at.Kind {
		case check.KArray:
			g.line("_ = %s", x)
			return "true"
		case check.KUnknown, check.KOneOf:
			g.helper("godeIsArray")
			return "godeIsArray(" + x + ")"
		}
		if !isSimple(x) {
			g.line("_ = %s", x)
		}
		return "false"
	case "Array.from":
		g.helper("godeArrayFrom")
		if len(e.Args) == 2 {
			n := g.expr(e.Args[0].(*syntax.ObjectLit).Props[0].Value)
			arrow := e.Args[1].(*syntax.ArrowFunc)
			fn := g.arrow(arrow, &check.Func{Params: []*check.Type{check.Null, check.Number}, Result: g.typeOf(e).Elem})
			return "godeFromLen(" + n + ", " + fn + ")"
		}
		switch at := g.typeOf(e.Args[0]); at.Kind {
		case check.KString:
			return "godeChars(" + arg(0) + ")"
		case check.KMap, check.KSet, check.KIter:
			return g.collectionElems(arg(0), at)
		}
		g.use("slices")
		return "slices.Clone(" + arg(0) + ")"
	case "__godeSqliteOpen", "__godeSqliteExec", "__godeSqliteRun", "__godeSqliteRows":
		g.helper("godeSqlite")
		args := g.seq(len(e.Args), func(i int) string { return g.expr(e.Args[i]) })
		fn := strings.Replace(name, "__godeSqlite", "godeSqlite", 1)
		if name == "__godeSqliteRows" {
			// The rows, read into the row type the query asks for.
			fn += "[" + g.goType(g.typeOf(e).Elem) + "]"
		}
		return g.checkErr(fn+"("+strings.Join(args, ", ")+")", &check.Func{Result: g.typeOf(e), Throws: true})
	case "__godePrismaOpen", "__godePrismaQuery", "__godePrismaRaw", "__godePrismaBegin", "__godePrismaEnd", "__godePrismaHook", "__godePrismaAs", "__godePrismaArgs":
		return g.prismaCall(e, name)
	case "__godeProcessEnviron", "__godeProcessArgv", "__godeProcessInfo", "__godeProcessExit", "__godeProcessUptime", "__godeProcessWrite", "__godeProcessSignal":
		g.helper("godeProcess")
		if name == "__godeProcessSignal" {
			g.helper("godeProcessSignals")
		}
		args := g.seq(len(e.Args), func(i int) string { return g.expr(e.Args[i]) })
		return strings.Replace(name, "__godeProcess", "godeProcess", 1) + "(" + strings.Join(args, ", ") + ")"
	case "__godeAlsNew", "__godeAlsEnter", "__godeAlsExit", "__godeAlsGet":
		g.helper("godeAls")
		args := g.seq(len(e.Args), func(i int) string { return g.expr(e.Args[i]) })
		if name == "__godeAlsEnter" {
			// run's frame goes in its context, to the awaits of fn.
			ctx := "nil"
			if g.fn != nil && token.IsIdentifier(g.fn.ctx) {
				ctx = "&" + g.fn.ctx
			}
			args = append([]string{ctx}, args...)
		}
		return strings.Replace(name, "__godeAls", "godeAls", 1) + "(" + strings.Join(args, ", ") + ")"
	case "__godePinoBase", "__godePinoBindings", "__godePinoWrite", "__godePinoRedaction":
		g.helper("godePino")
		ft := &check.Func{Params: []*check.Type{check.Number, check.Bool, check.String, check.String, check.String, check.String, check.Unknown, check.Unknown}}
		switch name {
		case "__godePinoBindings":
			ft.Params = []*check.Type{check.Unknown, check.Unknown}
		case "__godePinoRedaction":
			ft.Params = []*check.Type{check.Unknown}
		}
		args := g.seq(len(e.Args), func(i int) string {
			return g.convert(g.expr(e.Args[i]), g.typeOf(e.Args[i]), ft.Params[i])
		})
		return strings.Replace(name, "__godePino", "godePino", 1) + "(" + strings.Join(args, ", ") + ")"
	case "renderToStaticMarkup":
		return arg(0)
	case "structuredClone":
		g.helper("godeClone")
		return "godeClone(" + arg(0) + ")"
	case "Object.is":
		g.helper("godeObjectIs")
		return "godeObjectIs(" + g.convert(g.expr(e.Args[0]), g.typeOf(e.Args[0]), check.Unknown) + ", " + g.convert(g.expr(e.Args[1]), g.typeOf(e.Args[1]), check.Unknown) + ")"
	case "Object.getPrototypeOf":
		g.helper("godeProto")
		return "godePrototypeOf(" + g.convert(g.expr(e.Args[0]), g.typeOf(e.Args[0]), check.Unknown) + ")"
	case "Object.hasOwn":
		g.helper("godeHasOwn")
		return "godeHasOwn(" + g.convert(g.expr(e.Args[0]), g.typeOf(e.Args[0]), check.Unknown) + ", " + g.expr(e.Args[1]) + ")"
	case "Object.freeze":
		return arg(0)
	case "Object.defineProperty":
		return g.defineProperty(e)
	case "Reflect.construct":
		return g.ctorNew(g.info.CtorCalls[e])
	case "Reflect.apply":
		fn := g.expr(e.Args[0])
		if this := g.expr(e.Args[1]); !isSimple(this) {
			g.line("_ = %s", this)
		}
		elems := e.Args[2].(*syntax.ArrayLit).Elems
		args := g.seq(len(elems), func(i int) string { return g.toAny(g.expr(elems[i]), g.typeOf(elems[i])) })
		g.helper("godeDynCall")
		return g.checkErr(fmt.Sprintf("godeDynCall(%s, %s, []any{%s})", g.ctx(), fn, strings.Join(args, ", ")), &check.Func{Result: check.Unknown, Throws: true})
	case "Object.groupBy", "Map.groupBy":
		xs := arg(0)
		arrow := e.Args[1].(*syntax.ArrowFunc)
		ft := g.typeOf(arrow).Func
		elem := g.typeOf(e.Args[0]).Elem
		fn := g.arrow(arrow, &check.Func{Params: []*check.Type{elem, check.Number}, Result: ft.Result})
		if name == "Map.groupBy" {
			g.helper("godeMapGroupBy")
			return fmt.Sprintf("godeMapGroupBy(%s, %s)", xs, fn)
		}
		if ft.Result.Kind == check.KNumber {
			g.helper("godeNumStr")
			f := g.temp()
			g.line("%s := %s", f, fn)
			fn = fmt.Sprintf("func(x %s, i float64) string { return godeNumStr(%s(x, i)) }", g.goType(elem), f)
		}
		g.helper("godeGroupBy")
		return fmt.Sprintf("godeGroupBy(%s, %s)", xs, fn)
	case "Object.fromEntries":
		at := g.typeOf(e.Args[0])
		rec := g.temp()
		g.helper("godeRecord")
		g.line("%s := godeNewRecord[%s]()", rec, g.goType(g.typeOf(e).Elem))
		key := func(k string, t *check.Type) string { return g.strOf(k, t) }
		if at.Kind == check.KMap {
			g.line("for it := %s.Iter(); it.Next(); {", paren(arg(0)))
			g.line("%s.Set(%s, it.V)", rec, key("it.K", at.Key))
			g.line("}")
			return rec
		}
		elems := arg(0)
		if at.Kind == check.KIter {
			elems = g.collectionElems(elems, at)
		}
		g.line("for _, kv := range %s {", elems)
		if at.Elem.Kind == check.KArray {
			g.line("var v %s", g.goType(at.Elem.Elem))
			g.line("if len(kv) > 1 {")
			g.line("v = kv[1]")
			g.line("}")
			g.line("%s.Set(%s, v)", rec, key("kv[0]", at.Elem.Elem))
		} else {
			g.line("%s.Set(%s, kv.V1)", rec, key("kv.V0", at.Elem.Members[0]))
		}
		g.line("}")
		return rec
	case "Object.entries", "Object.values":
		if st := g.typeOf(e.Args[0]); st.Kind == check.KStruct {
			return g.objectFields(arg(0), st.Struct, g.typeOf(e).Elem, name == "Object.entries")
		}
	}
	if (name == "Object.entries" || name == "Object.keys" || name == "Object.values") && len(e.Args) == 1 && g.typeOf(e.Args[0]).Kind == check.KUnknown {
		// Of an unknown object: the properties it has, as { ...v } reads
		// them.
		t := g.typeOf(e).Elem
		out := g.temp()
		g.line("%s := []%s{}", out, g.goType(t))
		elem := "v"
		switch name {
		case "Object.entries":
			elem = g.tupleLit([]string{"k", "v"}, t)
		case "Object.keys":
			elem = "k"
		}
		g.helper("godeEntriesOf")
		g.line("godeEntriesOf(%s, func(k string, v any) {\n_, _ = k, v\n%s = append(%s, %s)\n})", arg(0), out, out, elem)
		return out
	}
	switch name {
	case "Object.entries":
		t := g.typeOf(e).Elem
		r := g.temp()
		g.line("%s := %s", r, arg(0))
		out := g.temp()
		g.line("%s := []%s{}", out, g.goType(t))
		g.line("for _, k := range %s.Keys() {", r)
		g.line("%s = append(%s, %s)", out, out, g.tupleLit([]string{"k", r + ".Get(k)"}, t))
		g.line("}")
		return out
	case "String.fromCharCode", "String.fromCodePoint":
		g.helper("godeFromCodes")
		if hasSpread(e.Args) {
			return fmt.Sprintf("godeFromCodes(%v, %s...)", name == "String.fromCodePoint", g.elemList(e.Args, check.Number))
		}
		return fmt.Sprintf("godeFromCodes(%v, %s)", name == "String.fromCodePoint", numbers())
	case "Promise.resolve":
		if len(e.Args) == 0 {
			return ""
		}
		return arg(0)
	case "Promise.reject":
		return g.promiseReject(e)
	case "promise.then", "promise.catch", "promise.finally":
		return g.promiseCall(e, ci)
	case "Object.keys":
		if t := g.typeOf(e.Args[0]); t.Kind == check.KStruct {
			// The properties it has: optional ones when set.
			x := g.temp()
			g.line("%s := %s", x, arg(0))
			g.line("_ = %s", x)
			out := g.temp()
			g.line("%s := []string{}", out)
			for _, f := range t.Struct.Fields {
				if f.Private {
					continue
				}
				if f.Optional {
					g.line("if %s.%s != nil {", x, f.GoName)
				}
				g.line("%s = append(%s, %q)", out, out, f.Name)
				if f.Optional {
					g.line("}")
				}
			}
			return out
		}
		return arg(0) + ".Keys()"
	case "Object.values":
		return arg(0) + ".Values()"
	}
	panic("gen: unsupported builtin " + name)
}

// logStr formats a console.log argument.
// inspectsAsText reports whether console.log writes a value of t as
// text that cannot change: a number, string or boolean.
func inspectsAsText(t *check.Type) bool {
	switch check.NonNull(t).Kind {
	case check.KNumber, check.KString, check.KBool, check.KNull, check.KError:
		return true
	}
	return false
}

// logStrOf is logStr of a value already evaluated.
func (g *gen) logStrOf(x string, t *check.Type) string {
	switch t.Kind {
	case check.KNumber:
		g.helper("godeLogNum")
		return "godeLogNum(" + x + ")"
	case check.KString, check.KBool:
		return g.strOf(x, t)
	case check.KNullable:
		switch t.Elem.Kind {
		case check.KString, check.KBool, check.KNumber:
			return g.strOf(x, t)
		}
		missing := `"null"`
		if t.Undef {
			missing = `"undefined"`
		}
		g.helper("godeInspect")
		return "godeInspectNil(" + x + ", " + missing + ")"
	case check.KError:
		return x + ".Error()"
	}
	g.helper("godeInspect")
	return "godeInspect(" + x + ")"
}

func (g *gen) logStr(e syntax.Expr) string {
	if n, ok := e.(*syntax.NullLit); ok {
		if n.Undefined {
			return `"undefined"`
		}
		return `"null"`
	}
	t := g.typeOf(e)
	switch t.Kind {
	case check.KNumber:
		// console.log shows -0, which String() writes as 0.
		g.helper("godeLogNum")
		return "godeLogNum(" + g.expr(e) + ")"
	case check.KString, check.KBool:
		return g.str(e)
	case check.KNullable:
		switch t.Elem.Kind {
		case check.KString, check.KBool, check.KNumber:
			return g.str(e)
		}
		missing := `"null"`
		if t.Undef {
			missing = `"undefined"`
		}
		g.helper("godeInspect")
		return "godeInspectNil(" + g.expr(e) + ", " + missing + ")"
	case check.KError:
		return g.expr(e) + ".Error()"
	}
	// Objects, arrays, Maps, Dates ...: as Node's util.inspect writes them.
	g.helper("godeInspect")
	return "godeInspect(" + g.expr(e) + ")"
}

func (g *gen) stringMethod(e *syntax.CallExpr, method string) string {
	if method == "localeCompare" {
		return g.localeCompare(e)
	}
	all := append([]syntax.Expr{e.Fn.(*syntax.MemberExpr).X}, e.Args...)
	args := g.seq(len(all), func(i int) string { return g.expr(all[i]) })
	recv := args[0]
	call := func(fn string) string { return fn + "(" + strings.Join(args, ", ") + ")" }
	std := func(fn string) string {
		g.use("strings")
		return call("strings." + fn)
	}
	helper := func(fn string) string {
		g.helper(fn)
		return call(fn)
	}
	switch method {
	case "normalize":
		form := `"NFC"`
		if len(args) > 1 {
			form = args[1]
		}
		if form == `"NFKC"` || form == `"NFKD"` {
			g.helper("godeNormalizeCompat")
			return "godeNormalizeCompat(" + recv + ", " + form + ")"
		}
		g.helper("godeNormalize")
		return "godeNormalize(" + recv + ", " + form + ")"
	case "toUpperCase", "toLocaleUpperCase":
		g.helper("godeToUpper")
		return "godeToUpper(" + recv + ")"
	case "toLowerCase", "toLocaleLowerCase":
		g.helper("godeToLower")
		return "godeToLower(" + recv + ")"
	case "trim":
		return std("TrimSpace")
	case "trimStart":
		g.use("unicode")
		g.use("strings")
		return "strings.TrimLeftFunc(" + recv + ", unicode.IsSpace)"
	case "trimEnd":
		g.use("unicode")
		g.use("strings")
		return "strings.TrimRightFunc(" + recv + ", unicode.IsSpace)"
	case "includes":
		return std("Contains")
	case "startsWith":
		return std("HasPrefix")
	case "endsWith":
		return std("HasSuffix")
	case "split":
		if len(args) == 3 {
			// s.split(sep, limit): the first limit parts.
			g.use("strings")
			g.helper("godeLimit")
			return "godeLimit(strings.Split(" + args[0] + ", " + args[1] + "), " + args[2] + ")"
		}
		return std("Split")
	case "replace":
		g.use("strings")
		return "strings.Replace(" + strings.Join(args, ", ") + ", 1)"
	case "replaceAll":
		return std("ReplaceAll")
	case "repeat":
		g.helper("godeRepeat")
		return call("godeRepeat")
	case "indexOf":
		return helper("godeIndexOf")
	case "lastIndexOf":
		return helper("godeLastIndexOf")
	case "slice":
		return helper("godeStrSlice")
	case "substring":
		return helper("godeSubstring")
	case "padStart":
		return helper("godePadStart")
	case "padEnd":
		return helper("godePadEnd")
	case "charAt":
		return helper("godeCharAt")
	case "charCodeAt":
		return helper("godeCharCodeAt")
	case "codePointAt":
		return helper("godeCodePointAt")
	}
	panic("gen: unsupported string method " + method)
}

func (g *gen) arrayMethod(e *syntax.CallExpr, recvType *check.Type, method string) string {
	m := e.Fn.(*syntax.MemberExpr)
	elem := recvType.Elem
	if method == "push" {
		return g.push(e, true)
	}
	if method == "shift" {
		t := g.typeOf(e)
		tmp := g.temp()
		g.line("var %s %s", tmp, g.goType(t))
		g.arrayPlace(m.X, func(target string) {
			g.line("if len(%s) > 0 {", target)
			g.line("%s = %s", tmp, g.convert(target+"[0]", elem, t))
			g.line("%s = %s[1:]", target, target)
			g.line("}")
		})
		return tmp
	}
	if method == "unshift" {
		vals := make([]string, len(e.Args))
		for i, a := range e.Args {
			vals[i] = g.valueAs(a, elem)
		}
		n := g.temp()
		g.arrayPlace(m.X, func(target string) {
			if len(vals) > 0 {
				g.line("%s = append(%s{%s}, %s...)", target, g.goType(recvType), strings.Join(vals, ", "), target)
			}
			g.line("%s := float64(len(%s))", n, target)
		})
		return n
	}
	if method == "splice" {
		args := g.seq(len(e.Args), func(i int) string {
			if i < 2 {
				return g.expr(e.Args[i])
			}
			return g.valueAs(e.Args[i], elem)
		})
		g.helper("godeSplice")
		removed := g.temp()
		g.arrayPlace(m.X, func(target string) {
			del := "-1"
			if len(args) > 1 {
				del = args[1]
			}
			items := g.goType(recvType) + "{" + strings.Join(args[min(2, len(args)):], ", ") + "}"
			g.line("%s := godeSplice(&%s, %s, %s, %v, %s)", removed, target, args[0], del, len(args) > 1, items)
		})
		return removed
	}
	if method == "pop" {
		t := g.typeOf(e)
		tmp := g.temp()
		g.line("var %s %s", tmp, g.goType(t))
		g.arrayPlace(m.X, func(target string) {
			g.line("if n := len(%s); n > 0 {", target)
			g.line("%s = %s", tmp, g.convert(target+"[n-1]", elem, t))
			g.line("%s = %s[:n-1]", target, target)
			g.line("}")
		})
		return tmp
	}
	recv := g.expr(m.X)
	callback := func(i int, params ...*check.Type) string {
		arrow := e.Args[i].(*syntax.ArrowFunc)
		info := g.info.Arrows[arrow]
		if len(params) == 2 && len(info.Type.Params) == 3 {
			// (value, index, array): a function of the two the helper
			// passes, calling the arrow with the array too.
			if !isSimple(recv) {
				xs := g.temp()
				g.line("%s := %s", xs, recv)
				recv = xs
			}
			inner := g.arrow(arrow, &check.Func{Params: append(params, recvType), Result: info.Type.Result})
			res, ret := "", ""
			if r := info.Type.Result; r != nil && r.Kind != check.KVoid {
				res, ret = " "+g.goType(r), "return "
			}
			return fmt.Sprintf("func(v %s, i float64)%s {\n%s(%s)(v, i, %s)\n}", g.goType(params[0]), res, ret, inner, recv)
		}
		return g.arrow(arrow, &check.Func{Params: params, Result: info.Type.Result})
	}
	helper := func(fn string, args ...string) string {
		g.helper(fn)
		return fn + "(" + strings.Join(append([]string{recv}, args...), ", ") + ")"
	}
	switch method {
	case "fill":
		args := []string{g.typedConst(g.valueAs(e.Args[0], elem), elem)}
		for _, a := range e.Args[1:] {
			args = append(args, g.expr(a))
		}
		return helper("godeFill", args...)
	case "includes", "indexOf":
		if check.NonNull(elem).Kind == check.KFunc {
			// Functions are the same when they are one closure.
			g.helper("godeSameFunc")
			fn := fmt.Sprintf("godeIndexFunc(%s, %s)", recv, g.valueAs(e.Args[0], elem))
			if method == "includes" {
				return fn + " >= 0"
			}
			return "float64(" + fn + ")"
		}
		if method == "includes" {
			g.use("slices")
			return fmt.Sprintf("slices.Contains(%s, %s)", recv, g.typedConst(g.valueAs(e.Args[0], elem), elem))
		}
		g.use("slices")
		return fmt.Sprintf("float64(slices.Index(%s, %s))", recv, g.typedConst(g.valueAs(e.Args[0], elem), elem))
	case "join":
		sep := `","`
		if len(e.Args) == 1 {
			sep = g.expr(e.Args[0])
		}
		switch elem.Kind {
		case check.KString:
			g.use("strings")
			return fmt.Sprintf("strings.Join(%s, %s)", recv, sep)
		case check.KNumber:
			return helper("godeJoinNum", sep)
		case check.KBool:
			return helper("godeJoinBool", sep)
		}
		// Instances with a toString(), errors, regexes: each written as
		// a string is.
		if !isSimple(sep) {
			s := g.temp()
			g.line("%s := %s", s, sep)
			sep = s
		}
		parts, x := g.temp(), g.temp()
		g.line("%s := make([]string, 0, len(%s))", parts, recv)
		g.line("for _, %s := range %s {", x, recv)
		if elem.Kind == check.KNullable && !elem.Elem.IsReference() {
			// null and undefined are written as "".
			g.line("if %s == nil {", x)
			g.line("%s = append(%s, \"\")", parts, parts)
			g.line("continue")
			g.line("}")
			g.line("%s = append(%s, %s)", parts, parts, g.strOf("(*"+x+")", elem.Elem))
		} else {
			g.line("%s = append(%s, %s)", parts, parts, g.strOf(x, elem))
		}
		g.line("}")
		g.use("strings")
		return fmt.Sprintf("strings.Join(%s, %s)", parts, sep)
	case "slice":
		args := make([]string, len(e.Args))
		for i, a := range e.Args {
			args[i] = g.expr(a)
		}
		return helper("godeArrSlice", args...)
	case "concat":
		return helper("godeConcat", g.expr(e.Args[0]))
	case "map":
		return helper("godeMap", callback(0, elem, check.Number))
	case "flatMap":
		if g.info.Arrows[e.Args[0].(*syntax.ArrowFunc)].Type.Result.Kind == check.KArray {
			return helper("godeFlatMap", callback(0, elem, check.Number))
		}
		return helper("godeMap", callback(0, elem, check.Number))
	case "flat":
		// Each level is a copy of the arrays one level down.
		nesting := func(t *check.Type) int {
			n := 0
			for ; t.Kind == check.KArray; t = t.Elem {
				n++
			}
			return n
		}
		if recvType.Elem.Kind == check.KTuple && g.typeOf(e).Elem.Kind != check.KTuple {
			// The elements of each tuple, in order.
			res := g.typeOf(e)
			xs, out := g.temp(), g.temp()
			g.line("%s := %s", xs, recv)
			g.line("%s := make(%s, 0, len(%s)*%d)", out, g.goType(res), xs, len(recvType.Elem.Members))
			g.line("for _, t := range %s {", xs)
			for i, m := range recvType.Elem.Members {
				g.line("%s = append(%s, %s)", out, out, g.convert(fmt.Sprintf("t.V%d", i), m, res.Elem))
			}
			g.line("}")
			return out
		}
		out := recv
		for range nesting(recvType) - nesting(g.typeOf(e)) {
			g.helper("godeFlat")
			out = "godeFlat(" + out + ")"
		}
		if out == recv {
			g.use("slices")
			return "slices.Clone(" + recv + ")"
		}
		return out
	case "filter":
		out := helper("godeFilter", callback(0, elem, check.Number))
		// A guard narrows the elements: unknown ones to a primitive,
		// nullable ones to their type.
		switch to := g.typeOf(e).Elem; {
		case elem.Kind == check.KUnknown && to.Kind != check.KUnknown && check.AsFromUnknown(to):
			// Each read as the guard's object type; the same object
			// twice, as the same one, as a Set of them tells.
			g.use("reflect")
			gt := g.goType(to)
			return fmt.Sprintf("func(xs []any) []%s {\nout := make([]%s, len(xs))\nsame := map[any]%s{}\nfor i, v := range xs {\nkeyed := reflect.ValueOf(v).Kind() == reflect.Pointer\nif keyed {\nif o, ok := same[v]; ok {\nout[i] = o\ncontinue\n}\n}\nout[i] = %s\nif keyed {\nsame[v] = out[i]\n}\n}\nreturn out\n}(%s)", gt, gt, gt, g.asFromUnknown("v", to), out)
		case elem.Kind == check.KUnknown && to.Kind != check.KUnknown:
			g.helper("godeAssertAll")
			return fmt.Sprintf("godeAssertAll[%s](%s)", g.goType(to), out)
		case elem.Kind == check.KNullable && to.Kind != check.KNullable && g.goType(to) != g.goType(elem):
			g.helper("godeDerefAll")
			return fmt.Sprintf("godeDerefAll(%s)", out)
		}
		return out
	case "find", "findLast":
		name := "godeFind"
		if method == "findLast" {
			name = "godeFindLast"
		}
		if to := check.NonNull(g.typeOf(e)); elem.Kind == check.KUnknown && to.Kind != check.KUnknown {
			g.helper(name + "As")
			return fmt.Sprintf("%sAs[%s](%s, %s)", name, g.goType(to), recv, callback(0, elem, check.Number))
		}
		if elem.Kind == check.KNullable && g.typeOf(e).Kind == check.KNullable && g.typeOf(e).Elem.Kind != check.KNullable {
			// Narrowed: the element found, or nil.
			return helper(name, callback(0, elem, check.Number))
		}
		if elem.IsReference() {
			return helper(name, callback(0, elem, check.Number))
		}
		return helper(name+"Ptr", callback(0, elem, check.Number))
	case "findIndex":
		return helper("godeFindIndex", callback(0, elem, check.Number))
	case "findLastIndex":
		return helper("godeFindLastIndex", callback(0, elem, check.Number))
	case "with":
		g.helper("godeWith")
		return fmt.Sprintf("godeWith(%s, %s, %s)", recv, g.expr(e.Args[0]), g.valueAs(e.Args[1], elem))
	case "at":
		return g.atMethod(recv, g.expr(e.Args[0]), recvType, g.typeOf(e))
	case "entries":
		g.helper("godeArrayEntries")
		tt := g.typeOf(e).Elem
		return fmt.Sprintf("godeArrayEntries(%s, func(i float64, v %s) %s {\nreturn %s\n})", recv, g.goType(elem), g.goType(tt), g.tupleLit([]string{"i", "v"}, tt))
	case "keys":
		g.helper("godeArrayEntries")
		return fmt.Sprintf("godeArrayEntries(%s, func(i float64, _ %s) float64 { return i })", recv, g.goType(elem))
	case "values":
		g.helper("godeArrayEntries")
		return fmt.Sprintf("godeArrayEntries(%s, func(_ float64, v %s) %s { return v })", recv, g.goType(elem), g.goType(elem))
	case "sort", "toSorted", "reverse", "toReversed":
		if strings.HasPrefix(method, "to") {
			// A sorted or reversed copy.
			g.use("slices")
			recv = "slices.Clone(" + recv + ")"
		}
		if strings.HasSuffix(method, "everse") || strings.HasSuffix(method, "eversed") {
			return helper("godeReverse")
		}
		if len(e.Args) == 1 {
			return helper("godeSort", callback(0, elem, elem))
		}
		g.helper("godeSortBy")
		switch elem.Kind {
		case check.KNumber:
			g.helper("godeNumStr")
			return "godeSortBy(" + recv + ", godeNumStr)"
		case check.KBool:
			g.use("strconv")
			return "godeSortBy(" + recv + ", strconv.FormatBool)"
		}
		return "godeSortBy(" + recv + ", func(s string) string { return s })"
	case "some":
		return helper("godeSome", callback(0, elem, check.Number))
	case "every":
		return helper("godeEvery", callback(0, elem, check.Number))
	case "forEach":
		if r := g.info.Arrows[e.Args[0].(*syntax.ArrowFunc)].Type.Result; r != nil && r.Kind != check.KVoid {
			// The callback's result is dropped.
			return helper("godeForEachR", callback(0, elem, check.Number))
		}
		return helper("godeForEach", callback(0, elem, check.Number))
	case "reduce":
		acc := g.typeOf(e)
		if len(e.Args) == 1 {
			return helper("godeReduce1", callback(0, acc, elem, check.Number))
		}
		init := g.typedConst(g.valueAs(e.Args[1], acc), acc)
		return helper("godeReduce", init, callback(0, acc, elem, check.Number))
	}
	panic("gen: unsupported array method " + method)
}

// localeCompare writes a.localeCompare(b, locales?, options?): the
// locales are evaluated and dropped.
func (g *gen) localeCompare(e *syntax.CallExpr) string {
	exprs := []syntax.Expr{e.Fn.(*syntax.MemberExpr).X, e.Args[0]}
	locales := -1
	if len(e.Args) > 1 && !isSimpleLiteral(e.Args[1]) {
		locales = len(exprs)
		exprs = append(exprs, e.Args[1])
	}
	numeric, sensitivity := -1, -1
	if len(e.Args) > 2 {
		for _, p := range e.Args[2].(*syntax.ObjectLit).Props {
			switch p.Key {
			case "numeric":
				numeric = len(exprs)
			case "sensitivity":
				sensitivity = len(exprs)
			}
			exprs = append(exprs, p.Value)
		}
	}
	v := g.seq(len(exprs), func(i int) string { return g.expr(exprs[i]) })
	if locales >= 0 {
		g.line("_ = %s", v[locales])
	}
	num, sens := "false", `"variant"`
	if numeric >= 0 {
		num = v[numeric]
	}
	if sensitivity >= 0 {
		sens = v[sensitivity]
	}
	g.helper("godeLocaleCompare")
	return fmt.Sprintf("godeLocaleCompare(%s, %s, %s, %s)", v[0], v[1], num, sens)
}

func isSimpleLiteral(e syntax.Expr) bool {
	switch e := e.(type) {
	case *syntax.StringLit, *syntax.NullLit:
		return true
	case *syntax.Ident:
		return e.Name == "undefined"
	}
	return false
}

// objectFields writes Object.values or Object.entries of an object whose
// properties have one type: those it has, in order.
func (g *gen) objectFields(x string, st *check.Struct, elem *check.Type, entries bool) string {
	obj := g.temp()
	g.line("%s := %s", obj, x)
	out := g.temp()
	g.line("%s := []%s{}", out, g.goType(elem))
	for _, f := range st.Fields {
		if f.Private {
			continue
		}
		v := obj + "." + f.GoName
		if f.Optional || f.Type.Kind == check.KNullable {
			g.line("if %s != nil {", v)
			if !check.NonNull(f.Type).IsReference() {
				v = "*" + v
			}
		}
		item := v
		if entries {
			item = g.tupleLit([]string{fmt.Sprintf("%q", f.Name), v}, elem)
		}
		g.line("%s = append(%s, %s)", out, out, item)
		if f.Optional || f.Type.Kind == check.KNullable {
			g.line("}")
		}
	}
	return out
}
