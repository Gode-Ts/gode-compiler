package gen

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
)

// NPMBundle is the file, next to the generated Go, that holds the npm
// packages the program imports, bundled into one script by godec.
const NPMBundle = "gode_npm_bundle.js"

// NPMGlobal is the global the bundle assigns its module namespaces to, as
// m0, m1, ... in the order of Info.NPMModules.
const NPMGlobal = "__gode"

// npmFunc writes the Go wrapper of a function exported by an npm package.
// It converts the arguments to JavaScript values by type, calls the
// function in the JavaScript runtime and converts the result back.
func (g *gen) npmFunc(fi *check.FuncInfo) {
	g.helper("godeJS")
	g.use("github.com/dop251/goja")
	module := 0
	for i, m := range g.info.NPMModules {
		if m == fi.NPM.Module {
			module = i
		}
	}
	what := npmDescribe(fi.NPM)
	result := fi.Type.Result
	fail := "return err"
	if result.Kind != check.KVoid {
		fail = "return " + g.zero(result) + ", err"
	}
	g.line("// %s calls %s from the npm package %q.", fi.GoName, what, fi.NPM.Module)
	// Parameters get names of their own, so that they cannot shadow the
	// wrapper's locals.
	sig := make([]string, 0, len(fi.Params)+1)
	if fi.Type.Async {
		g.use("context")
		sig = append(sig, "ctx context.Context")
	}
	for i, p := range fi.Params {
		name := fmt.Sprintf("x%d", i)
		if p.Name == "this" && i == 0 && fi.NPM.Class != nil && !fi.NPM.New {
			name = "this"
		}
		sig = append(sig, name+" "+g.goType(p.Type))
	}
	names := make([]string, len(sig))
	for i, p := range sig {
		names[i] = strings.Fields(p)[0]
	}
	// GoName takes the runtime; GoNameHeld runs with it held, as code
	// written in a callback the package called does.
	g.line("func %s(%s)%s {", fi.GoName, strings.Join(sig, ", "), g.results(fi.Type))
	pin := "nil"
	var handles []string
	for i, p := range fi.Params {
		if t := check.NonNull(p.Type); t.Kind == check.KHandle || t.Kind == check.KOneOf && slices.ContainsFunc(t.Members, func(m *check.Type) bool { return m.Kind == check.KHandle }) {
			handles = append(handles, names[i+boolInt(fi.Type.Async)])
		}
	}
	if len(handles) > 0 {
		pin = "godeJSPin(" + strings.Join(handles, ", ") + ")"
	}
	g.line("godeJS, unlock := godeJSLock(%s)", pin)
	g.line("if unlock {\ndefer godeJS.Unlock()\n}")
	g.line("return %sHeld(%s)", fi.GoName, strings.Join(append([]string{"godeJS"}, names...), ", "))
	g.line("}")
	g.line("")
	g.line("func %sHeld(%s)%s {", fi.GoName, strings.Join(append([]string{"godeJS *godeJSRT"}, sig...), ", "), g.results(fi.Type))
	if fi.Type.Async {
		// The async callbacks it is given run in its context.
		g.line("defer godeJSWithCtx(godeJS, ctx)()")
	}
	ref := fi.NPM
	params := fi.Params
	first := 0
	if ref.Class != nil && !ref.New {
		params = params[1:] // this
		first = 1
	}
	if ref.Getter {
		g.line("r, err := godeJSGet(godeJS, this, %q)", ref.Member)
		g.line("if err != nil {\n%s\n}", fail)
		g.npmResult("r", result, what)
		g.line("}")
		return
	}
	args := make([]string, len(params))
	argsCode := func() {
		for i, p := range params {
			args[i] = fmt.Sprintf("a%d", i)
			g.npmArg(args[i], fmt.Sprintf("x%d", first+i), p.Type, fail)
		}
	}
	var call string
	switch {
	case ref.New:
		// Arguments are encoded in the runtime, so it starts first.
		g.line("err := godeJSStart(godeJS)")
		g.line("if err != nil {\n%s\n}", fail)
		argsCode()
		path := []string{}
		if ref.Class.Export != "" {
			path = append(path, fmt.Sprintf("%q", ref.Class.Export))
		}
		call = fmt.Sprintf("godeJSNew(godeJS, %q, \"m%d\", []string{%s}%s)", what, module, strings.Join(path, ", "), strings.Join(append([]string{""}, args...), ", "))
	case ref.Class != nil:
		g.line("f, err := godeJSMethod(godeJS, this, %q, %q)", ref.Member, what)
		g.line("if err != nil {\n%s\n}", fail)
		argsCode()
		call = "godeJSCall(f" + strings.Join(append([]string{""}, args...), ", ") + ")"
	default:
		path := make([]string, len(ref.Path))
		for i, p := range ref.Path {
			path[i] = fmt.Sprintf("%q", p)
		}
		g.line("f, err := godeJSLookup(godeJS, %q, \"m%d\", %s)", what, module, strings.Join(path, ", "))
		g.line("if err != nil {\n%s\n}", fail)
		argsCode()
		call = "godeJSCall(f" + strings.Join(append([]string{""}, args...), ", ") + ")"
	}
	if result.Kind == check.KVoid {
		g.line("_, err = %s", call)
		g.line("return err")
		g.line("}")
		return
	}
	g.line("r, err := %s", call)
	g.line("if err != nil {\n%s\n}", fail)
	g.npmResult("r", result, what)
	g.line("}")
}

