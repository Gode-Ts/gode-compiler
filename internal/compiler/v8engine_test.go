package compiler_test

import (
	"io"
	"net/http"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Gode-Ts/gode-compiler/internal/compiler"
	"github.com/Gode-Ts/gode-compiler/internal/config"
	"github.com/Gode-Ts/gode-compiler/internal/gen"
	"github.com/Gode-Ts/gode-compiler/internal/npm"
)

// TestGonextV8Engine builds apps of client components with each engine
// that renders them on the server, goja and V8 (ssrEngine "v8"), and
// checks each page is the same of both, byte for byte: the engine changes
// how fast React renders, not what.
func TestGonextV8Engine(t *testing.T) {
	if _, err := exec.LookPath("g++"); err != nil {
		t.Skip("no C++ compiler for V8's cgo")
	}
	cases := []struct {
		app  string // the app's directory, of node_modules and src
		urls []string
		// vary are what differs of each render, as random numbers.
		vary *regexp.Regexp
		// want is in the first page, of both engines.
		want string
	}{
		{"testdata/gonext-client", []string{"/?tab=uno&x=1", "/docs/guia/inicio", "/?tab=dos"}, regexp.MustCompile(`<i class="(lucky|stamp)">[^<]*</i>|renders=[0-9]+`), ""},
		// No FinalizationRegistry nor WeakRef: V8's would keep what they
		// hold for ever, of no event loop to run their callbacks, as
		// react-aria's useId registers each render's.
		{"testdata/gonext-v8-env", []string{"/"}, nil, "<p>undefined | undefined | function | 25% | http://flota.test/viajes?id=7#mapa | 7 | TypeError Invalid URL: no es una url</p>"},
		{"testdata/gonext-intl-island", []string{"/"}, nil, ""},
		{"testdata/gonext-nested-providers", []string{"/", "/slow"}, nil, ""},
		{"testdata/gonext-island-defer", []string{"/shop?name=ana", "/shop?name=ana", "/plain", "/plain?fail=1", "/plain"}, nil, ""},
		{"testdata/gonext-table/apps/web", []string{"/"}, nil, ""},
	}
	for _, c := range cases {
		t.Run(filepath.Base(c.app), func(t *testing.T) {
			app, _ := filepath.Abs(c.app)
			bases := map[string]string{}
			for _, engine := range []string{"goja", "v8"} {
				cfg := config.Default().WithPackage("main").WithFramework("gonext")
				cfg.NPMRoot = app
				cfg.SSREngine = engine
				result := compiler.CompileDir(filepath.Join(app, "src"), cfg)
				if result.Diagnostics.HasErrors() {
					t.Fatalf("%s: diagnostics:\n%s", engine, result.Diagnostics.String())
				}
				uses := strings.Contains(result.Go, "v8go.NewIsolate(")
				if uses != (engine == "v8") || strings.Contains(result.Go, "goja.Compile(") == (engine == "v8") {
					t.Fatalf("%s: the program renders with the other engine", engine)
				}
				ssr, browser, err := npm.ClientBundles(result.Client, result.ClientActions, app)
				if err != nil {
					t.Fatal(err)
				}
				bases[engine] = serveGonext(t, result, map[string][]byte{gen.ClientSSR: ssr, gen.ClientJS: browser}, t.TempDir())
			}
			get := func(url string) string {
				resp, err := http.Get(url)
				if err != nil {
					t.Fatal(err)
				}
				defer resp.Body.Close()
				b, _ := io.ReadAll(resp.Body)
				if c.vary != nil {
					b = c.vary.ReplaceAll(b, []byte("…"))
				}
				return resp.Status + "\n" + string(b)
			}
			for i, u := range c.urls {
				g, v := get(bases["goja"]+u), get(bases["v8"]+u)
				if g != v {
					t.Errorf("%s: goja and V8 differ:\ngoja: %s\nv8:   %s", u, g, v)
				}
				if i == 0 && !strings.Contains(g, c.want) {
					t.Errorf("%s: missing %s in:\n%s", u, c.want, g)
				}
			}
		})
	}
}

// TestSSREngineUnknown: an engine that is neither goja nor V8 is an error.
func TestSSREngineUnknown(t *testing.T) {
	cfg := config.Default().WithPackage("main").WithFramework("gonext")
	cfg.SSREngine = "quickjs"
	result := compiler.CompileDir("testdata/gonext-intl-island/src", cfg)
	if !result.Diagnostics.HasErrors() || !strings.Contains(result.Diagnostics.String(), `unknown ssrEngine "quickjs"`) {
		t.Fatalf("diagnostics:\n%s", result.Diagnostics.String())
	}
}
