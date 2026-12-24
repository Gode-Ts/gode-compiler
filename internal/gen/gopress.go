package gen

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

const gopressPkg = "github.com/Gode-Ts/gopress"

// libType spells the Go type of a gopress value. Request views such as
// req.query are the request itself.
func (g *gen) libType(t *check.Type) string {
	if s, ok := g.resultType(t); ok {
		return s
	}
	if strings.HasPrefix(t.Lib, "zod") {
		return g.zodType(t)
	}
	if t.Lib == check.LibPromise {
		g.helper("godePromise")
		return "*godePromise[" + g.promiseElem(t.Elem) + "]"
	}
	if t.Lib == check.LibNodeHash {
		g.helper("godeHash")
		return "*godeHash"
	}
	if t.Lib == check.LibNodeBuffer {
		g.helper("godeBuffer")
		return "*godeBuffer"
	}
	g.use(gopressPkg)
	switch t.Lib {
	case check.LibResponse:
		return "*gopress.Response"
	case check.LibNext:
		return "gopress.NextFunc"
	case check.LibApp:
		return "*gopress.App"
	case check.LibRouter:
		return "*gopress.RouterGroup"
	case check.LibRoute:
		return "*gopress.RouteBuilder"
	case check.LibHandler:
		return "gopress.HandlerFunc"
	}
	return "*gopress.Request"
}

// gopressApp writes BuildGopressApp, which runs the top-level statements
// that set up routes, in source order.
func (g *gen) gopressApp(files []*syntax.File) {
	g.use(gopressPkg)
	g.line("func BuildGopressApp() *gopress.App {")
	for _, f := range files {
		for _, s := range f.Stmts {
			if v, ok := s.(*syntax.VarStmt); ok {
				defs := g.info.Defs[v]
				if len(defs) != 1 || defs[0].Kind != check.SymLib {
					continue // a module variable, declared at package level
				}
				g.line("%s := %s", defs[0].GoName, g.expr(v.Value))
				g.markUnused(defs[0])
				continue
			}
			g.stmt(s)
		}
	}
	if app := check.GopressApp(files, g.info); app != nil {
		g.line("return %s", app.GoName)
	} else {
		g.line("return gopress.New()")
	}
	g.line("}")
	g.line("")
}

// setup writes the top-level calls of a program that is not a gopress app
// as an init function: they run once, after the module variables are set.
func (g *gen) setup(files []*syntax.File) {
	calls := map[*syntax.CallExpr]bool{}
	for _, c := range g.info.SetupCalls {
		calls[c] = true
	}
	g.line("func init() {")
	for _, f := range files {
		for _, s := range f.Stmts {
			if es, ok := s.(*syntax.ExprStmt); ok {
				if ce, ok := es.X.(*syntax.CallExpr); ok && calls[ce] {
					if fi := g.info.Calls[ce].Func; fi != nil && fi.NPM != nil && fi.NPM.Class == nil && fi.Recv == nil && !fi.Type.Async && g.setupArgs(ce.Args) {
						g.npmSetup(ce, fi)
						continue
					}
					g.stmt(s)
				}
			}
		}
	}
	g.line("}")
	g.line("")
}

// setupArgs reports whether a top-level call to a package takes only
// literals and values of packages (dayjs.extend(relativeTime)), which each
// runtime has.
func (g *gen) setupArgs(args []syntax.Expr) bool {
	for _, a := range args {
		if id, ok := a.(*syntax.Ident); ok && g.npmValue(id) {
			continue
		}
		if !allLiteral([]syntax.Expr{a}) {
			return false
		}
	}
	return true
}

func (g *gen) npmValue(id *syntax.Ident) bool {
	sym := g.info.Uses[id]
	for _, v := range g.info.NPMValues {
		if v.Sym == sym {
			return true
		}
	}
	return false
}

