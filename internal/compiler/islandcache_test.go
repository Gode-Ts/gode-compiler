package compiler_test

import (
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Gode-Ts/gode-compiler/internal/compiler"
	"github.com/Gode-Ts/gode-compiler/internal/config"
	"github.com/Gode-Ts/gode-compiler/internal/gen"
	"github.com/Gode-Ts/gode-compiler/internal/npm"
)

// TestGonextIslandCache: a client component that throws rendered alone,
// as one reading a layout's provider, and the layouts' recomposed with
// it, are kept by what they were given: the same request renders the
// same page, another's props render theirs, and a render that reads the
// time is not kept. A client component of a page renders with the
// program's lock let go, as React renders it after the page in Next.js:
// the renders of requests at once run in parallel.
func TestGonextIslandCache(t *testing.T) {
	result := compiler.CompileDir("testdata/gonext-island-cache/src", config.Default().WithPackage("main").WithFramework("gonext"))
	if result.Diagnostics.HasErrors() {
		t.Fatalf("diagnostics:\n%s", result.Diagnostics.String())
	}
	root, _ := filepath.Abs("testdata/gonext-island-cache")
	ssr, browser, err := npm.ClientBundles(result.Client, result.ClientActions, root)
	if err != nil {
		t.Fatal(err)
	}
	base := serveGonext(t, result, map[string][]byte{gen.ClientSSR: ssr, gen.ClientJS: browser}, t.TempDir())
	get := func(path string) string {
		t.Helper()
		resp, err := http.Get(base + path)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("%s: %d\n%s", path, resp.StatusCode, b)
		}
		return string(b)
	}
	for _, c := range []struct{ path, want string }{
		{"/?name=ana", `<p class="needs">ana: listo</p>`},
		{"/?name=ana", `<p class="needs">ana: listo</p>`},
		{"/?name=beto", `<p class="needs">beto: listo</p>`},
		{"/?name=ana", `<p class="needs">ana: listo</p>`},
	} {
		page := get(c.path)
		if !strings.Contains(page, c.want) || strings.Contains(page, "data-gode-err") {
			t.Errorf("%s: want %s:\n%s", c.path, c.want, page)
		}
	}
	clock := regexp.MustCompile(`<p class="clock">(\d+)</p>`)
	first := clock.FindStringSubmatch(get("/clock"))
	time.Sleep(20 * time.Millisecond)
	second := clock.FindStringSubmatch(get("/clock"))
	if first == nil || second == nil || first[1] == second[1] {
		t.Errorf("a render that reads the time is kept: %v, %v", first, second)
	}
	if runtime.GOMAXPROCS(0) < 2 {
		return
	}
	get("/busy")
	start := time.Now()
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if page := get("/busy"); !strings.Contains(page, `<p class="busy">ok</p>`) {
				t.Errorf("busy:\n%s", page)
			}
		}()
	}
	wg.Wait()
	// Each renders 500ms: one after the other, a second at least.
	if took := time.Since(start); took > 900*time.Millisecond {
		t.Errorf("two renders at once took %v: one waited for the other", took)
	}
}
