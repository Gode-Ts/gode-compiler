package compiler_test

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Gode-Ts/gode-compiler/internal/compiler"
	"github.com/Gode-Ts/gode-compiler/internal/config"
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
		`app.Page("/", []string{"app/layout"}, GonextPage2, nil)`,
		`app.Route("GET", "/api/tasks", GonextRoute3GET)`,
		`app.Route("POST", "/api/tasks", GonextRoute3POST)`,
		`app.Page("/tasks/[id]", []string{"app/layout"}, GonextPage4, GonextPage4Meta)`,
		`app.NotFound([]string{"app/layout"}, nil, nil)`,
		`app.Action("createTask", GonextActionCreateTask)`,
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
		"action not server": {map[string]string{
			"app/page.tsx": `async function save(f: FormData) {}
export default function P() { return <form action={save}></form> }`,
		}, "save is not a server action"},
		"event handler": {map[string]string{
			"app/page.tsx": `export default function P() { return <button onClick={() => {}}>x</button> }`,
		}, "event handlers run in the browser"},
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
	runtime, _ := filepath.Abs("../../../gonext")
	if _, err := os.Stat(filepath.Join(runtime, "go.mod")); err != nil {
		t.Skip("the gonext runtime is not at ../gonext")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go command")
	}
	result := compileGonextApp(t)
	dir := t.TempDir()
	write := func(name, src string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("gode_gen.go", result.Go)
	write("main.go", `package main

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
`)
	write("go.mod", fmt.Sprintf("module app\n\ngo 1.23.0\n\nrequire github.com/Gode-Ts/gonext v0.0.0\n\nreplace github.com/Gode-Ts/gonext => %s\n", runtime))
	build := exec.Command("go", "build", "-o", "app", ".")
	build.Dir = dir
	build.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOTOOLCHAIN=local")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	public, _ := filepath.Abs("testdata/gonext/public")
	ctx, cancel := context.WithCancel(context.Background())
	srv := exec.CommandContext(ctx, filepath.Join(dir, "app"), public, addr)
	if err := srv.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	defer func() {
		cancel()
		srv.Wait()
	}()
	base := "http://" + addr
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for i := 0; ; i++ {
		if _, err := client.Get(base + "/robots.txt"); err == nil {
			break
		} else if i > 100 {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
	}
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
		strings.Contains(home, `<title>Tareas</title><meta name="description" content="Gestor de tareas en gonext"/>`) &&
		strings.Contains(home, `<body><nav><a href="/">Inicio</a></nav><main><div><h1>Tareas (2)</h1>`) &&
		strings.Contains(home, `<form action="/_gonext/action/toggle?args=%5B%221%22%5D" method="post">`) &&
		strings.Contains(home, `<form action="/_gonext/action/createTask" method="post">`), code, home)
	code, _, page := do("GET", "/tasks/2", "")
	expect("task", code == 200 && strings.Contains(page, "<title>Escribir gonext</title>") && strings.Contains(page, "<main><article><h1>Escribir gonext</h1><p>Estado: hecha</p></article></main>"), code, page)
	code, _, page = do("GET", "/tasks/99", "")
	expect("notFound()", code == 404 && strings.Contains(page, "This page could not be found."), code, page)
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
	expect("after actions", strings.Contains(home, `<h1>Tareas (4)</h1>`) && strings.Contains(home, `<li class="done"><a href="/tasks/1">Comprar pan</a>`) &&
		strings.Contains(home, `<p class="error">Falta el título</p>`), home)
	i := strings.Index(home, `<link rel="stylesheet" href="`)
	expect("stylesheet link", i > 0, home)
	if i > 0 {
		href := home[i+len(`<link rel="stylesheet" href="`):]
		href = href[:strings.IndexByte(href, '"')]
		code, _, css := do("GET", href, "")
		expect("stylesheet", code == 200 && css == "body { font-family: sans-serif; }\n", code, css)
	}
	code, _, robots := do("GET", "/robots.txt", "")
	expect("public", code == 200 && robots == "User-agent: *\n", code, robots)
}
