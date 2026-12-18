package gen

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// GonextPkg is the runtime of Next.js apps.
const GonextPkg = "github.com/Gode-Ts/gonext"

// nextCall writes a call of the gonext runtime: the request the program
// reads by its handle.
func (g *gen) nextCall(e *syntax.CallExpr, name string) string {
	g.use(GonextPkg)
	if name == "__gonextSuspense" {
		if arrow, ok := e.Args[2].(*syntax.ArrowFunc); ok {
			g.capturesCtx[arrow] = true
		}
	}
	args := g.seq(len(e.Args), func(i int) string { return g.expr(e.Args[i]) })
	fn := strings.TrimPrefix(name, "__gonext")
	switch name {
	case "__gonextCtxHandle":
		return "gonext.HandleOf(" + g.fn.ctx + ")"
	case "__gonextActionRef":
		return g.actionRef(e)
	case "__gonextURL":
		fn = "URLPart"
	case "__gonextSuspense":
		// The boundary's content renders after the function around it has
		// returned, so without its lock: it takes the lock it needs.
		if arrow, ok := e.Args[2].(*syntax.ArrowFunc); ok {
			g.helper("godeHeld")
			ctx := g.fn.ctx
			parent := ctx
			if g.slotLoading {
				parent = "gonext.SuspenseContext(" + ctx + ")"
			}
			// Not the lock of the function around it, which has returned.
			lock := ctx + " := godeFree(" + parent + ")\n_ = " + ctx + "\n"
			if info := g.info.Arrows[arrow]; info != nil && (info.UsesModuleState || info.ReadsState) {
				lock = fmt.Sprintf("%s, godeDone := godeTake(%s, %t)\ndefer godeDone()\n", ctx, parent, info.UsesModuleState)
			}
			i := strings.Index(args[2], "{\n")
			args[2] = args[2][:i+2] + lock + args[2][i+2:]
		}
		if len(g.info.NPMModules) > 0 {
			// It renders in a goroutine of its own, which keeps to the
			// JavaScript runtime of the code around it, as a branch.
			g.helper("godeJS")
			i := strings.Index(args[2], "{\n")
			sig := strings.TrimSpace(args[2][:i])
			args[2] = "func(godeJSp int64) " + sig + " {\nreturn " + args[2][:i+2] + "defer godeJSBranch(godeJSp)()\n" + args[2][i+2:] + "\n}(godeJSParent())"
		}
	case "__gonextProps", "__gonextArg":
		// JSON read as the type expected of it.
		g.helper("godeJSONParse")
		t := g.typeOf(e)
		return g.checkErr("godeJSONParse["+g.goType(t)+"](gonext."+fn+"("+strings.Join(args, ", ")+"))", &check.Func{Result: t, Throws: true})
	}
	return "gonext." + fn + "(" + strings.Join(args, ", ") + ")"
}

// GonextRoute is a file of a Next.js app, as the compiler registers it
// with the runtime.
type GonextRoute struct {
	// Kind is layout, loading, page, notfound, route, middleware or css.
	Kind string
	// Path is the route, as /tasks/[id]; for a layout, its id.
	Path string
	// Method is the HTTP method of a route handler.
	Method string
	// Layouts are a page or slot branch's layout and loading ids, outermost first.
	Layouts []string
	// Func and Meta name the TypeScript functions that render it and
	// read its metadata; Meta may be empty.
	Func, Meta string
	// CSS is the stylesheet's content, for css.
	CSS string
	// Matchers are a middleware's config.matcher.
	Matchers []string
	// Layout and Name are, for a slot or an intercepting route, the
	// layout (its id) and the parallel route it fills; Names are the
	// parallel routes of a layout, for slots.
	Layout, Name string
	Names        []string
}