// npmSetup writes a top-level call to a package, configure({ ... }), as
// one each JavaScript runtime makes: each has the settings it leaves.
func (g *gen) npmSetup(ce *syntax.CallExpr, fi *check.FuncInfo) {
	var call, args string
	pre := g.capture(func() { call, args = g.callParts(ce) })
	held := call + "Held(godeJS"
	if args != "" {
		held += ", " + args
	}
	held += ")"
	switch res := g.results(fi.Type); {
	case res == "":
		held += "\nreturn nil"
	case res == " error":
		held = "return " + held
	case strings.HasSuffix(res, ", error)"):
		held = "_, err := " + held + "\nreturn err"
	default:
		held = "_ = " + held + "\nreturn nil"
	}
	g.line("godeJSSetup(func(godeJS *godeJSRT) error {\n%s%s\n})", pre, held)
}

func (g *gen) libMember(x string, e *syntax.MemberExpr, info *check.MemberInfo) string {
	if strings.HasPrefix(info.Lib, "zod.") {
		return g.zodMember(x, info)
	}
	if strings.HasPrefix(info.Lib, "neverthrow.") {
		return g.resultMember(x, e, info)
	}
	if info.Lib == "uuid.namespace" {
		return uuidNamespace(e)
	}
	switch info.Lib {
	case "request.params", "request.query", "request.headers", "request.cookies", "request.body":
		return x
	case "request.method":
		return x + ".Method"
	case "request.path":
		return x + ".Path"
	}
	return g.libLookup(x, info.Lib, strconv.Quote(e.Name), e.Name)
}

// libLookup reads a key of a request map. literal is the key when it is
// known at compile time.
func (g *gen) libLookup(req, kind, key, literal string) string {
	switch strings.TrimSuffix(kind, ".key") {
	case check.LibParams:
		return req + ".Param(" + key + ")"
	case check.LibQuery:
		g.helper("godeLookup")
		return "godeLookup(" + req + ".Query, " + key + ")"
	case check.LibHeaders:
		g.helper("godeLookup")
		if literal != "" {
			key = strconv.Quote(strings.ToLower(literal))
		} else {
			g.use("strings")
			key = "strings.ToLower(" + key + ")"
		}
		return "godeLookup(" + req + ".Headers, " + key + ")"
	case check.LibCookies:
		g.helper("godeLookup")
		return "godeLookup(" + req + ".Cookies, " + key + ")"
	case check.LibBody:
		return req + ".Body[" + key + "]"
	}
	panic("gen: unsupported request lookup " + kind)
}

func (g *gen) libIndex(e *syntax.IndexExpr, x string) string {
	literal := ""
	if s, ok := e.Index.(*syntax.StringLit); ok {
		literal = s.Value
	}
	return g.libLookup(x, g.typeOf(e.X).Lib, g.expr(e.Index), literal)
}

var goMethod = map[string]string{
	"get": "Get", "post": "Post", "put": "Put", "patch": "Patch", "delete": "Delete",
	"options": "Options", "head": "Head", "all": "All",
}

