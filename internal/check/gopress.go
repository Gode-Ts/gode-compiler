package check

import "github.com/Gode-Ts/gode-compiler/internal/syntax"

// Gopress binds the "gopress" module, an Express-like framework implemented
// in Go by github.com/Gode-Ts/gopress.
type Gopress struct{}

// Library value kinds, in Type.Lib.
const (
	LibFactory       = "gopress"       // the default import: gopress(), gopress.json()
	LibRouterFactory = "routerFactory" // the Router import
	LibApp           = "app"
	LibRouter        = "router"
	LibRoute         = "route" // app.route(path)
	LibHandler       = "handler"
	LibRequest       = "request"
	LibResponse      = "response"
	LibNext          = "next"
	LibParams        = "params"
	LibQuery         = "query"
	LibHeaders       = "headers"
	LibCookies       = "cookies"
	LibBody          = "body"
)

var (
	requestType  = LibType(LibRequest)
	responseType = LibType(LibResponse)
	nextType     = LibType(LibNext)
	// HandlerType is (req, res, next) => void.
	HandlerType = &Type{Kind: KFunc, Func: &Func{Params: []*Type{requestType, responseType, nextType}, Names: []string{"req", "res", "next"}, Result: Void}}
	// ErrorHandlerType is (err, req, res, next) => void.
	ErrorHandlerType = &Type{Kind: KFunc, Func: &Func{Params: []*Type{ErrorT, requestType, responseType, nextType}, Names: []string{"err", "req", "res", "next"}, Result: Void}}
)

// GopressLib is the library value recorded in Info.Lib.
type GopressLib struct {
	// Handlers maps each handler argument of a registration call to how it
	// is passed.
	Handlers map[syntax.Expr]*HandlerArg
}

// HandlerArg describes a handler passed to a route or use() call.
type HandlerArg struct {
	Error bool // an error handler: (err, req, res, next)
	// One of these is set.
	Arrow  *syntax.ArrowFunc
	Func   *FuncInfo // a top-level function
	Value  *Symbol   // a variable holding a function
	Lib    string    // a library handler such as gopress.json(); or "mount" for a router
	Params int       // parameters the function declares
}

var routeMethods = map[string]bool{
	"get": true, "post": true, "put": true, "patch": true, "delete": true,
	"options": true, "head": true, "all": true,
}

func (Gopress) Bind(c *Checker, imp *syntax.Import) bool {
	if imp.Source == "gonext" {
		// gonext pages and API routes take gopress's requests.
		if imp.Default != "" {
			c.errorf(imp.Pos, "GODE_BIND_003", "gonext has no default export; import its types, as import { Request } from \"gonext\"")
		}
		for _, name := range imp.Names {
			switch name {
			case "Request", "Response", "NextFunction", "Handler":
			default:
				c.errorf(imp.Pos, "GODE_BIND_003", "gonext has no export %q", name)
			}
		}
		return true
	}
	if imp.Source != "gopress" {
		return false
	}
	if c.Info.Lib == nil {
		c.Info.Lib = &GopressLib{Handlers: map[syntax.Expr]*HandlerArg{}}
	}
	if imp.Default != "" {
		c.Declare(&Symbol{Name: imp.Default, GoName: "gopress", Kind: SymLib, Type: LibType(LibFactory), Const: true})
	}
	for _, name := range imp.Names {
		switch name {
		case "Router":
			c.Declare(&Symbol{Name: name, GoName: "gopress.Router", Kind: SymLib, Type: LibType(LibRouterFactory), Const: true})
		case "Request", "Response", "NextFunction", "Handler", "ErrorHandler", "App", "RouteChain", "RouterLike":
			// types only
		default:
			c.errorf(imp.Pos, "GODE_BIND_003", "gopress has no export %q", name)
		}
	}
	return true
}

func (Gopress) TypeNamed(name string) (*Type, bool) {
	switch name {
	case "Request":
		return requestType, true
	case "Response":
		return responseType, true
	case "NextFunction":
		return nextType, true
	case "Handler":
		return HandlerType, true
	case "ErrorHandler":
		return ErrorHandlerType, true
	case "App":
		return LibType(LibApp), true
	case "Router", "RouterLike":
		return LibType(LibRouter), true
	}
	return nil, false
}

