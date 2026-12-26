package gen

import (
	"sort"
	"strings"
)

// helperDef is Go source the generated file includes when it is used.
type helperDef struct {
	imports []string
	deps    []string
	code    string
}

func (g *gen) helper(name string) {
	if _, ok := helperDefs[name]; !ok {
		panic("gen: unknown helper " + name)
	}
	g.helpers[name] = true
}

// helperSource returns the used helpers, with their dependencies, and adds
// their imports.
func (g *gen) helperSource() string {
	var visit func(string)
	visit = func(name string) {
		for _, dep := range helperDefs[name].deps {
			if !g.helpers[dep] {
				g.helpers[dep] = true
				visit(dep)
			}
		}
	}
	for name := range g.helpers {
		visit(name)
	}
	if g.helpers["godeIsland"] {
		// The engine that renders client components on the server.
		engine := "godeIslandGoja"
		if g.ssrEngine == "v8" {
			engine = "godeIslandV8"
		}
		g.helpers[engine] = true
		visit(engine)
	}
	if g.helpers["godeDate"] && g.helpers["godeJS"] && !g.helpers["godeJSDate"] {
		// A Date passed as unknown to a package crosses as a Date.
		g.helpers["godeJSDate"] = true
	}
	names := make([]string, 0, len(g.helpers))
	for name := range g.helpers {
		names = append(names, name)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, name := range names {
		def := helperDefs[name]
		for _, imp := range def.imports {
			g.use(imp)
		}
		b.WriteString("\n")
		b.WriteString(strings.TrimSpace(def.code))
		b.WriteString("\n")
	}
	for _, code := range g.unionCode {
		b.WriteString(code)
	}
	return b.String()
}

var helperDefs = map[string]helperDef{
	"godeMu": {imports: []string{"sync"}, code: `
// godeMu serializes functions that touch module state, which JavaScript
// never runs concurrently; those that only read a database run together.
var godeMu sync.RWMutex`},

	"godeHeld": {deps: []string{"godeMu"}, imports: []string{"context", "sync", "sync/atomic"}, code: `
// godeHeld is godeMu as an async function that touches module state holds
// it. An await that waits (a timer, the branches of Promise.all) lets go of
// it, as JavaScript runs other code while a function awaits, and takes it
// again before going on. The branches running in parallel count: it is let
// go once all of them wait.
type godeHeld struct {
	mu     sync.Mutex
	write  bool
	locked bool
	done   bool
	active int
	// handoff is closed when a function godeDetach started first waits
	// or returns: the lock it borrowed goes back to its caller, held.
	handoff chan struct{}
	// g is the goroutine that last took the lock for writing, or went on
	// with it, when the program knows goroutines (godeCurG).
	g uintptr
}

type godeHeldKey struct{}

// godeCurG, set by gode_goroutine.go where the program has it, is
// the running goroutine. A wait whose context does not carry the lock
// (a synchronous function's call of an async one: Go gives it no
// context) lets go of the lock the goroutine holds for writing.
var godeCurG func() uintptr

// godeWriter is the lock as code holding it for writing holds it.
var godeWriter atomic.Pointer[godeHeld]

// own records that h holds godeMu for writing, in this goroutine.
func (h *godeHeld) own() {
	if godeCurG != nil {
		h.g = godeCurG()
		godeWriter.Store(h)
	}
}

// godeAlsSwitch, of a program with an AsyncLocalStorage, makes the frame
// of ctx the current one as code takes godeMu for writing; nil lets go.
var godeAlsSwitch func(context.Context)

// godeAlsKeep is ctx with the current frame, for code that runs later in
// it, as a timer's callback.
var godeAlsKeep func(context.Context) context.Context

// godeTake takes godeMu for an async function; ctx carries it to the
// function's awaits. done lets go of it when the function returns.
func godeTake(ctx context.Context, write bool) (context.Context, func()) {
	h := &godeHeld{write: write, locked: true, active: 1}
	if write {
		godeMu.Lock()
		h.own()
		if godeAlsSwitch != nil {
			godeAlsSwitch(ctx)
		}
	} else {
		godeMu.RLock()
	}
	return context.WithValue(ctx, godeHeldKey{}, h), func() {
		h.mu.Lock()
		if h.locked {
			if h.write && godeAlsSwitch != nil {
				godeAlsSwitch(nil)
			}
			h.unlock()
		}
		h.done = true
		h.mu.Unlock()
	}
}

// godeFree is ctx without the lock of the code around it, for code that
// runs on its own after it (a <Suspense> boundary's content).
func godeFree(ctx context.Context) context.Context {
	if ctx.Value(godeHeldKey{}) == nil {
		return ctx
	}
	return context.WithValue(ctx, godeHeldKey{}, (*godeHeld)(nil))
}

// release lets go of the lock: back to the caller of a function
// godeDetach started, or unlocked.
func (h *godeHeld) release() {
	if h.handoff != nil {
		close(h.handoff)
		h.handoff = nil
		h.locked = false
		return
	}
	h.unlock()
}

func (h *godeHeld) unlock() {
	if h.write {
		if godeCurG != nil {
			godeWriter.CompareAndSwap(h, nil)
			h.g = 0
		}
		godeMu.Unlock()
	} else {
		godeMu.RUnlock()
	}
	h.locked = false
}

func godeHeldOf(ctx context.Context) *godeHeld {
	h, _ := ctx.Value(godeHeldKey{}).(*godeHeld)
	return h
}

// godeWait is called when code holding the lock starts to wait.
func godeWait(ctx context.Context) {
	h := godeHeldOf(ctx)
	if h == nil {
		return
	}
	h.mu.Lock()
	if !h.done {
		h.active--
		if h.active == 0 && h.locked {
			if h.write && h.handoff == nil && godeAlsSwitch != nil {
				godeAlsSwitch(nil)
			}
			h.release()
		}
	}
	h.mu.Unlock()
}

// godeResume takes the lock again after a wait.
func godeResume(ctx context.Context) {
	h := godeHeldOf(ctx)
	if h == nil {
		return
	}
	h.mu.Lock()
	if !h.done {
		if !h.locked {
			if h.write {
				godeMu.Lock()
			} else {
				godeMu.RLock()
			}
			h.locked = true
		}
		if h.write {
			// This goroutine goes on with it.
			h.own()
		}
		if h.write && godeAlsSwitch != nil {
			godeAlsSwitch(ctx)
		}
		h.active++
	}
	h.mu.Unlock()
}

// godeBranches counts n branches about to start in parallel.
func godeBranches(ctx context.Context, n int) {
	h := godeHeldOf(ctx)
	if h == nil {
		return
	}
	h.mu.Lock()
	if !h.done {
		h.active += n
	}
	h.mu.Unlock()
}

// godeAwait waits for f, the branches of a Promise.all, letting go of the
// lock while it waits.
func godeAwait(ctx context.Context, f func() error) error {
	godeWait(ctx)
	defer godeResume(ctx)
	return f()
}`},

	"godeYield": {deps: []string{"godeHeld"}, imports: []string{"context"}, code: `
// godeYield lets go of the lock while code waits on something outside
// the program (a database, a request), as an await does, and gives what
// takes it again. Code whose context does not carry the lock, a
// synchronous function's call of an async one, waits with the lock this
// goroutine holds for writing, if it holds it: the current frame of an
// AsyncLocalStorage goes on after the wait.
func godeYield(ctx context.Context) func() {
	if ctx.Value(godeHeldKey{}) == nil && godeCurG != nil {
		if h := godeWriter.Load(); h != nil {
			g := godeCurG()
			h.mu.Lock()
			mine := h.locked && !h.done && h.g == g
			h.mu.Unlock()
			if mine {
				ctx = context.WithValue(ctx, godeHeldKey{}, h)
				if godeAlsKeep != nil {
					ctx = godeAlsKeep(ctx)
				}
			}
		}
	}
	godeWait(ctx)
	return func() { godeResume(ctx) }
}`},

	"godeLookup": {code: `
// godeLookup reads a request map; a missing key is undefined.
func godeLookup(m map[string]string, key string) *string {
	if v, ok := m[key]; ok {
		return &v
	}
	return nil
}`},

	"godeAppendNum": {imports: []string{"math", "strconv"}, code: `
// godeAppendNum appends a number as JSON.stringify writes it.
func godeAppendNum(b []byte, v float64) []byte {
	switch {
	case math.IsNaN(v) || math.IsInf(v, 0):
		return append(b, "null"...)
	case v == 0:
		return append(b, '0')
	case v == math.Trunc(v) && math.Abs(v) < 1e21:
		return strconv.AppendFloat(b, v, 'f', -1, 64)
	}
	if abs := math.Abs(v); abs >= 1e21 || abs < 1e-6 {
		start := len(b)
		b = strconv.AppendFloat(b, v, 'e', -1, 64)
		// Go writes e+06 and e-07; JavaScript writes e+6 and e-7.
		for i := start; i < len(b); i++ {
			if b[i] == 'e' {
				j := i + 2
				k := j
				for k < len(b)-1 && b[k] == '0' {
					k++
				}
				return append(b[:j], b[k:]...)
			}
		}
		return b
	}
	return strconv.AppendFloat(b, v, 'f', -1, 64)
}`},

	"godeAppendStr": {imports: []string{"unicode/utf8"}, code: `
// godeAppendStr appends a JSON string as JSON.stringify writes it: only
// quotes, backslashes and control characters are escaped.
func godeAppendStr(b []byte, s string) []byte {
	b = append(b, '"')
	start := 0
	for i := 0; i < len(s); {
		c := s[i]
		if c >= 0x20 && c != '"' && c != '\\' {
			if c < utf8.RuneSelf {
				i++
				continue
			}
			r, size := utf8.DecodeRuneInString(s[i:])
			if r == utf8.RuneError && size == 1 {
				b = append(b, s[start:i]...)
				b = append(b, "\\ufffd"...)
				i++
				start = i
				continue
			}
			i += size
			continue
		}
		b = append(b, s[start:i]...)
		switch c {
		case '"':
			b = append(b, '\\', '"')
		case '\\':
			b = append(b, '\\', '\\')
		case '\n':
			b = append(b, '\\', 'n')
		case '\r':
			b = append(b, '\\', 'r')
		case '\t':
			b = append(b, '\\', 't')
		case '\b':
			b = append(b, '\\', 'b')
		case '\f':
			b = append(b, '\\', 'f')
		default:
			const hex = "0123456789abcdef"
			b = append(b, '\\', 'u', '0', '0', hex[c>>4], hex[c&0xf])
		}
		i++
		start = i
	}
	b = append(b, s[start:]...)
	return append(b, '"')
}`},

	"godeBuilderHint": {imports: []string{"strings", "sync/atomic"}, code: `
// godeBuilderString returns the built string and records its size, so the
// next builder at the same place starts with enough room.
func godeBuilderString(b *strings.Builder, hint *atomic.Int64) string {
	if n := int64(b.Len()); n > hint.Load() && n <= 1<<20 {
		hint.Store(n)
	}
	return b.String()
}`},

	"godeJS": {deps: []string{"godeRecord", "godeJSURL"}, imports: []string{"context", "crypto/rand", "embed", "encoding/json", "errors", "fmt", "os", "runtime", "strconv", "strings", "sync", "sync/atomic", "github.com/dop251/goja"}, code: `
//go:embed gode_npm_bundle.js
var godeJSFiles embed.FS

// godeJSRT is a JavaScript runtime that runs the npm packages the program
// imports. It starts on first use and runs one call at a time, as Node runs
// one JavaScript thread. There are as many as CPUs, up to 8, so requests
// call packages in parallel, each package loaded in each runtime;
// GODE_JS_RUNTIMES sets how many (1 runs them as Node does). Each runtime
// runs the program's top-level calls to packages when it starts, so each
// has the settings they leave. A goroutine keeps to one runtime, and the
// branches it starts (Promise.all) to its; an object a package returns
// stays in the runtime that made it, and calls on it run there.
type godeJSRT struct {
	sync.Mutex
	id        int
	started   bool
	err       error
	vm        *goja.Runtime
	modules   *goja.Object
	parse     goja.Callable
	stringify goja.Callable
	funcs     map[string]godeJSFunc
	// callbacks counts the Go callbacks running inside JavaScript, all on
	// the goroutine owner, which holds the runtime. ownerSet tells whether
	// owner was found during the current hold: finding it costs a stack
	// trace, so only holds that run callbacks do.
	callbacks atomic.Int32
	owner     atomic.Int64
	ownerSet  bool
	// ctx is the context of the async call to a package that runs, which
	// the async callbacks it is given run in.
	ctx context.Context
	// timer runs the next of the package's timers, as setTimeout set
	// them, telling whether there was one.
	timer goja.Callable
}

// godeJSWithCtx makes ctx the context of the async callbacks made until
// the function it returns is called.
func godeJSWithCtx(godeJS *godeJSRT, ctx context.Context) func() {
	saved := godeJS.ctx
	godeJS.ctx = ctx
	return func() { godeJS.ctx = saved }
}

// godeJSCallbackCtx is the context an async callback made now runs in.
func godeJSCallbackCtx(godeJS *godeJSRT) context.Context {
	if godeJS.ctx != nil {
		return godeJS.ctx
	}
	return context.Background()
}

var godeJSPool = func() []*godeJSRT {
	n := min(runtime.GOMAXPROCS(0), 8)
	if v, err := strconv.Atoi(os.Getenv("GODE_JS_RUNTIMES")); err == nil && v >= 1 {
		n = v
	}
	pool := make([]*godeJSRT, n)
	for i := range pool {
		pool[i] = &godeJSRT{id: i}
	}
	return pool
}()

// godeJSInCallback counts the Go callbacks running inside any runtime.
var godeJSInCallback atomic.Int32

// godeJSLock takes a runtime for a call: pin's when the call works on an
// object of it, else a free one. unlock is false when the goroutine holds
// the runtime already, in a Go callback JavaScript called.
func godeJSLock(pin *godeJSRT) (rt *godeJSRT, unlock bool) {
	if godeJSInCallback.Load() > 0 {
		if held := godeJSOwned(); held != nil && (pin == nil || pin == held) {
			return held, false
		}
	}
	if pin == nil {
		// Each goroutine (a request) keeps to one runtime, and the
		// branches it starts to its, so the objects they make can meet in
		// their calls.
		pin = godeJSPool[0]
		if len(godeJSPool) > 1 {
			pin = godeJSHome(godeGoroutine())
		}
	}
	pin.Lock()
	pin.ownerSet = false
	return pin, true
}

// godeJSBranches maps a goroutine a branch of Promise.all runs in to the
// runtime of the goroutine that started it.
var godeJSBranches sync.Map

// godeJSHome is the runtime of goroutine id.
func godeJSHome(id int64) *godeJSRT {
	if rt, ok := godeJSBranches.Load(id); ok {
		return rt.(*godeJSRT)
	}
	return godeJSPool[id%int64(len(godeJSPool))]
}

// godeJSParent is the goroutine starting branches, for godeJSBranch; -1
// with one runtime.
func godeJSParent() int64 {
	if len(godeJSPool) == 1 {
		return -1
	}
	return godeGoroutine()
}

// godeJSBranch keeps the goroutine of a branch, until done is called, to
// the runtime of parent, the goroutine that started it.
func godeJSBranch(parent int64) (done func()) {
	if parent < 0 {
		return func() {}
	}
	id := godeGoroutine()
	if id == parent {
		// Run in place, as a boundary outside a page.
		return func() {}
	}
	godeJSBranches.Store(id, godeJSHome(parent))
	return func() { godeJSBranches.Delete(id) }
}

// godeJSSetups are the program's top-level calls to packages, as
// configure({ ... }), which each runtime runs, in order, when it starts.
var godeJSSetups []func(*godeJSRT) error

// godeJSSetup runs a top-level call to a package now, as Node runs it, in
// this goroutine's runtime and in those started; the others run it when
// they start. An error is thrown at load, as Node throws it.
func godeJSSetup(setup func(*godeJSRT) error) {
	godeJSSetups = append(godeJSSetups, setup)
	home := godeJSHome(godeGoroutine())
	for _, rt := range godeJSPool {
		rt.Lock()
		var err error
		switch {
		case rt.started:
			if err = rt.err; err == nil {
				err = setup(rt)
			}
		case rt == home:
			// Starting runs the setups, this one too.
			err = godeJSStart(rt)
		}
		rt.Unlock()
		if err != nil {
			panic(err)
		}
	}
}

// godeJSOwned is the runtime the current goroutine holds while a Go
// callback runs in it, or nil.
func godeJSOwned() *godeJSRT {
	id := godeGoroutine()
	for _, rt := range godeJSPool {
		if rt.callbacks.Load() > 0 && rt.owner.Load() == id {
			return rt
		}
	}
	return nil
}

// godeJSPin is the runtime of the first of the arguments that is an npm
// object, or nil.
func godeJSPin(args ...any) *godeJSRT {
	for _, a := range args {
		if o, ok := a.(*godeJSObject); ok && o != nil && o.rt != nil {
			return o.rt
		}
	}
	return nil
}

// godeJSEnterCallback marks a Go callback running inside JavaScript. Only
// the goroutine holding the runtime calls it; owner is stored before the
// count, so a goroutine that sees the count sees its owner.
func godeJSEnterCallback(godeJS *godeJSRT) {
	if !godeJS.ownerSet {
		godeJS.owner.Store(godeGoroutine())
		godeJS.ownerSet = true
	}
	godeJS.callbacks.Add(1)
	godeJSInCallback.Add(1)
}

func godeJSLeaveCallback(godeJS *godeJSRT) {
	godeJS.callbacks.Add(-1)
	godeJSInCallback.Add(-1)
}

// godeJSUndefined is what a callback returns for undefined, where Go's
// nil is null.
var godeJSUndefined any = godeJSUndefinedValue{}

type godeJSUndefinedValue struct{}

// godeGoroutine returns the current goroutine's id, from its stack header
// "goroutine 12 [running]:".
func godeGoroutine() int64 {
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

// godeJSThrow is the JavaScript exception for an error a Go callback
// returned, thrown into the package by panicking with it.
func godeJSThrow(godeJS *godeJSRT, err error) goja.Value {
	obj, e := godeJS.vm.New(godeJS.vm.Get("Error"), godeJS.vm.ToValue(err.Error()))
	if e != nil {
		return godeJS.vm.ToValue(err.Error())
	}
	return obj
}

type godeJSFunc struct {
	this goja.Value
	fn   goja.Callable
	rt   *godeJSRT
}

// godeJSStart loads the bundle. The caller holds godeJS.
func godeJSStart(godeJS *godeJSRT) error {
	if godeJS.started {
		return godeJS.err
	}
	godeJS.started = true
	godeJS.err = func() error {
		src, err := godeJSFiles.ReadFile("gode_npm_bundle.js")
		if err != nil {
			return err
		}
		vm := goja.New()
		console := vm.NewObject()
		for _, name := range []string{"log", "info", "debug", "warn", "error"} {
			out := os.Stdout
			if name == "warn" || name == "error" {
				out = os.Stderr
			}
			console.Set(name, func(call goja.FunctionCall) goja.Value {
				parts := make([]string, len(call.Arguments))
				for i, a := range call.Arguments {
					parts[i] = a.String()
				}
				fmt.Fprintln(out, strings.Join(parts, " "))
				return goja.Undefined()
			})
		}
		vm.Set("console", console)
		vm.Set("__godeRandom", func(n int) goja.ArrayBuffer {
			b := make([]byte, n)
			rand.Read(b)
			return vm.NewArrayBuffer(b)
		})
		if _, err := vm.RunScript("gode_npm_shims.js", godeJSShims); err != nil {
			return err
		}
		if err := godeJSURLInstall(vm); err != nil {
			return err
		}
		if _, err := vm.RunScript("gode_npm_bundle.js", string(src)); err != nil {
			return fmt.Errorf("loading npm packages: %w", err)
		}
		godeJS.vm = vm
		godeJS.timer, _ = goja.AssertFunction(vm.Get("__godeRunTimer"))
		godeJS.modules = vm.Get("__gode").ToObject(vm)
		json := vm.Get("JSON").ToObject(vm)
		godeJS.parse, _ = goja.AssertFunction(json.Get("parse"))
		godeJS.stringify, _ = goja.AssertFunction(json.Get("stringify"))
		godeJS.funcs = map[string]godeJSFunc{}
		for _, setup := range godeJSSetups {
			if err := setup(godeJS); err != nil {
				return err
			}
		}
		return nil
	}()
	return godeJS.err
}

// godeJSShims gives npm code the Web APIs it commonly expects and goja
// lacks: crypto.getRandomValues and crypto.randomUUID, backed by Go's
// crypto/rand, and TypedArray.from on strings.
const godeJSShims = ` + "`" + `(function () {
  var g = globalThis, random = g.__godeRandom;
  delete g.__godeRandom;
  if (!g.crypto) g.crypto = {};
  g.crypto.getRandomValues = function (a) {
    new Uint8Array(a.buffer, a.byteOffset, a.byteLength).set(new Uint8Array(random(a.byteLength)));
    return a;
  };
  g.crypto.randomUUID = function () {
    var b = new Uint8Array(random(16)), h = [];
    b[6] = (b[6] & 0x0f) | 0x40;
    b[8] = (b[8] & 0x3f) | 0x80;
    for (var i = 0; i < 16; i++) h.push((b[i] + 0x100).toString(16).slice(1));
    return h.slice(0, 4).join("") + "-" + h.slice(4, 6).join("") + "-" + h.slice(6, 8).join("") + "-" + h.slice(8, 10).join("") + "-" + h.slice(10).join("");
  };
  // Timers: a queue, by due time on a clock of its own, which a call
  // waiting on a promise runs (godeJSCall) without waiting the delay.
  var timers = [], seq = 0, now = 0;
  function add(fn, ms, args, repeat) {
    var id = ++seq, delay = Math.max(0, Number(ms) || 0);
    timers.push({ id: id, at: now + delay, seq: id, fn: fn, args: args, every: repeat ? Math.max(1, delay) : 0 });
    return id;
  }
  function clear(id) {
    for (var i = 0; i < timers.length; i++) if (timers[i].id === id) { timers.splice(i, 1); return; }
  }
  g.setTimeout = function (fn, ms) { return add(fn, ms, Array.prototype.slice.call(arguments, 2), false); };
  g.setInterval = function (fn, ms) { return add(fn, ms, Array.prototype.slice.call(arguments, 2), true); };
  g.setImmediate = function (fn) { return add(fn, 0, Array.prototype.slice.call(arguments, 1), false); };
  g.clearTimeout = g.clearInterval = g.clearImmediate = function (id) { clear(typeof id === "object" && id ? id.id : id); };
  g.__godeRunTimer = function () {
    if (!timers.length) return false;
    var next = 0;
    for (var i = 1; i < timers.length; i++) {
      if (timers[i].at < timers[next].at || timers[i].at === timers[next].at && timers[i].seq < timers[next].seq) next = i;
    }
    var t = timers.splice(next, 1)[0];
    now = t.at;
    if (t.every) { t.at = now + t.every; t.seq = ++seq; timers.push(t); }
    if (typeof t.fn === "function") t.fn.apply(undefined, t.args);
    return true;
  };
  var TA = Object.getPrototypeOf(Uint8Array), from = TA.from;
  Object.defineProperty(TA, "from", { configurable: true, writable: true, value: function (src) {
    var args = Array.prototype.slice.call(arguments);
    if (typeof src === "string") args[0] = Array.from(src);
    return from.apply(this, args);
  } });
})();` + "`" + `

// godeJSLookup returns the function at path in the bundle's module m. The
// caller holds godeJS.
func godeJSLookup(godeJS *godeJSRT, what, m string, path ...string) (godeJSFunc, error) {
	if err := godeJSStart(godeJS); err != nil {
		return godeJSFunc{}, err
	}
	key := m + "." + strings.Join(path, ".")
	if f, ok := godeJS.funcs[key]; ok {
		return f, nil
	}
	var this goja.Value = goja.Undefined()
	v := godeJSModule(godeJS, m, path)
	for i, p := range path {
		if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
			break
		}
		obj := v.ToObject(godeJS.vm)
		if i > 0 {
			this = obj
		}
		v = obj.Get(p)
	}
	fn, ok := goja.AssertFunction(v)
	if !ok {
		return godeJSFunc{}, fmt.Errorf("%s is not a function in the installed npm package", what)
	}
	f := godeJSFunc{this: this, fn: fn, rt: godeJS}
	godeJS.funcs[key] = f
	return f, nil
}

// godeJSObject is a JavaScript object the program holds, such as a class
// instance returned by an npm package.
type godeJSObject struct {
	v  *goja.Object
	rt *godeJSRT
	// init makes the object of a module variable, const md = new
	// Marked({...}), in each runtime that uses it: reps holds them.
	init func(*godeJSRT) *godeJSObject
	reps []*goja.Object
}

// godeJSReplica is the object of a module variable that init makes. With
// one runtime it is made at once, as Node makes it; with more, each
// runtime makes its own when a call there first uses it.
func godeJSReplica(init func(*godeJSRT) *godeJSObject) *godeJSObject {
	if len(godeJSPool) == 1 {
		rt := godeJSPool[0]
		rt.Lock()
		defer rt.Unlock()
		return init(rt)
	}
	return &godeJSObject{init: init, reps: make([]*goja.Object, len(godeJSPool))}
}

// in is o in the runtime godeJS, which the caller holds.
func (o *godeJSObject) in(godeJS *godeJSRT) *goja.Object {
	if o.init == nil {
		return o.v
	}
	if o.reps[godeJS.id] == nil {
		o.reps[godeJS.id] = o.init(godeJS).v
	}
	return o.reps[godeJS.id]
}

// godeJSHandle keeps the result v, which must be an object.
func godeJSHandle(godeJS *godeJSRT, v goja.Value, what string) (*godeJSObject, error) {
	if obj, ok := v.(*goja.Object); ok {
		return &godeJSObject{v: obj, rt: godeJS}, nil
	}
	return nil, fmt.Errorf("%s returned %s, not an object", what, godeJSTypeOf(v))
}

// godeJSArg is the JavaScript value of o; nil is undefined.
func godeJSArg(godeJS *godeJSRT, o *godeJSObject) goja.Value {
	if o == nil {
		return goja.Undefined()
	}
	if o.init != nil {
		return o.in(godeJS)
	}
	if o.rt != godeJS {
		panic(godeJSThrow(godeJS, errors.New("an npm object made in one JavaScript runtime was passed to another; run with GODE_JS_RUNTIMES=1")))
	}
	return o.v
}

// godeJSMethod looks up the method name of this.
func godeJSMethod(godeJS *godeJSRT, this *godeJSObject, name, what string) (godeJSFunc, error) {
	if this == nil {
		return godeJSFunc{}, fmt.Errorf("TypeError: Cannot read properties of undefined (reading '%s')", name)
	}
	var v goja.Value
	obj := this.in(godeJS) // which may start a runtime, for a module variable
	if ex := godeJS.vm.Try(func() { v = obj.Get(name) }); ex != nil {
		return godeJSFunc{}, godeJSThrown(ex.Value())
	}
	fn, ok := goja.AssertFunction(v)
	if !ok {
		return godeJSFunc{}, fmt.Errorf("TypeError: %s is not a function", what)
	}
	return godeJSFunc{this: obj, fn: fn, rt: godeJS}, nil
}

// godeJSGet reads the property name of this, running its getter.
func godeJSGet(godeJS *godeJSRT, this *godeJSObject, name string) (goja.Value, error) {
	if this == nil {
		return nil, fmt.Errorf("TypeError: Cannot read properties of undefined (reading '%s')", name)
	}
	var v goja.Value
	obj := this.in(godeJS) // which may start a runtime, for a module variable
	if ex := godeJS.vm.Try(func() { v = obj.Get(name) }); ex != nil {
		return nil, godeJSThrown(ex.Value())
	}
	if v == nil {
		v = goja.Undefined()
	}
	return v, nil
}

// godeJSNew calls the class at path of module m with new.
func godeJSNew(godeJS *godeJSRT, what, m string, path []string, args ...goja.Value) (goja.Value, error) {
	if err := godeJSStart(godeJS); err != nil {
		return nil, err
	}
	v := godeJSModule(godeJS, m, path)
	for _, p := range path {
		if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
			break
		}
		v = v.ToObject(godeJS.vm).Get(p)
	}
	ctor, ok := v.(*goja.Object)
	if !ok {
		return nil, fmt.Errorf("%s is not a class in the installed npm package", what)
	}
	for len(args) > 0 && goja.IsUndefined(args[len(args)-1]) {
		args = args[:len(args)-1]
	}
	obj, err := godeJS.vm.New(ctor, args...)
	if err != nil {
		var ex *goja.Exception
		if errors.As(err, &ex) {
			return nil, godeJSThrown(ex.Value())
		}
		return nil, err
	}
	return obj, nil
}

// godeJSValueOf is the export path of module m, as a value the program
// gives other packages (a dayjs plugin). A CommonJS package's default is
// its module.exports.
func godeJSValueOf(godeJS *godeJSRT, pkg, m string, path ...string) *godeJSObject {
	if err := godeJSStart(godeJS); err != nil {
		panic(err)
	}
	v := godeJSModule(godeJS, m, path)
	for i, p := range path {
		if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
			break
		}
		obj := v.ToObject(godeJS.vm)
		next := obj.Get(p)
		if p == "default" && i == 0 && len(path) == 1 && (next == nil || goja.IsUndefined(next)) {
			next = obj
		}
		v = next
	}
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		panic(fmt.Errorf("%s of npm package %q is not in the installed package", strings.Join(path, "."), pkg))
	}
	return &godeJSObject{v: v.ToObject(godeJS.vm), rt: godeJS}
}

// JSValue is o for a package that takes it as unknown.
func (o *godeJSObject) JSValue(godeJS *godeJSRT) goja.Value { return godeJSArg(godeJS, o) }

// godeJSModule returns the namespace of module m to look path up in. A
// package without a default export is its own default, as a CommonJS
// package is in Node.
func godeJSModule(godeJS *godeJSRT, m string, path []string) goja.Value {
	ns := godeJS.modules.Get(m)
	if len(path) > 1 && path[0] == "default" {
		if obj, ok := ns.(*goja.Object); ok {
			if d := obj.Get("default"); d == nil || goja.IsUndefined(d) {
				return godeJS.vm.ToValue(map[string]goja.Value{"default": obj})
			}
		}
	}
	return ns
}

// godeJSCall calls f and waits for the promise it may return. npm code
// runs without an event loop: a promise must settle through microtasks.
func godeJSCall(f godeJSFunc, args ...goja.Value) (goja.Value, error) {
	// Omitted optional arguments are left out, as in f(x), so that
	// arguments.length matches.
	for len(args) > 0 && goja.IsUndefined(args[len(args)-1]) {
		args = args[:len(args)-1]
	}
	v, err := f.fn(f.this, args...)
	if err != nil {
		var ex *goja.Exception
		if errors.As(err, &ex) {
			return nil, godeJSThrown(ex.Value())
		}
		return nil, err
	}
	if p, ok := v.Export().(*goja.Promise); ok {
		// The timers the package set, as bcryptjs's setImmediate between
		// rounds: run in order until the promise settles.
		for n := 0; p.State() == goja.PromiseStatePending && f.rt != nil && f.rt.timer != nil && n < 1_000_000; n++ {
			more, err := f.rt.timer(goja.Undefined())
			if err != nil {
				var ex *goja.Exception
				if errors.As(err, &ex) {
					return nil, godeJSThrown(ex.Value())
				}
				return nil, err
			}
			if !more.ToBoolean() {
				break
			}
		}
		switch p.State() {
		case goja.PromiseStateFulfilled:
			return p.Result(), nil
		case goja.PromiseStateRejected:
			return nil, godeJSThrown(p.Result())
		default:
			return nil, errors.New("an npm promise did not settle: timers and I/O in npm code are not supported")
		}
	}
	return v, nil
}

// godeJSThrown turns a thrown JavaScript value into an error with its
// message.
func godeJSThrown(v goja.Value) error {
	if obj, ok := v.(*goja.Object); ok {
		if m := obj.Get("message"); m != nil && !goja.IsUndefined(m) {
			return errors.New(m.String())
		}
	}
	return errors.New(v.String())
}

func godeJSTypeOf(v goja.Value) string {
	switch {
	case v == nil || goja.IsUndefined(v):
		return "undefined"
	case goja.IsNull(v):
		return "null"
	}
	switch v.Export().(type) {
	case string:
		return "a string"
	case int64, float64:
		return "a number"
	case bool:
		return "a boolean"
	}
	return "an object"
}

func godeJSString(v goja.Value, what string) (string, error) {
	if s, ok := v.Export().(string); ok {
		return s, nil
	}
	return "", fmt.Errorf("%s returned %s; its declaration says string", what, godeJSTypeOf(v))
}

func godeJSNumber(v goja.Value, what string) (float64, error) {
	switch n := v.Export().(type) {
	case int64:
		return float64(n), nil
	case float64:
		return n, nil
	}
	return 0, fmt.Errorf("%s returned %s; its declaration says number", what, godeJSTypeOf(v))
}

func godeJSBool(v goja.Value, what string) (bool, error) {
	if b, ok := v.Export().(bool); ok {
		return b, nil
	}
	return false, fmt.Errorf("%s returned %s; its declaration says boolean", what, godeJSTypeOf(v))
}

// godeJSEncode turns JSON into a JavaScript value.
func godeJSEncode(godeJS *godeJSRT, b []byte) (goja.Value, error) {
	return godeJS.parse(goja.Undefined(), godeJS.vm.ToValue(string(b)))
}

// godeJSDecode stores the JavaScript value v in out through JSON.
func godeJSDecode(godeJS *godeJSRT, v goja.Value, out any, what string, nullable bool) error {
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		if nullable {
			return nil
		}
		return fmt.Errorf("%s returned %s; its declaration says it cannot be null", what, godeJSTypeOf(v))
	}
	s, err := godeJS.stringify(goja.Undefined(), v)
	if err != nil {
		var ex *goja.Exception
		if errors.As(err, &ex) {
			return godeJSThrown(ex.Value())
		}
		return err
	}
	if p, ok := out.(*any); ok {
		// unknown: objects keep their keys' order.
		v, err := godeParseAny([]byte(s.String()))
		*p = v
		return err
	}
	if err := json.Unmarshal([]byte(s.String()), out); err != nil {
		return fmt.Errorf("%s returned a value that does not match its declaration: %v", what, err)
	}
	return godeOrderAny(out, []byte(s.String()))
}`},

	"godePtr": {code: `
func godePtr[T any](v T) *T { return &v }`},

	"godeDeref": {code: `
// godeDeref is the string a pointer holds, "" for undefined.
func godeDeref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}`},

	"godeErrName": {code: `
// godeErrName is the name of an error: that of a class extending
// Error, or "Error".
func godeErrName(err error) string {
	if n, ok := err.(interface{ GodeErrName() string }); ok {
		return n.GodeErrName()
	}
	return "Error"
}`},

	"godeErrString": {deps: []string{"godeErrName"}, code: `
// godeErrString is String(err): "Name: message", or the one that is
// not empty.
func godeErrString(err error) string {
	name, msg := godeErrName(err), err.Error()
	switch {
	case msg == "":
		return name
	case name == "":
		return msg
	}
	return name + ": " + msg
}`},

	"godeSplice": {imports: []string{"math"}, code: `
// godeSplice is xs.splice(start, deleteCount, ...items): it removes
// deleteCount elements from start, all of them when hasDel is false,
// puts items there, and returns the removed ones.
func godeSplice[T any](xs *[]T, start, del float64, hasDel bool, items []T) []T {
	n := float64(len(*xs))
	if start != start {
		start = 0
	}
	start = math.Trunc(start)
	if start < 0 {
		start = max(n+start, 0)
	} else {
		start = min(start, n)
	}
	s := int(start)
	d := len(*xs) - s
	if hasDel {
		if del != del {
			del = 0
		}
		d = int(min(max(math.Trunc(del), 0), float64(d)))
	}
	removed := append([]T{}, (*xs)[s:s+d]...)
	rest := append(append(append([]T{}, (*xs)[:s]...), items...), (*xs)[s+d:]...)
	*xs = rest
	return removed
}`},

	"godeSelfOf": {code: `
// godeSelfOf is v, or the instance of a class v, the object of an
// interface the class implements, was made of.
func godeSelfOf(v any) any {
	if s, ok := v.(interface{ GodeSelf() any }); ok {
		if self := s.GodeSelf(); self != nil {
			return self
		}
	}
	return v
}`},

	"godeInstOf": {code: `
// godeInstOf reports whether an instance, as the class it was made of,
// is an I: x instanceof C. An object of an interface a class implements
// is the instance it was made of.
func godeInstOf[I any](v any) bool {
	if _, ok := v.(I); ok {
		return true
	}
	if s, ok := v.(interface{ GodeSelf() any }); ok {
		if self := s.GodeSelf(); self != nil {
			_, ok := self.(I)
			return ok
		}
	}
	return false
}`},

	"godeNumStr": {imports: []string{"math", "strconv", "strings"}, code: `
// godeNumStr converts a number to a string as JavaScript does.
func godeNumStr(v float64) string {
	switch {
	case math.IsNaN(v):
		return "NaN"
	case math.IsInf(v, 1):
		return "Infinity"
	case math.IsInf(v, -1):
		return "-Infinity"
	case v == 0:
		return "0"
	}
	if abs := math.Abs(v); abs >= 1e21 || abs < 1e-6 {
		s := strconv.FormatFloat(v, 'e', -1, 64)
		mant, exp, _ := strings.Cut(s, "e")
		return mant + "e" + exp[:1] + strings.TrimLeft(exp[1:], "0")
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}`},

	"godeLogNum": {deps: []string{"godeNumStr"}, imports: []string{"math"}, code: `
func godeLogNum(x float64) string {
	if x == 0 && math.Signbit(x) {
		return "-0"
	}
	return godeNumStr(x)
}`},

	"godeNullStr": {code: `
func godeNullStr(ok bool, missing string, f func() string) string {
	if !ok {
		return missing
	}
	return f()
}`},

	"godeTruthy": {imports: []string{"math"}, code: `
func godeTruthy(v float64) bool { return v != 0 && !math.IsNaN(v) }`},

	"godeNull": {code: `
// godeNullT is null where Go holds an unknown, an any: nil there is
// undefined, as a property that is not set, a key that is not there.
type godeNullT struct{}

func (godeNullT) MarshalJSON() ([]byte, error) { return []byte("null"), nil }

var godeNull any = godeNullT{}

// godeNullish is v == null of an unknown: null or undefined.
func godeNullish(v any) bool { return v == nil || v == godeNull }`},

	"godeTruthyAny": {deps: []string{"godeTruthy", "godeNull"}, code: `
func godeTruthyAny(v any) bool {
	switch v := v.(type) {
	case nil, godeNullT:
		return false
	case bool:
		return v
	case float64:
		return godeTruthy(v)
	case string:
		return v != ""
	}
	return true
}`},

	"godeTypeof": {imports: []string{"reflect"}, code: `
func godeTypeof(v any) string {
	switch v.(type) {
	case nil:
		return "undefined"
	case bool:
		return "boolean"
	case float64:
		return "number"
	case string:
		return "string"
	case interface{ GodeSym() string }:
		return "symbol"
	case interface{ GodeClassValue() string }:
		return "function"
	}
	if reflect.ValueOf(v).Kind() == reflect.Func {
		return "function"
	}
	return "object"
}`},

	"godeObjectIs": {imports: []string{"math", "reflect"}, code: `
// godeObjectIs is Object.is: a === b, but NaN is NaN and -0 is not 0.
func godeObjectIs(a, b any) bool {
	if x, ok := a.(float64); ok {
		y, ok := b.(float64)
		if !ok {
			return false
		}
		if math.IsNaN(x) || math.IsNaN(y) {
			return math.IsNaN(x) && math.IsNaN(y)
		}
		return x == y && math.Signbit(x) == math.Signbit(y)
	}
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	ta, tb := reflect.TypeOf(a), reflect.TypeOf(b)
	if ta != tb {
		return false
	}
	if ta.Comparable() {
		return a == b
	}
	// An array or a map is the same one when it is held at one place.
	va, vb := reflect.ValueOf(a), reflect.ValueOf(b)
	switch va.Kind() {
	case reflect.Slice:
		return va.Pointer() == vb.Pointer() && va.Len() == vb.Len()
	case reflect.Map:
		return va.Pointer() == vb.Pointer()
	}
	return false
}`},

	"godeProto": {imports: []string{"reflect"}, deps: []string{"godeErrName"}, code: `
// godeProto stands for a prototype Object.getPrototypeOf gives: one of
// plain objects, Object.prototype, and one of each kind of value.
type godeProto struct{ name string }

var (
	godeObjectProto   = &godeProto{"Object"}
	godeArrayProto    = &godeProto{"Array"}
	godeDateProto     = &godeProto{"Date"}
	godeStringProto   = &godeProto{"String"}
	godeNumberProto   = &godeProto{"Number"}
	godeBooleanProto  = &godeProto{"Boolean"}
	godeFunctionProto = &godeProto{"Function"}
	godeErrorProtos   = map[string]*godeProto{}
)

// godePrototypeOf is Object.getPrototypeOf(v): a class's instances share
// one, as arrays, dates and errors of one name do; an object of data is
// Object.prototype.
func godePrototypeOf(v any) any {
	switch x := v.(type) {
	case nil:
		panic("TypeError: Cannot convert undefined or null to object")
	case string:
		return godeStringProto
	case float64:
		return godeNumberProto
	case bool:
		return godeBooleanProto
	case *godeDate:
		return godeDateProto
	case interface{ GodeClass() string }:
		return reflect.TypeOf(x)
	case error:
		name := godeErrName(x)
		p := godeErrorProtos[name]
		if p == nil {
			p = &godeProto{name}
			godeErrorProtos[name] = p
		}
		return p
	}
	switch reflect.ValueOf(v).Kind() {
	case reflect.Slice, reflect.Array:
		return godeArrayProto
	case reflect.Func:
		return godeFunctionProto
	}
	return godeObjectProto
}`},

	"godeHasOwn": {deps: []string{"godeEntriesOf"}, code: `
// godeHasOwn is Object.hasOwn(v, key): whether v has the property.
func godeHasOwn(v any, key string) bool {
	found := false
	godeEntriesOf(v, func(k string, _ any) {
		if k == key {
			found = true
		}
	})
	return found
}`},

	"godeEqPtr": {code: `
func godeEqPtr[T comparable](a *T, b T) bool { return a != nil && *a == b }`},

	"godeEqPtrs": {code: `
func godeEqPtrs[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}`},

	"godeBoolNum": {code: `
func godeBoolNum(b bool) float64 {
	if b {
		return 1
	}
	return 0
}`},

	"godeDerefAny": {code: `
// godeDerefAny is *p, or the zero value of a missing one.
func godeDerefAny[T any](p *T) T {
	if p == nil {
		var z T
		return z
	}
	return *p
}`},

	"godeAnyNum": {deps: []string{"godeNull", "godeToNumber"}, imports: []string{"math", "time"}, code: `
// godeAnyNum is Number(v) of an unknown: NaN of undefined and of objects,
// 0 of null and "", a string's number, a date's milliseconds, an array
// of one element that element's.
func godeAnyNum(v any) float64 {
	switch x := v.(type) {
	case nil:
		return math.NaN()
	case godeNullT:
		return 0
	case float64:
		return x
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case string:
		return godeToNumber(x)
	case bool:
		if x {
			return 1
		}
		return 0
	case time.Time:
		return float64(x.UnixMilli())
	case []any:
		switch len(x) {
		case 0:
			return 0
		case 1:
			if s, ok := x[0].(string); ok {
				return godeToNumber(s)
			}
			return godeAnyNum(x[0])
		}
	}
	return math.NaN()
}`},

	"godeToNumber": {imports: []string{"math", "strconv", "strings"}, code: `
// godeToNumber converts a string to a number as Number(s) does.
func godeToNumber(s string) float64 {
	s = strings.TrimSpace(s)
	switch s {
	case "":
		return 0
	case "Infinity", "+Infinity":
		return math.Inf(1)
	case "-Infinity":
		return math.Inf(-1)
	}
	if len(s) > 2 && s[0] == '0' {
		base := 0
		switch s[1] {
		case 'x', 'X':
			base = 16
		case 'o', 'O':
			base = 8
		case 'b', 'B':
			base = 2
		}
		if base != 0 {
			n, err := strconv.ParseUint(s[2:], base, 64)
			if err != nil {
				return math.NaN()
			}
			return float64(n)
		}
	}
	for i := 0; i < len(s); i++ {
		if c := s[i]; !(c >= '0' && c <= '9' || c == '.' || c == 'e' || c == 'E' || c == '+' || c == '-') {
			return math.NaN()
		}
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		if ne, ok := err.(*strconv.NumError); ok && ne.Err == strconv.ErrRange {
			return v
		}
		return math.NaN()
	}
	return v
}`},

	"godeParseFloat": {imports: []string{"math", "strconv", "strings", "unicode"}, code: `
// godeParseFloat parses the longest numeric prefix, as parseFloat does.
func godeParseFloat(s string) float64 {
	s = strings.TrimLeftFunc(s, unicode.IsSpace)
	if strings.HasPrefix(s, "Infinity") || strings.HasPrefix(s, "+Infinity") {
		return math.Inf(1)
	}
	if strings.HasPrefix(s, "-Infinity") {
		return math.Inf(-1)
	}
	end, digits, dot, exp := 0, false, false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			digits = true
			end = i + 1
		case (c == '+' || c == '-') && (i == 0 || s[i-1] == 'e' || s[i-1] == 'E'):
		case c == '.' && !dot && !exp:
			dot = true
			if digits {
				end = i + 1
			}
		case (c == 'e' || c == 'E') && digits && !exp:
			exp = true
		default:
			i = len(s)
		}
	}
	if !digits {
		return math.NaN()
	}
	v, err := strconv.ParseFloat(strings.TrimSuffix(s[:end], "."), 64)
	if err != nil {
		return math.NaN()
	}
	return v
}`},

	"godeParseInt": {imports: []string{"math", "strings", "unicode"}, code: `
// godeParseInt parses an integer prefix, as parseInt does.
func godeParseInt(s string, radix ...float64) float64 {
	s = strings.TrimLeftFunc(s, unicode.IsSpace)
	sign := 1.0
	if s != "" && (s[0] == '+' || s[0] == '-') {
		if s[0] == '-' {
			sign = -1
		}
		s = s[1:]
	}
	base := 10
	if len(radix) > 0 && radix[0] != 0 {
		base = int(radix[0])
		if base < 2 || base > 36 {
			return math.NaN()
		}
	}
	if (base == 10 && len(radix) == 0 || base == 16) && len(s) > 1 && s[0] == '0' && (s[1] == 'x' || s[1] == 'X') {
		base = 16
		s = s[2:]
	} else if len(radix) > 0 && radix[0] == 0 && len(s) > 1 && s[0] == '0' && (s[1] == 'x' || s[1] == 'X') {
		base = 16
		s = s[2:]
	}
	v, n := 0.0, 0
	for ; n < len(s); n++ {
		c := s[n]
		var d int
		switch {
		case c >= '0' && c <= '9':
			d = int(c - '0')
		case c >= 'a' && c <= 'z':
			d = int(c-'a') + 10
		case c >= 'A' && c <= 'Z':
			d = int(c-'A') + 10
		default:
			d = 99
		}
		if d >= base {
			break
		}
		v = v*float64(base) + float64(d)
	}
	if n == 0 {
		return math.NaN()
	}
	return sign * v
}`},

	"godeRound": {imports: []string{"math"}, code: `
// godeRound rounds halves up, as Math.round does.
func godeRound(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return v
	}
	r := math.Floor(v)
	if v-r >= 0.5 {
		r++
	}
	if r == 0 && math.Signbit(v) {
		return math.Copysign(0, -1)
	}
	return r
}`},

	"godeSign": {imports: []string{"math"}, code: `
func godeSign(v float64) float64 {
	switch {
	case math.IsNaN(v), v == 0:
		return v
	case v > 0:
		return 1
	}
	return -1
}`},

	"godeMin": {imports: []string{"math"}, code: `
func godeMin(vs ...float64) float64 {
	r := math.Inf(1)
	for _, v := range vs {
		if math.IsNaN(v) {
			return v
		}
		if v < r || v == 0 && r == 0 && math.Signbit(v) {
			r = v
		}
	}
	return r
}`},

	"godeMax": {imports: []string{"math"}, code: `
func godeMax(vs ...float64) float64 {
	r := math.Inf(-1)
	for _, v := range vs {
		if math.IsNaN(v) {
			return v
		}
		if v > r || v == 0 && r == 0 && !math.Signbit(v) {
			r = v
		}
	}
	return r
}`},

	"godePerfNow": {imports: []string{"time"}, code: `
var godeStart = time.Now()

// godePerfNow returns milliseconds since the program started, as
// performance.now does.
func godePerfNow() float64 { return float64(time.Since(godeStart).Nanoseconds()) / 1e6 }`},

	"godeNow": {imports: []string{"time"}, code: `
func godeNow() float64 { return float64(time.Now().UnixMilli()) }`},

	"godeJSON": {imports: []string{"encoding/json", "reflect", "strings"}, deps: []string{"godeAppendNum", "godeAppendStr", "godeNull"}, code: `
// godeJSON encodes v as JSON.stringify does: no HTML escaping, NaN and
// Infinity as null, -0 as 0, object keys in order, optional properties
// that are not there and functions left out.
func godeJSON(v any) string {
	return string(godeJSONValue(nil, reflect.ValueOf(v)))
}

type godeJSONKeyed interface {
	Keys() []string
	GetAny(string) any
}

func godeJSONValue(b []byte, v reflect.Value) []byte {
	for v.IsValid() && v.Kind() == reflect.Interface {
		if v.IsNil() {
			return append(b, "null"...)
		}
		v = v.Elem()
	}
	if !v.IsValid() {
		return append(b, "null"...)
	}
	if v.Kind() == reflect.Pointer && v.CanInterface() {
		// An object of properties given with getters: their values now.
		if f, ok := v.Interface().(interface{ GodeFresh() }); ok {
			f.GodeFresh()
		}
	}
	switch v.Kind() {
	case reflect.Float64:
		return godeAppendNum(b, v.Float())
	case reflect.String:
		return godeAppendStr(b, v.String())
	case reflect.Bool:
		if v.Bool() {
			return append(b, "true"...)
		}
		return append(b, "false"...)
	case reflect.Pointer, reflect.Slice, reflect.Func:
		if v.IsNil() {
			return append(b, "null"...)
		}
	}
	if v.Kind() == reflect.Pointer && v.CanInterface() {
		// An interface's object standing for an instance: the instance.
		if s, ok := v.Interface().(interface{ GodeSelf() any }); ok {
			if src := reflect.ValueOf(s.GodeSelf()); src.Kind() == reflect.Pointer && !src.IsNil() && src.Pointer() != v.Pointer() {
				return godeJSONValue(b, src)
			}
		}
	}
	if godeJSONSymbol(v) {
		return append(b, "null"...) // a symbol in an array
	}
	if v.CanInterface() {
		switch x := v.Interface().(type) {
		case interface{ GodeToJSON() any }:
			return godeJSONValue(b, reflect.ValueOf(x.GodeToJSON()))
		case godeJSONKeyed:
			b = append(b, '{')
			undef, _ := x.(interface{ GodeUndef(string) bool })
			first := true
			for _, k := range x.Keys() {
				if undef != nil && undef.GodeUndef(k) {
					continue
				}
				if x.GetAny(k) == nil || godeJSONSymbol(reflect.ValueOf(x.GetAny(k))) || reflect.ValueOf(x.GetAny(k)).Kind() == reflect.Func {
					continue // undefined in an unknown, a symbol or a function
				}
				if !first {
					b = append(b, ',')
				}
				first = false
				b = godeAppendStr(b, k)
				b = append(b, ':')
				b = godeJSONValue(b, reflect.ValueOf(x.GetAny(k)))
			}
			return append(b, '}')
		case error:
			// An Error writes none of its own properties; an instance
			// of a class that extends it writes those of the class.
			if _, class := x.(interface{ GodeSelf() any }); !class {
				return append(b, "{}"...)
			}
		}
	}
	switch v.Kind() {
	case reflect.Slice:
		// A RegExp match carries after its strings which groups did not
		// take part: those are undefined, written null.
		var unset string
		if m, ok := v.Interface().([]string); ok && cap(m)-len(m) >= 5 {
			if meta := m[len(m) : len(m)+5]; (meta[0] == "\x00godeRxMatch" || meta[0] == "\x00godeRxUnset") && len(meta[3]) == len(m) {
				unset = meta[3]
			}
		}
		b = append(b, '[')
		for i := 0; i < v.Len(); i++ {
			if i > 0 {
				b = append(b, ',')
			}
			if unset != "" && unset[i] == '1' {
				b = append(b, "null"...)
				continue
			}
			b = godeJSONValue(b, v.Index(i))
		}
		return append(b, ']')
	case reflect.Pointer:
		e := v.Elem()
		if e.Kind() == reflect.Struct && strings.HasPrefix(e.Type().Name(), "godeTuple") {
			b = append(b, '[')
			for i := 0; i < e.NumField(); i++ {
				if i > 0 {
					b = append(b, ',')
				}
				b = godeJSONValue(b, e.Field(i))
			}
			return append(b, ']')
		}
		if e.Kind() == reflect.Struct && !v.Type().Implements(reflect.TypeFor[json.Marshaler]()) {
			return godeJSONStruct(b, e)
		}
		if e.Kind() != reflect.Struct {
			return godeJSONValue(b, e)
		}
	case reflect.Struct:
		if !v.Type().Implements(reflect.TypeFor[json.Marshaler]()) {
			return godeJSONStruct(b, v)
		}
	case reflect.Func:
		return append(b, "null"...)
	}
	if v.CanInterface() {
		if out, err := json.Marshal(v.Interface()); err == nil {
			return append(b, out...)
		}
	}
	return append(b, "null"...)
}

// godeJSONSymbol reports a symbol or a class, which JSON writes as it
// writes a function: not at all in an object, null in an array.
func godeJSONSymbol(v reflect.Value) bool {
	for v.IsValid() && v.Kind() == reflect.Interface && !v.IsNil() {
		v = v.Elem()
	}
	if !v.IsValid() || v.Kind() != reflect.Pointer || v.IsNil() || !v.CanInterface() {
		return false
	}
	_, ok := v.Interface().(interface{ GodeNoJSON() })
	return ok
}

func godeJSONStruct(b []byte, s reflect.Value) []byte {
	b = append(b, '{')
	first := true
	b = godeJSONFields(b, s, &first)
	return append(b, '}')
}

func godeJSONFields(b []byte, s reflect.Value, first *bool) []byte {
	t := s.Type()
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.Anonymous && f.Type.Kind() == reflect.Struct {
			b = godeJSONFields(b, s.Field(i), first)
			continue
		}
		if !f.IsExported() {
			continue
		}
		if f.Tag.Get("gode") == "errname" {
			// An error's name, a property its class set.
			if !*first {
				b = append(b, ',')
			}
			*first = false
			b = append(b, "\"name\":"...)
			b = godeAppendStr(b, s.FieldByName("Name").String())
			continue
		}
		name, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "-" {
			continue
		}
		if name == "" {
			name = f.Name
		}
		fv := s.Field(i)
		if fv.Kind() == reflect.Func || strings.Contains(opts, "omitempty") && (fv.Kind() == reflect.Pointer || fv.Kind() == reflect.Interface || fv.Kind() == reflect.Slice) && fv.IsNil() {
			continue
		}
		if fv.Kind() == reflect.Interface && fv.NumMethod() == 0 && fv.IsNil() {
			continue // an unknown that is undefined
		}
		if godeJSONSymbol(fv) {
			continue // a symbol, which JSON leaves out
		}
		if !*first {
			b = append(b, ',')
		}
		*first = false
		b = godeAppendStr(b, name)
		b = append(b, ':')
		b = godeJSONValue(b, fv)
	}
	return b
}`},

	"godeLog": {imports: []string{"os", "strings"}, code: `
func godeLog(stderr bool, parts ...string) {
	out := os.Stdout
	if stderr {
		out = os.Stderr
	}
	out.WriteString(strings.Join(parts, " ") + "\n")
}`},

	"godeAs": {imports: []string{"encoding/json"}, deps: []string{"godeJSON", "godeRecord"}, code: `
// godeAs is x as T of an unknown x: x itself when it is a T, else its
// JSON read as a T, as a program that asserts a shape goes on to use it.
func godeAs[T any](v any) T {
	if t, ok := v.(T); ok {
		return t
	}
	var out T
	if v == nil {
		return out // undefined: nothing
	}
	data := []byte(godeJSON(v))
	if json.Unmarshal(data, &out) == nil {
		godeOrderAny(&out, data)
	}
	return out
}`},

	"godeView": {imports: []string{"reflect"}, deps: []string{"godeAs", "godeErrName", "godeErrCause"}, code: `
// godeView is x as T of an error or class instance x, T an object type of
// optional properties (Partial<AppError>, { type?: unknown }): those of
// x's properties T names, and an error's message, name and cause.
func godeView[T any](x any) T {
	out := godeAs[T](x)
	err, ok := x.(error)
	if !ok {
		return out
	}
	v := reflect.ValueOf(&out).Elem()
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			v.Set(reflect.New(v.Type().Elem()))
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return out
	}
	set := func(name string, val any) {
		f := v.FieldByName(name)
		if !f.IsValid() || !f.CanSet() {
			return
		}
		rv := reflect.ValueOf(val)
		if f.Kind() == reflect.Pointer && rv.IsValid() && rv.Type().AssignableTo(f.Type().Elem()) {
			p := reflect.New(f.Type().Elem())
			p.Elem().Set(rv)
			f.Set(p)
		} else if rv.IsValid() && rv.Type().AssignableTo(f.Type()) {
			f.Set(rv)
		}
	}
	set("Message", err.Error())
	set("Name", godeErrName(err))
	set("Cause", godeErrCause(err))
	return out
}`},

	"godeDeepEqual": {imports: []string{"math", "reflect", "sort"}, code: `
// godeDeepEqual is node:util's isDeepStrictEqual: values of one type with
// the same properties, in any order, of equal values; numbers as
// Object.is compares them; the same function.
func godeDeepEqual(a, b any) bool { return godeDeepEq(reflect.ValueOf(a), reflect.ValueOf(b)) }

type godeDeepKeyed interface {
	Keys() []string
	GetAny(string) any
}

func godeDeepEq(x, y reflect.Value) bool {
	for x.IsValid() && x.Kind() == reflect.Interface {
		if x.IsNil() {
			x = reflect.Value{}
		} else {
			x = x.Elem()
		}
	}
	for y.IsValid() && y.Kind() == reflect.Interface {
		if y.IsNil() {
			y = reflect.Value{}
		} else {
			y = y.Elem()
		}
	}
	if !x.IsValid() || !y.IsValid() {
		return x.IsValid() == y.IsValid()
	}
	if x.Type() != y.Type() {
		return false
	}
	if x.CanInterface() && x.Kind() == reflect.Pointer && !x.IsNil() && !y.IsNil() {
		if kx, ok := x.Interface().(godeDeepKeyed); ok {
			ky := y.Interface().(godeDeepKeyed)
			a, b := append([]string(nil), kx.Keys()...), append([]string(nil), ky.Keys()...)
			if len(a) != len(b) {
				return false
			}
			sort.Strings(a)
			sort.Strings(b)
			for i := range a {
				if a[i] != b[i] || !godeDeepEq(reflect.ValueOf(kx.GetAny(a[i])), reflect.ValueOf(ky.GetAny(a[i]))) {
					return false
				}
			}
			return true
		}
	}
	switch x.Kind() {
	case reflect.Pointer:
		if x.IsNil() || y.IsNil() {
			return x.IsNil() == y.IsNil()
		}
		return x.Pointer() == y.Pointer() || godeDeepEq(x.Elem(), y.Elem())
	case reflect.Struct:
		for i := 0; i < x.NumField(); i++ {
			if !godeDeepEq(x.Field(i), y.Field(i)) {
				return false
			}
		}
		return true
	case reflect.Slice, reflect.Array:
		if x.Kind() == reflect.Slice && x.IsNil() != y.IsNil() || x.Len() != y.Len() {
			return false
		}
		for i := 0; i < x.Len(); i++ {
			if !godeDeepEq(x.Index(i), y.Index(i)) {
				return false
			}
		}
		return true
	case reflect.Map:
		if x.Len() != y.Len() {
			return false
		}
		for _, k := range x.MapKeys() {
			if v := y.MapIndex(k); !v.IsValid() || !godeDeepEq(x.MapIndex(k), v) {
				return false
			}
		}
		return true
	case reflect.Float32, reflect.Float64:
		a, b := x.Float(), y.Float()
		return a == b && math.Signbit(a) == math.Signbit(b) || math.IsNaN(a) && math.IsNaN(b)
	case reflect.Func:
		return x.Pointer() == y.Pointer()
	case reflect.String:
		return x.String() == y.String()
	case reflect.Bool:
		return x.Bool() == y.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return x.Int() == y.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return x.Uint() == y.Uint()
	case reflect.Chan, reflect.UnsafePointer:
		return x.Pointer() == y.Pointer()
	}
	return true
}`},

	"godeArgAt": {code: `
// godeArgAt is the i-th of the arguments a, undefined (nil) past them.
func godeArgAt(a []any, i int) any {
	if i < len(a) {
		return a[i]
	}
	return nil
}`},

	"godeHash": {imports: []string{"crypto/hmac", "crypto/md5", "crypto/sha1", "crypto/sha256", "crypto/sha512", "encoding/base64", "encoding/hex", "errors", "hash", "strings"}, code: `
// godeHash is the object of node:crypto's createHash(algorithm) and
// createHmac(algorithm, key): Update adds a string as its UTF-8 bytes,
// Digest writes the hash in an encoding, once.
type godeHash struct {
	h    hash.Hash
	done bool
}

func godeHashFunc(algorithm string) func() hash.Hash {
	switch strings.ToLower(algorithm) {
	case "md5":
		return md5.New
	case "sha1":
		return sha1.New
	case "sha224":
		return sha256.New224
	case "sha256":
		return sha256.New
	case "sha384":
		return sha512.New384
	case "sha512":
		return sha512.New
	}
	return nil
}

// The ...Err functions are of the calls that may throw; the others, of
// an algorithm the checker read, and of a hash just made.
func godeCreateHashErr(algorithm string) (*godeHash, error) {
	f := godeHashFunc(algorithm)
	if f == nil {
		return nil, errors.New("Digest method not supported")
	}
	return &godeHash{h: f()}, nil
}

func godeCreateHash(algorithm string) *godeHash {
	h, _ := godeCreateHashErr(algorithm)
	return h
}

func godeCreateHmacErr(algorithm, key string) (*godeHash, error) {
	f := godeHashFunc(algorithm)
	if f == nil {
		return nil, errors.New("Invalid digest: " + algorithm)
	}
	return &godeHash{h: hmac.New(f, []byte(key))}, nil
}

func godeCreateHmac(algorithm, key string) *godeHash {
	h, _ := godeCreateHmacErr(algorithm, key)
	return h
}

func (h *godeHash) UpdateErr(data string) (*godeHash, error) {
	if h.done {
		return nil, errors.New("Digest already called")
	}
	return h.Update(data), nil
}

func (h *godeHash) Update(data string) *godeHash {
	h.h.Write([]byte(data))
	return h
}

func (h *godeHash) DigestErr(encoding string) (string, error) {
	if h.done {
		return "", errors.New("Digest already called")
	}
	return h.Digest(encoding), nil
}

func (h *godeHash) Digest(encoding string) string {
	h.done = true
	sum := h.h.Sum(nil)
	switch encoding {
	case "hex":
		return hex.EncodeToString(sum)
	case "base64":
		return base64.StdEncoding.EncodeToString(sum)
	case "base64url":
		return base64.RawURLEncoding.EncodeToString(sum)
	}
	// latin1: a character a byte.
	r := make([]rune, len(sum))
	for i, b := range sum {
		r[i] = rune(b)
	}
	return string(r)
}`},

	"godeMathRandom": {imports: []string{"crypto/rand", "encoding/binary"}, code: `
// godeMathRandom is Math.random(): a number in [0, 1) of 53 random bits,
// read from crypto/rand, which the program's other random values (UUIDs,
// tokens) share by name.
func godeMathRandom() float64 {
	var b [8]byte
	rand.Read(b[:])
	return float64(binary.BigEndian.Uint64(b[:])>>11) / (1 << 53)
}`},

	"godeRandomUUID": {imports: []string{"crypto/rand", "fmt"}, code: `
// godeRandomUUID is crypto.randomUUID(): a random UUID of version 4.
func godeRandomUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
`},
	"godeResult": {code: `
// godeResult is a Result of neverthrow: ok, with its value, or not, with
// its error.
type godeResult struct {
	ok bool
	v  any
	e  any
}

// GodeHas is key in r, as a Result of neverthrow has it: its methods,
// and value when it is ok, error when it is not.
func (r *godeResult) GodeHas(key string) bool {
	switch key {
	case "value":
		return r.ok
	case "error":
		return !r.ok
	case "isOk", "isErr", "map", "mapErr", "andThen", "orElse", "match", "unwrapOr",
		"andTee", "orTee", "andThrough", "asyncMap", "asyncAndThen", "asyncAndThrough",
		"_unsafeUnwrap", "_unsafeUnwrapErr", "safeUnwrap":
		return true
	}
	return false
}

// GodeProp is r.key of a Result read as an unknown: value or error, the
// one it has, and isOk and isErr; false for what it does not have.
func (r *godeResult) GodeProp(key string) (any, bool) {
	switch key {
	case "value":
		return r.v, r.ok
	case "error":
		return r.e, !r.ok
	case "isOk":
		return func() bool { return r.ok }, true
	case "isErr":
		return func() bool { return !r.ok }, true
	}
	return nil, false
}`},

	"godeUnionFits": {imports: []string{"slices"}, deps: []string{"godeGetProp", "godeEntriesOf"}, code: `
// godeUnionKeys are the properties v has, of values that are there.
func godeUnionKeys(v any) []string {
	var keys []string
	godeEntriesOf(v, func(k string, x any) {
		if x != nil {
			keys = append(keys, k)
		}
	})
	return keys
}

// godeUnionFits reports whether v, of the properties keys, fits a member
// of a union of the properties fields: it has the required ones, the
// literals' (lits, key and value in turn) of their values, and, exact,
// none other.
func godeUnionFits(v any, keys []string, exact bool, fields, required []string, lits []any) bool {
	for _, r := range required {
		if !slices.Contains(keys, r) {
			return false
		}
	}
	for i := 0; i+1 < len(lits); i += 2 {
		if godeGetProp(v, lits[i].(string)) != lits[i+1] {
			return false
		}
	}
	if exact {
		for _, k := range keys {
			if !slices.Contains(fields, k) {
				return false
			}
		}
	}
	return true
}`},

	"godeHasProp": {imports: []string{"reflect", "strings"}, deps: []string{"godeObjectAs"}, code: `
// godeHasProp is key in v of an unknown v: an object with the property,
// there when it may be missing.
func godeHasProp(v any, key string) bool {
	if s, ok := v.(interface{ GodeStatic(string) (any, bool) }); ok {
		// A class: its name, or a static method.
		_, has := s.GodeStatic(key)
		return has
	}
	if r, ok := v.(interface{ HasAny(string) bool }); ok {
		return r.HasAny(key)
	}
	if r, ok := v.(interface{ GodeHas(string) bool }); ok {
		return r.GodeHas(key)
	}
	rv := reflect.ValueOf(v)
	if !rv.IsValid() {
		return false
	}
	if rv.Kind() == reflect.Map && rv.Type().Key().Kind() == reflect.String {
		return rv.MapIndex(reflect.ValueOf(key).Convert(rv.Type().Key())).IsValid()
	}
	if rv.Kind() != reflect.Pointer || rv.IsNil() || rv.Elem().Kind() != reflect.Struct {
		return false
	}
	st := rv.Elem()
	for i := 0; i < st.NumField(); i++ {
		f := st.Type().Field(i)
		if !f.IsExported() || godeFieldKey(f) != key {
			continue
		}
		fv := st.Field(i)
		switch fv.Kind() {
		case reflect.Pointer, reflect.Interface, reflect.Func:
			// Missing, of an optional property; null, of a required one.
			gt := f.Tag.Get("gode")
			return !fv.IsNil() || strings.Contains(gt, "undef") || !strings.Contains(f.Tag.Get("json"), "omitempty") && !strings.Contains(gt, "opt")
		}
		return true
	}
	// A method of the instance, as "execute" in handler.
	return godeMethodByKey(rv, key).IsValid()
}`},

	"godeEntriesOf": {imports: []string{"reflect", "strings"}, deps: []string{"godeObjectAs", "godeJSON"}, code: `
// godeEntriesOf calls f with each property v has, as { ...v } copies
// them: a Record's entries, an object's set properties (an optional one
// when it is set), a map's entries; nothing of null or undefined.
func godeEntriesOf(v any, f func(k string, v any)) {
	if g, ok := v.(interface{ GodeFresh() }); ok {
		g.GodeFresh()
	}
	if r, ok := v.(godeJSONKeyed); ok {
		if rv := reflect.ValueOf(v); rv.Kind() == reflect.Pointer && rv.IsNil() {
			return
		}
		for _, k := range r.Keys() {
			f(k, r.GetAny(k))
		}
		return
	}
	rv := reflect.ValueOf(v)
	for rv.IsValid() && (rv.Kind() == reflect.Interface || rv.Kind() == reflect.Pointer) {
		if rv.IsNil() {
			return
		}
		rv = rv.Elem()
	}
	switch rv.Kind() {
	case reflect.Struct:
		for i := 0; i < rv.NumField(); i++ {
			sf := rv.Type().Field(i)
			if !sf.IsExported() {
				continue
			}
			fv := rv.Field(i)
			_, opts, _ := strings.Cut(sf.Tag.Get("json"), ",")
			if strings.Contains(opts, "omitempty") && (fv.Kind() == reflect.Pointer || fv.Kind() == reflect.Interface || fv.Kind() == reflect.Func) && fv.IsNil() {
				continue
			}
			if fv.Kind() == reflect.Func && fv.IsNil() {
				continue
			}
			f(godeFieldKey(sf), fv.Interface())
		}
	case reflect.Map:
		if rv.Type().Key().Kind() != reflect.String {
			return
		}
		for _, k := range rv.MapKeys() {
			f(k.String(), rv.MapIndex(k).Interface())
		}
	}
}
`},

	"godeObjectAs": {imports: []string{"reflect", "strings"}, code: `
// godeMethodByKey is the method of rv a property key names: key with its
// first letter up, or, as gode names $disconnect and getId, the method
// whose name is key's letters and digits, case aside.
func godeMethodByKey(rv reflect.Value, key string) reflect.Value {
	if key == "" {
		return reflect.Value{}
	}
	if m := rv.MethodByName(strings.ToUpper(key[:1]) + key[1:]); m.IsValid() {
		return m
	}
	// A class names $disconnect Sdisconnect.
	strip := func(dollar rune) string {
		return strings.Map(func(r rune) rune {
			switch r {
			case '$':
				return dollar
			case '_', '-':
				return -1
			}
			return r
		}, key)
	}
	plain, dollar := strip(-1), strip('s')
	t := rv.Type()
	for i := 0; i < t.NumMethod(); i++ {
		if n := t.Method(i).Name; strings.EqualFold(n, plain) || strings.EqualFold(n, dollar) {
			return rv.Method(i)
		}
	}
	return reflect.Value{}
}

// godeObjectAs is v, an object of another type, as a *T of the
// properties T names that v has, of their types; nil if v is not an
// object.
func godeObjectAs[T any](v any) *T {
	if g, ok := v.(interface{ GodeFresh() }); ok {
		g.GodeFresh()
	}
	if p, ok := v.(interface{ GodeProp(string) (any, bool) }); ok {
		// A Result: an object of the members it has.
		out := new(T)
		dst := reflect.ValueOf(out).Elem()
		for i := 0; i < dst.NumField(); i++ {
			f := dst.Type().Field(i)
			x, has := p.GodeProp(godeFieldKey(f))
			if !f.IsExported() || !has || x == nil {
				continue
			}
			if xv := reflect.ValueOf(x); xv.Type().AssignableTo(f.Type) {
				dst.Field(i).Set(xv)
			} else if f.Type.Kind() == reflect.Pointer && xv.Type().AssignableTo(f.Type.Elem()) {
				ptr := reflect.New(f.Type.Elem())
				ptr.Elem().Set(xv)
				dst.Field(i).Set(ptr)
			}
		}
		return out
	}
	rv := reflect.ValueOf(v)
	if !rv.IsValid() || rv.Kind() != reflect.Pointer || rv.IsNil() || rv.Elem().Kind() != reflect.Struct {
		return nil
	}
	src := rv.Elem()
	keys := map[string]reflect.Value{}
	for i := 0; i < src.NumField(); i++ {
		f := src.Type().Field(i)
		if !f.IsExported() {
			continue
		}
		key := godeFieldKey(f)
		keys[key] = src.Field(i)
	}
	out := new(T)
	dst := reflect.ValueOf(out).Elem()
	for i := 0; i < dst.NumField(); i++ {
		f := dst.Type().Field(i)
		if !f.IsExported() {
			continue
		}
		key := godeFieldKey(f)
		if sv, ok := keys[key]; ok && sv.Type().AssignableTo(f.Type) {
			dst.Field(i).Set(sv)
			continue
		}
		if f.Type.Kind() == reflect.Func && key != "" {
			// A method of the instance, as toPrimitives of a class:
			// called with what the field's function takes, its results
			// read as the field's.
			if m := godeMethodByKey(rv, key); m.IsValid() && godeFuncFits(m.Type(), f.Type) {
				ft := f.Type
				dst.Field(i).Set(reflect.MakeFunc(ft, func(args []reflect.Value) []reflect.Value {
					res := m.Call(args)
					out := make([]reflect.Value, ft.NumOut())
					for j := range out {
						out[j] = reflect.New(ft.Out(j)).Elem()
						if res[j].IsValid() && !(res[j].Kind() == reflect.Interface && res[j].IsNil()) {
							out[j].Set(res[j])
						}
					}
					return out
				}))
			}
		}
	}
	return out
}

// godeFuncFits reports whether a method of type m may be called as a
// function of type f: the same parameters, and results f's hold.
func godeFuncFits(m, f reflect.Type) bool {
	if m.NumIn() != f.NumIn() || m.NumOut() != f.NumOut() || m.IsVariadic() != f.IsVariadic() {
		return false
	}
	for i := 0; i < m.NumIn(); i++ {
		if m.In(i) != f.In(i) {
			return false
		}
	}
	for i := 0; i < m.NumOut(); i++ {
		if !m.Out(i).AssignableTo(f.Out(i)) {
			return false
		}
	}
	return true
}

// godeFieldKey is the property name of a Go field of an object.
func godeFieldKey(f reflect.StructField) string {
	if key := f.Tag.Get("godekey"); key != "" {
		return key
	}
	if key, _, _ := strings.Cut(f.Tag.Get("json"), ","); key != "" && key != "-" {
		return key
	}
	return f.Name
}`},

	"godeWeakSet": {imports: []string{"reflect"}, code: `
// godeWeakSet is a WeakSet: objects, by their identity (an array by
// its elements' place), held until deleted.
type godeWeakSet struct{ m map[any]bool }

func godeNewWeakSet() *godeWeakSet { return &godeWeakSet{m: map[any]bool{}} }

// godeIdentity is what tells the object v from others.
func godeIdentity(v any) any {
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Slice:
		return [3]uintptr{rv.Pointer(), uintptr(rv.Len()), uintptr(rv.Cap())}
	case reflect.Map, reflect.Func, reflect.Chan:
		return rv.Pointer()
	}
	return v
}

func (s *godeWeakSet) Add(v any) *godeWeakSet {
	s.m[godeIdentity(v)] = true
	return s
}
func (s *godeWeakSet) Has(v any) bool { return s.m[godeIdentity(v)] }
func (s *godeWeakSet) Delete(v any) bool {
	k := godeIdentity(v)
	had := s.m[k]
	delete(s.m, k)
	return had
}
`},

	"godeArgAs": {deps: []string{"godeAs"}, code: `
// godeArgAs is an argument v of an object type T that a call passes as
// unknown: v when it is a T, a Record of its properties read as one,
// else T's zero value.
func godeArgAs[T any](v any) T {
	if t, ok := v.(T); ok {
		return t
	}
	if r, ok := v.(interface{ GetAny(string) any }); ok {
		return godeAs[T](r)
	}
	var zero T
	return zero
}`},

	"godeAsOr": {code: `
// godeAsOr is v as a T that may be missing: v when it is one, else T's
// zero value, nil.
func godeAsOr[T any](v any) T {
	t, _ := v.(T)
	return t
}`},

	"godeAsPtr": {code: `
// godeAsPtr is a T | undefined of a union that holds a T as itself: a
// pointer to it, or nil.
func godeAsPtr[T any](v any) *T {
	switch t := v.(type) {
	case *T:
		return t
	case T:
		return &t
	}
	return nil
}`},

	"godeIndexOpt": {code: `
// godeIndexOpt is xs[i] as T | undefined: nil past the end.
func godeIndexOpt[T any](xs []T, i float64) *T {
	if i >= 0 && i < float64(len(xs)) && i == float64(int(i)) {
		v := xs[int(i)]
		return &v
	}
	return nil
}

// godeIndexRef is godeIndexOpt for a T that is nil-able itself.
func godeIndexRef[T any](xs []T, i float64) T {
	if i >= 0 && i < float64(len(xs)) && i == float64(int(i)) {
		return xs[int(i)]
	}
	var zero T
	return zero
}`},

	"godeAggregateError": {code: `
// godeAggregateError is an AggregateError: a message, and the errors it
// gathers.
type godeAggregateError struct {
	errs any
	msg  string
}

func (e *godeAggregateError) Error() string       { return e.msg }
func (e *godeAggregateError) GodeErrName() string { return "AggregateError" }
`},
	"godeGlobalOf": {imports: []string{"reflect", "sync"}, code: `
// godeGlobals are the objects globalThis as T gives: one of each type
// for the process, which keeps what the program sets on it.
var godeGlobals sync.Map

func godeGlobalOf[T any]() *T {
	v, _ := godeGlobals.LoadOrStore(reflect.TypeFor[T](), new(T))
	return v.(*T)
}
`},
	"godeRecord": {imports: []string{"bytes", "encoding/json", "reflect", "sort", "strconv", "strings", "sync"}, deps: []string{"godeNull"}, code: `
// godeRecord is a JavaScript object used as a map, Record<string, T>: its
// keys keep JavaScript's order, array indexes ascending and then the
// others as they were added.
type godeRecord[T any] struct {
	keys    []string
	vals    map[string]*T
	indexes bool // some key is an array index
	// The groups of a RegExp match are an object without a prototype,
	// whose groups that did not take part are undefined.
	nullProto bool
	undef     map[string]bool
}

// GodeNullProto reports an object without a prototype, which console.log
// marks so.
func (r *godeRecord[T]) GodeNullProto() bool { return r.nullProto }

// GodeUndef reports a key whose value is undefined.
func (r *godeRecord[T]) GodeUndef(k string) bool { return r.undef[k] }

func godeNewRecord[T any]() *godeRecord[T] { return &godeRecord[T]{vals: map[string]*T{}} }

func godeRecordFrom[T any](keys []string, vals []T) *godeRecord[T] {
	r := godeNewRecord[T]()
	for i, k := range keys {
		r.Set(k, vals[i])
	}
	return r
}

// Get reads a key; a missing one is the zero value.
func (r *godeRecord[T]) Get(k string) T {
	v, _ := r.Lookup(k)
	return v
}

// GetAny is Get for console.log, which reads records of every type.
func (r *godeRecord[T]) GetAny(k string) any { return r.Get(k) }

// HasAny is k in r, for a record held as unknown.
func (r *godeRecord[T]) HasAny(k string) bool {
	_, ok := r.Lookup(k)
	return ok
}

func (r *godeRecord[T]) Lookup(k string) (T, bool) {
	if r != nil {
		if p := r.vals[k]; p != nil {
			return *p, true
		}
	}
	var zero T
	return zero, false
}

// Set writes a key, adding it last when it is new.
func (r *godeRecord[T]) Set(k string, v T) {
	if p := r.vals[k]; p != nil {
		*p = v
		return
	}
	if r.vals == nil {
		r.vals = map[string]*T{}
	}
	r.keys = append(r.keys, k)
	r.vals[k] = &v
	r.indexes = r.indexes || godeIndexKey(k)
}

// Delete removes a key, as delete r[k] does: true, there or not.
func (r *godeRecord[T]) Delete(k string) bool {
	if r == nil || r.vals[k] == nil {
		return true
	}
	delete(r.vals, k)
	for i, x := range r.keys {
		if x == k {
			r.keys = append(r.keys[:i], r.keys[i+1:]...)
			break
		}
	}
	return true
}

// Slot returns where a key's value is, adding the key when it is new.
func (r *godeRecord[T]) Slot(k string) *T {
	if p := r.vals[k]; p != nil {
		return p
	}
	var zero T
	r.Set(k, zero)
	return r.vals[k]
}

func (r *godeRecord[T]) Keys() []string {
	if r == nil {
		return []string{}
	}
	out := make([]string, len(r.keys))
	copy(out, r.keys)
	if r.indexes {
		sort.SliceStable(out, func(i, j int) bool {
			a, b := godeIndexKey(out[i]), godeIndexKey(out[j])
			if a && b {
				x, _ := strconv.ParseUint(out[i], 10, 32)
				y, _ := strconv.ParseUint(out[j], 10, 32)
				return x < y
			}
			return a && !b
		})
	}
	return out
}

func (r *godeRecord[T]) Values() []T {
	keys := r.Keys()
	out := make([]T, len(keys))
	for i, k := range keys {
		out[i] = *r.vals[k]
	}
	return out
}

func (r *godeRecord[T]) MarshalJSON() ([]byte, error) {
	b := []byte{'{'}
	for i, k := range r.Keys() {
		if i > 0 {
			b = append(b, ',')
		}
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(k); err != nil {
			return nil, err
		}
		b = append(b, bytes.TrimSuffix(buf.Bytes(), []byte("\n"))...)
		b = append(b, ':')
		buf.Reset()
		if err := enc.Encode(*r.vals[k]); err != nil {
			return nil, err
		}
		b = append(b, bytes.TrimSuffix(buf.Bytes(), []byte("\n"))...)
	}
	return append(b, '}'), nil
}

// UnmarshalJSON reads an object keeping the order of its keys.
func (r *godeRecord[T]) UnmarshalJSON(data []byte) error {
	r.keys, r.vals, r.indexes = nil, map[string]*T{}, false
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil || tok == nil {
		return err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return &json.UnmarshalTypeError{Value: "non-object", Type: nil}
	}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return err
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return err
		}
		var v T
		if p, ok := any(&v).(*any); ok {
			*p, err = godeParseAny(raw)
		} else if err = json.Unmarshal(raw, &v); err == nil {
			err = godeOrderAny(&v, raw)
		}
		if err != nil {
			return err
		}
		r.Set(kt.(string), v)
	}
	_, err = dec.Token()
	return err
}

// godeIndexKey reports whether k is an array index, which JavaScript
// lists first.
func godeIndexKey(k string) bool {
	if k == "" || len(k) > 10 || len(k) > 1 && k[0] == '0' {
		return false
	}
	for i := 0; i < len(k); i++ {
		if k[i] < '0' || k[i] > '9' {
			return false
		}
	}
	n, err := strconv.ParseUint(k, 10, 64)
	return err == nil && n < 1<<32-1
}

// godeOrderAny gives the unknown values json.Unmarshal stored in out, a
// pointer, from data the order of their keys: Go decodes them as maps,
// whose keys it lists sorted.
func godeOrderAny(out any, data []byte) error {
	v := reflect.ValueOf(out)
	if !godeHoldsAny(v.Type()) {
		return nil
	}
	tree, err := godeParseAny(data)
	if err != nil {
		return err
	}
	godeSetAny(v, tree)
	return nil
}

var godeAnyTypes sync.Map // reflect.Type -> bool

var godeUnmarshaler = reflect.TypeOf((*json.Unmarshaler)(nil)).Elem()

// godeHoldsAny reports whether values of t hold an interface json decodes
// as a map, outside types that decode themselves.
func godeHoldsAny(t reflect.Type) bool {
	if v, ok := godeAnyTypes.Load(t); ok {
		return v.(bool)
	}
	godeAnyTypes.Store(t, false) // a recursive type: what else it holds
	var holds bool
	switch {
	case t.Kind() != reflect.Interface && t.Kind() != reflect.Pointer && reflect.PointerTo(t).Implements(godeUnmarshaler):
	case t.Kind() == reflect.Interface:
		holds = true
	case t.Kind() == reflect.Pointer, t.Kind() == reflect.Slice:
		holds = godeHoldsAny(t.Elem())
	case t.Kind() == reflect.Struct:
		for i := 0; i < t.NumField(); i++ {
			if f := t.Field(i); f.IsExported() && godeHoldsAny(f.Type) {
				holds = true
			}
		}
	}
	godeAnyTypes.Store(t, holds)
	return holds
}

// godeSetAny walks v and tree, the same JSON value as decoded into v and
// read in order, storing tree's unknown values in v's interfaces.
func godeSetAny(v reflect.Value, tree any) { godeSetAnyOf(v, tree, "") }

// godeUnionDecoders read an unknown value as a union of object types,
// by the members' Go names: the member its tag property names. They are
// read the first time one is wanted, as a package variable may decode a
// value before init functions run.
var (
	godeUnionDecoders    map[string]func(any) any
	godeUnionDecodersSet sync.Once
)

func godeUnionDecoder(union string) func(any) any {
	godeUnionDecodersSet.Do(func() { godeUnionDecoders = godeUnionTable() })
	return godeUnionDecoders[union]
}

func godeSetAnyOf(v reflect.Value, tree any, union string) {
	if tree == nil || !godeHoldsAny(v.Type()) {
		return
	}
	switch v.Kind() {
	case reflect.Interface:
		if v.CanSet() {
			if dec := godeUnionDecoder(union); union != "" && dec != nil {
				if u := dec(tree); u != nil {
					v.Set(reflect.ValueOf(u))
					return
				}
			}
			v.Set(reflect.ValueOf(tree))
		}
	case reflect.Pointer:
		if !v.IsNil() {
			godeSetAnyOf(v.Elem(), tree, union)
		}
	case reflect.Slice:
		if items, ok := tree.([]any); ok {
			for i := 0; i < v.Len() && i < len(items); i++ {
				godeSetAnyOf(v.Index(i), items[i], union)
			}
		}
	case reflect.Struct:
		obj, ok := tree.(*godeRecord[any])
		if !ok {
			return
		}
		t := v.Type()
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if !f.IsExported() || name == "" || name == "-" {
				continue
			}
			if x, ok := obj.Lookup(name); ok {
				godeSetAnyOf(v.Field(i), x, f.Tag.Get("godeunion"))
			}
		}
	}
}

// godeParseAny reads JSON as an unknown value: objects keep the order of
// their keys.
func godeParseAny(data []byte) (any, error) {
	return godeReadAny(json.NewDecoder(bytes.NewReader(data)))
}

func godeReadAny(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	d, ok := tok.(json.Delim)
	if !ok {
		if tok == nil {
			return godeNull, nil
		}
		return tok, nil
	}
	if d == '[' {
		out := []any{}
		for dec.More() {
			v, err := godeReadAny(dec)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		_, err := dec.Token()
		return out, err
	}
	r := godeNewRecord[any]()
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, err
		}
		v, err := godeReadAny(dec)
		if err != nil {
			return nil, err
		}
		r.Set(kt.(string), v)
	}
	_, err = dec.Token()
	return r, err
}`},

	// Strings index by UTF-16 code units, as JavaScript does.
	"godeUnits": {imports: []string{"unicode/utf16"}, code: `
func godeUnits(s string) []uint16 { return utf16.Encode([]rune(s)) }`},

	"godeFromUnits": {imports: []string{"unicode/utf16"}, code: `
func godeFromUnits(u []uint16) string { return string(utf16.Decode(u)) }`},

	"godeASCII": {code: `
func godeASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}`},

	"godeStrLen": {deps: []string{"godeASCII"}, code: `
func godeStrLen(s string) float64 {
	if godeASCII(s) {
		return float64(len(s))
	}
	n := 0
	for _, r := range s {
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return float64(n)
}`},

	"godeIndex": {imports: []string{"math"}, code: `
// godeIndex converts a relative index argument the way slice() does.
func godeIndex(v float64, n int) int {
	if math.IsNaN(v) {
		return 0
	}
	v = math.Trunc(v)
	if v < 0 {
		v += float64(n)
		if v < 0 {
			return 0
		}
	}
	if v > float64(n) {
		return n
	}
	return int(v)
}`},

	"godeClamp": {imports: []string{"math"}, code: `
// godeClamp converts an index argument the way substring() does.
func godeClamp(v float64, n int) int {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	if v > float64(n) {
		return n
	}
	return int(v)
}`},

	"godeStrSlice": {deps: []string{"godeASCII", "godeUnits", "godeFromUnits", "godeIndex"}, code: `
func godeStrSlice(s string, args ...float64) string {
	if godeASCII(s) {
		start, end := godeIndex(args[0], len(s)), len(s)
		if len(args) > 1 {
			end = godeIndex(args[1], len(s))
		}
		if start >= end {
			return ""
		}
		return s[start:end]
	}
	u := godeUnits(s)
	start, end := godeIndex(args[0], len(u)), len(u)
	if len(args) > 1 {
		end = godeIndex(args[1], len(u))
	}
	if start >= end {
		return ""
	}
	return godeFromUnits(u[start:end])
}`},

	"godeSubstring": {deps: []string{"godeUnits", "godeFromUnits", "godeClamp"}, code: `
func godeSubstring(s string, args ...float64) string {
	u := godeUnits(s)
	start, end := godeClamp(args[0], len(u)), len(u)
	if len(args) > 1 {
		end = godeClamp(args[1], len(u))
	}
	if start > end {
		start, end = end, start
	}
	return godeFromUnits(u[start:end])
}`},

	"godeCharAt": {deps: []string{"godeUnits", "godeFromUnits"}, code: `
func godeCharAt(s string, i float64) string {
	u := godeUnits(s)
	if i < 0 || i >= float64(len(u)) || i != i {
		return ""
	}
	return godeFromUnits(u[int(i) : int(i)+1])
}`},

	"godeIndexOf": {imports: []string{"strings"}, deps: []string{"godeStrLen"}, code: `
func godeIndexOf(s, sub string) float64 {
	i := strings.Index(s, sub)
	if i < 0 {
		return -1
	}
	return godeStrLen(s[:i])
}`},

	"godeLastIndexOf": {imports: []string{"strings"}, deps: []string{"godeStrLen"}, code: `
func godeLastIndexOf(s, sub string) float64 {
	i := strings.LastIndex(s, sub)
	if i < 0 {
		return -1
	}
	return godeStrLen(s[:i])
}`},

	"godeRepeat": {imports: []string{"strings"}, code: `
func godeRepeat(s string, n float64) string {
	if n < 0 || n != n {
		panic("RangeError: Invalid count value")
	}
	return strings.Repeat(s, int(n))
}`},

	"godePad": {deps: []string{"godeStrLen", "godeUnits", "godeFromUnits"}, code: `
func godePad(s string, n float64, pad []string) string {
	fill := " "
	if len(pad) > 0 {
		fill = pad[0]
	}
	missing := int(n) - int(godeStrLen(s))
	if missing <= 0 || fill == "" {
		return ""
	}
	var u []uint16
	f := godeUnits(fill)
	for len(u) < missing {
		u = append(u, f...)
	}
	return godeFromUnits(u[:missing])
}`},

	"godePadStart": {deps: []string{"godePad"}, code: `
func godePadStart(s string, n float64, pad ...string) string { return godePad(s, n, pad) + s }`},

	"godePadEnd": {deps: []string{"godePad"}, code: `
func godePadEnd(s string, n float64, pad ...string) string { return s + godePad(s, n, pad) }`},

	"godeJoinNum": {imports: []string{"strings"}, deps: []string{"godeNumStr"}, code: `
func godeJoinNum(xs []float64, sep string) string {
	parts := make([]string, len(xs))
	for i, x := range xs {
		parts[i] = godeNumStr(x)
	}
	return strings.Join(parts, sep)
}`},

	"godeJoinBool": {imports: []string{"strconv", "strings"}, code: `
func godeJoinBool(xs []bool, sep string) string {
	parts := make([]string, len(xs))
	for i, x := range xs {
		parts[i] = strconv.FormatBool(x)
	}
	return strings.Join(parts, sep)
}`},

	"godeArrSlice": {deps: []string{"godeIndex"}, code: `
func godeArrSlice[T any](xs []T, args ...float64) []T {
	start, end := 0, len(xs)
	if len(args) > 0 {
		start = godeIndex(args[0], len(xs))
	}
	if len(args) > 1 {
		end = godeIndex(args[1], len(xs))
	}
	if start >= end {
		return []T{}
	}
	return append([]T{}, xs[start:end]...)
}`},

	"godeConcat": {code: `
func godeConcat[T any](a, b []T) []T {
	out := make([]T, 0, len(a)+len(b))
	return append(append(out, a...), b...)
}`},

	"godeSort": {imports: []string{"sort"}, code: `
// godeSort sorts xs in place, stably, as Array.prototype.sort does with a
// compare function: a negative result puts a first, NaN is 0.
func godeSort[T any](xs []T, cmp func(T, T) float64) []T {
	sort.SliceStable(xs, func(i, j int) bool { return cmp(xs[i], xs[j]) < 0 })
	return xs
}`},

	"godeSortBy": {deps: []string{"godeLessUTF16"}, imports: []string{"sort"}, code: `
// godeSortBy sorts xs in place, stably, by the text of each element, as
// Array.prototype.sort does without a compare function.
func godeSortBy[T any](xs []T, text func(T) string) []T {
	keys := make([]string, len(xs))
	for i, x := range xs {
		keys[i] = text(x)
	}
	idx := make([]int, len(xs))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(i, j int) bool { return godeLessUTF16(keys[idx[i]], keys[idx[j]]) })
	sorted := make([]T, len(xs))
	for i, k := range idx {
		sorted[i] = xs[k]
	}
	copy(xs, sorted)
	return xs
}`},

	"godeLessUTF16": {imports: []string{"unicode/utf8"}, code: `
// godeLessUTF16 compares strings by UTF-16 code units, as JavaScript does.
func godeLessUTF16(a, b string) bool {
	for a != "" && b != "" {
		r1, n1 := utf8.DecodeRuneInString(a)
		r2, n2 := utf8.DecodeRuneInString(b)
		if r1 != r2 {
			u1, u2 := r1, r2
			if u1 >= 0x10000 {
				u1 = 0xD800 + (u1-0x10000)>>10
			}
			if u2 >= 0x10000 {
				u2 = 0xD800 + (u2-0x10000)>>10
			}
			if u1 != u2 {
				return u1 < u2
			}
			return r1 < r2
		}
		a, b = a[n1:], b[n2:]
	}
	return a == "" && b != ""
}`},

	"godeReverse": {imports: []string{"slices"}, code: `
func godeReverse[T any](xs []T) []T {
	slices.Reverse(xs)
	return xs
}`},

	"godeFlat": {code: `
// godeFlat is xs.flat(): the elements of the arrays xs holds, in a new
// array.
func godeFlat[T any](xs [][]T) []T {
	out := []T{}
	for _, x := range xs {
		out = append(out, x...)
	}
	return out
}`},

	"godeFlatMap": {code: `
func godeFlatMap[T, R any](xs []T, f func(T, float64) []R) []R {
	out := []R{}
	for i, x := range xs {
		out = append(out, f(x, float64(i))...)
	}
	return out
}`},

	"godeGrow": {code: `
// godeGrow makes *xs long enough to set element i, as setting past the
// end of a JavaScript array does.
func godeGrow[T any](xs *[]T, i float64) {
	if n := int(i); n >= len(*xs) && i == float64(n) && n < 1<<30 {
		*xs = append(*xs, make([]T, n+1-len(*xs))...)
	}
}`},
	"godeGroupBy": {deps: []string{"godeRecord"}, code: `
// godeGroupBy is Object.groupBy: an object without a prototype of the
// items by key, in the order the keys come.
func godeGroupBy[T any](xs []T, f func(T, float64) string) *godeRecord[[]T] {
	r := godeNewRecord[[]T]()
	r.nullProto = true
	for i, x := range xs {
		k := f(x, float64(i))
		r.Set(k, append(r.Get(k), x))
	}
	return r
}`},
	"godeMapGroupBy": {deps: []string{"godeOrdMap"}, code: `
// godeMapGroupBy is Map.groupBy.
func godeMapGroupBy[T any, K comparable](xs []T, f func(T, float64) K) *godeOrdMap[K, []T] {
	m := godeNewMap[K, []T]()
	for i, x := range xs {
		k := f(x, float64(i))
		v, _ := m.Get(k)
		m.Set(k, append(v, x))
	}
	return m
}`},
	"godeClone": {imports: []string{"reflect", "unsafe"}, code: `
// godeClone is structuredClone: a deep copy, which keeps shared and
// circular references as they are among the copies.
func godeClone[T any](v T) T {
	in := reflect.ValueOf(&v).Elem()
	return godeCloneValue(in, map[uintptr]reflect.Value{}).Interface().(T)
}

// godeSettable is v, where it can be read and set even when it came
// from an unexported field.
func godeSettable(v reflect.Value) reflect.Value {
	return reflect.NewAt(v.Type(), unsafe.Pointer(v.UnsafeAddr())).Elem()
}

func godeCloneValue(v reflect.Value, seen map[uintptr]reflect.Value) reflect.Value {
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return v
		}
		if c, ok := seen[v.Pointer()]; ok {
			return c
		}
		c := reflect.New(v.Type().Elem())
		seen[v.Pointer()] = c
		godeCloneInto(c.Elem(), godeSettable(v.Elem()), seen)
		return c
	case reflect.Slice:
		if v.IsNil() {
			return reflect.Zero(v.Type())
		}
		c := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		for i := 0; i < v.Len(); i++ {
			godeCloneInto(c.Index(i), v.Index(i), seen)
		}
		return c
	case reflect.Map:
		if v.IsNil() {
			return reflect.Zero(v.Type())
		}
		c := reflect.MakeMapWithSize(v.Type(), v.Len())
		for it := v.MapRange(); it.Next(); {
			c.SetMapIndex(godeCloneValue(it.Key(), seen), godeCloneValue(it.Value(), seen))
		}
		return c
	case reflect.Interface:
		if v.IsNil() {
			return reflect.Zero(v.Type())
		}
		c := reflect.New(v.Type()).Elem()
		c.Set(godeCloneValue(v.Elem(), seen))
		return c
	case reflect.Struct:
		c := reflect.New(v.Type()).Elem()
		src := reflect.New(v.Type()).Elem()
		src.Set(v)
		godeCloneInto(c, src, seen)
		return c
	}
	return v
}

// godeCloneInto sets dst, settable, to a copy of src, addressable.
func godeCloneInto(dst, src reflect.Value, seen map[uintptr]reflect.Value) {
	if src.Kind() != reflect.Struct {
		if src.CanAddr() {
			src = godeSettable(src)
		}
		dst.Set(godeCloneValue(src, seen))
		return
	}
	for i := 0; i < src.NumField(); i++ {
		godeCloneInto(godeSettable(dst.Field(i)), src.Field(i), seen)
	}
}`},
	"godeSameFunc": {imports: []string{"unsafe"}, code: `
// godeSameFunc is f === g of functions: one closure. A Go func value
// points to its closure, made where the function expression ran.
func godeSameFunc[F any](f, g F) bool {
	return *(*unsafe.Pointer)(unsafe.Pointer(&f)) == *(*unsafe.Pointer)(unsafe.Pointer(&g))
}

// godeIndexFunc is fs.indexOf(f) of functions.
func godeIndexFunc[F any](fs []F, f F) int {
	for i, x := range fs {
		if godeSameFunc(x, f) {
			return i
		}
	}
	return -1
}`},
	"godeAdapt": {imports: []string{"sync", "unsafe"}, code: `
type godeAdaptKey struct {
	fn   unsafe.Pointer
	kind string
}

var (
	godeAdaptMu sync.Mutex
	godeAdapted = map[godeAdaptKey]any{}
)

// godeAdapt gives wrap(f), made once for each function f and type kind,
// so that a function stays the same function where it takes fewer
// parameters than its type.
func godeAdapt[F, G any](f F, kind string, wrap func(F) G) G {
	p := *(*unsafe.Pointer)(unsafe.Pointer(&f))
	if p == nil {
		var zero G
		return zero
	}
	k := godeAdaptKey{p, kind}
	godeAdaptMu.Lock()
	defer godeAdaptMu.Unlock()
	if g, ok := godeAdapted[k]; ok {
		return g.(G)
	}
	g := wrap(f)
	godeAdapted[k] = g
	return g
}`},
	"godeMapSlice": {code: `
// godeMapSlice is a new slice of f of each element of xs, nil for nil.
func godeMapSlice[T, U any](xs []T, f func(T) U) []U {
	if xs == nil {
		return nil
	}
	out := make([]U, len(xs))
	for i, x := range xs {
		out[i] = f(x)
	}
	return out
}`},
	"godeMap": {code: `
func godeMap[T, R any](xs []T, f func(T, float64) R) []R {
	out := make([]R, len(xs))
	for i, x := range xs {
		out[i] = f(x, float64(i))
	}
	return out
}`},

	"godeFilter": {code: `
func godeFilter[T any](xs []T, f func(T, float64) bool) []T {
	out := []T{}
	for i, x := range xs {
		if f(x, float64(i)) {
			out = append(out, x)
		}
	}
	return out
}`},

	"godeFind": {code: `
func godeFind[T any](xs []T, f func(T, float64) bool) T {
	for i, x := range xs {
		if f(x, float64(i)) {
			return x
		}
	}
	var zero T
	return zero
}`},

	"godeCatch": {code: `
// godeThrown carries an error out of the callback of a built-in method.
type godeThrown struct{ err error }

// godeCatch runs f, returning the error a callback in it threw.
func godeCatch(f func()) (err error) {
	defer func() {
		if r := recover(); r != nil {
			t, ok := r.(godeThrown)
			if !ok {
				panic(r)
			}
			err = t.err
		}
	}()
	f()
	return nil
}`},

	"godeCharCodeAt": {imports: []string{"math"}, deps: []string{"godeUnits"}, code: `
// godeCharCodeAt is s.charCodeAt(i): the UTF-16 code unit at i, NaN
// past the end.
func godeCharCodeAt(s string, i float64) float64 {
	if i != i {
		i = 0
	}
	i = math.Trunc(i)
	if i < 0 {
		return math.NaN()
	}
	if i < float64(len(s)) {
		n, ascii := int(i), true
		for k := 0; k <= n; k++ {
			if s[k] >= 0x80 {
				ascii = false
				break
			}
		}
		if ascii {
			return float64(s[n])
		}
	}
	u := godeUnits(s)
	if i >= float64(len(u)) {
		return math.NaN()
	}
	return float64(u[int(i)])
}`},

	"godeCodePointAt": {imports: []string{"math", "unicode/utf16"}, deps: []string{"godeUnits"}, code: `
// godeCodePointAt is s.codePointAt(i): the code point starting at the
// UTF-16 unit i, undefined past the end.
func godeCodePointAt(s string, i float64) *float64 {
	if i != i {
		i = 0
	}
	i = math.Trunc(i)
	u := godeUnits(s)
	if i < 0 || i >= float64(len(u)) {
		return nil
	}
	n := int(i)
	v := float64(u[n])
	if utf16.IsSurrogate(rune(u[n])) && n+1 < len(u) {
		if r := utf16.DecodeRune(rune(u[n]), rune(u[n+1])); r != 0xFFFD {
			v = float64(r)
		}
	}
	return &v
}`},

	"godeFromCodes": {imports: []string{"fmt", "math", "unicode/utf16"}, code: `
// godeFromCodes is String.fromCharCode(...units), or with points
// String.fromCodePoint(...points).
func godeFromCodes(points bool, codes ...float64) string {
	var u []uint16
	for _, c := range codes {
		if points {
			r := rune(c)
			if c != math.Trunc(c) || c < 0 || c > 0x10FFFF {
				panic("RangeError: Invalid code point " + fmt.Sprint(c))
			}
			u = append(u, utf16.Encode([]rune{r})...)
			continue
		}
		if c != c || math.IsInf(c, 0) {
			c = 0
		}
		u = append(u, uint16(int64(math.Mod(math.Trunc(c), 65536))))
	}
	return string(utf16.Decode(u))
}`},

	"godeEncodeURI": {imports: []string{"strings"}, code: `
// godeEncodeURI is encodeURIComponent (or encodeURI, keeping more): the
// UTF-8 bytes of every other character as %XX.
func godeEncodeURI(s, keep string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c < 0x80 && strings.IndexByte(keep, c) >= 0 {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(hex[c>>4])
		b.WriteByte(hex[c&15])
	}
	return b.String()
}`},

	"godeDecodeURI": {imports: []string{"strings", "unicode/utf8"}, deps: []string{"godeNamedError"}, code: `
// godeDecodeURI is decodeURIComponent, or decodeURI keeping the escapes
// of reserved characters: a URIError on a malformed escape.
func godeDecodeURI(s, reserved string) (string, error) {
	if strings.IndexByte(s, '%') < 0 {
		return s, nil
	}
	malformed := &godeNamedError{"URIError", "URI malformed"}
	unhex := func(i int) (byte, bool) {
		if i+3 > len(s) || s[i] != '%' {
			return 0, false
		}
		var v byte
		for _, c := range []byte{s[i+1], s[i+2]} {
			switch {
			case '0' <= c && c <= '9':
				c -= '0'
			case 'a' <= c && c <= 'f':
				c -= 'a' - 10
			case 'A' <= c && c <= 'F':
				c -= 'A' - 10
			default:
				return 0, false
			}
			v = v<<4 | c
		}
		return v, true
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] != '%' {
			b.WriteByte(s[i])
			i++
			continue
		}
		c, ok := unhex(i)
		if !ok {
			return "", malformed
		}
		if c < 0x80 {
			if strings.IndexByte(reserved, c) >= 0 {
				b.WriteString(s[i : i+3])
			} else {
				b.WriteByte(c)
			}
			i += 3
			continue
		}
		n := 0
		for c<<n&0x80 != 0 {
			n++
		}
		if n < 2 || n > 4 {
			return "", malformed
		}
		buf := []byte{c}
		i += 3
		for k := 1; k < n; k++ {
			d, ok := unhex(i)
			if !ok || d&0xC0 != 0x80 {
				return "", malformed
			}
			buf = append(buf, d)
			i += 3
		}
		if r, size := utf8.DecodeRune(buf); r == utf8.RuneError || size != n {
			return "", malformed
		}
		b.Write(buf)
	}
	return b.String(), nil
}`},

	"godeRecordHas": {deps: []string{"godeRecord"}, code: `
func godeRecordHas[T any](r *godeRecord[T], k string) bool {
	_, ok := r.Lookup(k)
	return ok
}`},

	"godeIterOf": {code: `
// godeIterOf iterates over xs, read as it is when each value is asked
// for, as JavaScript's array iterator does.
func godeIterOf[T any](xs []T) func() (T, bool) {
	i := 0
	return func() (T, bool) {
		if i >= len(xs) {
			var zero T
			return zero, false
		}
		i++
		return xs[i-1], true
	}
}`},

	"godeGen": {imports: []string{"runtime"}, code: `
// godeGenStop stops a generator's body when nothing can ask it for
// values any more.
type godeGenStop struct{ stop func() }

// godeGen is the iterator of a generator: next as iter.Pull makes it, the
// body stopped once it ends or once the iterator is unreachable.
func godeGen[T any](next func() (T, bool), stop func()) func() (T, bool) {
	h := &godeGenStop{stop}
	runtime.SetFinalizer(h, func(h *godeGenStop) { h.stop() })
	done := false
	return func() (T, bool) {
		if done {
			var zero T
			return zero, false
		}
		v, ok := next()
		if !ok {
			done = true
			runtime.SetFinalizer(h, nil)
			h.stop()
		}
		return v, ok
	}
}`},

	"godeOptUnset": {code: `
// godeOptUnset is an option that may be undefined: unset when it is,
// else its value as godeNumOpts holds it.
func godeOptUnset[T, R any](v *T, unset R, conv func(T) R) R {
	if v == nil {
		return unset
	}
	return conv(*v)
}`},

	"godeBoolOpt": {code: `
// godeBoolOpt is a boolean option of godeNumOpts: 1 for true, 2 for false.
func godeBoolOpt(b bool) int {
	if b {
		return 1
	}
	return 2
}`},

	"godeRel": {imports: []string{"math"}, deps: []string{"godeToNumber"}, code: `
// godeRel is x < y, <=, > or >= of strings, numbers or booleans, as
// JavaScript compares them: two strings by their characters, else as
// numbers, false when either is NaN.
func godeRel(op string, x, y any) bool {
	if a, ok := x.(string); ok {
		if b, ok := y.(string); ok {
			switch op {
			case "<":
				return a < b
			case "<=":
				return a <= b
			case ">":
				return a > b
			}
			return a >= b
		}
	}
	num := func(v any) float64 {
		switch v := v.(type) {
		case float64:
			return v
		case bool:
			if v {
				return 1
			}
			return 0
		case int:
			return float64(v)
		case string:
			return godeToNumber(v)
		case nil:
			return 0
		}
		return math.NaN()
	}
	a, b := num(x), num(y)
	switch op {
	case "<":
		return a < b
	case "<=":
		return a <= b
	case ">":
		return a > b
	}
	return a >= b
}`},

	"godeCausedError": {code: `
// godeCausedError is new Error(message, { cause }), or another native
// error made so.
type godeCausedError struct {
	name, msg string
	cause     any
}

func godeNewCausedError(name, msg string, has bool, cause func() any) error {
	e := &godeCausedError{name: name, msg: msg}
	if has {
		e.cause = cause()
	}
	return e
}

func (e *godeCausedError) Error() string       { return e.msg }
func (e *godeCausedError) GodeErrName() string { return e.name }
func (e *godeCausedError) GodeErrCause() any   { return e.cause }`},

	"godeErrCause": {code: `
// godeErrCause is err.cause: what new Error(message, { cause }) was
// given, or undefined.
func godeErrCause(err error) any {
	if c, ok := err.(interface{ GodeErrCause() any }); ok {
		return c.GodeErrCause()
	}
	return nil
}`},

	"godeErrHeader": {code: `
// godeErrHeader is the first line of an error's stack: "Name: message",
// or the name alone.
func godeErrHeader(name, msg string) string {
	if msg == "" {
		return name
	}
	return name + ": " + msg
}`},

	"godeErrStack": {deps: []string{"godeErrName", "godeErrHeader"}, code: `
// godeErrStack is err.stack: its first line, as V8 writes it; gode has no
// JavaScript frames to add.
func godeErrStack(err error) string {
	if s, ok := err.(interface{ GodeErrStack() string }); ok {
		return s.GodeErrStack()
	}
	return godeErrHeader(godeErrName(err), err.Error())
}`},

	"godeNamedError": {code: `
// godeNamedError is new RangeError(message), and the other native errors
// but Error: its name is told by godeErrName.
type godeNamedError struct{ name, msg string }

func (e *godeNamedError) Error() string       { return e.msg }
func (e *godeNamedError) GodeErrName() string { return e.name }`},

	"godeFill": {code: `
// godeFill is xs.fill(v, start, end): v from start to end, which count
// from the end when negative.
func godeFill[T any](xs []T, v T, bounds ...float64) []T {
	n := len(xs)
	at := func(i int, def int) int {
		if i >= len(bounds) || bounds[i] != bounds[i] {
			if i < len(bounds) {
				return 0 // NaN
			}
			return def
		}
		k := int(bounds[i])
		if k < 0 {
			k += n
		}
		return max(0, min(k, n))
	}
	for i := at(0, 0); i < at(1, n); i++ {
		xs[i] = v
	}
	return xs
}`},

	"godeLimit": {code: `
// godeLimit is the first n of xs, as split's limit keeps them.
func godeLimit[T any](xs []T, n float64) []T {
	if n >= 0 && n < float64(len(xs)) {
		return xs[:int(n)]
	}
	return xs
}`},

	"godeArrayEntries": {code: `
// godeArrayEntries is xs.entries(), keys() or values(): an iterator over
// the elements, made into T with their indexes.
func godeArrayEntries[V, T any](xs []V, mk func(float64, V) T) func() (T, bool) {
	i := 0
	return func() (T, bool) {
		if i < len(xs) {
			i++
			return mk(float64(i-1), xs[i-1]), true
		}
		var zero T
		return zero, false
	}
}`},

	"godeStrPrim": {imports: []string{"reflect", "strconv", "strings"}, deps: []string{"godeNumStr", "godeErrString", "godeNull"}, code: `
// godeStrPrim is String(v) of an unknown: a string, number or boolean as
// itself, null, an error as "Name: message", an array as its elements
// joined by commas, another object as "[object Object]".
func godeStrPrim(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case float64:
		return godeNumStr(v)
	case bool:
		return strconv.FormatBool(v)
	case nil:
		return "undefined"
	case godeNullT:
		return "null"
	case error:
		return godeErrString(v)
	case interface{ GodeSym() string }:
		return v.GodeSym()
	case interface{ ToString() string }:
		// An object of a class with a toString(), as JavaScript calls it.
		return v.ToString()
	}
	if r := reflect.ValueOf(v); r.Kind() == reflect.Slice {
		parts := make([]string, r.Len())
		for i := range parts {
			if e := r.Index(i); !(e.Kind() == reflect.Interface || e.Kind() == reflect.Pointer) || !e.IsNil() {
				parts[i] = godeStrPrim(e.Interface())
			}
		}
		return strings.Join(parts, ",")
	}
	return "[object Object]"
}`},

	"godeJSONIndent": {imports: []string{"bytes", "encoding/json"}, code: `
// godeJSONIndent writes JSON as JSON.stringify(v, null, indent) does:
// each value on a line of its own, [] and {} kept.
func godeJSONIndent(s, indent string) string {
	if indent == "" {
		return s
	}
	var b bytes.Buffer
	if json.Indent(&b, []byte(s), "", indent) != nil {
		return s // undefined
	}
	return b.String()
}`},

	"godeJSONSpace": {code: `
// godeJSONSpace is the indentation of JSON.stringify(v, null, n): n
// spaces, at most 10.
func godeJSONSpace(n float64) string {
	k := int(min(max(n, 0), 10))
	return "          "[:k]
}`},

	"godeIndexIn": {code: `
// godeIndexIn is i as an index of an array of n elements, if it is one.
func godeIndexIn(i float64, n int) (int, bool) {
	k := int(i)
	return k, float64(k) == i && k >= 0 && k < n
}`},

	"godeI32": {imports: []string{"math"}, code: `
// godeI32 is ToInt32: the 32-bit integer bitwise operators work on.
func godeI32(x float64) int32 {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return 0
	}
	return int32(uint32(int64(math.Mod(math.Trunc(x), 4294967296))))
}`},

	"godeElem": {code: `
// godeElem is xs[i] of const [a, b] = xs: the zero value past the end.
func godeElem[T any](xs []T, i int) T {
	if i < len(xs) {
		return xs[i]
	}
	var zero T
	return zero
}`},

	"godeSleepHeld": {deps: []string{"godeSleep", "godeHeld"}, imports: []string{"context"}, code: `
// godeSleepHeld is godeSleep letting go of the module lock while it waits.
func godeSleepHeld(ctx context.Context, ms float64) error {
	godeWait(ctx)
	defer godeResume(ctx)
	return godeSleep(ctx, ms)
}`},

	"godeSleep": {imports: []string{"context", "time"}, code: `
// godeSleep waits ms milliseconds, as setTimeout, unless ctx ends first.
func godeSleep(ctx context.Context, ms float64) error {
	if !(ms > 0) {
		ms = 0
	}
	t := time.NewTimer(time.Duration(ms * float64(time.Millisecond)))
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}`},

	"godeCallV": {deps: []string{"godeCatch"}, code: `
// godeCallV calls a function value, returning the error it threw.
func godeCallV[R any](f func() R) (r R, err error) {
	err = godeCatch(func() { r = f() })
	return r, err
}

func godeCallV0(f func()) error {
	return godeCatch(f)
}`},

	"godeAssertAll": {code: `
// godeAssertAll converts values a type guard has checked to their type.
func godeAssertAll[T any](xs []any) []T {
	out := make([]T, len(xs))
	for i, x := range xs {
		out[i] = x.(T)
	}
	return out
}`},

	"godeDerefAll": {code: `
// godeDerefAll reads pointers a type guard has checked are not nil.
func godeDerefAll[T any](xs []*T) []T {
	out := make([]T, len(xs))
	for i, x := range xs {
		out[i] = *x
	}
	return out
}`},

	"godeFindAs": {code: `
// godeFindAs finds a value a type guard checks, as its type.
func godeFindAs[T any](xs []any, f func(any, float64) bool) *T {
	for i, x := range xs {
		if f(x, float64(i)) {
			v := x.(T)
			return &v
		}
	}
	return nil
}`},

	"godeFindLast": {code: `
func godeFindLast[T any](xs []T, f func(T, float64) bool) T {
	for i := len(xs) - 1; i >= 0; i-- {
		if f(xs[i], float64(i)) {
			return xs[i]
		}
	}
	var zero T
	return zero
}`},

	"godeFindLastPtr": {code: `
func godeFindLastPtr[T any](xs []T, f func(T, float64) bool) *T {
	for i := len(xs) - 1; i >= 0; i-- {
		if f(xs[i], float64(i)) {
			x := xs[i]
			return &x
		}
	}
	return nil
}`},

	"godeFindLastAs": {code: `
func godeFindLastAs[T any](xs []any, f func(any, float64) bool) *T {
	for i := len(xs) - 1; i >= 0; i-- {
		if f(xs[i], float64(i)) {
			v := xs[i].(T)
			return &v
		}
	}
	return nil
}`},

	"godeFindLastIndex": {code: `
func godeFindLastIndex[T any](xs []T, f func(T, float64) bool) float64 {
	for i := len(xs) - 1; i >= 0; i-- {
		if f(xs[i], float64(i)) {
			return float64(i)
		}
	}
	return -1
}`},

	"godeWith": {code: `
// godeWith is xs.with(i, v): a copy with element i, from the end when
// negative, set; out of range throws a RangeError.
func godeWith[T any](xs []T, i float64, v T) []T {
	n := int(i)
	if n < 0 {
		n += len(xs)
	}
	if n < 0 || n >= len(xs) {
		panic("RangeError: Invalid index : " + godeNumStr(i))
	}
	out := make([]T, len(xs))
	copy(out, xs)
	out[n] = v
	return out
}`, deps: []string{"godeNumStr"}},

	"godeFindPtr": {code: `
func godeFindPtr[T any](xs []T, f func(T, float64) bool) *T {
	for i, x := range xs {
		if f(x, float64(i)) {
			return &x
		}
	}
	return nil
}`},

	"godeFindIndex": {code: `
func godeFindIndex[T any](xs []T, f func(T, float64) bool) float64 {
	for i, x := range xs {
		if f(x, float64(i)) {
			return float64(i)
		}
	}
	return -1
}`},

	"godeSome": {code: `
func godeSome[T any](xs []T, f func(T, float64) bool) bool {
	for i, x := range xs {
		if f(x, float64(i)) {
			return true
		}
	}
	return false
}`},

	"godeEvery": {code: `
func godeEvery[T any](xs []T, f func(T, float64) bool) bool {
	for i, x := range xs {
		if !f(x, float64(i)) {
			return false
		}
	}
	return true
}`},

	"godeForEach": {code: `
func godeForEach[T any](xs []T, f func(T, float64)) {
	for i, x := range xs {
		f(x, float64(i))
	}
}`},

	"godeForEachR": {code: `
// godeForEachR is forEach with a callback that returns a value.
func godeForEachR[T, R any](xs []T, f func(T, float64) R) {
	for i, x := range xs {
		f(x, float64(i))
	}
}`},

	"godeLocaleCompare": {imports: []string{"strings", "unicode", "unicode/utf8"}, code: `
// godeCollTable holds, for the runes below U+0180, the weights ICU's root
// collation gives them, as Node compares strings: primary<<16 |
// secondary<<8 | tertiary, 0 for ignorable runes, all ones for runes that
// expand to two. The secondary and tertiary weights rank runes with the
// same primary (and secondary) weight.
var godeCollTable = [0x180]uint32{
	0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x10000, 0x20000, 0x30000,
	0x40000, 0x50000, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0,
	0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x60000, 0xc0000, 0x130000, 0x230000,
	0x3b0000, 0x240000, 0x220000, 0x120000, 0x160000, 0x170000, 0x1f0000, 0x2e0000, 0x90000, 0x80000, 0x100000, 0x200000,
	0x3e0000, 0x3f0000, 0x420000, 0x430000, 0x450000, 0x460000, 0x470000, 0x480000, 0x490000, 0x4a0000, 0xb0000, 0xa0000,
	0x320000, 0x330000, 0x340000, 0xe0000, 0x1e0000, 0x4b0001, 0x4c0001, 0x4d0001, 0x4e0001, 0x4f0001, 0x500001, 0x510001,
	0x520001, 0x530001, 0x550001, 0x560001, 0x570001, 0x580001, 0x590001, 0x5c0001, 0x5d0001, 0x5e0001, 0x600001, 0x610001,
	0x620001, 0x640001, 0x650001, 0x660001, 0x670001, 0x680001, 0x690001, 0x180000, 0x210000, 0x190000, 0x270000, 0x70000,
	0x250000, 0x4b0000, 0x4c0000, 0x4d0000, 0x4e0000, 0x4f0000, 0x500000, 0x510000, 0x520000, 0x530000, 0x550000, 0x560000,
	0x570000, 0x580000, 0x590000, 0x5c0000, 0x5d0000, 0x5e0000, 0x600000, 0x610000, 0x620000, 0x640000, 0x650000, 0x660000,
	0x670000, 0x680000, 0x690000, 0x1a0000, 0x360000, 0x1b0000, 0x380000, 0x0, 0x0, 0x0, 0x0, 0x0,
	0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0,
	0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0,
	0x0, 0x0, 0x0, 0x0, 0x60001, 0xd0000, 0x3a0000, 0x3c0000, 0x390000, 0x3d0000, 0x370000, 0x1c0000,
	0x290000, 0x2c0000, 0x4b0002, 0x140000, 0x350000, 0x0, 0x2d0000, 0x280000, 0x2b0000, 0x2f0000, 0x420001, 0x430001,
	0x260000, 0x6c0000, 0x1d0000, 0x110000, 0x2a0000, 0x3f0001, 0x5c0002, 0x150000, 0x410000, 0x400000, 0x440000, 0xf0000,
	0x4b0201, 0x4b0101, 0x4b0401, 0x4b0701, 0x4b0601, 0x4b0501, 0xffffffff, 0x4d0501, 0x4f0201, 0x4f0101, 0x4f0401, 0x4f0601,
	0x530201, 0x530101, 0x530401, 0x530501, 0x4e0301, 0x5a0001, 0x5c0201, 0x5c0101, 0x5c0401, 0x5c0701, 0x5c0501, 0x310000,
	0x5c0801, 0x640201, 0x640101, 0x640401, 0x640601, 0x680101, 0x6a0001, 0xffffffff, 0x4b0200, 0x4b0100, 0x4b0400, 0x4b0700,
	0x4b0600, 0x4b0500, 0xffffffff, 0x4d0500, 0x4f0200, 0x4f0100, 0x4f0400, 0x4f0600, 0x530200, 0x530100, 0x530400, 0x530500,
	0x4e0300, 0x5a0000, 0x5c0200, 0x5c0100, 0x5c0400, 0x5c0700, 0x5c0500, 0x300000, 0x5c0800, 0x640200, 0x640100, 0x640400,
	0x640600, 0x680100, 0x6a0000, 0x680300, 0x4b0901, 0x4b0900, 0x4b0301, 0x4b0300, 0x4b0801, 0x4b0800, 0x4d0101, 0x4d0100,
	0x4d0201, 0x4d0200, 0x4d0401, 0x4d0400, 0x4d0301, 0x4d0300, 0x4e0101, 0x4e0100, 0x4e0201, 0x4e0200, 0x4f0901, 0x4f0900,
	0x4f0301, 0x4f0300, 0x4f0701, 0x4f0700, 0x4f0801, 0x4f0800, 0x4f0501, 0x4f0500, 0x510201, 0x510200, 0x510101, 0x510100,
	0x510301, 0x510300, 0x510401, 0x510400, 0x520101, 0x520100, 0x520201, 0x520200, 0x530601, 0x530600, 0x530901, 0x530900,
	0x530301, 0x530300, 0x530801, 0x530800, 0x530700, 0x540000, 0xffffffff, 0xffffffff, 0x550101, 0x550100, 0x560101, 0x560100,
	0x5f0000, 0x570101, 0x570100, 0x570301, 0x570300, 0x570201, 0x570200, 0x570501, 0x570500, 0x570401, 0x570400, 0x590101,
	0x590100, 0x590301, 0x590300, 0x590201, 0x590200, 0x6b0000, 0x5b0001, 0x5b0000, 0x5c0901, 0x5c0900, 0x5c0301, 0x5c0300,
	0x5c0601, 0x5c0600, 0xffffffff, 0xffffffff, 0x600101, 0x600100, 0x600301, 0x600300, 0x600201, 0x600200, 0x610101, 0x610100,
	0x610201, 0x610200, 0x610401, 0x610400, 0x610301, 0x610300, 0x620201, 0x620200, 0x620101, 0x620100, 0x630001, 0x630000,
	0x640801, 0x640800, 0x640a01, 0x640a00, 0x640301, 0x640300, 0x640501, 0x640500, 0x640701, 0x640700, 0x640901, 0x640900,
	0x660101, 0x660100, 0x680201, 0x680200, 0x680301, 0x690101, 0x690100, 0x690301, 0x690300, 0x690201, 0x690200, 0x610500,
}

type godeCE struct {
	p    int32
	s, t uint8
	num  string // digits, with numeric: true
}

func godeExpand(ces []godeCE, r rune) []godeCE {
	switch r {
	case 198:
		return append(ces, godeCE{p: 0x4b, s: 0x0, t: 4}, godeCE{p: 0x4f, s: 0x0, t: 4})
	case 223:
		return append(ces, godeCE{p: 0x61, s: 0x0, t: 3}, godeCE{p: 0x61, s: 0x0, t: 3})
	case 230:
		return append(ces, godeCE{p: 0x4b, s: 0x0, t: 3}, godeCE{p: 0x4f, s: 0x0, t: 3})
	case 306:
		return append(ces, godeCE{p: 0x53, s: 0x0, t: 4}, godeCE{p: 0x55, s: 0x0, t: 4})
	case 307:
		return append(ces, godeCE{p: 0x53, s: 0x0, t: 3}, godeCE{p: 0x55, s: 0x0, t: 3})
	case 338:
		return append(ces, godeCE{p: 0x5c, s: 0x0, t: 4}, godeCE{p: 0x4f, s: 0x0, t: 4})
	case 339:
		return append(ces, godeCE{p: 0x5c, s: 0x0, t: 3}, godeCE{p: 0x4f, s: 0x0, t: 3})
	}
	return ces
}

// godeCollElems is s as collation elements.
func godeCollElems(s string, numeric bool) []godeCE {
	var ces []godeCE
	for i := 0; i < len(s); {
		if numeric && s[i] >= '0' && s[i] <= '9' {
			j := i
			for j < len(s) && s[j] >= '0' && s[j] <= '9' {
				j++
			}
			n := strings.TrimLeft(s[i:j], "0")
			ces = append(ces, godeCE{p: 62, num: n})
			i = j
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		if r < 0x180 {
			w := godeCollTable[r]
			switch w {
			case 0:
			case 0xFFFFFFFF:
				ces = godeExpand(ces, r)
			default:
				ces = append(ces, godeCE{p: int32(w >> 16), s: uint8(w >> 8), t: uint8(w)})
			}
			continue
		}
		// Past the table: by code point, lower case first.
		lower := unicode.ToLower(r)
		var t uint8
		if lower != r {
			t = 1
		}
		ces = append(ces, godeCE{p: 0x10000 + lower, t: t})
	}
	return ces
}

// godeLocaleCompare is a.localeCompare(b), with options numeric and
// sensitivity: ICU's root collation, for Latin text.
func godeLocaleCompare(a, b string, numeric bool, sensitivity string) float64 {
	if a == b {
		return 0
	}
	x, y := godeCollElems(a, numeric), godeCollElems(b, numeric)
	sign := func(c int) float64 {
		if c < 0 {
			return -1
		}
		if c > 0 {
			return 1
		}
		return 0
	}
	for i := 0; i < len(x) && i < len(y); i++ {
		if x[i].p != y[i].p {
			return sign(int(x[i].p) - int(y[i].p))
		}
		if x[i].num != y[i].num {
			if len(x[i].num) != len(y[i].num) {
				return sign(len(x[i].num) - len(y[i].num))
			}
			return sign(strings.Compare(x[i].num, y[i].num))
		}
	}
	if len(x) != len(y) {
		return sign(len(x) - len(y))
	}
	if sensitivity == "accent" || sensitivity == "variant" {
		for i := range x {
			if x[i].s != y[i].s {
				return sign(int(x[i].s) - int(y[i].s))
			}
		}
	}
	if sensitivity == "case" || sensitivity == "variant" {
		for i := range x {
			if x[i].t != y[i].t {
				return sign(int(x[i].t) - int(y[i].t))
			}
		}
	}
	return 0
}`},

	"godeReduce1": {code: `
// godeReduce1 is xs.reduce(f): the first element is the initial value.
func godeReduce1[T any](xs []T, f func(T, T, float64) T) T {
	if len(xs) == 0 {
		panic("TypeError: Reduce of empty array with no initial value")
	}
	acc := xs[0]
	for i := 1; i < len(xs); i++ {
		acc = f(acc, xs[i], float64(i))
	}
	return acc
}`},

	"godeReduce": {code: `
func godeReduce[T, A any](xs []T, acc A, f func(A, T, float64) A) A {
	for i, x := range xs {
		acc = f(acc, x, float64(i))
	}
	return acc
}`},
}