func (g *gen) libCall(e *syntax.CallExpr, ci *check.CallInfo) string {
	if strings.HasPrefix(ci.Builtin, "neverthrow.ResultAsync.") {
		return g.resultAsyncStatic(e, ci)
	}
	if strings.HasPrefix(ci.Builtin, "neverthrow.") {
		return g.resultCall(e, ci)
	}
	if strings.HasPrefix(ci.Builtin, "zod.") {
		return g.zodCall(e, ci)
	}
	if strings.HasPrefix(ci.Builtin, "uuid.") {
		return g.uuidCall(e, ci)
	}
	if ci.Builtin == "node:util.isDeepStrictEqual" {
		g.helper("godeDeepEqual")
		return fmt.Sprintf("godeDeepEqual(%s, %s)", g.valueAs(e.Args[0], check.Unknown), g.valueAs(e.Args[1], check.Unknown))
	}
	if ci.Builtin == "node:crypto.randomUUID" {
		g.helper("godeRandomUUID")
		return "godeRandomUUID()"
	}
	if s, ok := g.bufferCall(e, ci.Builtin); ok {
		return s
	}
	if b := strings.TrimSuffix(ci.Builtin, "!"); strings.HasPrefix(b, "node:crypto.") {
		// Of a hash: ...Err, giving an error, where it may throw.
		g.helper("godeHash")
		throws := strings.HasSuffix(ci.Builtin, "!")
		errSuffix := ""
		if throws {
			errSuffix = "Err"
		}
		var call string
		switch b {
		case "node:crypto.createHash":
			call = fmt.Sprintf("godeCreateHash%s(%s)", errSuffix, g.valueAs(e.Args[0], check.String))
		case "node:crypto.createHmac":
			call = fmt.Sprintf("godeCreateHmac%s(%s, %s)", errSuffix, g.valueAs(e.Args[0], check.String), g.valueAs(e.Args[1], check.String))
		case "node:crypto.update":
			call = fmt.Sprintf("%s.Update%s(%s)", g.expr(e.Fn.(*syntax.MemberExpr).X), errSuffix, g.valueAs(e.Args[0], check.String))
		case "node:crypto.digest":
			call = fmt.Sprintf("%s.Digest%s(%s)", g.expr(e.Fn.(*syntax.MemberExpr).X), errSuffix, g.valueAs(e.Args[0], check.String))
		}
		if call != "" {
			if throws {
				return g.checkErr(call, &check.Func{Result: g.typeOf(e), Throws: true})
			}
			return call
		}
	}
	g.use(gopressPkg)
	recv := func() string { return g.expr(e.Fn.(*syntax.MemberExpr).X) }
	arg := func(i int) string { return g.expr(e.Args[i]) }
	num := func(i int) string {
		if v, ok := constNumber(e.Args[i]); ok && v == float64(int(v)) {
			return strconv.Itoa(int(v))
		}
		return "int(" + arg(i) + ")"
	}
	handlers := func(args []syntax.Expr) string {
		out := make([]string, len(args))
		for i, a := range args {
			out[i] = g.handlerArg(a)
		}
		return strings.Join(out, ", ")
	}
	switch name := ci.Builtin; {
	case name == "gopress":
		return "gopress.New()"
	case name == "Router":
		return "gopress.Router()"
	case name == "json":
		return "gopress.JSON()"
	case name == "static":
		return "gopress.Static(" + arg(0) + ")"
	case strings.HasPrefix(name, "route."):
		x := recv()
		method := strings.TrimPrefix(name, "route.")
		if fast := g.fastRoute(e, x, method); fast != "" {
			return fast
		}
		return fmt.Sprintf("%s.%s(%s, %s)", x, goMethod[method], arg(0), handlers(e.Args[1:]))
	case strings.HasPrefix(name, "chain."):
		x := recv()
		return fmt.Sprintf("%s.%s(%s)", x, goMethod[strings.TrimPrefix(name, "chain.")], handlers(e.Args))
	case name == "route":
		x := recv()
		return x + ".Route(" + arg(0) + ")"
	case name == "use":
		return g.use_(e, recv())
	case name == "next":
		args := ""
		if len(e.Args) == 1 {
			args = arg(0)
		}
		return g.expr(e.Fn) + "(" + args + ")"
	case name == "res.status":
		return recv() + ".Status(" + num(0) + ")"
	case name == "res.sendStatus":
		return recv() + ".SendStatus(" + num(0) + ")"
	case name == "res.type":
		return recv() + ".Type(" + arg(0) + ")"
	case name == "res.set":
		x := recv()
		return x + ".Set(" + arg(0) + ", " + arg(1) + ")"
	case name == "res.cookie":
		x := recv()
		return x + ".Cookie(" + arg(0) + ", " + arg(1) + ")"
	case name == "res.send":
		x := recv()
		return x + ".Send(" + g.str(e.Args[0]) + ")"
	case name == "res.json":
		x := recv()
		v := arg(0)
		if enc := g.jsonBytes(v, g.typeOf(e.Args[0]), 128); enc != "" {
			return x + ".JSONBytes(" + enc + ")"
		}
		g.helper("godeJSON")
		return x + ".JSONString(godeJSON(" + v + "))"
	case name == "res.redirect":
		x := recv()
		if len(e.Args) == 2 {
			return x + ".Redirect(" + num(0) + ", " + arg(1) + ")"
		}
		return x + ".Redirect(" + arg(0) + ")"
	}
	panic("gen: unsupported gopress call " + ci.Builtin)
}

