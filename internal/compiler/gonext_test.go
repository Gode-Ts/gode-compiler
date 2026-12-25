package compiler_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Gode-Ts/gode-compiler/internal/compiler"
	"github.com/Gode-Ts/gode-compiler/internal/config"
	"github.com/Gode-Ts/gode-compiler/internal/gen"
	"github.com/Gode-Ts/gode-compiler/internal/npm"
)

func compileGonextApp(t *testing.T) compiler.Result {
	t.Helper()
	result := compiler.CompileDir("testdata/gonext/src", config.Default().WithPackage("main").WithFramework("gonext"))
	if result.Diagnostics.HasErrors() {
		t.Fatalf("diagnostics:\n%s", result.Diagnostics.String())
	}
	if !result.Gonext {
		t.Fatal("not compiled as a gonext app")
	}
	return result
}

func TestGonextAppRoutes(t *testing.T) {
	result := compileGonextApp(t)
	for _, want := range []string{
		`func BuildGonextApp(app *gonext.App) {`,
		`app.CSS("app/globals.css", "body { font-family: sans-serif; }\n")`,
		`app.Layout("app/layout", GonextLayout1, GonextLayout1Meta)`,
		`app.Page("/", []string{"app/layout"}, GonextPage3, nil)`,
		`app.Route("GET", "/api/auth", GonextRoute4GET)`,
		`app.Route("POST", "/api/auth", GonextRoute4POST)`,
		`app.Route("DELETE", "/api/auth", GonextRoute4DELETE)`,
		`app.Route("GET", "/api/drivers", GonextRoute5GET)`,
		`app.Route("OPTIONS", "/api/drivers", GonextRoute5OPTIONS)`,
		`app.Route("GET", "/api/drivers/[id]", GonextRoute6GET)`,
		`app.Route("GET", "/api/plain", GonextRoute7GET)`,
		`app.Route("GET", "/api/tasks", GonextRoute8GET)`,
		`app.Route("POST", "/api/tasks", GonextRoute8POST)`,
		`app.Route("POST", "/api/uploads", GonextRoute9POST)`,
		`app.Route("PUT", "/api/uploads", GonextRoute9PUT)`,
		`app.Route("GET", "/api/upstream", GonextRoute10GET)`,
		`app.Route("GET", "/api/upstream/slow", GonextRoute11GET)`,
		`app.Route("GET", "/api/zip", GonextRoute12GET)`,
		`app.Page("/tasks/[id]", []string{"app/layout"}, GonextPage13, GonextPage13Meta)`,
		`app.NotFound([]string{"app/layout"}, nil, nil)`,
		`app.Action("createTask", GonextActionCreateTask)`,
		`app.Middleware([]string{"/api/:path*"}, GonextMiddleware`,
		`app.Action("toggle", GonextActionToggle)`,
	} {
		if !strings.Contains(result.Go, want) {
			t.Errorf("missing %s", want)
		}
	}
	if t.Failed() {
		i := strings.Index(result.Go, "func BuildGonextApp")
		t.Logf("got:\n%s", result.Go[i:])
	}
}

func TestGonextConventions(t *testing.T) {
	cases := map[string]struct {
		files map[string]string
		want  string
	}{
		"page without default export": {map[string]string{
			"app/page.tsx": `export function Home() { return <p>x</p> }`,
		}, "a page exports its component as export default function"},
		"route without methods": {map[string]string{
			"app/layout.tsx":   `export default function L({ children }: { children: React.ReactNode }) { return <html><body>{children}</body></html> }`,
			"app/api/route.ts": `export async function handler() {}`,
		}, "a route.ts exports functions named for HTTP methods"},
		"nested slot": {map[string]string{
			"app/@side/@nested/layout.tsx": `export default function Layout() { return <div/> }`,
		}, "a parallel route inside another"},
		"slot route handler": {map[string]string{
			"app/@side/route.ts": `export function GET() {}`,
		}, "route.ts inside a parallel route (@side) is not supported"},
		"slot page collision across groups": {map[string]string{
			"app/layout.tsx":              `export default function Layout() { return <div/> }`,
			"app/@side/(a)/item/page.tsx": `export default function Page() { return <p/> }`,
			"app/@side/(b)/item/page.tsx": `export default function Page() { return <p/> }`,
		}, "two pages in @side match the same route /item"},
		"action not server": {map[string]string{
			"app/page.tsx": `async function save(f: FormData) {}
export default function P() { return <form action={save}></form> }`,
		}, "save is not a server action"},
		"function prop of a client component": {map[string]string{
			"app/b.tsx": "\"use client\"\nexport function B({ onPick }: { onPick: () => void }) { return <button onClick={onPick}>x</button> }",
			"app/page.tsx": `import { B } from "./b"
export default function P() { return <B onPick={() => {}} /> }`,
		}, "the prop onPick of the client component B is a function"},
		"default import by another name": {map[string]string{
			"app/c.tsx": "export default function Card() { return <p>x</p> }",
			"app/page.tsx": `import Tarjeta from "./c"
export default function P() { return <Tarjeta /> }`,
		}, "import the default export of ./c by its name, Card"},
		"event handler": {map[string]string{
			"app/page.tsx": `export default function P() { return <button onClick={() => {}}>x</button> }`,
		}, "event handlers run in the browser: move this JSX to a client component"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for f, src := range c.files {
				path := filepath.Join(dir, f)
				os.MkdirAll(filepath.Dir(path), 0o755)
				os.WriteFile(path, []byte(src), 0o644)
			}
			result := compiler.CompileDir(dir, config.Default().WithPackage("main"))
			if !strings.Contains(result.Diagnostics.String(), c.want) {
				t.Fatalf("want %q in:\n%s", c.want, result.Diagnostics.String())
			}
		})
	}
}

