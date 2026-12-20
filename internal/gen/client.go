package gen

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
)

// ClientSSR and ClientJS are the files, next to the generated Go, that hold
// the client components ("use client") bundled: for React to render them
// on the server, in the JavaScript runtime, and for the browser to hydrate
// them.
const (
	ClientSSR = "gode_client_ssr.js"
	ClientJS  = "gode_client.js"
)

// clientComponent writes the Go function of a client component: it renders
// it with React, inside the element the browser hydrates.
func (g *gen) clientComponent(fi *check.FuncInfo) {
	g.helper("godeIsland")
	g.line("%s {", g.signature(fi, fi.GoName))
	props, slots := `"null"`, ""
	slotsExpr := ""
	if len(fi.Params) > 0 {
		p := fi.Params[0]
		if st := check.NonNull(p.Type); st.Kind == check.KRecord && st.Elem.Kind == check.KUnknown {
			// A package's component, of any props: the call names those
			// given JSX.
			g.line("slots := \"\"")
			g.line("if %s != nil {", p.GoName)
			g.line("if s, ok := %s.Lookup(\"__godeSlots\"); ok {", p.GoName)
			g.line("slots, _ = s.(string)")
			g.line("%s.Delete(\"__godeSlots\")", p.GoName)
			g.line("}")
			g.line("}")
			slotsExpr = "slots"
		}
		props = g.jsonString(p.GoName, p.Type)
		if st := check.NonNull(p.Type); st.Kind == check.KStruct {
			var names []string
			for _, f := range st.Struct.Fields {
				if f.Action {
					// A server action: the browser makes the reference a
					// function.
					names = append(names, "!"+f.Name)
					continue
				}
				if check.IsHTML(check.NonNull(f.Type)) {
					// JSX given to it: server HTML it shows as is.
					names = append(names, f.Name)
				}
			}
			slots = strings.Join(names, ",")
		}
	}
	url, params := `""`, `""`
	if fi.Type.Async {
		// It reads the URL: it renders with the request's.
		g.use(GonextPkg)
		url, params = "gonext.URLOf(ctx)", "gonext.ParamsOf(ctx)"
	}
	if slotsExpr == "" {
		slotsExpr = strconv.Quote(slots)
	}
	g.line("return godeIsland(%d, %s, %s, %s, %s)", fi.Client-1, props, slotsExpr, url, params)
	g.line("}")
}

// jsonString is the Go expression of x, of type t, as JSON.
func (g *gen) jsonString(x string, t *check.Type) string {
	if enc := g.jsonBytes(x, t, 128); enc != "" {
		return "string(" + enc + ")"
	}
	g.helper("godeJSON")
	return fmt.Sprintf("godeJSON(%s)", x)
}

func init() {
	helperDefs["godeClientRef"] = helperDef{code: `// godeClientRef is a client component given to another as a value, as
// icon={Star}: its index, which the browser makes the component.
type godeClientRef struct {
	C int ` + "`json:\"__godeC\"`" + `
}
`}
	helperDefs["godeIsland"] = helperDef{imports: []string{"embed", "errors", "fmt", "html", "os", "runtime", "strconv", "sync", "sync/atomic", "github.com/dop251/goja"}, code: godeIslandSrc}
}

