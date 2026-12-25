package compiler_test

import (
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Gode-Ts/gode-compiler/internal/compiler"
	"github.com/Gode-Ts/gode-compiler/internal/config"
	"github.com/Gode-Ts/gode-compiler/internal/gen"
	"github.com/Gode-Ts/gode-compiler/internal/npm"
)

// TestGonextIslandDefer: a client component that threw rendered alone,
// as one reading a layout's provider, is not rendered alone again to
// throw again: the page's layouts render it in their tree only. One that
// no layout holds renders alone as before, with the URL of the page, or
// fails with what it throws.
func TestGonextIslandDefer(t *testing.T) {
	result := compiler.CompileDir("testdata/gonext-island-defer/src", config.Default().WithPackage("main").WithFramework("gonext"))
	if result.Diagnostics.HasErrors() {
		t.Fatalf("diagnostics:\n%s", result.Diagnostics.String())
	}
	root, _ := filepath.Abs("testdata/gonext-island-defer")
	ssr, browser, err := npm.ClientBundles(result.Client, result.ClientActions, root)
	if err != nil {
		t.Fatal(err)
	}
	base := serveGonext(t, result, map[string][]byte{gen.ClientSSR: ssr, gen.ClientJS: browser}, t.TempDir())
	get := func(path string) (int, string) {
		t.Helper()
		resp, err := http.Get(base + path)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp.StatusCode, string(b)
	}
	// Each name is another request of NeedsToast's: no cache holds it.
	// Rendered alone it takes 400 ms to throw: only the first does.
	for i, name := range []string{"ana", "beto", "caro"} {
		start := time.Now()
		code, page := get("/shop?name=" + name)
		took := time.Since(start)
		if want := `<p class="needs">` + name + `: listo</p>`; code != 200 || !strings.Contains(page, want) || strings.Contains(page, "data-gode-") {
			t.Errorf("%s: %d, want %s:\n%s", name, code, want, page)
		}
		if i > 0 && took > 300*time.Millisecond {
			t.Errorf("%s: rendered alone again, %v", name, took)
		}
	}
	for _, c := range []struct {
		path string
		code int
		want string
	}{
		{"/plain?n=1", 200, `data-p="{&#34;label&#34;:&#34;it&#39;s &lt;ok&gt;&#34;}"><p class="maybe">it's &lt;ok&gt; 1</p>`},
		{"/plain?fail=1&n=2", 500, `<h1>500</h1>`},
		{"/plain?n=3", 200, `data-p="{&#34;label&#34;:&#34;it&#39;s &lt;ok&gt;&#34;}"><p class="maybe">it's &lt;ok&gt; 3</p>`},
		{"/plain?fail=1&n=4", 500, `<h1>500</h1>`},
		{"/plain?n=5", 200, `data-p="{&#34;label&#34;:&#34;it&#39;s &lt;ok&gt;&#34;}"><p class="maybe">it's &lt;ok&gt; 5</p>`},
		{"/plain?n=6", 200, `data-p="{&#34;label&#34;:&#34;it&#39;s &lt;ok&gt;&#34;}"><p class="maybe">it's &lt;ok&gt; 6</p>`},
	} {
		code, page := get(c.path)
		if code != c.code || !strings.Contains(page, c.want) || (code == 200 && strings.Contains(page, "data-gode-")) {
			t.Errorf("%s: %d, want %d %s:\n%s", c.path, code, c.code, c.want, page)
		}
	}
}