func (Gopress) Member(c *Checker, e *syntax.MemberExpr, recv *Type) (*Type, bool) {
	info := func(t *Type) (*Type, bool) {
		c.Info.Members[e] = &MemberInfo{Lib: recv.Lib + "." + e.Name}
		return t, true
	}
	switch recv.Lib {
	case LibRequest:
		switch e.Name {
		case "params":
			return info(LibType(LibParams))
		case "query":
			return info(LibType(LibQuery))
		case "headers":
			return info(LibType(LibHeaders))
		case "cookies":
			return info(LibType(LibCookies))
		case "body":
			return info(LibType(LibBody))
		case "method", "path":
			return info(String)
		}
	case LibParams:
		c.Info.Members[e] = &MemberInfo{Lib: "params.key"}
		return String, true
	case LibQuery, LibHeaders, LibCookies:
		// Missing keys are undefined, so lookups may be null.
		c.Info.Members[e] = &MemberInfo{Lib: recv.Lib + ".key"}
		return NullableOf(String), true
	case LibBody:
		c.Info.Members[e] = &MemberInfo{Lib: "body.key"}
		return Unknown, true
	}
	return nil, false
}

// Index types req.headers["x-api-key"] and similar lookups.
func (Gopress) Index(c *Checker, e *syntax.IndexExpr, recv *Type) (*Type, bool) {
	var t *Type
	switch recv.Lib {
	case LibParams:
		t = String
	case LibQuery, LibHeaders, LibCookies:
		t = NullableOf(String)
	case LibBody:
		t = Unknown
	default:
		return nil, false
	}
	c.want(e.Index, c.expr(e.Index, String), String)
	return t, true
}

func (g Gopress) Call(c *Checker, e *syntax.CallExpr, recv *Type, method string) (*Type, bool) {
	record := func(name string) {
		c.Info.Calls[e] = &CallInfo{Kind: CallLib, Builtin: name, Recv: recv}
	}
	nargs := func(min, max int) {
		if len(e.Args) < min || len(e.Args) > max {
			c.errorf(e.Pos, "GODE_TYPE_002", "%s takes %d to %d argument(s), got %d", method, min, max, len(e.Args))
		}
	}
	argAs := func(i int, t *Type) {
		if i < len(e.Args) {
			c.want(e.Args[i], c.expr(e.Args[i], t), t)
		}
	}
	switch recv.Lib {
	case LibFactory:
		switch method {
		case "":
			nargs(0, 0)
			record("gopress")
			return LibType(LibApp), true
		case "Router":
			nargs(0, 0)
			record("Router")
			return LibType(LibRouter), true
		case "json":
			nargs(0, 0)
			record("json")
			return LibType(LibHandler), true
		case "static":
			nargs(1, 1)
			argAs(0, String)
			record("static")
			return LibType(LibHandler), true
		}
	case LibRouterFactory:
		if method == "" {
			nargs(0, 0)
			record("Router")
			return LibType(LibRouter), true
		}
	case LibApp, LibRouter:
		switch {
		case routeMethods[method]:
			if len(e.Args) < 2 {
				c.errorf(e.Pos, "GODE_TYPE_002", "%s needs a path and at least one handler", method)
			}
			argAs(0, String)
			for _, a := range e.Args[min(1, len(e.Args)):] {
				g.handler(c, a, false)
			}
			record("route." + method)
			return recv, true
		case method == "use":
			if len(e.Args) == 0 {
				c.errorf(e.Pos, "GODE_TYPE_002", "use needs a handler")
			}
			start := 0
			if len(e.Args) > 0 && c.isStringArg(e.Args[0]) {
				argAs(0, String)
				start = 1
			}
			for _, a := range e.Args[start:] {
				g.handler(c, a, true)
			}
			record("use")
			return recv, true
		case method == "route":
			nargs(1, 1)
			argAs(0, String)
			record("route")
			return LibType(LibRoute), true
		case method == "listen":
			c.errorf(e.Pos, "GODE_SUBSET_001", "gode starts the server; remove app.listen and export the app: export default app")
			return Void, true
		}
	case LibRoute:
		if routeMethods[method] {
			if len(e.Args) == 0 {
				c.errorf(e.Pos, "GODE_TYPE_002", "%s needs a handler", method)
			}
			for _, a := range e.Args {
				g.handler(c, a, false)
			}
			record("chain." + method)
			return recv, true
		}
	case LibResponse:
		switch method {
		case "status", "sendStatus":
			nargs(1, 1)
			argAs(0, Number)
		case "type":
			nargs(1, 1)
			argAs(0, String)
		case "set", "cookie":
			nargs(2, 2)
			argAs(0, String)
			argAs(1, String)
		case "send":
			nargs(1, 1)
			if len(e.Args) == 1 {
				t := c.expr(e.Args[0], String)
				if !isPrintable(t) {
					c.errorf(e.Args[0].ExprPos(), "GODE_TYPE_002", "send needs a string; use res.json for objects")
				}
			}
		case "json":
			nargs(1, 1)
			if len(e.Args) == 1 {
				t := c.expr(e.Args[0], nil)
				if t.Kind == KVoid || t.Kind == KFunc || t.Kind == KLib {
					c.errorf(e.Args[0].ExprPos(), "GODE_TYPE_002", "res.json cannot send a %s", t)
				}
			}
		case "redirect":
			nargs(1, 2)
			if len(e.Args) == 2 {
				argAs(0, Number)
				argAs(1, String)
			} else {
				argAs(0, String)
			}
		default:
			return nil, false
		}
		record("res." + method)
		switch method {
		case "status", "type", "set", "cookie":
			return responseType, true
		}
		return Void, true
	case LibNext:
		if method == "" {
			nargs(0, 1)
			argAs(0, String)
			record("next")
			return Void, true
		}
	}
	return nil, false
}