// TestGonextServes builds the app with the gonext runtime next to this
// repository and checks it over HTTP.
func TestGonextServes(t *testing.T) {
	result := compileGonextApp(t)
	public, _ := filepath.Abs("testdata/gonext/public")
	base := serveGonext(t, result, nil, public)
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	do := func(method, path, body string, hdr ...string) (int, http.Header, string) {
		t.Helper()
		req, _ := http.NewRequest(method, base+path, strings.NewReader(body))
		for i := 0; i+1 < len(hdr); i += 2 {
			req.Header.Set(hdr[i], hdr[i+1])
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, resp.Header, string(b)
	}
	expect := func(what string, ok bool, got ...any) {
		t.Helper()
		if !ok {
			t.Errorf("%s: %v", what, got)
		}
	}

	code, _, home := do("GET", "/", "")
	expect("home", code == 200 && strings.HasPrefix(home, `<!DOCTYPE html><html lang="es"><head><meta charSet="utf-8"/>`) &&
		strings.Contains(home, `<title>Tareas</title><meta name="description" content="Gestor de tareas en gonext"/><link rel="shortcut icon" href="/favicon.ico"/><link rel="icon" href="/favicon.ico"/><meta name="«nxt-icon»"/>`) &&
		strings.Contains(home, `<body><nav><a href="/" data-gode-link="">Inicio</a></nav><main><div><h1>Tareas (2)</h1>`) &&
		strings.Contains(home, `<form action="/_gonext/action/toggle?args=%5B%221%22%5D" method="post">`) &&
		strings.Contains(home, `<form action="/_gonext/action/createTask" method="post">`), code, home)
	code, _, page := do("GET", "/tasks/2", "")
	expect("task", code == 200 && strings.Contains(page, "<title>Escribir gonext</title>") && strings.Contains(page, "<main><article><h1>Escribir gonext</h1><p>Estado: hecha</p>"+`<img alt="Logo" loading="lazy" width="40" height="40" decoding="async" data-nimg="1" style="color:transparent" src="/logo.png"/></article></main>`), code, page)
	code, _, page = do("GET", "/tasks/99", "")
	expect("notFound()", code == 404 && strings.Contains(page, "This page could not be found."), code, page)
	code, hdr0, page := do("GET", "/api/old?q=PAN", "")
	expect("middleware rewrite", code == 200 && page == `[{"id":"1","title":"Comprar pan","done":false}]` && hdr0.Get("x-mw") == "", code, page, hdr0)
	code, _, page = do("GET", "/api/tasks", "", "x-block", "1")
	expect("middleware response", code == 403 && page == `{"error":"blocked"}`, code, page)
	_, hdr0, _ = do("GET", "/api/tasks", "")
	expect("middleware next", hdr0.Get("x-mw") == "/api/tasks", hdr0)
	_, hdr0, _ = do("GET", "/", "")
	expect("middleware matcher", hdr0.Get("x-mw") == "", hdr0)
	code, _, page = do("GET", "/api/tasks?q=PAN", "")
	expect("GET route", code == 200 && page == `[{"id":"1","title":"Comprar pan","done":false}]`, code, page)
	code, hdr, page := do("POST", "/api/tasks", `{"title":"Nueva"}`)
	expect("POST route", code == 201 && page == `{"id":"3","title":"Nueva","done":false}` && hdr.Get("Content-Type") == "application/json", code, page, hdr)
	code, hdr, _ = do("POST", "/_gonext/action/toggle?args="+url.QueryEscape(`["1"]`), "", "Referer", base+"/?x=1")
	expect("bound action", code == 303 && hdr.Get("Location") == "/?x=1", code, hdr)
	code, hdr, _ = do("POST", "/_gonext/action/createTask", "title=Desde+form", "Content-Type", "application/x-www-form-urlencoded")
	expect("action redirect", code == 303 && hdr.Get("Location") == "/tasks/4", code, hdr)
	code, hdr, _ = do("POST", "/_gonext/action/createTask", "title=", "Content-Type", "application/x-www-form-urlencoded")
	expect("action redirect on error", code == 303 && hdr.Get("Location") == "/?error=empty", code, hdr)
	_, _, home = do("GET", "/?error=empty", "")
	expect("after actions", strings.Contains(home, `<h1>Tareas (4)</h1>`) && strings.Contains(home, `<li class="done"><a href="/tasks/1" data-gode-link="">Comprar pan</a>`) &&
		strings.Contains(home, `<p class="error">Falta el título</p>`), home)
	i := strings.Index(home, `<link rel="stylesheet" href="`)
	expect("stylesheet link", i > 0, home)
	if i > 0 {
		href := home[i+len(`<link rel="stylesheet" href="`):]
		href = href[:strings.IndexByte(href, '"')]
		code, _, css := do("GET", href, "")
		expect("stylesheet", code == 200 && css == "body { font-family: sans-serif; }\n", code, css)
	}
	code, _, page = do("GET", "/api/auth", "")
	expect("route of exported handlers", code == 200 && page == `{"provider":"credentials","method":"GET"}`, code, page)
	code, _, page = do("POST", "/api/auth", "user=ana", "Content-Type", "application/x-www-form-urlencoded")
	expect("route of exported handlers, POST", code == 200 && page == `{"provider":"credentials","user":"ana"}`, code, page)
	code, hdr, _ = do("DELETE", "/api/auth", "")
	expect("route of an exported arrow", code == 204 && hdr.Get("x-method") == "DELETE", code, hdr)
	code, _, page = do("GET", "/api/drivers", "")
	expect("route of a handler a function makes", code == 200 && page == `{"apiId":"drivers.list","method":"GET","params":{}}`, code, page)
	code, _, page = do("GET", "/api/drivers/42", "")
	expect("route of a handler a function makes, with params", code == 200 && page == `{"apiId":"drivers.get","method":"GET","params":{"id":"42"}}`, code, page)
	code, hdr, _ = do("OPTIONS", "/api/drivers", "")
	expect("route of a handler that returns a Response", code == 204 && hdr.Get("access-control-allow-methods") == "GET, OPTIONS" && hdr.Get("x-path") == "/api/drivers", code, hdr)
	code, _, page = do("GET", "/api/plain", "")
	expect("route of a handler of one parameter", code == 200 && page == `{"plain":true,"method":"GET"}`, code, page)
	code, _, page = do("GET", "/api/zip", "", "x-real-ip", " 10.0.0.7 ")
	expect("next/headers.js imported as the program runs", code == 200 && page == `{"ip":"10.0.0.7"}`, code, page)
	code, hdr, page = do("GET", "/api/zip", "", "x-real-ip", "10.0.0.7", "x-override", "1")
	expect("NextResponse.next({ request: { headers } })", code == 200 && page == `{"ip":"10.9.9.9"}` && hdr.Get("x-middleware-override-headers") == "" && hdr.Get("x-middleware-request-x-real-ip") == "", code, page, hdr)
	code, hdr, _ = do("GET", "/api/private?x=1&y=a%20b", "")
	expect("nextUrl.clone() with its path and query set", code == 307 && strings.HasSuffix(hdr.Get("Location"), "/login?x=1&y=a+b&callbackUrl=%2Fapi%2Fprivate%3Fx%3D1%26y%3Da%2520b"), code, hdr)
	code, _, page = do("GET", "/api/upstream", "")
	expect("route that fetches", code == 200 && page == `{"status":200,"ok":true,"type":"application/json","body":"{\"apiId\":\"drivers.list\",\"method\":\"GET\",\"params\":{}}","late":"TimeoutError: The operation was aborted due to timeout","closed":"TypeError: fetch failed"}`, code, page)
	var upload bytes.Buffer
	mw := multipart.NewWriter(&upload)
	mw.WriteField("kind", "driver")
	mw.WriteField("title", "  Foto  ")
	part, _ := mw.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {`form-data; name="photo"; filename="cara.png"`},
		"Content-Type":        {"image/png"},
	})
	part.Write([]byte("héllo"))
	mw.Close()
	code, _, page = do("POST", "/api/uploads", upload.String(), "Content-Type", mw.FormDataContentType())
	expect("route of a multipart upload", code == 200 && page == `{"name":"cara.png","size":6,"type":"image/png","text":"héllo","role":"driver","title":"Foto","echoed":"héllo","echoedType":"image/png"}`, code, page)
	code, _, page = do("POST", "/api/uploads", "kind=driver", "Content-Type", "application/x-www-form-urlencoded")
	expect("route of an upload without its file", code == 400 && page == `{"error":"photo"}`, code, page)
	code, _, robots := do("GET", "/robots.txt", "")
	expect("public", code == 200 && robots == "User-agent: *\n", code, robots)
}