// npmDescribe names an npm function in messages: slugify(), marked.parse().
func npmDescribe(ref *check.NPMRef) string {
	switch {
	case ref.New:
		return "new " + ref.Class.Name + "()"
	case ref.Getter:
		return ref.Class.Name + "." + ref.Member
	case ref.Class != nil:
		return ref.Class.Name + "." + ref.Member + "()"
	}
	parts := []string{ref.Module}
	for _, p := range ref.Path {
		if p != "default" {
			parts = append(parts, p)
		}
	}
	if len(ref.Path) > 0 && ref.Path[0] != "default" {
		parts = parts[1:]
	}
	return strings.Join(parts, ".") + "()"
}

// npmArg writes `name := <JavaScript value of x>`.
func (g *gen) npmArg(name, x string, t *check.Type, fail string) {
	switch t.Kind {
	case check.KNumber, check.KString, check.KBool:
		g.line("%s := godeJS.vm.ToValue(%s)", name, x)
		return
	case check.KHandle:
		g.line("%s := godeJSArg(godeJS, %s)", name, x)
		return
	}
	g.line("%s, err := %s(godeJS, %s)", name, g.toJS(t), x)
	g.line("if err != nil {\n%s\n}", fail)
}

// npmResult writes the return of the Go value of r, of type t.
func (g *gen) npmResult(r string, t *check.Type, what string) {
	g.line("return %s(godeJS, %s, %q)", g.fromJS(t), r, what)
}

// toJS returns the generated function that converts a Go value of type t
// to JavaScript: func(x T) (goja.Value, error).
func (g *gen) toJS(t *check.Type) string {
	key := "to " + nullMark(t) + g.convKey(t)
	if name, ok := g.encoders[key]; ok {
		return name
	}
	name := fmt.Sprintf("godeToJS%d", len(g.encoders)+1)
	g.encoders[key] = name
	var body strings.Builder
	saved := g.out
	g.out = &body
	g.line("func %s(godeJS *godeJSRT, x %s) (goja.Value, error) {", name, g.goType(t))
	g.toJSBody("x", t)
	g.line("}")
	g.out = saved
	g.encoderSrc.WriteString("\n" + body.String())
	return name
}

