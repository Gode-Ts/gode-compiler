package gen

// The engines that render client components on the server, for
// godeIsland: goja, a JavaScript interpreter of Go, by default, or V8, by
// cgo, many times faster (Options.SSREngine). Each gives godeIslandVM, a
// runtime that renders one at a time, of render and recompose, and
// godeIslandStart, which makes one.

// V8Module and V8Version are the binding of V8 the generated Go of
// SSREngine "v8" imports: it builds with cgo, by a C++ compiler.
const (
	V8Module  = "rogchap.com/v8go"
	V8Version = "v0.9.0"
)

// helperAlternatives are helpers of which a program has one at most, as
// the engines: they declare the same names.
var helperAlternatives = [][]string{{"godeIslandGoja", "godeIslandV8"}}

func init() {
	helperDefs["godeIslandGoja"] = helperDef{deps: []string{"godeJSURL"}, imports: []string{"errors", "fmt", "os", "sync", "time", "github.com/dop251/goja"}, code: `
// godeIslandVM is a runtime of goja that renders client components.
type godeIslandVM struct {
	vm                    *goja.Runtime
	renderFn, recomposeFn goja.Callable
}

// render renders client component i with React: its HTML, the props it
// crosses with if a client component given it as server HTML changed
// them, and whether it read neither the time nor random numbers. What it
// threw is a godeIslandThrew.
func (r *godeIslandVM) render(i int, props, slots, url, params string) (string, string, bool, error) {
	vm := r.vm
	out, err := r.renderFn(goja.Undefined(), vm.ToValue(i), vm.ToValue(props), vm.ToValue(slots), vm.ToValue(url), vm.ToValue(params))
	if err != nil {
		var ex *goja.Exception
		if errors.As(err, &ex) {
			return "", "", !vm.Get("__godeImpure").ToBoolean(), godeIslandThrew{ex.Value().String()}
		}
		return "", "", false, err
	}
	given := ""
	if v := vm.Get("__godeProps"); v != nil && !goja.IsNull(v) && !goja.IsUndefined(v) {
		given = v.String()
	}
	return out.String(), given, !vm.Get("__godeImpure").ToBoolean(), nil
}

// recompose renders again the client components of layouts in body,
// with those of the page they hold: the page, whether it read neither the
// time nor random numbers, and the components, of those not rendered
// alone (godeIslandThrows), that rendered alone.
func (r *godeIslandVM) recompose(body, url, params string) (string, bool, []int, error) {
	vm := r.vm
	out, err := r.recomposeFn(goja.Undefined(), vm.ToValue(body), vm.ToValue(url), vm.ToValue(params))
	if err != nil {
		var ex *goja.Exception
		if errors.As(err, &ex) {
			return "", false, nil, errors.New(ex.Value().String())
		}
		return "", false, nil, err
	}
	var alone []int
	if ok := vm.Get("__godeAloneOK"); ok != nil {
		if o := ok.ToObject(vm); o != nil {
			for _, k := range o.Keys() {
				alone = append(alone, int(o.Get(k).ToInteger()))
			}
		}
	}
	return out.String(), !vm.Get("__godeImpure").ToBoolean(), alone, nil
}

// godeIslandProfile profiles, when GODE_JS_PROFILE names a file, the
// JavaScript of the renders of client components for ten seconds from
// the first one, as pprof's profile: go tool pprof FILE.
var godeIslandProfile = sync.OnceFunc(func() {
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

// godeIslandProgram is the client components' script, compiled once:
// each runtime runs it, sharing its code.
var godeIslandProgram = sync.OnceValues(func() (*goja.Program, error) {
	src, err := godeClientFiles.ReadFile("` + ClientSSR + `")
	if err != nil {
		return nil, err
	}
	return goja.Compile("` + ClientSSR + `", string(src), false)
})

func godeIslandStart() (*godeIslandVM, error) {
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
	render, _ := goja.AssertFunction(vm.Get("__godeRender"))
	recompose, _ := goja.AssertFunction(vm.Get("__godeRecompose"))
	return &godeIslandVM{vm, render, recompose}, nil
}
`}

	helperDefs["godeIslandV8"] = helperDef{deps: []string{"godeURLParts", "godeJSIntlShim"}, imports: []string{"encoding/json", "errors", "fmt", "os", V8Module}, code: `
// godeIslandVM is an isolate of V8 that renders client components: V8
// compiles the JavaScript goja interprets, and renders many times faster.
// An isolate renders one at a time, from any goroutine.
type godeIslandVM struct {
	iso    *v8go.Isolate
	global *v8go.ObjectTemplate
	script *v8go.UnboundScript
	godeIslandV8Context
	// held are the values the program made for a render, as the
	// arguments of its functions JavaScript calls: let go of after it.
	held []*v8go.Value
}

// godeIslandV8Context is a context of the isolate, of React and the
// client components loaded, and its functions.
type godeIslandV8Context struct {
	ctx                              *v8go.Context
	renderFn, recomposeFn, typeError *v8go.Function
}

// godeIslandV8Kept is how many values V8 may keep for the program in a
// context before it is made again: those not let go of, as the arguments
// of a function a script kept.
const godeIslandV8Kept = 4096

func (r *godeIslandVM) render(i int, props, slots, url, params string) (string, string, bool, error) {
	defer r.done()
	out, err := r.renderFn.Call(v8go.Undefined(r.iso), r.value(int32(i)), r.value(props), r.value(slots), r.value(url), r.value(params))
	if err != nil {
		var ex *v8go.JSError
		if errors.As(err, &ex) {
			return "", "", !r.global1("__godeImpure").Boolean(), godeIslandThrew{ex.Message}
		}
		return "", "", false, err
	}
	r.held = append(r.held, out)
	given := ""
	if v := r.global1("__godeProps"); !v.IsNullOrUndefined() {
		given = v.String()
	}
	return out.String(), given, !r.global1("__godeImpure").Boolean(), nil
}

func (r *godeIslandVM) recompose(body, url, params string) (string, bool, []int, error) {
	defer r.done()
	out, err := r.recomposeFn.Call(v8go.Undefined(r.iso), r.value(body), r.value(url), r.value(params))
	if err != nil {
		var ex *v8go.JSError
		if errors.As(err, &ex) {
			return "", false, nil, errors.New(ex.Message)
		}
		return "", false, nil, err
	}
	r.held = append(r.held, out)
	var alone []int
	if v := r.global1("__godeAloneOK"); !v.IsNullOrUndefined() {
		if s, err := v8go.JSONStringify(r.ctx, v); err == nil {
			json.Unmarshal([]byte(s), &alone)
		}
	}
	return out.String(), !r.global1("__godeImpure").Boolean(), alone, nil
}

// global1 is the global name of the context, held for the render.
func (r *godeIslandVM) global1(name string) *v8go.Value {
	g := r.ctx.Global()
	r.held = append(r.held, g.Value)
	v, err := g.Get(name)
	if err != nil {
		return v8go.Undefined(r.iso)
	}
	r.held = append(r.held, v)
	return v
}

// value is x in V8, held for the render.
func (r *godeIslandVM) value(x any) *v8go.Value {
	v, err := v8go.NewValue(r.iso, x)
	if err != nil {
		return v8go.Undefined(r.iso)
	}
	r.held = append(r.held, v)
	return v
}

// args are the arguments of a function of the program JavaScript calls,
// held for the render, as its this.
func (r *godeIslandVM) args(info *v8go.FunctionCallbackInfo) []*v8go.Value {
	args := info.Args()
	r.held = append(r.held, args...)
	if this := info.This(); this != nil {
		r.held = append(r.held, this.Value)
	}
	return args
}

// done lets go of the values of a render, and makes the context again if
// V8 keeps too many others for the program.
func (r *godeIslandVM) done() {
	for _, v := range r.held {
		v.Release()
	}
	clear(r.held)
	r.held = r.held[:0]
	if r.ctx.RetainedValueCount() > godeIslandV8Kept {
		if c, err := r.load(); err == nil {
			old := r.ctx
			r.godeIslandV8Context = c
			old.Close()
		}
	}
}

func godeIslandProfile() {}

func godeIslandStart() (*godeIslandVM, error) {
	src, err := godeClientFiles.ReadFile("` + ClientSSR + `")
	if err != nil {
		return nil, fmt.Errorf("loading the client components: %w", err)
	}
	r := &godeIslandVM{iso: v8go.NewIsolate()}
	if r.script, err = r.iso.CompileUnboundScript(string(src), "` + ClientSSR + `", v8go.CompileOptions{}); err != nil {
		r.iso.Dispose()
		return nil, fmt.Errorf("loading the client components: %w", err)
	}
	r.global = r.globals()
	if r.godeIslandV8Context, err = r.load(); err != nil {
		r.iso.Dispose()
		return nil, err
	}
	return r, nil
}

// load makes a context of the isolate: the program's URL and Intl, as
// goja's runtimes have them, then React and the client components.
func (r *godeIslandVM) load() (godeIslandV8Context, error) {
	ctx := v8go.NewContext(r.iso, r.global)
	fail := func(err error) (godeIslandV8Context, error) {
		ctx.Close()
		return godeIslandV8Context{}, fmt.Errorf("loading the client components: %w", err)
	}
	// What goja's runtimes have not, V8's has not either: its own Intl,
	// of the ICU it was built with, formats some numbers otherwise than
	// the browser (the program's formats as Node); FinalizationRegistry
	// and WeakRef need an event loop to let go of what they hold, which
	// the isolate has not (react-aria's useId registers each render's).
	for _, s := range [...]struct{ name, src string }{{"gode_v8.js", "delete globalThis.Intl; delete globalThis.FinalizationRegistry; delete globalThis.WeakRef;"}, {"gode_url.js", godeJSURLShim}, {"gode_intl.js", godeJSIntlShim}} {
		v, err := ctx.RunScript(s.src, s.name)
		if err != nil {
			return fail(err)
		}
		v.Release()
	}
	v, err := r.script.Run(ctx)
	if err != nil {
		return fail(err)
	}
	v.Release()
	g := ctx.Global()
	defer g.Release()
	fn := func(name string) (*v8go.Function, error) {
		v, err := g.Get(name)
		if err != nil {
			return nil, err
		}
		return v.AsFunction()
	}
	c := godeIslandV8Context{ctx: ctx}
	if c.renderFn, err = fn("__godeRender"); err != nil {
		return fail(err)
	}
	if c.recomposeFn, err = fn("__godeRecompose"); err != nil {
		return fail(err)
	}
	if c.typeError, err = fn("TypeError"); err != nil {
		return fail(err)
	}
	return c, nil
}

// globals are the functions of the program the isolate's contexts have:
// console, and those of the URL and Intl of godeJSURLShim and
// godeJSIntlShim.
func (r *godeIslandVM) globals() *v8go.ObjectTemplate {
	iso := r.iso
	global := v8go.NewObjectTemplate(iso)
	console := v8go.NewObjectTemplate(iso)
	for _, name := range []string{"log", "info", "debug", "warn", "error"} {
		out := os.Stdout
		if name == "warn" || name == "error" {
			out = os.Stderr
		}
		console.Set(name, v8go.NewFunctionTemplate(iso, func(info *v8go.FunctionCallbackInfo) *v8go.Value {
			args := r.args(info)
			parts := make([]any, len(args))
			for i, a := range args {
				parts[i] = a.String()
			}
			fmt.Fprintln(out, parts...)
			return nil
		}))
	}
	global.Set("console", console)
	global.Set("__godeURLParse", v8go.NewFunctionTemplate(iso, func(info *v8go.FunctionCallbackInfo) *v8go.Value {
		args := r.args(info)
		input, base := "", ""
		if len(args) > 0 {
			input = args[0].String()
		}
		hasBase := len(args) > 1 && !args[1].IsNullOrUndefined()
		if hasBase {
			base = args[1].String()
		}
		u, err := godeURLParts(input, base, hasBase)
		if err != nil {
			msg := r.value("Invalid URL: " + input)
			e, err := r.typeError.NewInstance(msg)
			if err != nil {
				return iso.ThrowException(msg)
			}
			r.held = append(r.held, e.Value)
			return iso.ThrowException(e.Value)
		}
		b, _ := json.Marshal(u)
		v, err := v8go.JSONParse(info.Context(), string(b))
		if err != nil {
			return nil
		}
		r.held = append(r.held, v)
		return v
	}))
	global.Set("__godeTimeZone", godeJSZone())
	global.Set("__godeZoneOffset", v8go.NewFunctionTemplate(iso, func(info *v8go.FunctionCallbackInfo) *v8go.Value {
		args := r.args(info)
		if len(args) < 2 {
			return r.value(0.0)
		}
		return r.value(godeJSZoneOffset(args[0].Number(), args[1].String()))
	}))
	// Numbers as the program's own toLocaleString writes them, of the
	// locales of Node's ICU.
	global.Set("__godeNumFormat", v8go.NewFunctionTemplate(iso, func(info *v8go.FunctionCallbackInfo) *v8go.Value {
		args := r.args(info)
		if len(args) < 10 {
			return r.value("")
		}
		var locales []string
		if s, err := v8go.JSONStringify(info.Context(), args[1]); err == nil {
			json.Unmarshal([]byte(s), &locales)
		}
		n := func(k int) int { return int(args[k].Int32()) }
		return r.value(godeNumFormat(args[0].Number(), locales, godeNumOpts{Style: args[2].String(), Currency: args[3].String(), MinFD: n(4), MaxFD: n(5), MinInt: n(6), MinSig: n(7), MaxSig: n(8), Grouping: n(9)}))
	}))
	return global
}
`}
}