// use_ writes app.use: one Use call per handler, so that error handlers
// can go to UseError, in order.
func (g *gen) use_(e *syntax.CallExpr, recv string) string {
	lib := g.info.Lib.(*check.GopressLib)
	path := ""
	args := e.Args
	if len(args) > 0 && lib.Handlers[args[0]] == nil {
		path = g.expr(args[0]) + ", "
		args = args[1:]
	}
	calls := make([]string, len(args))
	for i, a := range args {
		h := g.handlerArg(a)
		if lib.Handlers[a].Error {
			calls[i] = fmt.Sprintf("%s.UseError(%s)", recv, h)
		} else {
			calls[i] = fmt.Sprintf("%s.Use(%s%s)", recv, path, h)
		}
	}
	for _, c := range calls[:len(calls)-1] {
		g.line(c)
	}
	return calls[len(calls)-1]
}

// handlerArg writes a handler argument as a gopress.HandlerFunc (or
// ErrorHandlerFunc) value.
func (g *gen) handlerArg(e syntax.Expr) string {
	h := g.info.Lib.(*check.GopressLib).Handlers[e]
	switch {
	case h.Lib != "":
		return g.expr(e)
	case h.Arrow != nil:
		info := g.info.Arrows[h.Arrow]
		names := make([]string, len(info.Params))
		for i, p := range info.Params {
			names[i] = p.GoName
		}
		return g.handlerFunc(h.Error, names, lockOf(info.UsesModuleState, info.ReadsState), func(ctx string) {
			saved := g.fn
			g.fn = &fnState{result: check.Void, hasErr: true, ctx: ctx}
			body := h.Arrow.Body
			if h.Arrow.Expr != nil {
				g.exprStmt(h.Arrow.Expr)
			} else {
				g.stmts(body.Stmts)
			}
			if h.Arrow.Expr != nil || !endsInExit(body.Stmts) {
				g.line("return nil")
			}
			g.fn = saved
		})
	}
	// A function declared elsewhere: wrap it to the handler signature.
	var fn *check.Func
	var callee string
	locked := noLock
	if h.Func != nil {
		fn = h.Func.Type
		callee = h.Func.GoName
		if impl, ok := g.impl[h.Func]; ok {
			callee = impl
			locked = lockOf(h.Func.UsesModuleState, h.Func.ReadsState)
		}
	} else {
		fn = h.Value.Type.Func
		callee = h.Value.GoName
	}
	all := []string{"req", "res", "next"}
	if h.Error {
		all = append([]string{"err"}, all...)
	}
	return g.handlerFunc(h.Error, all, locked, func(ctx string) {
		args := append([]string{}, all[:len(fn.Params)]...)
		if fn.Async {
			args = append([]string{ctx}, args...)
		}
		call := callee + "(" + strings.Join(args, ", ") + ")"
		if fn.Async || fn.Throws {
			g.line("return " + call)
			return
		}
		g.line(call)
		g.line("return nil")
	})
}

// handlerFunc writes a func literal with the gopress handler signature.
// names are the Go parameter names in order; missing ones are blank.
// lockMode is the module lock a handler takes: none, shared with other
// readers, or alone.
type lockMode int

const (
	noLock lockMode = iota
	readLock
	writeLock
)

func lockOf(writes, reads bool) lockMode {
	switch {
	case writes:
		return writeLock
	case reads:
		return readLock
	}
	return noLock
}

func (g *gen) handlerFunc(isError bool, names []string, lock lockMode, body func(ctx string)) string {
	return g.handlerFuncTypes(isError, false, names, lock, body)
}

// handlerFuncTypes writes a handler literal; fast handlers take no next.
func (g *gen) handlerFuncTypes(isError, fast bool, names []string, lock lockMode, body func(ctx string)) string {
	types := []string{"*gopress.Request", "*gopress.Response", "gopress.NextFunc"}
	if fast {
		types = types[:2]
	}
	if isError {
		types = append([]string{"error"}, types...)
	}
	params := make([]string, len(types))
	reqName := ""
	for i, t := range types {
		name := "_"
		if i < len(names) {
			name = names[i]
		}
		if t == "*gopress.Request" && name != "_" {
			reqName = name
		}
		params[i] = name + " " + t
	}
	ctx := "context.Background()"
	if reqName != "" {
		ctx = reqName + ".Native.Context()"
	}
	var text string
	if lock != noLock {
		// A handler that awaits lets go of the lock while it waits. One
		// that only reads runs beside other readers.
		held := g.capture(func() { body("godeCtx") })
		switch {
		case strings.Contains(held, "godeCtx"):
			g.helper("godeHeld")
			text = fmt.Sprintf("godeCtx, godeDone := godeTake(%s, %t)\ndefer godeDone()\n", ctx, lock == writeLock) + held
		case lock == writeLock:
			g.helper("godeMu")
			text = "godeMu.Lock()\ndefer godeMu.Unlock()\n" + held
		default:
			g.helper("godeMu")
			text = "godeMu.RLock()\ndefer godeMu.RUnlock()\n" + held
		}
	} else {
		text = g.capture(func() { body(ctx) })
	}
	if reqName == "" && strings.Contains(text, "context.Background()") {
		g.use("context")
	}
	return "func(" + strings.Join(params, ", ") + ") error {\n" + text + "}"
}