// gonextApp writes BuildGonextApp, which registers the app's files with
// the runtime.
func (g *gen) gonextApp(routes []GonextRoute) {
	g.use(GonextPkg)
	funcs := map[string]string{}
	for _, fi := range g.info.Funcs {
		funcs[fi.Name] = fi.GoName
	}
	ref := func(name string) string {
		if name == "" {
			return "nil"
		}
		goName, ok := funcs[name]
		if !ok {
			panic("gen: no function " + name)
		}
		return goName
	}
	layouts := func(ids []string) string {
		q := make([]string, len(ids))
		for i, id := range ids {
			q[i] = strconv.Quote(id)
		}
		return "[]string{" + strings.Join(q, ", ") + "}"
	}
	g.line("// BuildGonextApp registers the files of src/app.")
	g.line("func BuildGonextApp(app *gonext.App) {")
	for _, r := range routes {
		switch r.Kind {
		case "css":
			g.line("app.CSS(%s, %s)", strconv.Quote(r.Path), strconv.Quote(r.CSS))
		case "layout":
			g.line("app.Layout(%s, %s, %s)", strconv.Quote(r.Path), ref(r.Func), ref(r.Meta))
		case "loading":
			g.line("app.Loading(%s, %s)", strconv.Quote(r.Path), ref(r.Func))
		case "middleware":
			q := make([]string, len(r.Matchers))
			for i, m := range r.Matchers {
				q[i] = strconv.Quote(m)
			}
			g.line("app.Middleware([]string{%s}, %s)", strings.Join(q, ", "), ref(r.Func))
		case "page":
			g.line("app.Page(%s, %s, %s, %s)", strconv.Quote(r.Path), layouts(r.Layouts), ref(r.Func), ref(r.Meta))
		case "notfound":
			g.line("app.NotFound(%s, %s, %s)", layouts(r.Layouts), ref(r.Func), ref(r.Meta))
		case "slots":
			g.line("app.Slots(%s, %s)", strconv.Quote(r.Path), layouts(r.Names))
		case "slot", "intercept":
			method := "Slot"
			if r.Kind == "intercept" {
				method = "Intercept"
			}
			if len(r.Layouts) == 0 {
				g.line("app.%s(%q, %q, %q, %s)", method, r.Path, r.Layout, r.Name, ref(r.Func))
			} else {
				g.line("app.%sBranch(%q, %q, %q, %s, %s)", method, r.Path, r.Layout, r.Name, layouts(r.Layouts), ref(r.Func))
			}
		case "route":
			g.line("app.Route(%s, %s, %s)", strconv.Quote(r.Method), strconv.Quote(r.Path), ref(r.Func))
		default:
			panic(fmt.Sprintf("gen: unknown gonext file kind %q", r.Kind))
		}
	}
	if g.helpers["godeIsland"] {
		g.line("app.Client(godeClientJS)")
	}
	for _, fi := range check.ServerActions(g.info) {
		if w, ok := funcs["__gonextAction_"+fi.Name]; ok {
			g.line("app.Action(%s, %s)", strconv.Quote(fi.Name), w)
		}
	}
	g.line("}")
	g.line("")
}

// actionRef is the reference a client component gets to a server action:
// the JSON of {"id": name, "args": [bound...]}.
func (g *gen) actionRef(e *syntax.CallExpr) string {
	id := e.Args[0].(*syntax.StringLit).Value
	head := strconv.Quote(`{"id":` + strconv.Quote(id) + `,"args":[`)
	if len(e.Args) == 1 {
		return strconv.Quote(`{"id":` + strconv.Quote(id) + `,"args":[]}`)
	}
	parts := make([]string, len(e.Args)-1)
	for i, a := range e.Args[1:] {
		x := g.expr(a)
		if enc := g.jsonBytes(x, g.typeOf(a), 64); enc != "" {
			parts[i] = "string(" + enc + ")"
		} else {
			g.helper("godeJSON")
			parts[i] = "godeJSON(" + x + ")"
		}
	}
	return "(" + head + " + " + strings.Join(parts, ` + "," + `) + ` + "]}")`
}
