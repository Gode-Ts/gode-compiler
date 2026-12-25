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
	if fi.Type.Async {
		// React renders it after the function that gave it, as Next.js
		// does: with the lock that function holds let go, so that the
		// renders of requests at once run in parallel.
		g.line("return godeIslandIn(ctx, %d, %s, %s, %s, %s)", fi.Client-1, props, slotsExpr, url, params)
	} else {
		g.line("return godeIsland(%d, %s, %s, %s, %s)", fi.Client-1, props, slotsExpr, url, params)
	}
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
	helperDefs["godeIslandRef"] = helperDef{deps: []string{"godeIsland", "godeClientRef"}, imports: []string{"errors"}, code: `// godeIslandRef renders c, a component given as a value (a godeClientRef,
// as icon={Star} gives), with props, as JSON. A render that fails, or a
// value that is not a client component, panics, as React throws.
func godeIslandRef(c any, props string) string {
	r, ok := c.(godeClientRef)
	if !ok {
		panic(errors.New("gode: <Component /> of a value renders a client component, given as icon={Star}"))
	}
	out, err := godeIsland(r.C, props, "", "", "")
	if err != nil {
		panic(err)
	}
	return out
}
`}
	helperDefs["godeIsland"] = helperDef{deps: []string{"godeJSURL", "godeHeld"}, imports: []string{"context", "embed", "encoding/json", "errors", "fmt", "html", "os", "runtime", "strconv", "strings", "sync", "sync/atomic", "time", "crypto/sha256", "github.com/dop251/goja", GonextPkg}, code: godeIslandSrc}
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
	return godeIslandIn(nil, i, props, slots, url, params)
}