// fastRoute registers a route with a single handler that takes no next
// through gopress's fast path, which builds only the request maps the
// handler reads. It returns "" when the route does not qualify.
func (g *gen) fastRoute(e *syntax.CallExpr, recv, method string) string {
	if len(e.Args) != 2 {
		return ""
	}
	h := g.info.Lib.(*check.GopressLib).Handlers[e.Args[1]]
	if h == nil || h.Arrow == nil || h.Error || len(h.Arrow.Params) > 2 {
		return ""
	}
	info := g.info.Arrows[h.Arrow]
	var req *check.Symbol
	if len(info.Params) > 0 {
		req = info.Params[0]
	}
	opts, ok := g.requestUsage(h.Arrow, req)
	if !ok {
		return ""
	}
	names := make([]string, len(info.Params))
	for i, p := range info.Params {
		names[i] = p.GoName
	}
	path := g.expr(e.Args[0])
	fn := g.handlerFuncTypes(false, true, names, lockOf(info.UsesModuleState, info.ReadsState), func(ctx string) {
		saved := g.fn
		g.fn = &fnState{result: check.Void, hasErr: true, ctx: ctx}
		if h.Arrow.Expr != nil {
			g.exprStmt(h.Arrow.Expr)
		} else {
			g.stmts(h.Arrow.Body.Stmts)
		}
		if h.Arrow.Expr != nil || !endsInExit(h.Arrow.Body.Stmts) {
			g.line("return nil")
		}
		g.fn = saved
	})
	return fmt.Sprintf("%s.HandleFastOptions(%q, %s, gopress.FastRequestOptions{%s}, %s)", recv, strings.ToUpper(method), path, opts, fn)
}

// requestUsage returns the FastRequestOptions fields a handler needs. It
// fails when the request escapes, for instance when passed to a function.
func (g *gen) requestUsage(arrow *syntax.ArrowFunc, req *check.Symbol) (string, bool) {
	if req == nil {
		return "", true
	}
	uses, covered := 0, 0
	need := map[string]bool{}
	visit := func(e syntax.Expr) {
		switch e := e.(type) {
		case *syntax.Ident:
			if sym := g.info.Uses[e]; sym == req || sym != nil && sym.NarrowedFrom == req {
				uses++
			}
		case *syntax.MemberExpr:
			id, ok := e.X.(*syntax.Ident)
			if !ok || g.info.Uses[id] != req {
				return
			}
			info := g.info.Members[e]
			if info == nil {
				return
			}
			covered++
			switch info.Lib {
			case "request.query":
				need["Query"] = true
			case "request.headers":
				need["Headers"] = true
			case "request.cookies":
				need["Cookies"] = true
			case "request.body":
				need["Body"] = true
			case "request.params", "request.method", "request.path":
			default:
				covered--
			}
		}
	}
	walkArrow(arrow, visit)
	if uses != covered {
		return "", false
	}
	var fields []string
	for _, f := range []string{"Query", "Headers", "Cookies", "Body"} {
		if need[f] {
			fields = append(fields, f+": true")
		}
	}
	return strings.Join(fields, ", "), true
}

// walkArrow calls visit on every expression in an arrow function.
func walkArrow(a *syntax.ArrowFunc, visit func(syntax.Expr)) {
	w := &visitor{visit: visit}
	if a.Body != nil {
		w.stmts(a.Body.Stmts)
	}
	w.expr(a.Expr)
}
