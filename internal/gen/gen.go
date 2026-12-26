// Package gen writes Go source for a program checked by package check.
//
// TypeScript semantics are kept where Go differs: numbers are float64 and
// constant expressions are folded with float64 arithmetic, strings measure
// UTF-16 code units, program objects are pointers so they share like
// JavaScript objects, and errors travel as Go error results.
package gen

import (
	"fmt"
	"go/format"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// Options controls generation.
type Options struct {
	Package string
	// Gonext lists the files of a Next.js app, for BuildGonextApp.
	Gonext []GonextRoute
	// LocalWeb marks a program that uses the Web API (Response,
	// Request, Headers, URL) and is not a Next.js app: it serves no
	// request, so the API's calls of gonext are gode's own.
	LocalWeb bool
	// SSREngine is the engine that renders client components on the
	// server: "v8", or else goja.
	SSREngine string
}

type gen struct {
	// loose counts the adaptLoose being written: an adapter of a port of
	// looser types reads each value whose types differ through its data.
	loose int
	// narrow is set while x as T of an object with more properties is
	// copied: its copies drop what T has not, at every depth.
	narrow bool
	// settling is the settled arrow (check.Info.Settled) being written as
	// the function it is, before it is run.
	settling *syntax.ArrowFunc

	// localWeb: the Web API's calls of gonext are gode's own (see
	// Options.LocalWeb).
	localWeb bool
	// ssrEngine is Options.SSREngine.
	ssrEngine string
	// throwingNames are the Go names of the program's functions that
	// throw (namedThrowing).
	throwingNames map[string]bool
	subst         map[syntax.Expr]substitute
	// loops are the loops around the statement being written, innermost
	// last: continue in a do...while jumps to its condition.
	loops []*loopCtx
	// jsLabels and goLabels name the labeled loops: their label in the
	// program, and in Go when Go needs one.
	jsLabels, goLabels map[syntax.Stmt]string
	info               *check.Info
	out                *strings.Builder
	indent             int
	imports            map[string]bool
	helpers            map[string]bool
	// unionGetters names the functions reading a property of a union of
	// object types, by property and members; unionCode is their code.
	unionGetters map[string]string
	unionCode    []string
	temps        int
	groups       int
	exits        int // try statements that a return, break or continue leaves
	fn           *fnState
	// reads counts the uses of each symbol that Go considers a use, which
	// excludes being the target of an assignment.
	reads map[*check.Symbol]int
	// impl maps functions that take the module lock to the name of their
	// unlocked body, which internal calls use.
	impl map[*check.FuncInfo]string
	// locking is set when some code takes the module lock: Promise.all
	// then counts its branches, for awaits to let go of it.
	locking bool
	// slotLoading emits suspension signals only in apps using a loading
	// boundary inside a named slot. Older apps keep their runtime API.
	slotLoading bool
	// npmCallbacks are the arrows passed as callbacks to npm functions.
	npmCallbacks map[*syntax.ArrowFunc]bool
	// capturesCtx are async arrows the runtime calls with no context, as
	// a Suspense boundary's: they use that of the code around them.
	capturesCtx map[*syntax.ArrowFunc]bool
	// builders are local strings grown with +=, declared as strings.Builder.
	builders map[*check.Symbol]bool
	// builderHint names the capacity hint of each builder; hintVars lists
	// them for declaration.
	builderHint map[*check.Symbol]string
	hintVars    []string
	hints       int
	// encoders maps Go types to their generated JSON encoders.
	encoders map[string]string
	// dateTables names the tables of date formats, by key and locales.
	dateTables map[string]string
	// jsxSelect holds the value of the <select> whose options are being
	// written, "" outside one.
	jsxSelect string
	// goAliases name the Go packages the program imports, by path.
	goAliases map[string]string
	// jsxTag lets a framework write the elements it gives.
	jsxTag     func(*syntax.JSXElement) (string, bool)
	encoderSrc strings.Builder
	// adapters are the functions written for an instance of a class
	// passed as an interface it implements, by name.
	adapters map[string]bool
	// unionDecoders are the decoders of unions read from unknown values,
	// by key: godeUnionTable, which godeSetAnyOf reads.
	unionDecoders [][2]string
}

// fnState describes the function being written.
type fnState struct {
	result  *check.Type
	yields  *check.Type // what a generator yields
	hasErr  bool        // the Go function returns an error
	ctx     string      // name of the context.Context in scope, "" if none
	tryDeep int         // inside try closures, which return only an error
	// tryExits names, for each try closure the code is in, the variable
	// its return, break or continue sets before leaving it, "" when none
	// does; retVar holds the value returned.
	tryExits []string
	retVar   string
	// npmHeld is set in the body of a callback passed to an npm package,
	// which runs while the JavaScript runtime is held: its npm calls use
	// the wrappers that do not take it.
	npmHeld bool
	// panics is set in the callback of a built-in method, which carries an
	// error out as a panic.
	panics bool
}

// Generate writes the Go file for a checked program.
func Generate(files []*syntax.File, info *check.Info, opts Options) (string, error) {
	g := &gen{
		localWeb:     opts.LocalWeb,
		ssrEngine:    opts.SSREngine,
		info:         info,
		imports:      map[string]bool{},
		helpers:      map[string]bool{},
		unionGetters: map[string]string{},
		npmCallbacks: map[*syntax.ArrowFunc]bool{},
		capturesCtx:  map[*syntax.ArrowFunc]bool{},
		reads:        map[*check.Symbol]int{},
		jsLabels:     map[syntax.Stmt]string{},
		goLabels:     map[syntax.Stmt]string{},
		impl:         map[*check.FuncInfo]string{},

		builders:   map[*check.Symbol]bool{},
		encoders:   map[string]string{},
		dateTables: map[string]string{},

		builderHint: map[*check.Symbol]string{},
	}
	g.countReads(files)
	for _, route := range opts.Gonext {
		if route.Kind == "loading" && strings.Contains(route.Path, "/@") {
			g.slotLoading = true
			break
		}
	}
	body := &strings.Builder{}
	g.out = body

	for _, st := range info.Structs {
		g.line("type %s %s", st.GoName, g.structBody(st))
		g.line("")
		g.getterMethods(st)
		if st.Implemented {
			// An instance passed as this interface: console.log and JSON
			// write the instance.
			g.line("func (this *%s) GodeSelf() any {\nif this == nil {\nreturn nil\n}\nreturn this.godeSrc\n}", st.GoName)
			g.line("")
		}
		// A Person as each interface it extends, embedded.
		path := "this"
		for e := st.Embeds; e != nil; e = e.Embeds {
			path += "." + e.GoName
			g.line("func (this *%s) godeTo%s() *%s {\nif this == nil {\nreturn nil\n}\nreturn &%s\n}", st.GoName, e.GoName, e.GoName, path)
			g.line("")
		}
	}
	for _, fi := range info.Funcs {
		if (fi.UsesModuleState || fi.ReadsState) && !fi.Declare && fi.Owner == nil {
			g.impl[fi] = "impl" + fi.GoName
			g.locking = true
		}
	}
	// A module value holding a function holds its body, not the function
	// that takes the lock: whoever calls a function value holds it.
	for _, mv := range info.ModuleVars {
		g.moduleVar(mv)
	}
	if len(info.ModuleVars) > 0 {
		g.line("")
	}
	for _, r := range info.ClassRefs {
		// A class used as a value: one for the class.
		g.classRef(r)
	}
	if len(info.ClassRefs) > 0 {
		g.line("")
	}
	for _, fi := range info.StaticInits {
		// static { ... } of a class.
		if fi.Type.Throws {
			g.line("var _ = func() bool {\nif err := %s(); err != nil {\npanic(err)\n}\nreturn true\n}()", fi.GoName)
		} else {
			g.line("var _ = func() bool {\n%s()\nreturn true\n}()", fi.GoName)
		}
		g.line("")
	}
	for _, a := range info.Arrows {
		// Route handlers and <Suspense> boundaries take the lock too.
		g.locking = g.locking || a.UsesModuleState || a.ReadsState
	}
	for _, fi := range info.Funcs {
		if fi.Declare {
			if fi.Client > 0 {
				g.clientComponent(fi)
				g.line("")
			}
			continue
		}
		g.function(fi)
		g.line("")
	}
	for _, fi := range info.NPMFuncs {
		g.npmFunc(fi)
		g.line("")
	}
	for _, v := range info.NPMValues {
		// A value of a package the program gives others: each runtime's.
		g.helper("godeJS")
		quoted := make([]string, len(v.Ref.Path))
		for i, p := range v.Ref.Path {
			quoted[i] = strconv.Quote(p)
		}
		module := 0
		for i, m := range info.NPMModules {
			if m == v.Ref.Module {
				module = i
			}
		}
		g.line("// %s is %s of the npm package %q.", v.Sym.GoName, strings.Join(v.Ref.Path, "."), v.Ref.Module)
		if v.Data && v.Sym.Type.Kind != check.KUnknown {
			// Data of its type, as const empty: Result<JsonObject>:
			// decoded once, as the result of a function would be.
			gt := g.goType(v.Sym.Type)
			g.line("var %s %s = func() %s {\nrt := godeJSPool[0]\nrt.Lock()\ndefer rt.Unlock()\nout, err := %s(rt, godeJSValueOf(rt, %q, \"m%d\", %s).v, %q)\nif err != nil {\npanic(err)\n}\nreturn out\n}()", v.Sym.GoName, gt, gt, g.fromJS(v.Sym.Type), v.Ref.Module, module, strings.Join(quoted, ", "), v.Ref.Module+"."+strings.Join(v.Ref.Path, "."))
			g.line("")
			continue
		}
		if v.Data {
			// Data of a type gode cannot represent: its value, decoded
			// as the result of a function would be.
			g.line("var %s any = func() any {\nrt := godeJSPool[0]\nrt.Lock()\ndefer rt.Unlock()\nvar out any\nif err := godeJSDecode(rt, godeJSValueOf(rt, %q, \"m%d\", %s).v, &out, %q, true); err != nil {\npanic(err)\n}\nreturn out\n}()", v.Sym.GoName, v.Ref.Module, module, strings.Join(quoted, ", "), v.Ref.Module+"."+strings.Join(v.Ref.Path, "."))
			g.line("")
			continue
		}
		g.line("var %s any = godeJSReplica(func(godeJS *godeJSRT) *godeJSObject {\nreturn godeJSValueOf(godeJS, %q, \"m%d\", %s)\n})", v.Sym.GoName, v.Ref.Module, module, strings.Join(quoted, ", "))
		g.line("")
	}
	if _, ok := info.Lib.(*check.GopressLib); ok {
		g.gopressApp(files)
	} else if len(info.SetupCalls) > 0 {
		g.setup(files)
	}
	if opts.Gonext != nil {
		g.gonextApp(opts.Gonext)
	}

	var file strings.Builder
	file.WriteString("// Code generated by godec; DO NOT EDIT.\n\n")
	fmt.Fprintf(&file, "package %s\n\n", opts.Package)
	if len(g.hintVars) > 0 {
		g.use("sync/atomic")
		g.line("// Capacity hints: the size each string builder reached last time.")
		g.line("var (")
		for _, h := range g.hintVars {
			g.line("%s atomic.Int64", h)
		}
		g.line(")")
	}
	helperSrc := g.helperSource()
	if strings.Contains(helperSrc, "godeUnionTable()") {
		// The decoders, read the first time one is wanted: a package
		// variable may decode one before init functions run.
		g.encoderSrc.WriteString("\n// godeUnionTable is the decoders of the unions values are read as.\nfunc godeUnionTable() map[string]func(any) any {\nreturn map[string]func(any) any{\n")
		for _, d := range g.unionDecoders {
			fmt.Fprintf(&g.encoderSrc, "%q: %s,\n", d[0], d[1])
		}
		g.encoderSrc.WriteString("}\n}\n")
	}
	encoderSrc := g.encoderSrc.String()
	if len(g.imports) > 0 {
		paths := make([]string, 0, len(g.imports))
		for p := range g.imports {
			paths = append(paths, p)
		}
		sort.Strings(paths)
		file.WriteString("import (\n")
		third := false
		// An import may name the package, as "_ modernc.org/sqlite".
		spec := func(p string) (string, string) {
			if name, path, ok := strings.Cut(p, " "); ok {
				return name + " ", path
			}
			return "", p
		}
		for _, p := range paths {
			if name, path := spec(p); !strings.Contains(strings.Split(path, "/")[0], ".") {
				fmt.Fprintf(&file, "%s%q\n", name, path)
			} else {
				third = true
			}
		}
		if third {
			file.WriteString("\n")
			for _, p := range paths {
				if name, path := spec(p); strings.Contains(strings.Split(path, "/")[0], ".") {
					fmt.Fprintf(&file, "%s%q\n", name, path)
				}
			}
		}
		file.WriteString(")\n\n")
	}
	file.WriteString(body.String())
	file.WriteString(encoderSrc)
	file.WriteString(helperSrc)
	if opts.Package == "main" {
		file.WriteString(g.programExit(files))
	}
	src, err := format.Source([]byte(file.String()))
	if err != nil {
		return file.String(), fmt.Errorf("generated Go does not parse: %w", err)
	}
	return string(src), nil
}

func (g *gen) line(format string, args ...any) {
	if len(args) == 0 {
		g.out.WriteString(format)
	} else {
		fmt.Fprintf(g.out, format, args...)
	}
	g.out.WriteByte('\n')
}

func (g *gen) use(path string) { g.imports[path] = true }

func (g *gen) temp() string {
	g.temps++
	return fmt.Sprintf("godeT%d", g.temps)
}

// capture runs f with output redirected and returns what it wrote.
func (g *gen) capture(f func()) string {
	saved := g.out
	buf := &strings.Builder{}
	g.out = buf
	f()
	g.out = saved
	return buf.String()
}

// ---- declarations ----

func (g *gen) moduleVar(mv *check.ModuleVar) {
	sym := mv.Sym
	t := g.goType(sym.Type)
	if mv.Stmt.Value == nil {
		g.line("var %s %s", sym.GoName, t)
		return
	}
	var val string
	pre := g.capture(func() { val = g.valueAs(mv.Stmt.Value, sym.Type) })
	if mv.SelfRef {
		// const Rules = { a() {...}, b() { ... Rules.a() ... } }: set
		// after it is declared, before what reads it later.
		g.line("var %s %s\n\nvar _ = func() bool {\n%s%s = %s\nreturn true\n}()", sym.GoName, t, pre, sym.GoName, val)
		return
	}
	if ne, ok := mv.Stmt.Value.(*syntax.NewExpr); ok && sym.Type.Kind == check.KHandle && sym.Const && allLiteral(ne.Args) {
		if fi := g.info.News[ne]; fi != nil && fi.NPM != nil {
			// const md = new Marked({ gfm: true }): made again in each
			// JavaScript runtime that uses it.
			held := strings.ReplaceAll(pre+"return "+val, fi.GoName+"(", fi.GoName+"Held(godeJS, ")
			g.line("var %s = godeJSReplica(func(godeJS *godeJSRT) *godeJSObject {\n%s\n})", sym.GoName, held)
			return
		}
	}
	if pre != "" {
		g.line("var %s %s = func() %s {\n%sreturn %s\n}()", sym.GoName, t, t, pre, val)
		return
	}
	g.line("var %s %s = %s", sym.GoName, t, val)
}

func (g *gen) signature(fi *check.FuncInfo, name string) string {
	var params []string
	if fi.Type.Async {
		g.use("context")
		params = append(params, "ctx context.Context")
	}
	for i, p := range fi.Params {
		if fi.Type.Rest && i == len(fi.Params)-1 {
			params = append(params, p.GoName+" ..."+g.goType(p.Type.Elem))
			continue
		}
		params = append(params, p.GoName+" "+g.goType(p.Type))
	}
	return fmt.Sprintf("func %s(%s)%s", name, strings.Join(params, ", "), g.results(fi.Type))
}

func (g *gen) results(fn *check.Func) string {
	hasErr := fn.Async || fn.Throws
	switch {
	case fn.Result.Kind == check.KVoid && hasErr:
		return " error"
	case fn.Result.Kind == check.KVoid:
		return ""
	case hasErr:
		return " (" + g.goType(fn.Result) + ", error)"
	}
	return " " + g.goType(fn.Result)
}

func (g *gen) function(fi *check.FuncInfo) {
	if fi.Ctor {
		g.constructor(fi)
		return
	}
	name := fi.GoName
	if impl, ok := g.impl[fi]; ok {
		if fi.Decl.Exported {
			g.lockedWrapper(fi, impl)
			g.line("")
		}
		name = impl
	}
	g.fn = &fnState{result: fi.Type.Result, hasErr: fi.Type.Async || fi.Type.Throws}
	if fi.Type.Async {
		g.fn.ctx = "ctx"
	}
	sig := g.signature(fi, name)
	if fi.Recv != nil {
		sig = "func (this *" + fi.Recv.GoName + ") " + strings.TrimPrefix(sig, "func ")
	}
	if fi.Abstract {
		// Each class that is not abstract has its own.
		g.line("%s {\npanic(%q)\n}", sig, "abstract method "+fi.Name)
		g.fn = nil
		return
	}
	g.line("%s {", sig)
	if fi.Recv != nil {
		g.line("_ = this")
	}
	g.defaults(fi)
	if fi.Decl.Generator {
		g.generatorBody(fi)
		g.line("}")
		g.fn = nil
		return
	}
	g.stmts(fi.Decl.Body.Stmts)
	if g.fn.hasErr && fi.Type.Result.Kind == check.KVoid && !endsInExit(fi.Decl.Body.Stmts) {
		g.line("return nil")
	}
	g.line("}")
	g.fn = nil
}

// defaults sets the parameters x = v: to the argument, or to v when it
// was left out.
func (g *gen) defaults(fi *check.FuncInfo) { g.paramDefaults(fi.Defaults) }

// paramDefaults sets each parameter with a default to its value or the
// default.
func (g *gen) paramDefaults(defaults []*check.ParamDefault) {
	for _, d := range defaults {
		local, arg := d.Local.GoName, d.Param.GoName
		if d.Local.Type.IsReference() {
			g.line("%s := %s", local, arg)
			g.line("if %s == nil {", local)
		} else {
			g.line("var %s %s", local, g.goType(d.Local.Type))
			g.line("if %s != nil {\n%s = *%s\n} else {", arg, local, arg)
		}
		g.line("%s = %s", local, g.valueAs(d.Value, d.Local.Type))
		g.line("}")
		g.line("_ = %s", local)
	}
}

// constructor writes the function that makes an instance of a class: its
// body runs as a function of its own, whose return ends it.
func (g *gen) constructor(fi *check.FuncInfo) {
	ci := fi.Recv
	var params, args []string
	for i, p := range fi.Params {
		if fi.Type.Rest && i == len(fi.Params)-1 {
			params = append(params, p.GoName+" ..."+g.goType(p.Type.Elem))
			args = append(args, p.GoName+"...")
			continue
		}
		params = append(params, p.GoName+" "+g.goType(p.Type))
		args = append(args, p.GoName)
	}
	// godeInitC runs the constructor on an instance: super(...) runs the
	// parent's on the same one.
	g.fn = &fnState{result: check.Void, hasErr: fi.Type.Throws}
	errResult := ""
	if fi.Type.Throws {
		errResult = " error"
	}
	g.line("func (this *%s) godeInit%s(%s)%s {", ci.GoName, ci.GoName, strings.Join(params, ", "), errResult)
	g.defaults(fi)
	g.stmts(fi.Decl.Body.Stmts)
	if fi.Type.Throws && !endsInExit(fi.Decl.Body.Stmts) {
		g.line("return nil")
	}
	g.line("}")
	g.line("")
	g.fn = nil
	if !ci.Abstract {
		result := " *" + ci.GoName
		if fi.Type.Throws {
			result = " (*" + ci.GoName + ", error)"
		}
		g.line("func %s(%s)%s {", fi.GoName, strings.Join(params, ", "), result)
		g.line("this := &%s{}", ci.GoName)
		if ci.Hierarchy() {
			g.line("this.godeSelf = this")
		}
		init := fmt.Sprintf("this.godeInit%s(%s)", ci.GoName, strings.Join(args, ", "))
		if fi.Type.Throws {
			g.line("if err := %s; err != nil {\nreturn nil, err\n}", init)
			g.line("return this, nil")
		} else {
			g.line("%s", init)
			g.line("return this")
		}
		g.line("}")
		g.line("")
	}
	// console.log writes the class name before the properties.
	g.line("func (*%s) GodeClass() string { return %q }", ci.GoName, ci.JSName())
	if m := check.JSONer(ci.Type); m != nil {
		// JSON.stringify writes what toJSON() returns.
		recv := "this"
		if ci.Dispatches(m.MemberKey()) {
			recv = "this.godeSelf.(" + virtName(m) + ")"
		}
		g.line("")
		g.line("func (this *%s) GodeToJSON() any { return %s.%s() }", ci.GoName, recv, m.GoName)
	}
	if !ci.Hierarchy() {
		return
	}
	// x instanceof C asks the instance for its C, which a class under C
	// has embedded.
	g.line("")
	g.line("type godeIs%s interface{ godeAs%s() *%s }", ci.GoName, ci.GoName, ci.GoName)
	g.line("")
	g.line("func (this *%s) godeAs%s() *%s { return this }", ci.GoName, ci.GoName, ci.GoName)
	if ci.Parent == nil {
		g.line("")
		g.line("func (this *%s) GodeSelf() any { return this.godeSelf }", ci.GoName)
	}
	if ci.ErrorBase {
		// It is a Go error, of its message.
		g.line("")
		g.line("func (this *%s) Error() string { return this.Message }", ci.GoName)
		g.line("")
		g.line("func (this *%s) GodeErrName() string { return this.Name }", ci.GoName)
		g.line("")
		g.line("func (this *%s) GodeErrCause() any { return this.Cause }", ci.GoName)
	}
	for a := ci.Parent; a != nil; a = a.Parent {
		// An instance used as one of a class it extends.
		g.line("")
		g.line("func (this *%s) godeTo%s() *%s {\nif this == nil {\nreturn nil\n}\nreturn &this.%s\n}", ci.GoName, a.GoName, a.GoName, a.GoName)
	}
	// A member that a class under this one declares again is called
	// through the instance.
	for _, own := range ci.Own() {
		for _, m := range own.Instances() {
			if ci.Dispatches(m.MemberKey()) {
				g.line("")
				g.line("type %s interface{ %s }", virtName(m), strings.TrimPrefix(g.signature(m, m.GoName), "func "))
			}
		}
	}
}

// virtName names the interface a call of the member m through the
// instance uses.
func virtName(m *check.FuncInfo) string {
	return "godeV" + m.Owner.GoName + "_" + m.GoName
}

// classRecv is the receiver of a call of the member fi on x, Go code
// recv: the instance's own class's member, unless no class under x's
// declares it again, or x is super.
func (g *gen) classRecv(recv string, x syntax.Expr, fi *check.FuncInfo) string {
	if id, ok := x.(*syntax.Ident); ok && id.Name == "super" {
		return recv
	}
	ci := check.ClassOf(g.typeOf(x))
	if ci == nil || !ci.Dispatches(fi.MemberKey()) {
		return recv
	}
	return paren(recv) + ".godeSelf.(" + virtName(fi) + ")"
}

// branchHeld counts a branch of Promise.all out of the lock's holders
// when it ends.
func (g *gen) branchHeld(gctx string) {
	if g.locking {
		g.line("defer godeWait(%s)", gctx)
	}
}

// groupWait waits for the branches of a Promise.all, letting go of the lock
// meanwhile, and fails with their error.
func (g *gen) groupWait(ctx, group string) {
	if g.locking {
		g.line("if err := godeAwait(%s, %s.Wait); err != nil {", ctx, group)
	} else {
		g.line("if err := %s.Wait(); err != nil {", group)
	}
	g.fail("err")
	g.line("}")
}

// lockedWrapper writes the exported entry point of a function that touches
// module state: requests run concurrently in Go, so they take turns.
func (g *gen) lockedWrapper(fi *check.FuncInfo, impl string) {
	g.helper("godeMu")
	var args []string
	if fi.Type.Async {
		args = append(args, "ctx")
	}
	for i, p := range fi.Params {
		if fi.Type.Rest && i == len(fi.Params)-1 {
			args = append(args, p.GoName+"...")
			continue
		}
		args = append(args, p.GoName)
	}
	g.line("%s {", g.signature(fi, fi.GoName))
	if g.info.UsesTimers && fi.Name == "main" && fi.Owner == nil {
		// Node runs until the timers set have fired: main waits for them
		// once it lets go of the lock.
		g.helper("godeTimers")
		g.line("defer godeTimersWait()")
	}
	if fi.Type.Async {
		// Its awaits let go of the lock while they wait.
		g.helper("godeHeld")
		g.line("ctx, godeDone := godeTake(ctx, %t)", fi.UsesModuleState)
		g.line("defer godeDone()")
	} else if fi.UsesModuleState {
		g.line("godeMu.Lock()")
		g.line("defer godeMu.Unlock()")
	} else {
		// It only reads: it runs beside other readers.
		g.line("godeMu.RLock()")
		g.line("defer godeMu.RUnlock()")
	}
	call := fmt.Sprintf("%s(%s)", impl, strings.Join(args, ", "))
	if g.results(fi.Type) == "" {
		g.line(call)
	} else {
		g.line("return " + call)
	}
	g.line("}")
}

func endsInExit(stmts []syntax.Stmt) bool {
	if len(stmts) == 0 {
		return false
	}
	switch s := stmts[len(stmts)-1].(type) {
	case *syntax.ReturnStmt, *syntax.ThrowStmt:
		return true
	case *syntax.ExprStmt:
		return s.NoReturn
	}
	return false
}

// ---- statements ----

func (g *gen) stmts(list []syntax.Stmt) {
	for _, s := range list {
		// An arrow a function before it uses: declared first.
		if v, ok := s.(*syntax.VarStmt); ok && g.info.EarlyArrows[v] {
			sym := g.info.Defs[v][0]
			g.line("var %s %s", sym.GoName, g.goType(sym.Type))
		}
	}
	for _, s := range list {
		g.stmt(s)
	}
	if n := len(list); n > 0 {
		if s, ok := list[n-1].(*syntax.ExprStmt); ok && s.NoReturn {
			// After a call of a function returning never, as notFound().
			g.line("panic(\"unreachable\")")
		}
	}
}

func (g *gen) block(b *syntax.Block) {
	g.line("{")
	g.stmts(b.Stmts)
	g.line("}")
}

func (g *gen) stmt(s syntax.Stmt) {
	switch s := s.(type) {
	case *syntax.Block:
		g.block(s)
	case *syntax.VarStmt:
		if g.info.Parallel[s] {
			g.parallel(s)
			return
		}
		if s.Names != nil {
			// const [a, b] = t
			tmp := g.temp()
			g.line("%s := %s", tmp, g.valueAs(s.Value, g.tupleOf(s)))
			g.line("_ = %s", tmp)
			g.destructure(g.info.Defs[s], tmp, g.tupleOf(s))
			return
		}
		g.localVar(s, false)
	case *syntax.ExprStmt:
		if y, ok := s.X.(*syntax.YieldExpr); ok {
			g.yield(y)
			return
		}
		if u, ok := s.X.(*syntax.UnaryExpr); ok && u.Op == "delete" {
			if x := g.unary(u); x != "true" {
				g.line("%s", x)
			}
			return
		}
		g.exprStmt(s.X)
	case *syntax.AssignStmt:
		g.assign(s)
	case *syntax.IfStmt:
		g.ifStmt(s)
	case *syntax.ForStmt:
		g.forStmt(s)
	case *syntax.ForOfStmt:
		iter := g.expr(s.Iter)
		if it := g.typeOf(s.Iter); !s.In && (it.Kind == check.KMap || it.Kind == check.KSet || it.Kind == check.KIter) {
			g.forOfCollection(s, iter, it)
			return
		}
		if s.In {
			// for (const k in record): its keys, in order.
			iter = paren(iter) + ".Keys()"
		} else if g.typeOf(s.Iter).Kind == check.KString {
			// for (const ch of s): its code points.
			g.helper("godeChars")
			iter = "godeChars(" + iter + ")"
		}
		if s.Names != nil {
			tmp := g.temp()
			g.loopHead(s, "for _, %s := range %s {", tmp, iter)
			g.line("_ = %s", tmp)
			var elem *check.Type
			if it := check.NonNull(g.typeOf(s.Iter)); it.Kind == check.KArray {
				elem = it.Elem
			}
			g.destructure(g.info.Defs[s], tmp, elem)
			g.loopBody(g.loopCtxFor(s), s.Body.Stmts)
			g.line("}")
			return
		}
		sym := g.info.Defs[s][0]
		name := sym.GoName
		if g.reads[sym] == 0 {
			name = "_"
		}
		g.loopHead(s, "for _, %s := range %s {", name, iter)
		g.loopBody(g.loopCtxFor(s), s.Body.Stmts)
		g.line("}")
	case *syntax.SwitchStmt:
		g.switchStmt(s)
	case *syntax.WhileStmt:
		if s.Do {
			g.doWhile(s)
			return
		}
		var cond string
		pre := g.capture(func() { cond = g.cond(s.Cond) })
		if pre == "" {
			g.loopHead(s, "for %s {", cond)
		} else {
			g.loopHead(s, "for {")
			g.out.WriteString(pre)
			g.line("if !(%s) {\nbreak\n}", cond)
		}
		g.loopBody(g.loopCtxFor(s), s.Body.Stmts)
		g.line("}")
	case *syntax.ReturnStmt:
		g.returnStmt(s)
	case *syntax.LabeledStmt:
		use := g.info.Labels[s]
		g.temps++
		g.jsLabels[s.Body] = s.Label
		if use.Break || use.Continue && !use.Do {
			g.goLabels[s.Body] = fmt.Sprintf("%s_%d", goLabel(s.Label), g.temps)
		}
		g.stmt(s.Body)
	case *syntax.BreakStmt:
		if s.Label != "" {
			g.line("break %s", g.labeledLoop(s.Label).goLabel)
			return
		}
		if n := g.info.Escapes[s]; n > 0 && g.fn.tryDeep > 0 {
			g.line("%s = %d", g.fn.tryExits[len(g.fn.tryExits)-1], 2+4*(n-1))
			g.line("return nil")
			return
		}
		g.line("break")
	case *syntax.ContinueStmt:
		if s.Label != "" {
			l := g.labeledLoop(s.Label)
			if l.next != "" {
				// A do...while's: on to its condition.
				l.used = true
				g.line("goto %s", l.next)
				return
			}
			g.line("continue %s", l.goLabel)
			return
		}
		if n := g.info.Escapes[s]; n > 0 && g.fn.tryDeep > 0 {
			g.line("%s = %d", g.fn.tryExits[len(g.fn.tryExits)-1], 3+4*(n-1))
			g.line("return nil")
			return
		}
		if n := len(g.loops); n > 0 && g.loops[n-1].next != "" {
			// In a do...while: on to its condition.
			g.loops[n-1].used = true
			g.line("goto %s", g.loops[n-1].next)
			return
		}
		g.line("continue")
	case *syntax.ThrowStmt:
		g.fail(g.errorValue(s.Value))
	case *syntax.TryStmt:
		g.tryStmt(s)
	default:
		panic(fmt.Sprintf("gen: unexpected statement %T", s))
	}
}

// localVar declares a local. In a for-loop header only `name := value` is
// valid Go, which simple asks for.
func (g *gen) localVar(v *syntax.VarStmt, simple bool) {
	sym := g.info.Defs[v][0]
	t := sym.Type
	if g.builders[sym] {
		g.use("strings")
		g.helper("godeBuilderHint")
		g.hints++
		hint := fmt.Sprintf("godeHint%d", g.hints)
		g.builderHint[sym] = hint
		g.hintVars = append(g.hintVars, hint)
		g.line("var %s strings.Builder", sym.GoName)
		g.line("%s.Grow(int(%s.Load()))", sym.GoName, hint)
		if v.Value != nil {
			g.line("%s.WriteString(%s)", sym.GoName, g.str(v.Value))
		}
		if g.reads[sym] == 0 {
			g.line("_ = %s.Len()", sym.GoName)
		}
		return
	}
	if g.info.EarlyArrows[v] {
		g.line("%s = %s", sym.GoName, g.valueAs(v.Value, t))
	} else if g.info.SelfRefs[v] {
		g.line("var %s %s", sym.GoName, g.goType(t))
		g.line("%s = %s", sym.GoName, g.valueAs(v.Value, t))
	} else if v.Value == nil {
		g.line("var %s %s", sym.GoName, g.goType(t))
	} else if _, isNull := v.Value.(*syntax.NullLit); isNull && !simple && t.Kind != check.KUnknown {
		g.line("var %s %s", sym.GoName, g.goType(t))
	} else if call := g.directCall(v.Value, t); call != "" {
		g.line("%s, err := %s", sym.GoName, call)
		g.line("if err != nil {")
		g.fail("err")
		g.line("}")
	} else {
		val := g.valueAs(v.Value, t)
		valType := g.info.Types[v.Value]
		if t.Kind == check.KUnknown || t.Kind == check.KOneOf && valType != nil && valType.Kind != check.KOneOf || (valType != nil && valType.Kind == check.KNull) {
			g.line("var %s %s = %s", sym.GoName, g.goType(t), val)
		} else {
			g.line("%s := %s", sym.GoName, g.typedConst(val, t))
		}
	}
	if !simple {
		g.markUnused(sym)
	}
}

// programExit is GodeProgramExit, which a program's main calls once its
// package is initialized, as Node ends a program whose module has run: it
// waits for the timers and the async work still pending, and gives the
// code to exit with, process.exitCode's.
func (g *gen) programExit(files []*syntax.File) string {
	var b strings.Builder
	b.WriteString("\n// GodeProgramExit waits for the program's pending timers and async\n// work, as Node does before it ends, and gives process.exitCode.\nfunc GodeProgramExit() int {\n")
	if g.helpers["godeTimers"] {
		b.WriteString("godeTimersWait()\n")
	}
	if name := processVar(files, g.info); name != "" {
		fmt.Fprintf(&b, "if code := %s.ExitCode; code != nil {\nreturn int(*code)\n}\n", name)
	}
	b.WriteString("return 0\n}\n")
	return b.String()
}

// processVar is the Go name of Node's process, of the program that reads
// it, or "".
func processVar(files []*syntax.File, info *check.Info) string {
	for _, f := range files {
		if filepath.Base(f.Path) != check.ProcessFile {
			continue
		}
		for _, st := range f.Stmts {
			v, ok := st.(*syntax.VarStmt)
			if !ok {
				continue
			}
			for _, sym := range info.Defs[v] {
				if sym.Name == "process" {
					return sym.GoName
				}
			}
		}
	}
	return ""
}

// tupleOf is the type a destructured value is read as: the declared one,
// or the value's.
func (g *gen) tupleOf(v *syntax.VarStmt) *check.Type {
	return g.info.Types[v.Value]
}

func (g *gen) markUnused(sym *check.Symbol) {
	if g.reads[sym] == 0 {
		g.line("_ = %s", sym.GoName)
	}
}

func (g *gen) exprStmt(e syntax.Expr) {
	if aw, ok := e.(*syntax.AwaitExpr); ok && g.info.AwaitPromises[aw] {
		if v := g.awaitPromise(aw); v != "" {
			g.line("_ = %s", v)
		}
		return
	}
	if aw, ok := e.(*syntax.AwaitExpr); ok {
		e = aw.X
	}
	if as, ok := e.(*syntax.AssertExpr); ok && g.typeOf(e).Kind == check.KVoid {
		// x as void: x, read for what it does.
		e = as.X
	}
	if t := g.typeOf(e); t.Kind == check.KLib && t.Lib == check.LibNever {
		// Promise.reject(err): it raises; it has no value to drop.
		if v := g.expr(e); v != "" && v != "nil" {
			g.line("_ = %s", v)
		}
		return
	}
	if n, ok := e.(*syntax.NewExpr); ok && g.info.Sleeps[n] != nil {
		// await new Promise((r) => setTimeout(r, ms))
		sleep := "godeSleep"
		if g.locking {
			sleep = "godeSleepHeld"
		}
		g.helper(sleep)
		ms := g.expr(g.info.Sleeps[n])
		if g.slotLoading {
			g.line("gonext.SuspendSlot(%s)", g.fn.ctx)
		}
		g.line("if err := %s(%s, %s); err != nil {", sleep, g.fn.ctx, ms)
		g.fail("err")
		g.line("}")
		return
	}
	call, ok := e.(*syntax.CallExpr)
	if !ok {
		g.line("_ = %s", g.expr(e))
		return
	}
	if set := g.info.WriteBacks[call]; set != nil {
		// list.push(x) on an entry of a Map: the entry is list again.
		defer g.line(g.expr(set))
	}
	if dc := g.info.DynCalls[call]; dc != nil {
		g.dynCall(call, dc, true)
		return
	}
	if g.callStmt(call) {
		return
	}
	if ci := g.info.Calls[call]; ci != nil && ci.Kind == check.CallLib && !strings.HasPrefix(ci.Builtin, "uuid.") {
		v := g.expr(call)
		if strings.HasPrefix(v, "godeT") && !strings.ContainsAny(v, "(.") {
			// h.update(data) of a hash that may throw: its value, checked
			// into a temporary already.
			g.line("_ = %s", v)
		} else if v != "" {
			g.line(v)
		}
		return
	}
	val := g.expr(call)
	t := g.info.Types[call]
	if t != nil && t.Kind != check.KVoid && val != "" {
		if strings.HasPrefix(val, "godeT") && !strings.ContainsAny(val, "(.") {
			// already evaluated into a temporary by an error check
			g.line("_ = %s", val)
			return
		}
		g.line("_ = %s", val)
		return
	}
	if val != "" {
		g.line(val)
	}
}

func (g *gen) assign(s *syntax.AssignStmt) {
	targetType := g.info.Types[s.Target]
	if m, ok := s.Target.(*syntax.MemberExpr); ok {
		if info := g.info.Members[m]; info != nil && info.Field != nil && info.Field.Optional && !g.externalRecv(m) {
			targetType = check.NullableOf(info.Field.Type)
		}
	}
	if id, ok := s.Target.(*syntax.Ident); ok && g.builders[g.info.Uses[id]] {
		name := g.info.Uses[id].GoName
		val := g.str(s.Value)
		if s.Op == "=" {
			// the new value may read the old one
			if !isStable(val) {
				tmp := g.temp()
				g.line("%s := %s", tmp, val)
				val = tmp
			}
			g.line("%s.Reset()", name)
		}
		g.line("%s.WriteString(%s)", name, val)
		return
	}
	if m, ok := s.Target.(*syntax.MemberExpr); ok {
		if info := g.info.Members[m]; info != nil && info.ClassSetter != nil {
			// p.x = v, or p.x += v, of a setter.
			recv := g.expr(m.X)
			if !isSimple(recv) {
				tmp := g.temp()
				g.line("%s := %s", tmp, recv)
				recv = tmp
			}
			getRecv, setRecv := recv, g.classRecv(recv, m.X, info.ClassSetter)
			if info.ClassGetter != nil {
				getRecv = g.classRecv(recv, m.X, info.ClassGetter)
			}
			value := g.valueAs(s.Value, info.ClassSetter.Type.Params[0])
			if s.Op != "=" {
				old := g.checkErr(getRecv+"."+info.ClassGetter.GoName+"()", info.ClassGetter.Type)
				op := strings.TrimSuffix(s.Op, "=")
				if op == "+" && targetType.Kind == check.KString {
					value = old + " + " + g.str(s.Value)
				} else {
					value = old + " " + op + " " + paren(value)
				}
			}
			if call := g.checkErr(setRecv+"."+info.ClassSetter.GoName+"("+value+")", info.ClassSetter.Type); call != "" {
				g.line("%s", call)
			}
			return
		}
	}
	if recv, key, ok := g.recordTarget(s.Target); ok && s.Op == "=" {
		// The value is computed before the key is added, as in
		// JavaScript.
		g.line("%s.Set(%s, %s)", recv, key, g.valueAs(s.Value, targetType))
		return
	}
	target := g.lvalue(s.Target)
	if g.info.BoxedAssign[s] {
		// x += v of a narrowed nullable: a new box, the old one may be
		// shared.
		g.helper("godePtr")
		old := "*" + target
		var value string
		switch op := strings.TrimSuffix(s.Op, "="); op {
		case "+":
			if targetType.Kind == check.KString {
				value = old + " + " + g.str(s.Value)
			} else {
				value = old + " + " + paren(g.expr(s.Value))
			}
		case "%":
			g.use("math")
			value = fmt.Sprintf("math.Mod(%s, %s)", old, g.expr(s.Value))
		case "**":
			g.helper(mathHelper("Pow"))
			value = fmt.Sprintf("%s(%s, %s)", mathHelper("Pow"), old, g.expr(s.Value))
		case "<<", ">>", ">>>", "&", "|", "^":
			value = g.bitwiseOp(op, old, g.expr(s.Value))
		default:
			value = old + " " + op + " " + paren(g.expr(s.Value))
		}
		g.line("%s = godePtr(%s)", target, value)
		return
	}
	if targetType.Kind == check.KBigInt && s.Op != "=" {
		// total += x: a new bigint.
		g.helper("godeBig")
		op := strings.TrimSuffix(s.Op, "=")
		value := g.expr(s.Value)
		switch op {
		case "/", "%", "**":
			call := g.checkErr("godeBigDiv("+quoteOp(op)+", "+target+", "+value+")", &check.Func{Result: check.BigIntT, Throws: true})
			g.line("%s = %s", target, call)
		default:
			g.line("%s = godeBigOp(%s, %s, %s)", target, quoteOp(op), target, value)
		}
		return
	}
	switch s.Op {
	case "=":
		g.line("%s = %s", target, g.valueAs(s.Value, targetType))
	case "+=":
		if targetType.Kind == check.KString {
			g.line("%s += %s", target, g.str(s.Value))
			return
		}
		g.line("%s += %s", target, g.expr(s.Value))
	case "%=":
		g.use("math")
		g.line("%s = math.Mod(%s, %s)", target, target, g.expr(s.Value))
	case "**=":
		g.helper(mathHelper("Pow"))
		g.line("%s = %s(%s, %s)", target, mathHelper("Pow"), target, g.expr(s.Value))
	case "<<=", ">>=", ">>>=", "&=", "|=", "^=":
		g.line("%s = %s", target, g.bitwiseOp(strings.TrimSuffix(s.Op, "="), target, g.expr(s.Value)))
	default:
		g.line("%s %s %s", target, s.Op, g.expr(s.Value))
	}
}

// lvalue spells an assignment target.
func (g *gen) lvalue(e syntax.Expr) string {
	switch e := e.(type) {
	case *syntax.AssertExpr:
		// xs! = ..., xs!.push(...): the same place
		return g.lvalue(e.X)
	case *syntax.Ident:
		return g.info.Uses[e].GoName
	case *syntax.MemberExpr:
		if info := g.info.Members[e]; info != nil && info.Builtin == "record.key" {
			return fmt.Sprintf("(*%s.Slot(%q))", g.expr(e.X), e.Name)
		}
		return g.expr(e.X) + "." + g.info.Members[e].Field.GoName
	case *syntax.IndexExpr:
		if m := g.info.IndexMembers[e]; m != nil {
			// registry[KEY] = r, of a property keyed by a symbol.
			return g.lvalue(m)
		}
		x := g.expr(e.X)
		if t := g.info.Types[e.X]; t != nil && t.Kind == check.KRecord {
			return fmt.Sprintf("(*%s.Slot(%s))", x, g.expr(e.Index))
		}
		if t := g.info.Types[e.X]; t != nil && t.Kind == check.KTuple {
			return fmt.Sprintf("%s.V%d", x, int(e.Index.(*syntax.NumberLit).Value))
		}
		idx := g.expr(e.Index)
		if t := g.info.Types[e.X]; t != nil && t.Kind == check.KArray && g.growable(e.X) {
			// xs[i] = v past the end makes the array longer, as in
			// JavaScript.
			if !isSimple(idx) {
				tmp := g.temp()
				g.line("%s := %s", tmp, idx)
				idx = tmp
			}
			g.helper("godeGrow")
			g.line("godeGrow(&%s, %s)", x, idx)
		}
		return fmt.Sprintf("%s[int(%s)]", x, idx)
	}
	panic(fmt.Sprintf("gen: unexpected assignment target %T", e))
}

// recordTarget returns the record and key of an assignment to r[k] or
// r.k, a Record<string, T>.
func (g *gen) recordTarget(e syntax.Expr) (recv, key string, ok bool) {
	switch e := e.(type) {
	case *syntax.MemberExpr:
		if info := g.info.Members[e]; info != nil && info.Builtin == "record.key" {
			return g.expr(e.X), strconv.Quote(e.Name), true
		}
	case *syntax.IndexExpr:
		if t := g.info.Types[e.X]; t != nil && t.Kind == check.KRecord {
			return g.expr(e.X), g.expr(e.Index), true
		}
	}
	return "", "", false
}

func (g *gen) externalRecv(m *syntax.MemberExpr) bool {
	t := g.info.Types[m.X]
	if t == nil {
		return false
	}
	t = check.NonNull(t)
	return t.Kind == check.KStruct && t.Struct.External
}

func (g *gen) ifStmt(s *syntax.IfStmt) {
	g.ifTail(s, g.cond(s.Cond))
}

// ifTail writes an if statement whose condition is already evaluated.
func (g *gen) ifTail(s *syntax.IfStmt, cond string) {
	g.line("if %s {", cond)
	g.stmts(s.Then.Stmts)
	switch e := s.Else.(type) {
	case nil:
		g.line("}")
	case *syntax.Block:
		g.line("} else {")
		g.stmts(e.Stmts)
		g.line("}")
	case *syntax.IfStmt:
		var next string
		pre := g.capture(func() { next = g.cond(e.Cond) })
		if pre == "" {
			g.out.WriteString("} else ")
			g.ifTail(e, next)
			return
		}
		// The else-if condition needs statements of its own.
		g.line("} else {")
		g.out.WriteString(pre)
		g.ifTail(e, next)
		g.line("}")
	default:
		g.line("} else {")
		g.stmt(e)
		g.line("}")
	}
}

func (g *gen) forStmt(s *syntax.ForStmt) {
	init := ""
	var initSym *check.Symbol
	setup := g.capture(func() {
		switch v := s.Init.(type) {
		case nil:
		case *syntax.VarStmt:
			initSym = g.info.Defs[v][0]
			if v.Value == nil {
				g.line("var %s %s", initSym.GoName, g.goType(initSym.Type))
				initSym = nil
				return
			}
			val := g.valueAs(v.Value, initSym.Type)
			init = fmt.Sprintf("%s := %s", initSym.GoName, g.typedConst(val, initSym.Type))
		default:
			g.stmt(v)
		}
	})
	var cond, post string
	condPre := ""
	if s.Cond != nil {
		condPre = g.capture(func() { cond = g.cond(s.Cond) })
	}
	if s.Post != nil {
		post = strings.TrimSpace(g.capture(func() { g.stmt(s.Post) }))
		if strings.Contains(post, "\n") {
			// A post statement must be a single simple statement.
			post = "func() {\n" + post + "\n}()"
		}
	}
	if setup != "" {
		g.line("{")
		g.out.WriteString(setup)
	}
	if condPre == "" {
		g.loopHead(s, "for %s; %s; %s {", init, cond, post)
	} else {
		g.loopHead(s, "for %s; ; %s {", init, post)
		g.out.WriteString(condPre)
		g.line("if !(%s) {\nbreak\n}", cond)
	}
	if initSym != nil && g.reads[initSym] == 0 {
		g.line("_ = %s", initSym.GoName)
	}
	g.loopBody(g.loopCtxFor(s), s.Body.Stmts)
	g.line("}")
	if setup != "" {
		g.line("}")
	}
}

func (g *gen) returnStmt(s *syntax.ReturnStmt) {
	fn := g.fn
	if g.info.Escapes[s] > 0 && fn.tryDeep > 0 {
		// return inside try: keep the value, leave the closures.
		if s.Value != nil {
			if fn.result.Kind == check.KVoid {
				g.exprStmt(s.Value)
			} else {
				g.line("%s = %s", fn.retVar, g.valueAs(s.Value, fn.result))
			}
		}
		g.line("%s = 1", fn.tryExits[len(fn.tryExits)-1])
		g.line("return nil")
		return
	}
	if s.Value == nil {
		switch {
		case fn.hasErr && fn.tryDeep == 0:
			g.line("return nil")
		default:
			g.line("return")
		}
		return
	}
	if fn.npmHeld && g.goType(fn.result) == "any" {
		// A callback passed to a package keeps undefined apart from null,
		// as JavaScript does: return undefined, or c ? undefined : x.
		if isUndefined(s.Value) {
			g.helper("godeJS")
			if fn.hasErr {
				g.line("return godeJSUndefined, nil")
			} else {
				g.line("return godeJSUndefined")
			}
			return
		}
		if c, ok := s.Value.(*syntax.CondExpr); ok && (isUndefined(c.Then) || isUndefined(c.Else)) {
			g.line("if %s {", g.cond(c.Cond))
			g.returnStmt(&syntax.ReturnStmt{Pos: s.Pos, Value: c.Then})
			g.line("}")
			g.returnStmt(&syntax.ReturnStmt{Pos: s.Pos, Value: c.Else})
			return
		}
	}
	if fn.result.Kind == check.KVoid {
		// `return voidCall()` returns nothing; async () => undefined,
		// nothing to run.
		if _, null := s.Value.(*syntax.NullLit); !null && !isUndefined(s.Value) {
			g.exprStmt(s.Value)
		}
		if fn.hasErr {
			g.line("return nil")
		} else {
			g.line("return")
		}
		return
	}
	if fn.hasErr && fn.tryDeep == 0 {
		if call := g.directCall(s.Value, fn.result); call != "" {
			g.line("return %s", call)
			return
		}
	}
	val := g.valueAs(s.Value, fn.result)
	if fn.hasErr {
		g.line("return %s, nil", val)
		return
	}
	g.line("return %s", val)
}

// fail returns err from the current function, or from the try closure.
func (g *gen) fail(err string) {
	fn := g.fn
	switch {
	case fn == nil:
		g.line("panic(%s)", err)
	case fn.panics && fn.tryDeep == 0:
		g.helper("godeCatch")
		g.line("panic(godeThrown{%s})", err)
	case fn.tryDeep > 0 || fn.result.Kind == check.KVoid:
		g.line("return %s", err)
	default:
		g.line("return %s, %s", g.zero(fn.result), err)
	}
}

func (g *gen) errorValue(e syntax.Expr) string {
	if ci := check.ClassOf(g.typeOf(e)); ci != nil {
		// throw new HttpError(...)
		return g.convert(g.expr(e), g.typeOf(e), check.ErrorT)
	}
	if ne, ok := e.(*syntax.NewExpr); ok && ne.Name == "AggregateError" && g.info.News[ne] == nil && len(ne.Args) == 2 {
		// new AggregateError(errors, message).
		g.helper("godeAggregateError")
		return fmt.Sprintf("&godeAggregateError{errs: %s, msg: %s}", g.expr(ne.Args[0]), g.expr(ne.Args[1]))
	}
	if ne, ok := e.(*syntax.NewExpr); ok && len(ne.Args) == 2 {
		// new Error(message, { cause }): an error with its cause.
		g.helper("godeCausedError")
		opts := g.temp()
		g.line("%s := %s", opts, g.expr(ne.Args[1]))
		return fmt.Sprintf("godeNewCausedError(%q, %s, %s != nil, func() any { return %s.Cause })", ne.Name, g.expr(ne.Args[0]), opts, opts)
	}
	if ne, ok := e.(*syntax.NewExpr); ok && ne.Name != "Error" {
		// new RangeError(message): an error with that name.
		g.helper("godeNamedError")
		return fmt.Sprintf("&godeNamedError{%q, %s}", ne.Name, g.expr(ne.Args[0]))
	}
	if ne, ok := e.(*syntax.NewExpr); ok {
		g.use("errors")
		return fmt.Sprintf("errors.New(%s)", g.expr(ne.Args[0]))
	}
	return g.expr(e)
}

// tryStmt runs the try block in a closure that returns the first error.
// With a finally block, the error comes back after it.
func (g *gen) tryStmt(s *syntax.TryStmt) {
	fn := g.fn
	how := g.tryEscapes(s)
	exit, ownsRet := "", false
	if how.any() {
		g.exits++
		exit = fmt.Sprintf("godeExit%d", g.exits)
		g.line("%s := 0", exit)
		if how.returns && fn.retVar == "" && fn.result.Kind != check.KVoid {
			fn.retVar = fmt.Sprintf("godeRet%d", g.exits)
			ownsRet = true
			g.line("var %s %s", fn.retVar, g.goType(fn.result))
		}
	}
	errVar := "err"
	if s.Finally != nil {
		g.exits++
		errVar = fmt.Sprintf("godeErr%d", g.exits)
		g.line("%s := func() error {", errVar)
	} else {
		g.line("if err := func() error {")
	}
	fn.tryDeep++
	fn.tryExits = append(fn.tryExits, exit)
	g.stmts(s.Body.Stmts)
	fn.tryExits = fn.tryExits[:len(fn.tryExits)-1]
	fn.tryDeep--
	g.line("return nil")
	if s.Finally != nil {
		g.line("}()")
		g.stmts(s.Finally.Stmts)
		if fn.tryDeep == 0 && !fn.hasErr && !fn.panics {
			// Nothing in the body throws.
			g.line("_ = %s", errVar)
		} else {
			g.line("if %s != nil {", errVar)
			g.fail(errVar)
			g.line("}")
		}
	} else {
		g.line("}(); err != nil {")
		if defs := g.info.Defs[s]; len(defs) == 1 {
			sym := defs[0]
			if g.reads[sym] > 0 {
				g.line("%s := err", sym.GoName)
			}
		}
		g.stmts(s.Catch.Stmts)
		g.line("}")
	}
	if exit != "" {
		// Leave as the statement inside the try did.
		g.line("if %s != 0 {", exit)
		if how.returns {
			g.line("if %s == 1 {", exit)
			switch {
			case fn.tryDeep > 0:
				g.line("%s = 1", fn.tryExits[len(fn.tryExits)-1])
				g.line("return nil")
			case fn.result.Kind == check.KVoid && fn.hasErr:
				g.line("return nil")
			case fn.result.Kind == check.KVoid:
				g.line("return")
			case fn.hasErr:
				g.line("return %s, nil", fn.retVar)
			default:
				g.line("return %s", fn.retVar)
			}
			g.line("}")
		}
		if how.further {
			g.line("if %s >= 4 {\n%s = %s - 4\nreturn nil\n}", exit, fn.tryExits[len(fn.tryExits)-1], exit)
		}
		if how.breaks {
			g.line("if %s == 2 {", exit)
			g.stmt(&syntax.BreakStmt{Pos: s.Pos})
			g.line("}")
		}
		if how.continues {
			g.line("if %s == 3 {", exit)
			g.stmt(&syntax.ContinueStmt{Pos: s.Pos})
			g.line("}")
		}
		g.line("}")
	}
	if ownsRet {
		fn.retVar = ""
	}
	if check.AlwaysExits([]syntax.Stmt{s}) {
		g.line(`panic("unreachable")`)
	}
}

// tryExit says how the statements of a try block leave it: returns,
// breaks or continues out of the loop just outside it, or leaves
// further, through the try blocks around it.
type tryExit struct{ returns, breaks, continues, further bool }

func (x tryExit) any() bool { return x.returns || x.breaks || x.continues || x.further }

func (g *gen) tryEscapes(t *syntax.TryStmt) tryExit {
	var x tryExit
	var walk func(n any, depth int)
	walk = func(n any, depth int) {
		syntax.Walk(n, func(n any) bool {
			switch s := n.(type) {
			case *syntax.ArrowFunc:
				return false
			case *syntax.TryStmt:
				walk(s.Body, depth+1)
				if s.Catch != nil {
					walk(s.Catch, depth)
				}
				if s.Finally != nil {
					walk(s.Finally, depth)
				}
				return false
			}
			s, ok := n.(syntax.Stmt)
			if !ok {
				return true
			}
			esc := g.info.Escapes[s]
			if esc == 0 || esc < depth {
				return true
			}
			switch s.(type) {
			case *syntax.ReturnStmt:
				x.returns = true
			case *syntax.BreakStmt:
				x.breaks = x.breaks || esc == depth
				x.further = x.further || esc > depth
			case *syntax.ContinueStmt:
				x.continues = x.continues || esc == depth
				x.further = x.further || esc > depth
			}
			return true
		})
	}
	walk(t.Body, 1)
	return x
}

// parallel runs the awaited calls of `const [a, b] = await Promise.all(...)`
// in an errgroup.
func (g *gen) parallel(v *syntax.VarStmt) {
	g.groups++
	group, gctx := "g", "gctx"
	if g.groups > 1 {
		group = fmt.Sprintf("g%d", g.groups)
		gctx = fmt.Sprintf("gctx%d", g.groups)
	}
	syms := g.info.Defs[v]
	arr := v.Value.(*syntax.AwaitExpr).X.(*syntax.CallExpr).Args[0].(*syntax.ArrayLit)
	for _, elem := range arr.Elems {
		if ci := g.info.Calls[elem.(*syntax.CallExpr)]; ci == nil || ci.Func == nil || ci.Func.UsesModuleState || !ci.Func.Type.Async {
			// JavaScript interleaves these calls but never runs them at the
			// same time; in Go they would race on module state. A call
			// giving a ResultAsync holds its Result already.
			g.groups--
			for i, elem := range arr.Elems {
				sym := syms[i]
				val := g.expr(elem)
				if sym.Type.Kind == check.KVoid {
					g.line("var %s struct{}", sym.GoName)
				} else {
					g.line("%s := %s", sym.GoName, val)
				}
				g.markUnused(sym)
			}
			return
		}
	}
	g.use("golang.org/x/sync/errgroup")
	g.line("%s, %s := errgroup.WithContext(%s)", group, gctx, g.fn.ctx)
	saved := g.fn.ctx
	parent := g.branchParent()
	if g.locking {
		g.helper("godeHeld")
		g.line("godeBranches(%s, %d)", saved, len(arr.Elems))
	}
	for i, elem := range arr.Elems {
		sym := syms[i]
		g.line("var %s %s", sym.GoName, g.goType(sym.Type))
		g.line("%s.Go(func() error {", group)
		g.branch(parent)
		g.branchHeld(gctx)
		g.fn.ctx = gctx
		call, args := g.callParts(elem.(*syntax.CallExpr))
		g.fn.ctx = saved
		if sym.Type.Kind == check.KVoid {
			g.line("return %s(%s)", call, args)
		} else {
			g.line("var err error")
			g.line("%s, err = %s(%s)", sym.GoName, call, args)
			g.line("return err")
		}
		g.line("})")
	}
	g.groupWait(saved, group)
	for _, sym := range syms {
		g.markUnused(sym)
	}
}

// directCall returns the Go call for e when e is a call to a function that
// returns (T, error) with T already the Go type of want, so the result can
// be bound or returned without a temporary.
func (g *gen) directCall(e syntax.Expr, want *check.Type) string {
	if aw, ok := e.(*syntax.AwaitExpr); ok {
		e = aw.X
	}
	call, ok := e.(*syntax.CallExpr)
	if !ok {
		return ""
	}
	ci := g.info.Calls[call]
	if ci == nil || ci.Kind != check.CallUser {
		return ""
	}
	ft := ci.Func.Type
	if !(ft.Async || ft.Throws) || ft.Result.Kind == check.KVoid || g.goType(ft.Result) != g.goType(want) || g.convKey(ft.Result) != g.convKey(want) {
		return ""
	}
	var fn, args string
	pre := g.capture(func() { fn, args = g.callParts(call) })
	g.out.WriteString(pre)
	return fn + "(" + args + ")"
}

func isUndefined(e syntax.Expr) bool {
	n, ok := e.(*syntax.NullLit)
	return ok && n.Undefined
}

// generatorBody writes a function*'s body as an iterator Go pulls from:
// it runs when the first value is asked for, and stops at each yield
// until the next one is. godeGen frees an iterator left unfinished.
func (g *gen) generatorBody(fi *check.FuncInfo) {
	elem := g.goType(fi.Type.Result.Elem)
	g.use("iter")
	g.helper("godeGen")
	g.fn.result, g.fn.yields = check.Void, fi.Type.Result.Elem
	g.line("godeNext, godeStop := iter.Pull(func(godeYield func(%s) bool) {", elem)
	g.stmts(fi.Decl.Body.Stmts)
	g.line("})")
	g.line("return godeGen(godeNext, godeStop)")
}

// yield writes yield x, or yield* xs: each value handed over, the body
// ending when the iterator is dropped.
func (g *gen) yield(y *syntax.YieldExpr) {
	if !y.Delegate {
		v := "nil"
		if y.X != nil {
			v = g.valueAs(y.X, g.fn.yields)
		}
		g.line("if !godeYield(%s) {\nreturn\n}", v)
		return
	}
	xs := g.expr(y.X)
	t := g.typeOf(y.X)
	if !isSimple(xs) {
		src := g.temp()
		g.line("%s := %s", src, xs)
		xs = src
	}
	tmp := g.temp()
	switch t.Kind {
	case check.KIter:
		ok := g.temp()
		g.line("for %s, %s := %s(); %s; %s, %s = %s() {", tmp, ok, paren(xs), ok, tmp, ok, paren(xs))
	case check.KSet:
		g.line("for _, %s := range %s.Values() {", tmp, paren(xs))
	default:
		g.line("for _, %s := range %s {", tmp, xs)
	}
	g.line("if !godeYield(%s) {\nreturn\n}", g.convert(tmp, t.Elem, g.fn.yields))
	g.line("}")
}

// growable reports whether the array x is kept where Go can make it
// longer: a local or module variable, a property, or an element of one.
// A parameter's array is the caller's too, which would not see it.
func (g *gen) growable(x syntax.Expr) bool {
	switch x := x.(type) {
	case *syntax.Ident:
		sym := g.info.Uses[x]
		return sym != nil && (sym.Kind == check.SymLocal || sym.Kind == check.SymModuleVar) && sym.NarrowedFrom == nil && !g.builders[sym]
	case *syntax.MemberExpr:
		info := g.info.Members[x]
		return info != nil && info.Field != nil && !x.Optional && !info.Field.Optional
	}
	return false
}

// allLiteral reports whether the expressions are literals, or arrays and
// objects of them, which give the same value each time.
func allLiteral(es []syntax.Expr) bool {
	for _, e := range es {
		switch e := e.(type) {
		case *syntax.StringLit, *syntax.NumberLit, *syntax.BoolLit, *syntax.NullLit:
		case *syntax.TemplateLit:
			if len(e.Exprs) > 0 {
				return false
			}
		case *syntax.UnaryExpr:
			if _, ok := e.X.(*syntax.NumberLit); !ok || e.Op != "-" {
				return false
			}
		case *syntax.ArrayLit:
			if !allLiteral(e.Elems) {
				return false
			}
		case *syntax.ObjectLit:
			for _, p := range e.Props {
				if p.Spread || p.KeyExpr != nil || !allLiteral([]syntax.Expr{p.Value}) {
					return false
				}
			}
		default:
			return false
		}
	}
	return true
}