// isStringArg reports whether a use() argument is a path.
func (c *Checker) isStringArg(e syntax.Expr) bool {
	switch e.(type) {
	case *syntax.StringLit, *syntax.TemplateLit:
		return true
	}
	if id, ok := e.(*syntax.Ident); ok {
		if sym := c.scope.lookup(id.Name); sym != nil && sym.Type.Kind == KString {
			return true
		}
	}
	return false
}

// handler checks a handler argument. Error handlers, with four parameters,
// are accepted only by use().
func (Gopress) handler(c *Checker, e syntax.Expr, inUse bool) {
	lib := c.Info.Lib.(*GopressLib)
	arg := &HandlerArg{}
	lib.Handlers[e] = arg
	checkArity := func(n int) {
		arg.Params = n
		if n == 4 {
			arg.Error = true
			if !inUse {
				c.errorf(e.ExprPos(), "GODE_TYPE_002", "error handlers (err, req, res, next) can only be passed to use()")
			}
		}
		if n > 4 {
			c.errorf(e.ExprPos(), "GODE_TYPE_002", "a handler takes at most 4 parameters")
		}
	}
	switch h := e.(type) {
	case *syntax.ArrowFunc:
		checkArity(len(h.Params))
		want := HandlerType
		if arg.Error {
			want = ErrorHandlerType
		}
		t := c.Arrow(h, want)
		if t.Func.Result.Kind != KVoid && t.Func.Result.Kind != KInvalid {
			c.errorf(h.Pos, "GODE_TYPE_002", "handlers return nothing; send the response with res")
		}
		arg.Arrow = h
		return
	case *syntax.Ident:
		sym := c.scope.lookup(h.Name)
		if sym == nil {
			c.errorf(h.Pos, "GODE_BIND_002", "unknown name %q", h.Name)
			return
		}
		c.useSymbol(h, sym)
		switch {
		case sym.Kind == SymLib && (sym.Type.Lib == LibRouter || sym.Type.Lib == LibApp):
			if !inUse {
				c.errorf(h.Pos, "GODE_TYPE_002", "routers can only be mounted with use()")
			}
			arg.Lib = "mount"
			c.Info.Types[h] = sym.Type
			return
		case sym.Kind == SymFunc:
			c.funcResult(sym.Func)
			arg.Func = sym.Func
			checkArity(len(sym.Func.Type.Params))
			c.handlerSignature(h, sym.Func.Type, arg.Error)
			if c.fn != nil {
				if c.fn.info != nil {
					c.fn.info.calls = append(c.fn.info.calls, sym.Func)
				}
			}
			c.Info.Types[h] = sym.Type
			return
		case sym.Type.Kind == KFunc:
			arg.Value = sym
			checkArity(len(sym.Type.Func.Params))
			c.handlerSignature(h, sym.Type.Func, arg.Error)
			c.Info.Types[h] = sym.Type
			return
		}
		c.errorf(h.Pos, "GODE_TYPE_002", "%s is not a handler", h.Name)
		return
	case *syntax.CallExpr:
		t := c.expr(h, nil)
		if t.Kind == KLib && t.Lib == LibHandler {
			arg.Lib = c.Info.Calls[h].Builtin
			return
		}
		if t.Kind == KLib && (t.Lib == LibRouter || t.Lib == LibApp) && inUse {
			arg.Lib = "mount"
			return
		}
	default:
		c.expr(e, nil)
	}
	c.errorf(e.ExprPos(), "GODE_SUBSET_001", "handlers must be arrow functions, function names or gopress middleware")
}