const godeIslandSrc = "//go:embed " + ClientSSR + " " + ClientJS + `
var godeClientFiles embed.FS

// godeClientJS is the script that hydrates the client components in the
// browser.
var godeClientJS = func() string {
	b, _ := godeClientFiles.ReadFile("` + ClientJS + `")
	return string(b)
}()

// godeIslands are the JavaScript runtimes that render client components
// with React, one render at a time each; rendering keeps no state, so
// renders run in parallel: as many as CPUs, up to 8, each made when
// renders at once first need it. Each holds React and the components, some
// megabytes; GODE_ISLAND_RUNTIMES sets how many.
var godeIslands = make(chan *goja.Runtime, godeIslandRuntimes)

var godeIslandsMade = make(chan struct{}, godeIslandRuntimes)

var godeIslandRuntimes = func() int {
	if v, err := strconv.Atoi(os.Getenv("GODE_ISLAND_RUNTIMES")); err == nil && v >= 1 {
		return v
	}
	return min(runtime.GOMAXPROCS(0), 8)
}()

// godeIsland renders client component i with props, as JSON, inside the
// element the browser hydrates. slots names the props that hold server
// HTML.
//
// React renders are pure, so a render is kept and given again for the
// same component, props and URL: unless it read the time or random numbers
// (Date, Math.random, performance.now, crypto), which make each different.
//
// url and params, the JSON of the route's dynamic params, are those of the
// request for a component reading them; else "".
func godeIsland(i int, props, slots, url, params string) (string, error) {
	var key string
	if len(props)+len(url)+len(params) <= godeIslandKeyMax {
		key = strconv.Itoa(i) + "\x00" + slots + "\x00" + url + "\x00" + params + "\x00" + props
		if out, ok := godeIslandCache.Load().Load(key); ok {
			return out.(string), nil
		}
	}
	out, pure, err := godeIslandRender(i, props, slots, url, params)
	if err == nil && pure && key != "" {
		c := godeIslandCache.Load()
		if godeIslandCached.Add(1) > godeIslandCacheMax {
			// Full: start again, rather than track the least used.
			c = new(sync.Map)
			godeIslandCache.Store(c)
			godeIslandCached.Store(1)
		}
		c.Store(key, out)
	}
	return out, err
}

const (
	godeIslandKeyMax   = 16 << 10
	godeIslandCacheMax = 4096
)

var (
	godeIslandCache  = func() *atomic.Pointer[sync.Map] { p := new(atomic.Pointer[sync.Map]); p.Store(new(sync.Map)); return p }()
	godeIslandCached atomic.Int64
)

func godeIslandRender(i int, props, slots, url, params string) (string, bool, error) {
	var vm *goja.Runtime
	select {
	case vm = <-godeIslands:
	case godeIslandsMade <- struct{}{}:
		var err error
		if vm, err = godeIslandStart(); err != nil {
			<-godeIslandsMade
			return "", false, err
		}
	}
	defer func() { godeIslands <- vm }()
	render, _ := goja.AssertFunction(vm.Get("__godeRender"))
	out, err := render(goja.Undefined(), vm.ToValue(i), vm.ToValue(props), vm.ToValue(slots), vm.ToValue(url), vm.ToValue(params))
	if err != nil {
		var ex *goja.Exception
		if errors.As(err, &ex) {
			return "", false, errors.New(ex.Value().String())
		}
		return "", false, err
	}
	pure := !vm.Get("__godeImpure").ToBoolean()
	if v := vm.Get("__godeProps"); v != nil && !goja.IsNull(v) && !goja.IsUndefined(v) {
		// Client components given as server HTML: by their props, in the
		// one tree the browser hydrates.
		props = v.String()
	}
	tag := "<gode-island data-c=\"" + strconv.Itoa(i) + "\" data-p=\"" + html.EscapeString(props) + "\""
	if slots != "" {
		tag += " data-s=\"" + slots + "\""
	}
	if params != "" && params != "{}" {
		// The browser does not know the routes: the params cross.
		tag += " data-r=\"" + html.EscapeString(params) + "\""
	}
	return tag + ">" + out.String() + "</gode-island>", pure, nil
}

func godeIslandStart() (*goja.Runtime, error) {
	src, err := godeClientFiles.ReadFile("` + ClientSSR + `")
	if err != nil {
		return nil, err
	}
	vm := goja.New()
	console := vm.NewObject()
	for _, name := range []string{"log", "info", "debug", "warn", "error"} {
		out := os.Stdout
		if name == "warn" || name == "error" {
			out = os.Stderr
		}
		console.Set(name, func(call goja.FunctionCall) goja.Value {
			parts := make([]any, len(call.Arguments))
			for i, a := range call.Arguments {
				parts[i] = a.String()
			}
			fmt.Fprintln(out, parts...)
			return goja.Undefined()
		})
	}
	vm.Set("console", console)
	if _, err := vm.RunScript("` + ClientSSR + `", string(src)); err != nil {
		return nil, fmt.Errorf("loading the client components: %w", err)
	}
	return vm, nil
}
`