// godeIslandIn is godeIsland for code of ctx, which holds the lock of
// the program's state: a render lets go of it while React renders.
func godeIslandIn(ctx context.Context, i int, props, slots, url, params string) (string, error) {
	if url == "" {
		// A component rendered where the request is not at hand, as a
		// package's page function: the URL of the page or layout this
		// goroutine renders, for a component it renders reading it.
		if at, ok := godeIslandAts.Load(godeIslandGoroutine()); ok {
			url, params = at.(godeIslandAt).url, at.(godeIslandAt).params
		}
	}
	var key string
	if len(props)+len(url)+len(params) <= godeIslandKeyMax {
		key = strconv.Itoa(i) + "\x00" + slots + "\x00" + url + "\x00" + params + "\x00" + props
		if out, ok := godeIslandCache.Load().Load(key); ok {
			return out.(string), nil
		}
	}
	if msg, ok := godeIslandThrows.Load(i); ok && !strings.Contains(props, "<gode-island") {
		// It threw rendered alone before, as one reading the context of a
		// layout's provider: it is not rendered alone again, to throw
		// again. The element says so, and the recompose of the page
		// renders it in the tree of the layout's component holding it,
		// or alone if none holds it (renderDeferred).
		return godeIslandTag(i, props, slots, params) + " data-gode-defer=\"" + html.EscapeString(godeIslandDeferred(url, params)) + "\" data-gode-err=\"" + html.EscapeString(msg.(string)) + "\"></gode-island>", nil
	}
	if ctx != nil {
		godeWait(ctx)
	}
	out, pure, err := godeIslandRender(i, props, slots, url, params)
	if ctx != nil {
		godeResume(ctx)
	}
	var threw godeIslandThrew
	if errors.As(err, &threw) {
		godeIslandThrows.Store(i, threw.msg)
		// It threw rendered alone, as a component reading the context of
		// a provider around the server HTML it is in: a client component
		// holding it renders it again, in its tree. The element says the
		// error, which gonext reports if no component took it.
		// Of the same props it throws again: kept as a render is.
		out, err = godeIslandTag(i, props, slots, params)+" data-gode-err=\""+html.EscapeString(threw.msg)+"\"></gode-island>", nil
	}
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

// godeIslandTag is the start of the element of client component i, of
// the props given, without its end: that of a component rendered alone
// adds its HTML.
func godeIslandTag(i int, props, slots, params string) string {
	tag := "<gode-island data-c=\"" + strconv.Itoa(i) + "\" data-p=\"" + html.EscapeString(props) + "\""
	if slots != "" {
		tag += " data-s=\"" + slots + "\""
	}
	if params != "" && params != "{}" {
		// The browser does not know the routes: the params cross.
		tag += " data-r=\"" + html.EscapeString(params) + "\""
	}
	return tag
}

// godeIslandDeferred says the URL and params a component not rendered
// alone (godeIslandThrows) renders with, if no layout's holds it.
func godeIslandDeferred(url, params string) string {
	b, _ := json.Marshal(map[string]string{"u": url, "r": params})
	return string(b)
}

// godeIslandThrows holds, by component, the error of the last render of
// it alone that threw: one that rendered alone since is taken out.
var godeIslandThrows sync.Map

const (
	godeIslandKeyMax   = 16 << 10
	godeIslandCacheMax = 4096
)

var (
	godeIslandCache  = func() *atomic.Pointer[sync.Map] { p := new(atomic.Pointer[sync.Map]); p.Store(new(sync.Map)); return p }()
	godeIslandCached atomic.Int64
)

// godeJSProfile profiles, when GODE_JS_PROFILE names a file, the
// JavaScript of the renders of client components for ten seconds from
// the first one, as pprof's profile: go tool pprof FILE.
var godeJSProfile = sync.OnceFunc(func() {
	path := os.Getenv("GODE_JS_PROFILE")
	if path == "" {
		return
	}
	f, err := os.Create(path)
	if err != nil {
		return
	}
	if err := goja.StartProfile(f); err != nil {
		f.Close()
		return
	}
	go func() {
		time.Sleep(10 * time.Second)
		goja.StopProfile()
		f.Close()
	}()
})

func godeIslandRender(i int, props, slots, url, params string) (string, bool, error) {
	godeJSProfile()
	vm, err := godeIslandTake()
	if err != nil {
		return "", false, err
	}
	defer func() { godeIslands <- vm }()
	render, _ := goja.AssertFunction(vm.Get("__godeRender"))
	out, err := render(goja.Undefined(), vm.ToValue(i), vm.ToValue(props), vm.ToValue(slots), vm.ToValue(url), vm.ToValue(params))
	if err != nil {
		var ex *goja.Exception
		if errors.As(err, &ex) {
			return "", !vm.Get("__godeImpure").ToBoolean(), godeIslandThrew{ex.Value().String()}
		}
		return "", false, err
	}
	pure := !vm.Get("__godeImpure").ToBoolean()
	if v := vm.Get("__godeProps"); v != nil && !goja.IsNull(v) && !goja.IsUndefined(v) {
		// Client components given as server HTML: by their props, in the
		// one tree the browser hydrates.
		props = v.String()
	}
	return godeIslandTag(i, props, slots, params) + ">" + out.String() + "</gode-island>", pure, nil
}

// godeIslandRecompose renders again, in the page gonext composed, the
// client components of layouts whose children hold client components,
// with those children: one tree, as a provider of a layout gives its
// context to the page's components.
func godeIslandRecompose(body, url, params string) (string, error) {
	// The same page, of the same data, recomposes as it did: a render
	// that read neither the time nor random numbers is kept, by the hash
	// of what it was given.
	key := sha256.Sum256([]byte(body + "\x00" + url + "\x00" + params))
	if out, ok := godeRecomposeCache.Load().Load(key); ok {
		return out.(string), nil
	}
	out, pure, err := godeIslandRecomposed(body, url, params)
	if err == nil && pure {
		c := godeRecomposeCache.Load()
		if godeRecomposeCached.Add(int64(len(out))) > godeRecomposeCacheMax {
			// Full: start again, rather than track the least used.
			c = new(sync.Map)
			godeRecomposeCache.Store(c)
			godeRecomposeCached.Store(int64(len(out)))
		}
		c.Store(key, out)
	}
	return out, err
}

// godeRecomposeCacheMax is how many bytes of recomposed pages are kept.
const godeRecomposeCacheMax = 64 << 20

var (
	godeRecomposeCache  = func() *atomic.Pointer[sync.Map] { p := new(atomic.Pointer[sync.Map]); p.Store(new(sync.Map)); return p }()
	godeRecomposeCached atomic.Int64
)

func godeIslandRecomposed(body, url, params string) (string, bool, error) {
	godeJSProfile()
	vm, err := godeIslandTake()
	if err != nil {
		return "", false, err
	}
	defer func() { godeIslands <- vm }()
	recompose, _ := goja.AssertFunction(vm.Get("__godeRecompose"))
	out, err := recompose(goja.Undefined(), vm.ToValue(body), vm.ToValue(url), vm.ToValue(params))
	if err != nil {
		var ex *goja.Exception
		if errors.As(err, &ex) {
			return "", false, errors.New(ex.Value().String())
		}
		return "", false, err
	}
	// Components not rendered alone, for having thrown so, that rendered
	// alone now (renderDeferred): they are again.
	if ok := vm.Get("__godeAloneOK"); ok != nil {
		if o := ok.ToObject(vm); o != nil {
			for _, k := range o.Keys() {
				godeIslandThrows.Delete(int(o.Get(k).ToInteger()))
			}
		}
	}
	return out.String(), !vm.Get("__godeImpure").ToBoolean(), nil
}

var godeIslandHooked = func() bool {
	gonext.Recompose = godeIslandRecompose
	gonext.Enter = func(ctx context.Context) func() { return godeIslandEnter(gonext.URLOf(ctx), gonext.ParamsOf(ctx)) }
	return true
}()

// godeIslandThrew is what a component threw as React rendered it.
type godeIslandThrew struct{ msg string }

func (e godeIslandThrew) Error() string { return e.msg }

// godeIslandAts holds, for each goroutine rendering a page or layout,
// its URL and params.
var godeIslandAts sync.Map

type godeIslandAt struct{ url, params string }

// godeIslandEnter keeps url and params as the current goroutine's, for
// the components it renders, until the returned function is called.
func godeIslandEnter(url, params string) func() {
	id := godeIslandGoroutine()
	prev, had := godeIslandAts.Load(id)
	godeIslandAts.Store(id, godeIslandAt{url, params})
	return func() {
		if had {
			godeIslandAts.Store(id, prev)
		} else {
			godeIslandAts.Delete(id)
		}
	}
}

// godeIslandGoroutine is the current goroutine's id, from its stack
// header "goroutine 12 [running]:".
func godeIslandGoroutine() int64 {
	var buf [32]byte
	n := runtime.Stack(buf[:], false)
	var id int64
	for _, c := range buf[len("goroutine "):n] {
		if c < '0' || c > '9' {
			break
		}
		id = id*10 + int64(c-'0')
	}
	return id
}

// godeIslandTake is a runtime to render with: one that is free, or a
// new one while there are fewer than godeIslandRuntimes, or else the
// first to be freed. A free one is taken first, so that renders one at a
// time keep to one runtime, and the memory the collector scans, of the
// runtimes there are, to what renders at once need.
func godeIslandTake() (*goja.Runtime, error) {
	select {
	case vm := <-godeIslands:
		return vm, nil
	default:
	}
	select {
	case vm := <-godeIslands:
		return vm, nil
	case godeIslandsMade <- struct{}{}:
		vm, err := godeIslandStart()
		if err != nil {
			<-godeIslandsMade
			return nil, err
		}
		return vm, nil
	}
}

// godeIslandProgram is the client components' script, compiled once:
// each runtime runs it, sharing its code.
var godeIslandProgram = sync.OnceValues(func() (*goja.Program, error) {
	src, err := godeClientFiles.ReadFile("` + ClientSSR + `")
	if err != nil {
		return nil, err
	}
	return goja.Compile("` + ClientSSR + `", string(src), false)
})

func godeIslandStart() (*goja.Runtime, error) {
	prog, err := godeIslandProgram()
	if err != nil {
		return nil, fmt.Errorf("loading the client components: %w", err)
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
	if err := godeJSURLInstall(vm); err != nil {
		return nil, err
	}
	if _, err := vm.RunProgram(prog); err != nil {
		return nil, fmt.Errorf("loading the client components: %w", err)
	}
	return vm, nil
}
`