// serveGonext builds the compiled app, with files written next to its Go,
// against the gonext runtime next to this repository, and serves it with
// public as its static files. It returns the server's URL.
func serveGonext(t *testing.T, result compiler.Result, files map[string][]byte, public string) string {
	t.Helper()
	runtime, _ := filepath.Abs("../../../gonext")
	if _, err := os.Stat(filepath.Join(runtime, "go.mod")); err != nil {
		t.Skip("the gonext runtime is not at ../gonext")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go command")
	}
	dir := t.TempDir()
	write := func(name string, src []byte) {
		if err := os.WriteFile(filepath.Join(dir, name), src, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("gode_gen.go", []byte(result.Go))
	for name, src := range result.GoFiles {
		write(name, []byte(src))
	}
	for name, b := range files {
		write(name, b)
	}
	write("main.go", []byte(`package main

import (
	"log"
	"os"

	"github.com/Gode-Ts/gonext"
)

func main() {
	app := gonext.New()
	app.Public(os.Args[1])
	BuildGonextApp(app)
	log.Fatal(app.Listen(os.Args[2]))
}
`))
	// x/sync as gode's builder pins it: newer versions need Go 1.26.
	requires := "require github.com/Gode-Ts/gonext v0.0.0\nrequire golang.org/x/sync v0.15.0\n"
	for mod, v := range result.GoRequires {
		requires += "require " + mod + " " + v + "\n"
	}
	if _, ok := result.GoRequires[npm.GojaModule]; !ok && len(result.NPMModules) > 0 {
		requires += "require " + npm.GojaModule + " " + npm.GojaVersion + "\n"
	}
	write("go.mod", []byte(fmt.Sprintf("module app\n\ngo 1.23.0\n\n%s\nreplace github.com/Gode-Ts/gonext => %s\n", requires, runtime)))
	build := exec.Command("go", "build", "-o", "app", ".")
	build.Dir = dir
	build.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOTOOLCHAIN=local")
	if out, err := build.CombinedOutput(); err != nil {
		if strings.Contains(string(out), "dial tcp") || strings.Contains(string(out), "no such host") {
			t.Skipf("a module is not in the module cache and the network is unreachable:\n%s", out)
		}
		t.Fatalf("go build: %v\n%s", err, out)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	ctx, cancel := context.WithCancel(context.Background())
	srv := exec.CommandContext(ctx, filepath.Join(dir, "app"), public, addr)
	if err := srv.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		srv.Wait()
	})
	base := "http://" + addr
	for i := 0; ; i++ {
		conn, err := net.Dial("tcp", addr)
		if err == nil {
			conn.Close()
			break
		} else if i > 200 {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	return base
}

// TestGonextWorkspaceClient: a workspace package's "use client" file,
// rendered by a server component of the package and by the app's page,
// is a client component of the app, hydrated as the app's own are.
func TestGonextWorkspaceClient(t *testing.T) {
	app, _ := filepath.Abs("testdata/gonext-workspace/apps/web")
	cfg := config.Default().WithPackage("main").WithFramework("gonext")
	cfg.NPMRoot = app
	result := compiler.CompileDir(filepath.Join(app, "src"), cfg)
	if result.Diagnostics.HasErrors() {
		t.Fatalf("diagnostics:\n%s", result.Diagnostics.String())
	}
	var comps []string
	for _, c := range result.Client {
		comps = append(comps, filepath.Base(c.File)+":"+c.Export)
	}
	if got := strings.Join(comps, " "); got != "counter.tsx:Counter card.tsx:Card" {
		t.Errorf("client components: %s", got)
	}
	ssr, browser, err := npm.ClientBundles(result.Client, result.ClientActions, app)
	if err != nil {
		t.Fatal(err)
	}
	base := serveGonext(t, result, map[string][]byte{gen.ClientSSR: ssr, gen.ClientJS: browser}, t.TempDir())
	resp, err := http.Get(base + "/")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	page := string(b)
	for _, want := range []string{
		`<section class="panel"><h2>Panel</h2><gode-island data-k="p:/" data-c="0" data-p="{&#34;start&#34;:2,&#34;label&#34;:&#34;Clicks&#34;}"><div class="counter"><p>Clicks: 2</p><button>+1</button></div></gode-island></section>`,
		`<gode-island data-k="p:/" data-c="0" data-p="{&#34;start&#34;:5,&#34;label&#34;:&#34;Directo&#34;}"><div class="counter"><p>Directo: 5</p><button>+1</button></div></gode-island>`,
		// A const component, of props gode does not type: what it is
		// given, as JSON; JSX given to it, as server HTML.
		`<gode-island data-k="p:/" data-c="1" data-p="{&#34;title&#34;:&#34;Hola&#34;,&#34;icon&#34;:&#34;&lt;i&gt;*&lt;/i&gt;&#34;,&#34;data-variant&#34;:&#34;primary&#34;,&#34;children&#34;:&#34;&lt;p&gt;Server &lt;b&gt;HTML&lt;/b&gt;&lt;/p&gt;&#34;}" data-s="icon,children"><div class="card"><h3><gode-slot style="display:contents"><i>*</i></gode-slot>Hola</h3><gode-slot style="display:contents"><p>Server <b>HTML</b></p></gode-slot></div></gode-island>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %s in:\n%s", want, page)
		}
	}
}

// TestGonextClientTypes: the types a workspace package's "use client" file
// exports (ConsoleProps, and ChatMessage and Reminder of another file
// that it reads) are there for a server file of the package and the
// app's page, which index them (ConsoleProps["messages"][number]["refs"])
// as they import the component.
func TestGonextClientTypes(t *testing.T) {
	app, _ := filepath.Abs("testdata/gonext-client-types/apps/web")
	cfg := config.Default().WithPackage("main").WithFramework("gonext")
	cfg.NPMRoot = app
	result := compiler.CompileDir(filepath.Join(app, "src"), cfg)
	if result.Diagnostics.HasErrors() {
		t.Fatalf("diagnostics:\n%s", result.Diagnostics.String())
	}
	ssr, browser, err := npm.ClientBundles(result.Client, result.ClientActions, app)
	if err != nil {
		t.Fatal(err)
	}
	base := serveGonext(t, result, map[string][]byte{gen.ClientSSR: ssr, gen.ClientJS: browser}, t.TempDir())
	resp, err := http.Get(base + "/")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	page := string(b)
	for _, want := range []string{
		`<h1>Soporte</h1><p>a,b</p>`,
		`<div class="console"><p>Soporte: 1</p><button>abrir</button></div>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %s in:\n%s", want, page)
		}
	}
}

// TestGonextTable: a package's "use client" file that exports its
// components in a list, as an object of components (TableCard.Root) and as
// members set on a component (Table.Row = TableRow), as UI libraries do,
// and an npm package's component (an icon), rendered, given as a value and
// rendered by a server component given it (<Icon />):
// each is a client component, by the name JSX gives it. Client components
// inside others are one tree, which React renders and the browser hydrates
// at once: given by their props, not the HTML they were rendered to.
func TestGonextTable(t *testing.T) {
	app, _ := filepath.Abs("testdata/gonext-table/apps/web")
	cfg := config.Default().WithPackage("main").WithFramework("gonext")
	cfg.NPMRoot = app
	result := compiler.CompileDir(filepath.Join(app, "src"), cfg)
	if result.Diagnostics.HasErrors() {
		t.Fatalf("diagnostics:\n%s", result.Diagnostics.String())
	}
	var comps []string
	for _, c := range result.Client {
		comps = append(comps, filepath.Base(c.File)+":"+c.Export)
	}
	if got := strings.Join(comps, " "); got != "table.tsx:TableCell table.tsx:TableCard.Root table.tsx:TableCard.Header table.tsx:Table table.tsx:Table.Row table.tsx:Table.Cell fx-icons:Star" {
		t.Errorf("client components: %s", got)
	}
	ssr, browser, err := npm.ClientBundles(result.Client, result.ClientActions, app)
	if err != nil {
		t.Fatal(err)
	}
	base := serveGonext(t, result, map[string][]byte{gen.ClientSSR: ssr, gen.ClientJS: browser}, t.TempDir())
	resp, err := http.Get(base + "/")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	page := string(b)
	want := `<body><main>` +
		`<gode-island data-k="p:/" data-c="6" data-p="{&#34;className&#34;:&#34;s&#34;}"><svg data-icon="star" class="s"></svg></gode-island>` +
		// <Icon className="t" />, of the Star a server component is given.
		`<p><gode-island data-k="p:/" data-c="6" data-p="{&#34;className&#34;:&#34;t&#34;}"><svg data-icon="star" class="t"></svg></gode-island>stat</p>` +
		`<gode-island data-k="p:/" data-c="1" data-p="{&#34;children&#34;:{&#34;$t&#34;:[` +
		`{&#34;i&#34;:2,&#34;p&#34;:{&#34;title&#34;:&#34;Ventas &amp; más&#34;,&#34;icon&#34;:{&#34;__godeC&#34;:6}},&#34;s&#34;:&#34;&#34;},` +
		`{&#34;i&#34;:3,&#34;p&#34;:{&#34;children&#34;:{&#34;$t&#34;:[{&#34;i&#34;:4,&#34;p&#34;:{&#34;children&#34;:{&#34;$t&#34;:[` +
		`{&#34;i&#34;:5,&#34;p&#34;:{&#34;children&#34;:&#34;uno&#34;},&#34;s&#34;:&#34;children&#34;},` +
		`{&#34;i&#34;:0,&#34;p&#34;:{&#34;children&#34;:&#34;&lt;b&gt;dos&lt;/b&gt; y tres&#34;},&#34;s&#34;:&#34;children&#34;}]}},&#34;s&#34;:&#34;children&#34;}]}},&#34;s&#34;:&#34;children&#34;}]}}" data-s="children">` +
		`<div class="card"><h3><svg data-icon="star" class="i"></svg>Ventas &amp; más</h3>` +
		`<table class="t"><tr><td>uno</td><td><gode-slot style="display:contents"><b>dos</b> y tres</gode-slot></td></tr></table></div>` +
		`</gode-island></main></body>`
	if !strings.Contains(page, want) {
		t.Errorf("page:\n%s\nwant:\n%s", page, want)
	}
}

// TestGonextNarrowProps serves a page that gives a component records of
// more properties than it reads, of which the program sets a property
// elsewhere: the component renders a copy of each, as its props.
func TestGonextNarrowProps(t *testing.T) {
	app, _ := filepath.Abs("testdata/gonext-narrow-props")
	cfg := config.Default().WithPackage("main").WithFramework("gonext")
	result := compiler.CompileDir(filepath.Join(app, "src"), cfg)
	if result.Diagnostics.HasErrors() {
		t.Fatalf("diagnostics:\n%s", result.Diagnostics.String())
	}
	base := serveGonext(t, result, nil, t.TempDir())
	resp, err := http.Get(base + "/")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	want := `<main><ul data-owner="u1"><li>Básico: 9</li><li>Pro: 29</li></ul></main>`
	if !strings.Contains(string(b), want) {
		t.Errorf("page:\n%s\nwant:\n%s", b, want)
	}
}

// TestGonextNodeCoalesce renders a ReactNode prop given x ?? "fallback",
// of a property of a union of objects that may be null: the HTML of
// either, built in one place.
func TestGonextNodeCoalesce(t *testing.T) {
	app, _ := filepath.Abs("testdata/gonext-node-coalesce")
	cfg := config.Default().WithPackage("main").WithFramework("gonext")
	result := compiler.CompileDir(filepath.Join(app, "src"), cfg)
	if result.Diagnostics.HasErrors() {
		t.Fatalf("diagnostics:\n%s", result.Diagnostics.String())
	}
	base := serveGonext(t, result, nil, t.TempDir())
	resp, err := http.Get(base + "/")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	for _, want := range []string{
		`<section><div><b>Email</b><i>a@x</i></div><div><b>Teléfono</b><i>Sin teléfono</i></div></section>`,
		`<section><div><b>Email</b><i>b@x</i></div><div><b>Teléfono</b><i>555</i></div></section>`,
	} {
		if !strings.Contains(string(b), want) {
			t.Errorf("page:\n%s\nwant:\n%s", b, want)
		}
	}
}

// TestGonextClientActions compiles an app whose client component imports
// server actions, a function and a const that a function made: the browser
// gets stubs that call the server, and none of the actions' code.
func TestGonextClientActions(t *testing.T) {
	result := compiler.CompileDir("testdata/gonext-actions/src", config.Default().WithPackage("main").WithFramework("gonext"))
	if result.Diagnostics.HasErrors() {
		t.Fatalf("diagnostics:\n%s", result.Diagnostics.String())
	}
	for _, want := range []string{`app.Action("bump", `, `app.Action("bumpConst", `} {
		if !strings.Contains(result.Go, want) {
			t.Errorf("missing %s", want)
		}
	}
	root, _ := filepath.Abs("testdata/gonext-actions")
	ssr, browser, err := npm.ClientBundles(result.Client, result.ClientActions, root)
	if err != nil {
		t.Fatal(err)
	}
	for name, b := range map[string][]byte{"ssr": ssr, "browser": browser} {
		js := string(b)
		if strings.Contains(js, "SERVER-ONLY-SECRET") {
			t.Errorf("the %s bundle has the actions' code", name)
		}
		for _, want := range []string{`"bump"`, `"bumpConst"`} {
			if !strings.Contains(js, want) {
				t.Errorf("the %s bundle has no stub %s:\n%s", name, want, js[max(0, strings.Index(js, "__gonextServerAction")-200):][:600])
			}
		}
	}
	base := serveGonext(t, result, map[string][]byte{gen.ClientSSR: ssr, gen.ClientJS: browser}, t.TempDir())
	// The const action, called as a client component calls it: its
	// arguments by its parameters, the FormData from the form's data.
	req, _ := http.NewRequest("POST", base+"/_gonext/action/bumpConst?args="+url.QueryEscape(`[{"n":4,"by":""}]`), strings.NewReader("step=3"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Gonext-Action", "1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(b), `{"n":7,"by":"c18"}`) {
		t.Errorf("bumpConst: %d %s", resp.StatusCode, b)
	}
	call := func(action, form string) (int, http.Header, string) {
		req, _ := http.NewRequest("POST", base+"/_gonext/action/"+action, strings.NewReader(form))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("X-Gonext-Action", "1")
		resp, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp.StatusCode, resp.Header, string(b)
	}
	if code, _, body := call("listEntries", "a=1&b=2&a=3"); code != 200 || !strings.Contains(body, `"a=1&b=2&a=3"`) {
		t.Errorf("formData.entries(): %d %s", code, body)
	}
	if code, _, body := call("guarded", "go=0"); code != 200 || !strings.Contains(body, `"caught boom"`) {
		t.Errorf("unstable_rethrow of another error: %d %s", code, body)
	}
	if code, hdr, body := call("guarded", "go=1"); code != 303 || hdr.Get("Location") != "/done" || strings.Contains(body, "caught") {
		t.Errorf("unstable_rethrow of redirect(): %d %v %s", code, hdr, body)
	}
}

// TestGonextClient compiles an app with client components ("use client"),
// renders them with the stand-in React of its node_modules, and checks the
// islands the browser hydrates.
func TestGonextClient(t *testing.T) {
	result := compiler.CompileDir("testdata/gonext-client/src", config.Default().WithPackage("main").WithFramework("gonext"))
	if result.Diagnostics.HasErrors() {
		t.Fatalf("diagnostics:\n%s", result.Diagnostics.String())
	}
	var comps []string
	for _, c := range result.Client {
		comps = append(comps, filepath.Base(c.File)+":"+c.Export)
	}
	if got := strings.Join(comps, " "); got != "Box.tsx:Box Counter.tsx:default Crumbs.tsx:Crumbs Here.tsx:Here Notes.tsx:Notes Probe.tsx:Renders Probe.tsx:Lucky Probe.tsx:Stamp SignupForm.tsx:SignupForm" {
		t.Errorf("client components: %s", got)
	}
	for _, want := range []string{
		// A client component renders with the request: with its URL, and
		// letting go of the lock of the code giving it.
		"func Counter(ctx context.Context, props *Props) (string, error) {", "return godeIslandIn(ctx, 0, ",
		// React's runtimes, as many as CPUs up to 8, or GODE_ISLAND_RUNTIMES.
		`os.Getenv("GODE_ISLAND_RUNTIMES")`, "return min(runtime.GOMAXPROCS(0), 8)", `"children", gonext.URLOf(ctx), gonext.ParamsOf(ctx))`, "app.Client(godeClientJS)",
		"func Here(ctx context.Context) (string, error) {", `return godeIslandIn(ctx, 3, "null", "", gonext.URLOf(ctx), gonext.ParamsOf(ctx))`,
	} {
		if !strings.Contains(result.Go, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(result.Go, "func Plural(") {
		t.Error("ui/fmt.ts, which only client code imports, is in the Go program")
	}
	root, _ := filepath.Abs("testdata/gonext-client")
	ssr, browser, err := npm.ClientBundles(result.Client, result.ClientActions, root)
	if err != nil {
		t.Fatal(err)
	}
	base := serveGonext(t, result, map[string][]byte{gen.ClientSSR: ssr, gen.ClientJS: browser}, t.TempDir())
	resp, err := http.Get(base + "/?tab=uno&x=1")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	page := string(b)
	for _, want := range []string{
		`<body><gode-island data-k="l:app/layout" data-c="3" data-p="null"><p class="here">/ tab=uno n=2</p></gode-island>`,
		// Server actions as props: references, which the browser (and
		// the server's render) makes functions.
		`<gode-island data-k="p:/" data-c="4" data-p="{&#34;title&#34;:&#34;Notas&#34;,&#34;save&#34;:&#34;{\&#34;id\&#34;:\&#34;saveNote\&#34;,\&#34;args\&#34;:[]}&#34;,&#34;rate&#34;:&#34;{\&#34;id\&#34;:\&#34;rate\&#34;,\&#34;args\&#34;:[7]}&#34;}" data-s="!save,!rate"><form class="notes"><h3>Notas</h3><input name="note"></input><button type="button">function function</button></form></gode-island>`,
		`<main><gode-island data-k="p:/" data-c="1" data-p="{&#34;initial&#34;:3,&#34;label&#34;:&#34;Clicks&#34;,&#34;tags&#34;:[&#34;go&#34;,&#34;ts&#34;]}"><div class="counter"><p>Clicks: 3 clicks</p><button>+1</button><ul><li>go</li><li>ts</li></ul></div></gode-island>`,
		`<gode-island data-k="p:/" data-c="0" data-p="{&#34;title&#34;:&#34;Caja&#34;,&#34;children&#34;:&#34;&lt;p&gt;Server &lt;b&gt;HTML&lt;/b&gt;&lt;/p&gt;&#34;}" data-s="children"><section><h2>Caja</h2><div class="body"><gode-slot style="display:contents"><p>Server <b>HTML</b></p></gode-slot></div></section></gode-island>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %s in:\n%s", want, page)
		}
	}
	// Pure renders are kept. Each JavaScript runtime counts the renders of
	// Renders; there are at most as many runtimes as CPUs, so without the
	// kept render some runtime would render n=1 twice in 2×40 elements.
	get := func() string {
		resp, err := http.Get(base + "/?tab=uno&x=1")
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return string(b)
	}
	first := regexp.MustCompile(`<i class="renders">n=1 renders=(\d+)</i>`).FindStringSubmatch(page)
	if first == nil {
		t.Fatalf("no Renders in:\n%s", page)
	}
	want := `<i class="renders">n=1 renders=` + first[1] + `</i>`
	luck := map[string]bool{}
	for k := 0; k < 40 && k*2 <= 2*runtime.NumCPU()+4; k++ {
		again := get()
		if strings.Count(again, want) != 2 {
			t.Fatalf("a kept render was rendered again: want %s in\n%s", want, again)
		}
		m := regexp.MustCompile(`<i class="lucky">([^<]*)</i></gode-island><gode-island[^>]*><i class="stamp">([^<]*)</i>`).FindStringSubmatch(again)
		if m == nil {
			t.Fatalf("no Lucky and Stamp in:\n%s", again)
		}
		luck[m[1]+" "+m[2]] = true
	}
	if len(luck) < 2 {
		t.Errorf("renders reading Math.random or the time are kept: %v", luck)
	}
	// A server action returning a value (useActionState): a client
	// component's call gets its JSON; a form's post is sent back.
	post := func(header bool) (int, string, string) {
		req, _ := http.NewRequest("POST", base+"/_gonext/action/signup?args="+url.QueryEscape(`[{"ok":false,"message":"","tries":2}]`), strings.NewReader("email=ana%40x.org"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Referer", base+"/")
		if header {
			req.Header.Set("X-Gonext-Action", "1")
		}
		resp, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp.StatusCode, resp.Header.Get("Content-Type"), string(b)
	}
	if code, ct, body := post(true); code != 200 || ct != "application/json" || body != `{"ok":true,"message":"hola ana@x.org","tries":3}` {
		t.Errorf("action result: %d %s %s", code, ct, body)
	}
	if code, _, _ := post(false); code != 303 {
		t.Errorf("a form's post of an action returning a value: %d", code)
	}
	if !strings.Contains(page, `data-s="!action"><form class="signup"><p></p></form></gode-island>`) {
		t.Errorf("no SignupForm in:\n%s", page)
	}
	// useParams: the route's params, also on the island for the browser.
	docs := func() string {
		resp, err := http.Get(base + "/docs/guia/inicio")
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return string(b)
	}()
	if want := `<article><gode-island data-k="p:/docs/[...slug]/guia%2Finicio" data-c="2" data-p="null" data-r="{&#34;slug&#34;:[&#34;guia&#34;,&#34;inicio&#34;]}"><ol class="crumbs"><li>guia</li><li>inicio</li></ol></gode-island></article>`; !strings.Contains(docs, want) {
		t.Errorf("missing %s in:\n%s", want, docs)
	}
	i := strings.Index(page, `<script src="/_gonext/js/client-`)
	if i < 0 {
		t.Fatalf("no client script in:\n%s", page)
	}
	src := page[i+len(`<script src="`):]
	src = src[:strings.IndexByte(src, '"')]
	resp, err = http.Get(base + src)
	if err != nil {
		t.Fatal(err)
	}
	b, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(b), "gode-island") || resp.Header.Get("Content-Type") != "text/javascript; charset=utf-8" {
		t.Errorf("client script: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
}

// TestGonextStreaming serves an app with a loading.tsx and <Suspense>
// boundaries, and checks the response streams as React's does.
func TestGonextStreaming(t *testing.T) {
	result := compiler.CompileDir("testdata/gonext-stream/src", config.Default().WithPackage("main").WithFramework("gonext"))
	if result.Diagnostics.HasErrors() {
		t.Fatalf("diagnostics:\n%s", result.Diagnostics.String())
	}
	if !strings.Contains(result.Go, `app.Loading("app/lento/loading", GonextLoading`) || !strings.Contains(result.Go, `app.Page("/lento", []string{"app/layout", "app/lento/loading"}`) {
		i := strings.Index(result.Go, "func BuildGonextApp")
		t.Fatalf("loading not registered:\n%s", result.Go[i:])
	}
	root, _ := filepath.Abs("testdata/gonext-stream")
	bundle, err := npm.Bundle(result.NPMModules, root, gen.NPMGlobal)
	if err != nil {
		t.Fatal(err)
	}
	// Several JavaScript runtimes, so objects of different goroutines
	// could be in different ones.
	t.Setenv("GODE_JS_RUNTIMES", "4")
	base := serveGonext(t, result, map[string][]byte{gen.NPMBundle: bundle}, t.TempDir())
	get := func(path string) (string, []time.Duration) {
		t.Helper()
		start := time.Now()
		resp, err := http.Get(base + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var body strings.Builder
		var at []time.Duration
		buf := make([]byte, 1<<16)
		for {
			n, err := resp.Body.Read(buf)
			if n > 0 {
				body.Write(buf[:n])
				at = append(at, time.Since(start))
			}
			if err != nil {
				break
			}
		}
		return body.String(), at
	}
	page, at := get("/lento")
	for _, want := range []string{
		`<body><nav>menú</nav><!--$?--><template id="B:0"></template><p class="loading">Cargando...</p><!--/$--><script id="_R_">`,
		`<div hidden id="S:0"><main><h1>Lento</h1><!--$?--><template id="B:1"></template><p>cargando stats…</p><!--/$--></main></div><script>$RB=[];`,
		`$RC("B:0","S:0")</script><div hidden id="S:1"><section><h2>Stats</h2><ul><li>tardó 200 ms</li><li>en total 300 ms</li></ul></section></div><script>$RC("B:1","S:1")</script></body></html>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %s in:\n%s", want, page)
		}
	}
	if len(at) < 3 || at[0] > 80*time.Millisecond {
		t.Errorf("not streamed: chunks at %v", at)
	}
	list, at := get("/lista")
	if !strings.Contains(list, `<div><ul><li>1</li><li>2</li></ul><ul><li>3</li><li>4</li><li>5</li></ul></div>`) {
		t.Errorf("async items: %s", list)
	}
	if d := at[len(at)-1]; d > 400*time.Millisecond {
		t.Errorf("the async items did not render at once: %v", d)
	}
}

func TestSuspenseOutsideGonext(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "main.tsx"), []byte(`import { Suspense } from "react"
import { renderToStaticMarkup } from "react-dom/server"
function A() { return <Suspense fallback={<p>x</p>}><b>y</b></Suspense> }
export function main(): void { console.log(renderToStaticMarkup(<A />)) }
`), 0o644)
	result := compiler.CompileDir(dir, config.Default().WithPackage("main"))
	if want := "<Suspense> streams in gonext apps"; !strings.Contains(result.Diagnostics.String(), want) {
		t.Fatalf("want %q in:\n%s", want, result.Diagnostics.String())
	}
}

// TestClientActionProps checks what a client component's function prop
// takes: a server action, bound or not, and nothing else.
func TestClientActionProps(t *testing.T) {
	dir := t.TempDir()
	write := func(name, src string) {
		p := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(src), 0o644)
	}
	write("app/layout.tsx", `export default function RootLayout({ children }: { children: React.ReactNode }) {
  return <html><body>{children}</body></html>
}
`)
	write("app/actions.ts", `"use server"
export async function save(formData: FormData): Promise<void> {}
`)
	write("app/Pick.tsx", `"use client"
export function Pick({ onPick, label }: { onPick: (fd: FormData) => Promise<void>; label: (n: number) => string }) {
  return <button>{label(1)}</button>
}
`)
	write("app/page.tsx", `import { Pick } from "./Pick"
import { save } from "./actions"
function local(fd: FormData): Promise<void> { return Promise.resolve() }
export default function Page() {
  return <main><Pick onPick={save} label={(n: number) => "x"} /><Pick onPick={local} label={(n: number) => "y"} /></main>
}
`)
	result := compiler.CompileDir(dir, config.Default().WithPackage("main").WithFramework("gonext"))
	got := result.Diagnostics.String()
	for _, want := range []string{
		"the prop label of the client component Pick is a function returning string; a function prop holds a server action, an async function",
		"the prop label of the client component Pick is a function: give it a server action",
		"onPick={local}: local is not a server action",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("want %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "onPick={save}") {
		t.Errorf("a server action given as a prop is an error:\n%s", got)
	}
}

// TestGonextParallelRoutes compiles an app with parallel routes (@side,
// @modal) and an intercepting one (@modal/(.)photo/[id]), and serves it.
func TestGonextParallelRoutes(t *testing.T) {
	result := compiler.CompileDir("testdata/gonext-slots/src", config.Default().WithPackage("main").WithFramework("gonext"))
	if result.Diagnostics.HasErrors() {
		t.Fatalf("diagnostics:\n%s", result.Diagnostics.String())
	}
	for _, want := range []string{
		`app.Slots("app/gallery/layout", []string{"modal", "side"})`,
		`app.Slot("/gallery", "app/gallery/layout", "side", GonextSlot`,
		`app.Slot("/gallery/photo/[id]", "app/gallery/layout", "modal", GonextSlotDefault`,
		// Only @side has a page for /gallery/stats: its children are the
		// folder's default.tsx.
		`app.Page("/gallery/stats", []string{"app/layout", "app/gallery/layout"}, GonextDefault`,
		`app.Intercept("/gallery/photo/[id]", "app/gallery/layout", "modal", GonextIntercept`,
	} {
		if !strings.Contains(result.Go, want) {
			t.Errorf("generated Go lacks %s", want)
		}
	}
	base := serveGonext(t, result, nil, t.TempDir())
	get := func(path string, hdr ...string) (int, string, http.Header) {
		req, _ := http.NewRequest("GET", base+path, nil)
		for i := 0; i+1 < len(hdr); i += 2 {
			req.Header.Set(hdr[i], hdr[i+1])
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b), res.Header
	}
	for path, want := range map[string]string{
		"/gallery":         `<div class="gallery"><main><h1>galería</h1></main><aside><b>recientes</b></aside></div>`,
		"/gallery/photo/7": `<div class="gallery"><main><h1>foto 7</h1></main><aside><b>sobre la foto 7</b></aside></div>`,
		"/gallery/stats":   `<div class="gallery"><main><p>elegí una foto</p></main><aside><b>estadísticas</b></aside></div>`,
	} {
		if code, body, _ := get(path); code != 200 || !strings.Contains(body, want) {
			t.Errorf("%s: %d\n got: %s\nwant: %s", path, code, body, want)
		}
	}
	// A Link from the gallery: the gallery, with the photo in @modal.
	code, body, hdr := get("/gallery/photo/7", "X-Gonext-Refresh", "1", "X-Gonext-From", "/gallery")
	want := `<div class="gallery"><main><h1>galería</h1></main><aside><b>recientes</b></aside><dialog open="">foto 7 en un modal</dialog></div>`
	if code != 200 || !strings.Contains(body, want) || hdr.Get("X-Gonext-Intercepted") != "/gallery" {
		t.Errorf("intercepted: %d %v\n got: %s\nwant: %s", code, hdr, body, want)
	}
	// From outside the gallery's layout: the photo's page.
	if _, body, _ := get("/gallery/photo/7", "X-Gonext-Refresh", "1", "X-Gonext-From", "/"); strings.Contains(body, "dialog") || !strings.Contains(body, "<h1>foto 7</h1>") {
		t.Errorf("from /: %s", body)
	}
}

func TestGonextSlotSegments(t *testing.T) {
	result := compiler.CompileDir("../gen/testdata/run/gonext-slot-segments", config.Default().WithPackage("main").WithFramework("gonext"))
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	base := serveGonext(t, result, nil, t.TempDir())
	for _, tc := range []struct{ path, header, value, head, want string }{
		{"/", "", "", "<title>Side</title>", "<main><h1>home</h1></main><aside><section><p>default side</p></section></aside><footer><small>badge</small></footer>"},
		{"/item/7", "X-Gonext-Refresh", "1", `<title>Item</title><meta name="description" content="Side 7"/>`, `<main><h1>item 7</h1></main><aside><section><article data-id="7"><!--$--><b>side 7</b><!--/$--></article></section></aside><footer><small>badge</small></footer>`},
		{"/item/7", "", "", `<title>Item</title>`, `<article data-id="7"><!--$--><b>side 7</b><!--/$--></article>`},
		{"/item/slow", "", "", `<div hidden id="S:0"><b>side slow</b></div>`, `<article data-id="slow"><!--$?--><template id="B:0"></template><i>loading item</i><!--/$--></article>`},
		{"/item/inner", "", "", `<div hidden id="S:0"><b>side inner</b></div>`, `<article data-id="inner"><!--$--><!--$?--><template id="B:0"></template><i>detail</i><!--/$--><!--/$--></article>`},
		{"/item/7", "X-Gonext-Loading", "1", `<title>Side item</title><meta name="description" content="Side 7"/>`, `<main><h1>item 7</h1></main><aside><section><article data-id="7"><!--$?--><i>loading item</i><!--/$--></article></section></aside><footer><small>badge</small></footer>`},
		{"/item/8", "X-Gonext-From", "/", "<title>Side</title>", `<main><h1>home</h1></main><aside><section><dialog open="">modal 8</dialog></section></aside><footer><small>badge</small></footer>`},
	} {
		req, err := http.NewRequest(http.MethodGet, base+tc.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if tc.header != "" {
			req.Header.Set(tc.header, tc.value)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil || res.StatusCode != 200 || !strings.Contains(string(body), tc.want) || !strings.Contains(string(body), tc.head) {
			t.Errorf("GET %s %s=%s: %d %s (%v), want %s and %s", tc.path, tc.header, tc.value, res.StatusCode, body, err, tc.head, tc.want)
		}
	}
}

// TestGonextContext: client components of a page read the context of a
// client provider in the layout, as in Next.js, where the page's
// components are of the layout's React tree: one rendered alone throws,
// and gonext renders the layout's again holding them. A client component
// a function without the request renders (Panel) reads the URL of the
// page that renders it. And next/font/google, next/image in a client
// component, and a client component's import of one that imports server
// actions.
func TestGonextContext(t *testing.T) {
	result := compiler.CompileDir("testdata/gonext-context/src", config.Default().WithPackage("main").WithFramework("gonext"))
	if result.Diagnostics.HasErrors() {
		t.Fatalf("diagnostics:\n%s", result.Diagnostics.String())
	}
	if !strings.Contains(result.Go, "gonext.Enter = func(ctx context.Context) func() {") {
		t.Error("the parts of a route do not give their URL to the components they render")
	}
	root, _ := filepath.Abs("testdata/gonext-context")
	ssr, browser, err := npm.ClientBundles(result.Client, result.ClientActions, root)
	if err != nil {
		t.Fatal(err)
	}
	// A client component importing one that imports a server action:
	// the browser gets a stub, not the action's code.
	if js := string(browser); strings.Contains(js, "SERVER-ONLY-NOTE") || !strings.Contains(js, `"saveNote"`) {
		t.Error("the browser bundle has the action's code, or no stub for it")
	}
	for _, m := range result.NPMModules {
		if strings.HasPrefix(m, "next/font") {
			t.Errorf("%s runs in goja", m)
		}
	}
	if !strings.Contains(result.Go, "GodeNextFontPoppins(&GodeNextFontOptions{") {
		t.Error("next/font/google's Poppins is not native")
	}
	base := serveGonext(t, result, map[string][]byte{gen.ClientSSR: ssr, gen.ClientJS: browser}, t.TempDir())
	for path, wants := range map[string][]string{
		// next/font/google, native: the font's classes; next/image in a
		// client component, as the server renders it.
		"/": {`<p class="needs">home: listo</p>`, `<span class="where">/</span>`, `<p class="needs">panel: listo</p>`,
			`<body class="__variable_`, `<img alt="marca"`, `src="/m.png"`, `<button type="button">Guardar</button>`},
		"/alone": {`<p class="needs">alone: listo</p>`},
	} {
		resp, err := http.Get(base + path)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		page := string(b)
		if resp.StatusCode != 200 {
			t.Errorf("%s: %d %s", path, resp.StatusCode, page)
			continue
		}
		for _, want := range wants {
			if !strings.Contains(page, want) {
				t.Errorf("%s: missing %s in\n%s", path, want, page)
			}
		}
		if strings.Contains(page, "data-gode-err") {
			t.Errorf("%s: an error mark is left:\n%s", path, page)
		}
		// One tree: the layout's provider holds the page's components, by
		// their props.
		if !strings.Contains(page, `&#34;$t&#34;`) {
			t.Errorf("%s: the layout's component does not hold the page's:\n%s", path, page)
		}
	}
}

// TestGonextEventStream: a route handler's new Response(stream) of a
// ReadableStream piped through a TransformStream is sent as its chunks
// come, server-sent events each on its own; the stream's cancel runs once
// the client goes away.
func TestGonextEventStream(t *testing.T) {
	result := compiler.CompileDir("testdata/gonext-stream/src", config.Default().WithPackage("main").WithFramework("gonext"))
	if result.Diagnostics.HasErrors() {
		t.Fatalf("diagnostics:\n%s", result.Diagnostics.String())
	}
	root, _ := filepath.Abs("testdata/gonext-stream")
	bundle, err := npm.Bundle(result.NPMModules, root, gen.NPMGlobal)
	if err != nil {
		t.Fatal(err)
	}
	base := serveGonext(t, result, map[string][]byte{gen.NPMBundle: bundle}, t.TempDir())
	start := time.Now()
	resp, err := http.Get(base + "/eventos")
	if err != nil {
		t.Fatal(err)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream; charset=utf-8" {
		t.Errorf("content type %q", ct)
	}
	var got strings.Builder
	var at []time.Duration
	buf := make([]byte, 1<<12)
	for strings.Count(got.String(), "\n\n") < 3 {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			got.Write(buf[:n])
			at = append(at, time.Since(start))
		}
		if err != nil {
			t.Fatalf("stream ended: %v, after:\n%s", err, got.String())
		}
	}
	resp.Body.Close()
	want := "id: 1\nevent: tick\ndata: {\"tick\":1}\n\nid: 2\nevent: tick\ndata: {\"tick\":2}\n\nid: 3\nevent: tick\ndata: {\"tick\":3}\n\n"
	if got.String() != want {
		t.Errorf("events:\n%q\nwant:\n%q", got.String(), want)
	}
	if len(at) < 3 || at[0] > 200*time.Millisecond || at[len(at)-1]-at[0] < 60*time.Millisecond {
		t.Errorf("not streamed as they came: chunks at %v", at)
	}
	// The client went away: the stream's cancel ran, clearing its interval.
	var state string
	for i := 0; i < 50; i++ {
		r, err := http.Get(base + "/estado")
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if state = string(b); state == `{"cancelled":1}` {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if state != `{"cancelled":1}` {
		t.Errorf("cancel did not run: %s", state)
	}
}

// A client component renders on the server with numbers as Node's ICU
// writes them in its locale, as the browser then does: else React finds
// other text where it hydrates.
func TestGonextIntlIsland(t *testing.T) {
	result := compiler.CompileDir("testdata/gonext-intl-island/src", config.Default().WithPackage("main").WithFramework("gonext"))
	if result.Diagnostics.HasErrors() {
		t.Fatalf("diagnostics:\n%s", result.Diagnostics.String())
	}
	root, _ := filepath.Abs("testdata/gonext-intl-island")
	ssr, browser, err := npm.ClientBundles(result.Client, result.ClientActions, root)
	if err != nil {
		t.Fatal(err)
	}
	base := serveGonext(t, result, map[string][]byte{gen.ClientSSR: ssr, gen.ClientJS: browser}, t.TempDir())
	resp, err := http.Get(base + "/")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	// As Node: ["$ 1.235","46%","-1.234,50 €","1,234,567.891","98.765,4","$ 0"].
	want := "$\u00a01.235 | 46% | -1.234,50\u00a0€ | 1,234,567.891 | 98.765,4 | $\u00a00"
	if !strings.Contains(string(b), want) {
		t.Errorf("page:\n%s\nwant %q", b, want)
	}
}

// The page's client components are of one tree with providers a layout
// renders nested, through a function of its own, and with a group
// layout's: they read both contexts, on the server and in the browser.
func TestGonextNestedProviders(t *testing.T) {
	result := compiler.CompileDir("testdata/gonext-nested-providers/src", config.Default().WithPackage("main").WithFramework("gonext"))
	if result.Diagnostics.HasErrors() {
		t.Fatalf("diagnostics:\n%s", result.Diagnostics.String())
	}
	root, _ := filepath.Abs("testdata/gonext-nested-providers")
	ssr, browser, err := npm.ClientBundles(result.Client, result.ClientActions, root)
	if err != nil {
		t.Fatal(err)
	}
	base := serveGonext(t, result, map[string][]byte{gen.ClientSSR: ssr, gen.ClientJS: browser}, t.TempDir())
	resp, err := http.Get(base + "/")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	page := string(b)
	if resp.StatusCode != 200 || !strings.Contains(page, `<p class="needs">home: listo dark</p>`) {
		t.Errorf("%d:\n%s", resp.StatusCode, page)
	}
	if strings.Contains(page, "data-gode-err") {
		t.Errorf("an error mark is left:\n%s", page)
	}
	if strings.Contains(page, `data-k="p:`) {
		t.Errorf("the page's component is an island of its own, outside the providers' tree:\n%s", page)
	}
	// A page that streams after the layouts were sent: the browser asks
	// for it whole, which holds it in the providers' tree.
	resp, err = http.Get(base + "/slow")
	if err != nil {
		t.Fatal(err)
	}
	b, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if page := string(b); !strings.Contains(page, `<p class="loading">Cargando</p>`) || !strings.Contains(page, "__godeRefresh()") {
		t.Errorf("streamed:\n%s", page)
	}
	req, _ := http.NewRequest("GET", base+"/slow", nil)
	req.Header.Set("X-Gonext-Refresh", "1")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if page := string(b); !strings.Contains(page, `<p class="needs">slow: listo dark</p>`) || strings.Contains(page, "data-gode-err") {
		t.Errorf("refreshed:\n%s", page)
	}
}