func (g *gen) toJSBody(x string, t *check.Type) {
	switch t.Kind {
	case check.KNumber, check.KString, check.KBool:
		g.line("return godeJS.vm.ToValue(%s), nil", x)
		return
	case check.KHandle:
		g.line("return godeJSArg(godeJS, %s), nil", x)
		return
	case check.KDate:
		g.helper("godeJSDate")
		g.line("return godeJSDate(godeJS, %s), nil", x)
		return
	case check.KFunc:
		g.callbackToJS(x, t.Func)
		return
	case check.KOneOf:
		// x holds one of the members' Go types.
		g.helper("godeNull")
		g.line("switch v := %s.(type) {", x)
		g.line("case nil:\nreturn goja.Undefined(), nil")
		g.line("case godeNullT:\nreturn goja.Null(), nil")
		// any matches every value, so it goes last.
		members := slices.Clone(t.Members)
		slices.SortStableFunc(members, func(a, b *check.Type) int {
			return boolInt(g.goType(a) == "any") - boolInt(g.goType(b) == "any")
		})
		seen := map[string]bool{}
		for _, m := range members {
			gt := g.goType(m)
			if seen[gt] {
				continue
			}
			seen[gt] = true
			g.line("case %s:\nreturn %s(godeJS, v)", gt, g.toJS(m))
		}
		g.line("}")
		g.line("return goja.Undefined(), nil")
		return
	case check.KNullable:
		if k := t.Elem.Kind; k == check.KHandle || k == check.KFunc || k == check.KOneOf {
			g.toJSBody(x, t.Elem)
			return
		}
		g.line("if %s == nil {\nreturn goja.Undefined(), nil\n}", x)
		if !t.Elem.IsReference() {
			g.line("return godeJS.vm.ToValue(*%s), nil", x)
			return
		}
		t = t.Elem
		if t.Kind == check.KDate {
			g.helper("godeJSDate")
			g.line("return godeJSDate(godeJS, %s), nil", x)
			return
		}
	}
	if check.HasCallbacks(t) {
		if t.Kind == check.KArray {
			g.line("a := make([]any, len(%s))", x)
			g.line("for i, e := range %s {", x)
			g.line("v, err := %s(godeJS, e)", g.toJS(t.Elem))
			g.line("if err != nil {\nreturn nil, err\n}")
			g.line("a[i] = v")
			g.line("}")
			g.line("return godeJS.vm.NewArray(a...), nil")
			return
		}
		g.objectToJS(x, t.Struct)
		return
	}
	if enc := g.jsonEncoder(t); enc != "" {
		g.line("return godeJSEncode(godeJS, %s(nil, %s))", enc, x)
		return
	}
	// unknown values have no static shape.
	g.helper("godeJSON")
	if t.Kind == check.KUnknown {
		g.line("if j, ok := %s.(interface{ JSValue(*godeJSRT) goja.Value }); ok {\nreturn j.JSValue(godeJS), nil\n}", x)
	}
	g.line("return godeJSEncode(godeJS, []byte(godeJSON(%s)))", x)
}

// convKey spells t for caching converters: its Go type, except that a
// KOneOf, which Go holds as any, is told apart by its members.
func (g *gen) convKey(t *check.Type) string {
	if check.IsResultLike(t) {
		// Go holds every Result as a *godeResult: its value's and error's
		// types tell the copies of one from another's.
		return fmt.Sprintf("result %s %v<%s,%s>", t.Lib, t.Either, g.convKey(check.ResultValue(t)), g.convKey(check.ResultError(t)))
	}
	switch t.Kind {
	case check.KOneOf:
		parts := make([]string, len(t.Members))
		for i, m := range t.Members {
			parts[i] = g.convKey(m)
		}
		return "oneof{" + strings.Join(parts, "|") + "}"
	case check.KFunc:
		if t.Func.NilUndefined {
			return g.goType(t) + " undefined"
		}
		if t.Func.Result != nil && check.IsResultLike(t.Func.Result) {
			// A function that gives a Result: of which.
			parts := make([]string, len(t.Func.Params))
			for i, p := range t.Func.Params {
				parts[i] = g.convKey(p)
			}
			return fmt.Sprintf("func(%s)%v %s", strings.Join(parts, ","), t.Func.Async, g.convKey(t.Func.Result))
		}
	case check.KNullable:
		return "?" + g.convKey(t.Elem)
	case check.KArray:
		return "[]" + g.convKey(t.Elem)
	case check.KStruct:
		if t.Struct.Name == "" {
			var b strings.Builder
			b.WriteString("struct{")
			for _, f := range t.Struct.Fields {
				fmt.Fprintf(&b, "%s:%s;", f.Name, g.convKey(f.Type))
			}
			b.WriteString("}")
			return b.String()
		}
	}
	return g.goType(t)
}

// objectToJS writes the return of a JavaScript object built from the
// struct x property by property, since its callbacks are not JSON. A
// property that is nil is left out.
func (g *gen) objectToJS(x string, st *check.Struct) {
	if !st.External {
		g.line("if %s == nil {\nreturn goja.Null(), nil\n}", x)
	}
	g.line("o := godeJS.vm.NewObject()")
	for _, f := range st.Fields {
		ft := f.Type
		if f.Optional && !st.External {
			ft = check.NullableOf(ft)
		}
		g.line("if v, err := %s(godeJS, %s.%s); err != nil {", g.toJS(ft), x, f.GoName)
		g.line("return nil, err")
		g.line("} else if !goja.IsUndefined(v) {")
		g.line("o.Set(%q, v)", f.Name)
		g.line("}")
	}
	g.line("return o, nil")
}