// handlerSignature checks that a function's parameters fit a handler.
func (c *Checker) handlerSignature(id *syntax.Ident, fn *Func, isError bool) {
	want := HandlerType.Func
	if isError {
		want = ErrorHandlerType.Func
	}
	for i, p := range fn.Params {
		if i < len(want.Params) && !Identical(p, want.Params[i]) && p.Kind != KInvalid {
			c.errorf(id.Pos, "GODE_TYPE_002", "%s cannot be a handler: parameter %d is %s, want %s", id.Name, i+1, p, want.Params[i])
		}
	}
	if fn.Result.Kind != KVoid && fn.Result.Kind != KInvalid {
		c.errorf(id.Pos, "GODE_TYPE_002", "%s cannot be a handler: handlers return nothing", id.Name)
	}
}

func (Gopress) TopLevel(c *Checker, stmt syntax.Stmt) bool {
	es, ok := stmt.(*syntax.ExprStmt)
	if !ok {
		return false
	}
	call, ok := es.X.(*syntax.CallExpr)
	if !ok {
		return false
	}
	c.expr(call, nil)
	if m, ok := call.Fn.(*syntax.MemberExpr); ok {
		if recv := c.Info.Types[m.X]; recv != nil && recv.Kind == KLib {
			return true // a route, a middleware
		}
	}
	if ci := c.Info.Calls[call]; ci == nil || ci.Kind != CallUser || ci.Func == nil {
		c.errorf(stmt.StmtPos(), "GODE_SUBSET_001", "top-level statements can set up routes or call a function of the program, such as initDb(); move this into a handler")
		return true
	}
	// Set-up code, as initDb(), run once when the app is built.
	c.Info.SetupCalls = append(c.Info.SetupCalls, call)
	return true
}

func (Gopress) Finish(c *Checker) {}

// setupStmt checks a top-level statement of a program that is not a
// gopress app: a call, as initDb(), run once when the program starts,
// after its module variables are set.
func (c *Checker) setupStmt(stmt syntax.Stmt) {
	es, ok := stmt.(*syntax.ExprStmt)
	call, isCall := func() (*syntax.CallExpr, bool) {
		if !ok {
			return nil, false
		}
		ce, ok := es.X.(*syntax.CallExpr)
		return ce, ok
	}()
	if !isCall {
		c.errorf(stmt.StmtPos(), "GODE_SUBSET_001", "top-level statements can only call functions, as initDb(); move this into a function")
		return
	}
	c.expr(call, nil)
	if ci := c.Info.Calls[call]; ci != nil && ci.Kind == CallUser && ci.Func != nil && ci.Func.Type.Async {
		c.errorf(stmt.StmtPos(), "GODE_SUBSET_001", "a top-level call cannot be async; make %s synchronous", ci.Func.Name)
		return
	}
	c.Info.SetupCalls = append(c.Info.SetupCalls, call)
}

// GopressApp reports the app a gopress program exports: the default export
// if any, else the first app it creates.
func GopressApp(files []*syntax.File, info *Info) *Symbol {
	var first *Symbol
	for _, f := range files {
		for _, s := range f.Stmts {
			v, ok := s.(*syntax.VarStmt)
			if !ok {
				continue
			}
			for _, sym := range info.Defs[v] {
				if sym.Kind != SymLib || sym.Type.Lib != LibApp {
					continue
				}
				if first == nil {
					first = sym
				}
				if f.DefaultExport == sym.Name {
					return sym
				}
			}
		}
	}
	return first
}
