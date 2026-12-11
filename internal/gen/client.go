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
	if len(fi.Params) > 0 {
		p := fi.Params[0]
		props = g.jsonString(p.GoName, p.Type)
		if st := check.NonNull(p.Type); st.Kind == check.KStruct {
			var names []string
			for _, f := range st.Struct.Fields {
				if check.IsHTML(check.NonNull(f.Type)) {
					// JSX given to it: server HTML it shows as is.
					names = append(names, f.Name)
				}
			}
			slots = strings.Join(names, ",")
		}
	}
	g.line("return godeIsland(%d, %s, %s)", fi.Client-1, props, strconv.Quote(slots))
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
	helperDefs["godeIsland"] = helperDef{imports: []string{"embed", "errors", "fmt", "html", "os", "runtime", "strconv", "github.com/dop251/goja"}, code: godeIslandSrc}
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
// renders run in parallel, as many as there are CPUs.
var godeIslands = make(chan *goja.Runtime, runtime.NumCPU())

var godeIslandsMade = make(chan struct{}, runtime.NumCPU())

// godeIsland renders client component i with props, as JSON, inside the
// element the browser hydrates. slots names the props that hold server
// HTML.
func godeIsland(i int, props, slots string) (string, error) {
	var vm *goja.Runtime
	select {
	case vm = <-godeIslands:
	case godeIslandsMade <- struct{}{}:
		var err error
		if vm, err = godeIslandStart(); err != nil {
			<-godeIslandsMade
			return "", err
		}
	}
	defer func() { godeIslands <- vm }()
	render, _ := goja.AssertFunction(vm.Get("__godeRender"))
	out, err := render(goja.Undefined(), vm.ToValue(i), vm.ToValue(props), vm.ToValue(slots))
	if err != nil {
		var ex *goja.Exception
		if errors.As(err, &ex) {
			return "", errors.New(ex.Value().String())
		}
		return "", err
	}
	tag := "<gode-island data-c=\"" + strconv.Itoa(i) + "\" data-p=\"" + html.EscapeString(props) + "\""
	if slots != "" {
		tag += " data-s=\"" + slots + "\""
	}
	return tag + ">" + out.String() + "</gode-island>", nil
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
