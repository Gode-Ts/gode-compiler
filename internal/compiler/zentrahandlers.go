package compiler

import (
	_ "embed"
	"fmt"
	"reflect"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// The handler runtime of @zentra-os/decorators: @ZentraCommandHandler and
// @ZentraQueryHandler record on a class what ZentraHandlerRuntime.run reads
// as the program runs (the class it handles, its providers and inject),
// and the runtime calls the class, its input class's create and its
// execute through what it finds there. gode compiles zentra/decorators.ts,
// di-resolution.ts and handler-runtime.ts for the package's, and writes
// where a class is what they need of it, typed:
//
//   - of a handler class, its decorator's parse (the input as the class
//     it handles), execute and isHandler, and a static __zentraRun, which
//     ZentraHandlerRuntime.run(Handler, ...) of the program calls for the
//     handler's result type;
//   - of a handler class and of @ZentraAdapter, @ZentraRepository,
//     @ZentraStorage and @ZentraPublisher classes, its constructor's
//     parameters, which a named inject is put in the order of, and a call
//     of it on the dependencies;
//   - a const array of providers (const xProviders = [...] as const)
//     typed as readonly ZentraProviderRegistration[].

//go:embed zentra/decorators.ts
var zentraDecoratorsSource []byte

//go:embed zentra/di-resolution.ts
var zentraDIResolutionSource []byte

//go:embed zentra/handler-runtime.ts
var zentraHandlerRuntimeSource []byte

//go:embed zentra/handler-registry.ts
var zentraHandlerRegistrySource []byte

//go:embed zentra/module-registry-factory.ts
var zentraModuleRegistrySource []byte

// zentraProvided are the files of @zentra-os/decorators gode compiles its
// own of.
var zentraProvided = map[string][]byte{
	"src/validation.ts":      zentraValidationSource,
	"src/decorators.ts":      zentraDecoratorsSource,
	"src/di-resolution.ts":   zentraDIResolutionSource,
	"src/handler-runtime.ts": zentraHandlerRuntimeSource,
	// The registries ZentraRuntime runs a module's handlers with.
	"src/handler-registry.ts":        zentraHandlerRegistrySource,
	"src/module-registry-factory.ts": zentraModuleRegistrySource,
}

// zentraRunCall is a ZentraHandlerRuntime.run(Handler, ...) of the
// program, written as Handler.__zentraRun(...) once Handler is known to
// be a handler class.
type zentraRunCall struct {
	call  *syntax.CallExpr
	class string
}

// zentraHandlers writes what the handler runtime needs of f's classes and
// providers, and returns its ZentraHandlerRuntime.run calls; handlers
// gets the names of the handler classes written with __zentraRun.
func zentraHandlers(f *syntax.File, handlers map[string]bool) []zentraRunCall {
	names := map[string]string{} // local name -> the package's
	imported := map[string]string{}
	zentra := false
	for _, imp := range f.Imports {
		if strings.HasPrefix(imp.Source, "@zentra-os/") {
			zentra = true
		}
		for i, n := range imp.Names {
			as := n
			if i < len(imp.Locals) {
				as = imp.Locals[i]
			}
			imported[as] = n
			if imp.Source == zentraDecorators && !imp.TypeOnly {
				names[as] = n
			}
		}
	}
	var imports []*syntax.Import
	need := map[string]bool{}
	for _, cd := range f.Classes {
		for i, d := range cd.Decorators {
			call, ok := d.(*syntax.CallExpr)
			if !ok {
				continue
			}
			id, ok := call.Fn.(*syntax.Ident)
			if !ok {
				continue
			}
			switch names[id.Name] {
			case "ZentraCommandHandler", "ZentraQueryHandler":
				if zentraHandlerClass(f, cd, call, need) {
					handlers[cd.Name] = true
				}
			case "ZentraAdapter", "ZentraRepository", "ZentraStorage", "ZentraPublisher":
				if glue := zentraClassGlue(f, cd); glue != nil && len(call.Args) >= 1 && len(call.Args) <= 2 {
					if len(call.Args) == 1 {
						call.Args = append(call.Args, &syntax.NullLit{Pos: call.Pos, Undefined: true})
					}
					call.Args = append(call.Args, glue)
					cd.Decorators[i] = call
				}
			}
		}
	}
	for _, s := range f.Stmts {
		if v, ok := s.(*syntax.VarStmt); ok && zentraProvidersArray(f, v, zentra) {
			need["ZentraProviderRegistration"] = true
		}
	}
	var calls []zentraRunCall
	runtime := ""
	for as, n := range names {
		if n == "ZentraHandlerRuntime" {
			runtime = as
		}
	}
	if runtime != "" {
		syntax.Rewrite(f, func(e syntax.Expr) syntax.Expr {
			call, ok := e.(*syntax.CallExpr)
			if !ok || len(call.Args) == 0 || len(call.TypeArgs) > 0 {
				return e
			}
			m, ok := call.Fn.(*syntax.MemberExpr)
			if !ok || m.Name != "run" || m.Optional {
				return e
			}
			if rt, ok := m.X.(*syntax.Ident); !ok || rt.Name != runtime {
				return e
			}
			h, ok := call.Args[0].(*syntax.Ident)
			if !ok {
				return e
			}
			class := h.Name
			if n := imported[class]; n != "" {
				class = n
			}
			calls = append(calls, zentraRunCall{call: call, class: class})
			return e
		})
	}
	if need["handler"] {
		imports = append(imports,
			&syntax.Import{Names: []string{"ok", "err", "Result", "ResultAsync"}, Locals: []string{"__zentraOk", "__zentraErr", "__ZentraHandlerResult", "__ZentraResultAsync"}, Source: "@zentra-os/result"},
			&syntax.Import{Names: []string{"ZentraHandlerRuntime", "RunZentraHandlerOptions"}, Locals: []string{"__ZentraRuntime", "__ZentraRunOptions"}, Source: zentraDecorators})
	}
	if need["ZentraProviderRegistration"] {
		imports = append(imports, &syntax.Import{Names: []string{"ZentraProviderRegistration"}, Locals: []string{"__ZentraProviderRegistration"}, Source: zentraDecorators, TypeOnly: true})
	}
	f.Imports = append(f.Imports, imports...)
	return calls
}

// zentraRunCalls writes the program's ZentraHandlerRuntime.run(Handler,
// ...) of handler classes as Handler.__zentraRun(...).
func zentraRunCalls(calls []zentraRunCall, handlers map[string]bool) {
	for _, c := range calls {
		if !handlers[c.class] {
			continue
		}
		c.call.Fn = &syntax.MemberExpr{Pos: c.call.Pos, X: c.call.Args[0], Name: "__zentraRun"}
		c.call.Args = c.call.Args[1:]
	}
}

// zentraParse parses what gode writes for a class where it is, its types
// __ZentraT<n> placed from types.
func zentraParse(f *syntax.File, src string, pos syntax.Pos, types map[string]*syntax.TypeExpr) *syntax.File {
	written, d := syntax.Parse(f.Path, []byte(src))
	if d.HasErrors() {
		panic("gode: what is written for a Zentra class does not parse: " + d.String() + "\n" + src)
	}
	setPos(reflect.ValueOf(written), pos)
	placeTypes(reflect.ValueOf(written), types)
	return written
}

// zentraClassGlue is the ZentraGodeClassGlue of cd: its constructor's
// parameters and a call of it; nil for a class gode does not call so.
func zentraClassGlue(f *syntax.File, cd *syntax.ClassDecl) syntax.Expr {
	if cd.Abstract || len(cd.TypeParams) > 0 {
		return nil
	}
	types := map[string]*syntax.TypeExpr{}
	var params, args []string
	if cd.Ctor != nil {
		for i, p := range cd.Ctor.Params {
			if p.Rest || len(p.Destructure) > 0 {
				return nil
			}
			t := "unknown"
			if p.Type != nil {
				t = fmt.Sprintf("__ZentraT%d", i)
				types[t] = p.Type
			}
			if p.Optional || p.Default != nil {
				t += " | undefined"
			}
			params = append(params, fmt.Sprintf("%q", p.Name))
			args = append(args, fmt.Sprintf("__zentraDeps[%d] as %s", i, t))
		}
	}
	src := fmt.Sprintf("const __zentraGlue = { parameters: [%s], construct: (__zentraDeps: readonly unknown[]): unknown => new %s(%s) }\n",
		strings.Join(params, ", "), cd.Name, strings.Join(args, ", "))
	written := zentraParse(f, src, cd.Pos, types)
	return written.Stmts[0].(*syntax.VarStmt).Value
}

// zentraHandlerClass writes what the runtime needs of cd, a class of the
// handler decorator call, and reports whether it wrote its __zentraRun.
func zentraHandlerClass(f *syntax.File, cd *syntax.ClassDecl, call *syntax.CallExpr, need map[string]bool) bool {
	if len(call.Args) != 1 {
		return false
	}
	opts, ok := call.Args[0].(*syntax.ObjectLit)
	if !ok {
		return false
	}
	handles := ""
	for _, p := range opts.Props {
		if p.Key == "handles" && !p.Spread {
			if id, ok := p.Value.(*syntax.Ident); ok {
				handles = id.Name
			}
		}
	}
	if handles == "" {
		return false
	}
	need["handler"] = true
	src := fmt.Sprintf(`const __zentraHandler = {
  parse: (input: unknown): __ZentraHandlerResult<unknown, Error> => {
    if (input instanceof %[1]s) {
      return __zentraOk(input)
    }
    const parsed = %[1]s.create(input)
    return parsed.isOk() ? __zentraOk(parsed.value) : __zentraErr(parsed.error)
  },
  execute: (handler: unknown, input: unknown): __ZentraResultAsync<unknown, Error> => (handler as %[2]s).execute(input as %[1]s).map((value): unknown => value),
  isHandler: (value: unknown): boolean => value instanceof %[2]s,
}
`, handles, cd.Name)
	written := zentraParse(f, src, cd.Pos, nil)
	opts.Props = append(opts.Props, written.Stmts[0].(*syntax.VarStmt).Value.(*syntax.ObjectLit).Props...)
	if glue := zentraClassGlue(f, cd); glue != nil {
		opts.Props = append(opts.Props, &syntax.Prop{Pos: cd.Pos, Key: "gode", Value: glue})
	}
	result := zentraHandlerResult(f, cd)
	if result == nil {
		return false
	}
	run := fmt.Sprintf(`class __ZentraShadow {
  static __zentraRun(input: unknown, options?: __ZentraRunOptions): __ZentraResultAsync<__ZentraT0, Error> {
    return __ZentraRuntime.run<__ZentraT0>(%s, input, options)
  }
}
`, cd.Name)
	written = zentraParse(f, run, cd.Pos, map[string]*syntax.TypeExpr{"__ZentraT0": result})
	cd.Methods = append(cd.Methods, written.Classes[0].Methods...)
	return true
}

// zentraHandlerResult is the result type of a handler class: TResult of
// extends ZentraCommandHandlerBase<TInput, TResult>, or the T of its
// execute's ResultAsync<T, E>.
func zentraHandlerResult(f *syntax.File, cd *syntax.ClassDecl) *syntax.TypeExpr {
	base := cd.Extends
	for _, imp := range f.Imports {
		for i, n := range imp.Names {
			if i < len(imp.Locals) && imp.Locals[i] == cd.Extends {
				base = n
			}
		}
	}
	if (base == "ZentraCommandHandlerBase" || base == "ZentraQueryHandlerBase") && len(cd.ExtendsArgs) == 2 {
		return cd.ExtendsArgs[1]
	}
	for _, m := range cd.Methods {
		if m.Name == "execute" && !m.Static && m.Result != nil && len(m.Result.Args) == 2 {
			return m.Result.Args[0]
		}
	}
	return nil
}

// zentraProvidersArray types v, a const array of providers, as readonly
// ZentraProviderRegistration[], and reports whether it did.
func zentraProvidersArray(f *syntax.File, v *syntax.VarStmt, zentra bool) bool {
	if !v.Const || v.Type != nil || v.Name == "" || !strings.HasSuffix(strings.ToLower(v.Name), "providers") {
		return false
	}
	value := v.Value
	if a, ok := value.(*syntax.AssertExpr); ok && a.Op == "const" {
		value = a.X
	}
	arr, ok := value.(*syntax.ArrayLit)
	if !ok || len(arr.Elems) == 0 {
		return false
	}
	for _, e := range arr.Elems {
		switch e := e.(type) {
		case *syntax.Ident:
		case *syntax.SpreadExpr:
			if _, ok := e.X.(*syntax.Ident); !ok {
				return false
			}
		case *syntax.ObjectLit:
			provide := false
			for _, p := range e.Props {
				provide = provide || p.Key == "provide"
			}
			if !provide {
				return false
			}
			zentra = true
		default:
			return false
		}
	}
	if !zentra {
		return false
	}
	written := zentraParse(f, "const __zentraProviders: readonly __ZentraProviderRegistration[] = []\n", v.Pos, nil)
	v.Type = written.Stmts[0].(*syntax.VarStmt).Type
	v.Value = arr
	return true
}