// callbackToJS writes the return of a JavaScript function that calls the Go
// callback f: JavaScript's arguments are converted to its parameter types,
// and an error it returns is thrown as a JavaScript exception.
func (g *gen) callbackToJS(f string, fn *check.Func) {
	g.line("if %s == nil {\nreturn goja.Undefined(), nil\n}", f)
	if fn.Async {
		// It runs in the context of the call it was given to, and gives
		// JavaScript a promise, settled once it returns.
		g.line("cbCtx := godeJSCallbackCtx(godeJS)")
	}
	g.line("return godeJS.vm.ToValue(func(call goja.FunctionCall) goja.Value {")
	g.line("godeJSEnterCallback(godeJS)")
	g.line("defer godeJSLeaveCallback(godeJS)")
	args := make([]string, len(fn.Params))
	for i, p := range fn.Params {
		args[i] = fmt.Sprintf("p%d", i)
		// Packages often pass fewer arguments than their declarations
		// list: a missing one is the zero value.
		g.line("var %s %s", args[i], g.goType(p))
		g.line("if len(call.Arguments) > %d {", i)
		g.line("var err error")
		g.line("%s, err = %s(godeJS, call.Arguments[%d], %q)", args[i], g.fromJS(p), i, fmt.Sprintf("callback argument %d", i+1))
		g.line("if err != nil {\npanic(godeJSThrow(godeJS, err))\n}")
		g.line("}")
	}
	if fn.Async {
		call := f + "(" + strings.Join(append([]string{"cbCtx"}, args...), ", ") + ")"
		g.line("p, resolve, reject := godeJS.vm.NewPromise()")
		if fn.Result.Kind == check.KVoid {
			g.line("if err := %s; err != nil {\nreject(godeJSThrow(godeJS, err))\n} else {\nresolve(goja.Undefined())\n}", call)
		} else {
			g.line("r, err := %s", call)
			g.line("if err != nil {\nreject(godeJSThrow(godeJS, err))\nreturn godeJS.vm.ToValue(p)\n}")
			if k := fn.Result.Kind; k == check.KUnknown || k == check.KNullable {
				missing := "goja.Null()"
				if fn.NilUndefined {
					missing = "goja.Undefined()"
				}
				g.line("if r == nil {\nresolve(%s)\nreturn godeJS.vm.ToValue(p)\n}", missing)
			}
			g.line("v, err := %s(godeJS, r)", g.toJS(fn.Result))
			g.line("if err != nil {\nreject(godeJSThrow(godeJS, err))\n} else {\nresolve(v)\n}")
		}
		g.line("return godeJS.vm.ToValue(p)")
		g.line("}), nil")
		return
	}
	call := f + "(" + strings.Join(args, ", ") + ")"
	if fn.Result.Kind == check.KVoid {
		g.line("if err := %s; err != nil {\npanic(godeJSThrow(godeJS, err))\n}", call)
		g.line("return goja.Undefined()")
		g.line("}), nil")
		return
	}
	g.line("r, err := %s", call)
	g.line("if err != nil {\npanic(godeJSThrow(godeJS, err))\n}")
	if g.goType(fn.Result) == "any" {
		// undefined, as the callback wrote it.
		g.line("if r == godeJSUndefined {\nreturn goja.Undefined()\n}")
	}
	if k := fn.Result.Kind; k == check.KUnknown || k == check.KNullable {
		// null is null, unless the callback is declared to return
		// undefined.
		missing := "goja.Null()"
		if fn.NilUndefined {
			missing = "goja.Undefined()"
		}
		g.line("if r == nil {\nreturn %s\n}", missing)
	}
	g.line("v, err := %s(godeJS, r)", g.toJS(fn.Result))
	g.line("if err != nil {\npanic(godeJSThrow(godeJS, err))\n}")
	g.line("return v")
	g.line("}), nil")
}

