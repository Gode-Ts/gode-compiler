package compiler_test

import (
	"io"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Gode-Ts/gode-compiler/internal/compiler"
	"github.com/Gode-Ts/gode-compiler/internal/config"
)

// TestGonextPrismaWait: a query lets go of the program's lock while it
// waits on the database, as Node runs other requests at its await: two
// requests at once of a handler that writes the module's state and waits
// 0.4 s on PostgreSQL take about 0.4 s, not 0.8. So do those of one whose
// query a synchronous function starts (/api/sync, as a handler giving a
// ResultAsync), whose call in Go has no context of its own.
func TestGonextPrismaWait(t *testing.T) {
	base := os.Getenv("GODE_TEST_POSTGRES_URL")
	if base == "" {
		t.Skip("GODE_TEST_POSTGRES_URL is not set")
	}
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	if runtime.GOMAXPROCS(0) < 2 {
		t.Skip("needs two CPUs")
	}
	result := compiler.CompileDir("testdata/gonext-prisma-wait/src", config.Default().WithPackage("main").WithFramework("gonext"))
	if result.Diagnostics.HasErrors() {
		t.Fatalf("diagnostics:\n%s", result.Diagnostics.String())
	}
	t.Setenv("SHOP_DATABASE_URL", shopDatabase(t, base, "gode_prisma_wait_test"))
	url := serveGonext(t, result, nil, t.TempDir())
	get := func(path, want string) {
		resp, err := http.Get(url + path)
		if err != nil {
			t.Error(err)
			return
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 || !strings.Contains(string(b), want) {
			t.Errorf("%s: %d %s", path, resp.StatusCode, b)
		}
	}
	for _, c := range []struct{ path, want string }{
		{"/api/slow", `{"n":1,"seen":true}`},
		{"/api/sync", `{"n":2,"seen":true}`},
	} {
		get(c.path, c.want)
		start := time.Now()
		var wg sync.WaitGroup
		for range 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				get(c.path, c.want)
			}()
		}
		wg.Wait()
		if d := time.Since(start); d > 700*time.Millisecond {
			t.Errorf("%s: two requests at once took %v: the queries waited one after the other", c.path, d)
		}
	}
}
