package check

import (
	"strconv"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// ActionInfo is a server action given to a form: action={create}, or
// action={remove.bind(null, id)} with the arguments it binds.
type ActionInfo struct {
	Func  *FuncInfo
	Bound []syntax.Expr
}

// NextDecode stands for the functions of gonext that read JSON into the
// program's types, which throw when it does not fit.
var NextDecode = &FuncInfo{Name: "gonext", GoName: "gonext", Type: &Func{Result: String, Throws: true}}

// nextFetchThrows stands for fetch's request, which rejects when it
// cannot be sent or its signal's timeout comes first.
var nextFetchThrows = &FuncInfo{Name: "fetch", GoName: "godeFetch", Type: &Func{Result: ArrayOf(String), Throws: true}}

var nextIntrinsics = map[string]struct {
	params []*Type
	result *Type
}{
	"__gonextReq":         {[]*Type{Number, String}, String},
	"__gonextHeader":      {[]*Type{Number, String}, NullableOf(String)},
	"__gonextHeaderNames": {[]*Type{Number}, ArrayOf(String)},
	"__gonextForm":        {[]*Type{Number, String}, NullableOf(String)},
	"__gonextFormAll":     {[]*Type{Number, String}, ArrayOf(String)},
	"__gonextFormKeys":    {[]*Type{Number}, ArrayOf(String)},
	"__gonextFormOrder":   {[]*Type{Number}, ArrayOf(String)},
	"__gonextFormFiles":   {[]*Type{Number, String}, ArrayOf(String)},
	"__gonextCookie":      {[]*Type{Number, String}, NullableOf(String)},
	"__gonextCookieNames": {[]*Type{Number}, ArrayOf(String)},
	"__gonextSetCookie":   {[]*Type{Number, String, String, Number, String, Bool, Bool, String}, Void},
	"__gonextSend":        {[]*Type{Number, Number, ArrayOf(String), String}, Void},
	"__gonextURL":         {[]*Type{String, String, String}, String},
	"__gonextQueryGet":    {[]*Type{String, String}, NullableOf(String)},
	"__gonextQueryAll":    {[]*Type{String, String}, ArrayOf(String)},
	"__gonextQueryKeys":   {[]*Type{String}, ArrayOf(String)},
	"__gonextCtxHandle":   {nil, Number},
	// Bytes, held as a Go string holds them: their length, a part, made
	// of numbers, and read as UTF-8 (the text, and of stream the bytes of
	// a character they end inside of).
	"__gonextByteLen":    {[]*Type{String}, Number},
	"__gonextByteAt":     {[]*Type{String, Number}, UndefOf(Number)},
	"__gonextByteSlice":  {[]*Type{String, Number, Number}, String},
	"__gonextBytesOf":    {[]*Type{ArrayOf(Number)}, String},
	"__gonextUTF8Decode": {[]*Type{String, Bool}, ArrayOf(String)},
	// The numbers of bytes, and of a Uint32Array: made of numbers, one,
	// and all.
	"__gonextByteValues":   {[]*Type{String}, ArrayOf(Number)},
	"__gonextUint32Of":     {[]*Type{ArrayOf(Number)}, String},
	"__gonextUint32At":     {[]*Type{String, Number}, UndefOf(Number)},
	"__gonextUint32Values": {[]*Type{String}, ArrayOf(Number)},
	// Web Crypto and base64: random bytes, a UUID, a digest (null of
	// another algorithm), btoa (null of a character past U+00FF) and atob
	// (the text, and "length" or "character" where it fails).
	"__gonextRandomBytes": {[]*Type{Number}, String},
	"__gonextRandomUUID":  {nil, String},
	"__gonextDigest":      {[]*Type{String, String}, NullableOf(String)},
	"__gonextBtoa":        {[]*Type{String}, NullableOf(String)},
	"__gonextAtob":        {[]*Type{String}, ArrayOf(String)},
	// A response of chunks: its status and headers sent, then each chunk
	// as it comes, until its end; cancel is called if the client goes
	// away first.
	"__gonextStream":      {[]*Type{Number, Number, ArrayOf(String), {Kind: KFunc, Func: &Func{Result: Void}}}, Void},
	"__gonextStreamWrite": {[]*Type{Number, String}, Void},
	"__gonextStreamEnd":   {[]*Type{Number}, Void},
	// fetch's request, sent as the function waits without its lock:
	// status, status text, body and the headers, name and value.
	"__gonextFetch": {[]*Type{String, String, ArrayOf(String), NullableOf(String), Number}, ArrayOf(String)},
	// <Suspense fallback={f}>{children}</Suspense>: the boundary's
	// fallback, and its content, rendered apart and streamed.
	"__gonextSuspense": {[]*Type{Number, HTML, {Kind: KFunc, Func: &Func{Async: true, Result: HTML}}}, HTML},
	// The props of a page or layout, and an argument bound to a server
	// action: JSON read as the type expected of them.
	"__gonextProps": {[]*Type{Number}, nil},
	"__gonextArg":   {[]*Type{Number, Number}, nil},
	// __gonextCallAction(action, h) calls a const server action with
	// the arguments of the request, by the parameters of its type.
	"__gonextCallAction": {nil, nil},
	// The reference to a server action a client component gets as a prop:
	// its id and the arguments bound to it, checked against it.
	"__gonextActionRef": {nil, String},
	// What a server action returned, as JSON, for the browser.
	"__gonextActionResult": {[]*Type{Number, String}, Void},
}

// IsNextIntrinsic reports whether name is a function of the gonext
// runtime that NextSource and the code gonext writes call.
func IsNextIntrinsic(name string) bool {
	_, ok := nextIntrinsics[name]
	return ok
}

func (c *Checker) nextCall(e *syntax.CallExpr, name string) *Type {
	want := c.callExpected
	c.callExpected = nil
	if name == "__gonextActionRef" {
		c.Info.UsesNext = true
		return String
	}
	if name == "__gonextCallAction" {
		return c.callConstAction(e)
	}
	sig := nextIntrinsics[name]
	if len(e.Args) != len(sig.params) {
		c.errorf(e.Pos, "GODE_TYPE_002", "%s takes %d arguments", name, len(sig.params))
		c.args(e.Args)
		return Invalid
	}
	for i, a := range e.Args {
		c.want(a, c.expr(a, sig.params[i]), sig.params[i])
	}
	c.Info.UsesNext = true
	switch name {
	case "__gonextCtxHandle":
		if c.fn == nil || !c.fn.async {
			c.errorf(e.Pos, "GODE_SUBSET_001", "%s is only valid inside async functions", name)
		}
	case "__gonextFetch":
		if c.fn == nil || !c.fn.async {
			c.errorf(e.Pos, "GODE_SUBSET_001", "%s is only valid inside async functions", name)
		}
		c.noteCall(e.Pos, nextFetchThrows)
	case "__gonextProps", "__gonextArg":
		if want == nil {
			c.errorf(e.Pos, "GODE_TYPE_002", "%s needs the type expected of it", name)
			return Invalid
		}
		c.noteCall(e.Pos, NextDecode)
		return want
	}
	return sig.result
}

// bindNext binds an import of a next module.
func (c *Checker) bindNext(imp *syntax.Import, exports map[string]bool) {
	for i, name := range imp.Names {
		if !exports[name] {
			c.errorf(imp.Pos, "GODE_BIND_003", "%s has no export %q gode supports", imp.Source, name)
		}
		if i < len(imp.Locals) && imp.Locals[i] != name {
			c.errorf(imp.Pos, "GODE_SUBSET_001", "renaming %s on import is not supported: the files of a program share their names", name)
		}
	}
	if imp.Default != "" {
		def, ok := nextDefaults[imp.Source]
		switch {
		case !ok:
			c.errorf(imp.Pos, "GODE_BIND_003", "%s has no default export", imp.Source)
		case imp.Default != def:
			c.errorf(imp.Pos, "GODE_SUBSET_001", "import %s from %q: the files of a program share their names, so it keeps its name", def, imp.Source)
		}
	}
}

// jsxServerAction checks action={fn} or action={fn.bind(null, ...)} on a
// form or a button, fn a server action. It reports false when the value
// is not a function of the program, as action="/search".
func (c *Checker) jsxServerAction(a *syntax.JSXAttr) bool { return c.jsxServerActionOf(a, false) }

// jsxServerActionOf is jsxServerAction; for a client component's prop
// (client), the browser gives the arguments after those bound.
func (c *Checker) jsxServerActionOf(a *syntax.JSXAttr, client bool) bool {
	fnExpr := a.Value
	var bound []syntax.Expr
	if call, ok := a.Value.(*syntax.CallExpr); ok {
		m, ok := call.Fn.(*syntax.MemberExpr)
		if !ok || m.Name != "bind" || len(call.Args) == 0 {
			return false
		}
		fnExpr, bound = m.X, call.Args[1:]
		switch this := call.Args[0].(type) {
		case *syntax.NullLit:
		case *syntax.Ident:
			if this.Name != "undefined" {
				c.errorf(this.Pos, "GODE_SUBSET_001", "a server action is bound as fn.bind(null, ...)")
			}
		default:
			c.errorf(call.Args[0].ExprPos(), "GODE_SUBSET_001", "a server action is bound as fn.bind(null, ...)")
		}
	}
	id, ok := fnExpr.(*syntax.Ident)
	if !ok {
		return false
	}
	sym := c.scope.lookup(id.Name)
	if sym == nil || sym.Kind != SymFunc || sym.Func == nil {
		return false
	}
	c.useSymbol(id, sym)
	fi := sym.Func
	if fi.Decl == nil || !fi.Decl.ServerAction {
		c.errorf(a.Pos, "GODE_SUBSET_001", "%s={%s}: %s is not a server action; declare it in a \"use server\" file or start its body with \"use server\"", a.Name, id.Name, id.Name)
		return true
	}
	ft := fi.Type
	if len(bound) > len(ft.Params) {
		c.errorf(a.Pos, "GODE_TYPE_002", "%s takes %d argument(s), %d bound", id.Name, len(ft.Params), len(bound))
		return true
	}
	for i, arg := range bound {
		c.want(arg, c.expr(arg, ft.Params[i]), ft.Params[i])
	}
	switch rest := ft.Params[len(bound):]; {
	case client:
		for _, p := range rest {
			if isFormData(p) {
				continue
			}
			if k := NonNull(p).Kind; k == KFunc || k == KGo || k == KLib || k == KHandle || k == KDate || k == KMap || k == KSet || k == KRegExp {
				c.errorf(a.Pos, "GODE_SUBSET_001", "the server action %s takes %s, which the browser cannot send: it sends JSON or a FormData", id.Name, p)
			}
		}
	case len(rest) == 0:
	case len(rest) == 1 && isFormData(rest[0]):
	default:
		c.errorf(a.Pos, "GODE_TYPE_002", "the server action %s takes the form's FormData after what it binds", id.Name)
	}
	c.Info.Actions[a] = &ActionInfo{Func: fi, Bound: bound}
	return true
}

func isFormData(t *Type) bool {
	ci := ClassOf(t)
	return ci != nil && ci.Name == "FormData"
}

// ServerActions lists the server actions of the program.
func ServerActions(info *Info) []*FuncInfo {
	var out []*FuncInfo
	for _, fi := range info.Funcs {
		if fi.Decl != nil && fi.Decl.ServerAction && !strings.Contains(fi.Name, ".") {
			out = append(out, fi)
		}
	}
	return out
}

// callConstAction checks __gonextCallAction(action, h, form) of a const
// server action, awaited: it becomes the call action(...), with form, the
// FormData of the request, for a FormData parameter and the request's
// arguments, read as their types, for the others.
func (c *Checker) callConstAction(e *syntax.CallExpr) *Type {
	c.Info.UsesNext = true
	if len(e.Args) != 3 {
		c.errorf(e.Pos, "GODE_TYPE_002", "__gonextCallAction takes an action, a handle and the form")
		return Invalid
	}
	action, h, form := e.Args[0], e.Args[1], e.Args[2]
	id, _ := action.(*syntax.Ident)
	t := NonNull(c.expr(action, nil))
	if t.Kind == KInvalid {
		return Invalid
	}
	if t.Kind != KFunc || id == nil {
		c.errorf(action.ExprPos(), "GODE_SUBSET_001", "the server action %s is not a function, %s", describe(action), t)
		return Invalid
	}
	pos := e.Pos
	args := make([]syntax.Expr, len(t.Func.Params))
	for i, p := range t.Func.Params {
		if ci := classOf(NonNull(p)); ci != nil && ci.Name == "FormData" && form != nil {
			args[i], form = form, nil
			continue
		}
		args[i] = &syntax.CallExpr{Pos: pos, Fn: &syntax.Ident{Pos: pos, Name: "__gonextArg"}, Args: []syntax.Expr{h, &syntax.NumberLit{Pos: pos, Text: strconv.Itoa(i), Value: float64(i)}}}
	}
	c.Info.ConstActions = append(c.Info.ConstActions, id.Name)
	e.Fn, e.Args = action, args
	return c.call(e, true)
}