// fromJS returns the generated function that converts a JavaScript value
// to Go type t, checking it: func(v goja.Value, what string) (T, error).
func (g *gen) fromJS(t *check.Type) string {
	key := "from " + nullMark(t) + g.convKey(t)
	if name, ok := g.encoders[key]; ok {
		return name
	}
	name := fmt.Sprintf("godeFromJS%d", len(g.encoders)+1)
	g.encoders[key] = name
	var body strings.Builder
	saved := g.out
	g.out = &body
	g.line("func %s(godeJS *godeJSRT, v goja.Value, what string) (%s, error) {", name, g.goType(t))
	switch t.Kind {
	case check.KNumber:
		g.line("return godeJSNumber(v, what)")
	case check.KString:
		g.line("return godeJSString(v, what)")
	case check.KBool:
		g.line("return godeJSBool(v, what)")
	case check.KHandle:
		g.line("return godeJSHandle(godeJS, v, what)")
	case check.KDate:
		g.helper("godeJSDate")
		g.line("return godeJSDateOf(v, what)")
	case check.KUnknown:
		g.line("var out %s", g.goType(t))
		g.line("err := godeJSDecode(godeJS, v, &out, what, true)")
		g.line("return out, err")
	case check.KOneOf:
		if disc := check.Discriminant(t); disc != "" {
			g.unionFromJS(t, disc, false)
			break
		}
		g.line("var out %s", g.goType(t))
		g.line("err := godeJSDecode(godeJS, v, &out, what, false)")
		g.line("return out, err")
	case check.KNullable:
		switch {
		case check.Discriminant(t.Elem) != "":
			g.unionFromJS(t.Elem, check.Discriminant(t.Elem), true)
		case t.Elem.Kind == check.KHandle:
			g.line("if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {\nreturn nil, nil\n}")
			g.line("return godeJSHandle(godeJS, v, what)")
		case t.Elem.Kind == check.KDate:
			g.helper("godeJSDate")
			g.line("if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {\nreturn nil, nil\n}")
			g.line("return godeJSDateOf(v, what)")
		case !t.Elem.IsReference():
			g.line("if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {\nreturn nil, nil\n}")
			g.line("x, err := %s(godeJS, v, what)", g.fromJS(t.Elem))
			g.line("return &x, err")
		default:
			g.line("var out %s", g.goType(t))
			g.line("err := godeJSDecode(godeJS, v, &out, what, true)")
			g.line("return out, err")
		}
	default:
		g.line("var out %s", g.goType(t))
		g.line("err := godeJSDecode(godeJS, v, &out, what, false)")
		g.line("return out, err")
	}
	g.line("}")
	g.out = saved
	g.encoderSrc.WriteString("\n" + body.String())
	return name
}

// unionFromJS writes the body of a fromJS for the union t, objects told
// apart by the property disc: JavaScript's object is read as the member
// its property names.
func (g *gen) unionFromJS(t *check.Type, disc string, nullable bool) {
	if nullable {
		g.line("if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {\nreturn nil, nil\n}")
	}
	g.use("reflect")
	g.use("fmt")
	g.line("o, ok := v.(*goja.Object)")
	g.line("if !ok {\nreturn nil, fmt.Errorf(%q, what, godeJSTypeOf(v))\n}", "%s returned %s; its declaration says it is an object")
	g.line("d := o.Get(%q)", disc)
	g.line("switch {")
	for _, m := range t.Members {
		lit := check.FieldLiteral(m.Struct, disc)
		var test string
		switch {
		case check.FieldOf(m.Struct, disc).Type.Kind == check.KBool:
			test = fmt.Sprintf("d != nil && d.ExportType() != nil && d.ExportType().Kind() == reflect.Bool && d.ToBoolean() == %s", lit)
		default:
			test = fmt.Sprintf("d != nil && d.ExportType() != nil && d.ExportType().Kind() == reflect.String && d.String() == %q", lit)
		}
		g.line("case %s:", test)
		g.line("return %s(godeJS, v, what)", g.fromJS(m))
	}
	g.line("}")
	g.line("return nil, fmt.Errorf(\"%%s returned an object whose %%s matches no type of its declaration\", what, %q)", disc)
}

// nullMark tells apart T and T | null where both are the same Go type.
func nullMark(t *check.Type) string {
	if t.Kind == check.KNullable {
		return "?"
	}
	return ""
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
