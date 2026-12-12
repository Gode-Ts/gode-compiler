package gen

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// heldSrc touches module state and awaits timers, directly and through the
// branches of a Promise.all.
const heldSrc = `let count = 0
let log: string[] = []

async function pause(ms: number): Promise<number> {
  await new Promise<void>((r) => setTimeout(r, ms))
  return ms
}

export async function slow(ms: number): Promise<number> {
  count++
  const mine = count
  await new Promise<void>((r) => setTimeout(r, ms))
  log.push("done " + mine)
  return count
}

export async function both(): Promise<number> {
  count++
  const [a, b] = await Promise.all([pause(80), pause(100)])
  return a + b
}

export function peek(): number {
  return count
}

export function logged(): number {
  return log.length
}
`

// heldMain calls them from 10 requests at once: as in Node, which runs
// other code while a function awaits, they wait together, and what each
// changed is seen by the others meanwhile.
const heldMain = `
func main() {
	ctx := context.Background()
	start := time.Now()
	var wg sync.WaitGroup
	results := make([]float64, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			n, err := Slow(ctx, 100)
			if err != nil {
				panic(err)
			}
			results[i] = n
		}(i)
	}
	time.Sleep(50 * time.Millisecond)
	fmt.Println("during the waits:", Peek(), Logged())
	wg.Wait()
	slowFor := time.Since(start)
	fmt.Println("after:", Peek(), Logged())
	last := 0
	for _, n := range results {
		if n == 10 {
			last++
		}
	}
	fmt.Println("all saw the 10 calls:", last == 10)
	start = time.Now()
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if n, err := Both(ctx); err != nil || n != 180 {
				panic(fmt.Sprint(n, err))
			}
		}()
	}
	wg.Wait()
	bothFor := time.Since(start)
	fmt.Println("count:", Peek())
	if slowFor > 600*time.Millisecond || bothFor > 600*time.Millisecond {
		fmt.Println("serialized:", slowFor, bothFor)
	}
}
`

func TestAwaitLetsGoOfTheLock(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	f, diags := syntax.Parse("main.ts", []byte(heldSrc))
	if diags.HasErrors() {
		t.Fatal(diags.String())
	}
	info, diags := check.Check([]*syntax.File{f})
	if diags.HasErrors() {
		t.Fatal(diags.String())
	}
	goSrc, err := Generate([]*syntax.File{f}, info, Options{Package: "main"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"ctx, godeDone := godeTake(ctx, true)", "godeSleepHeld(ctx", "godeAwait(ctx, g.Wait)", "defer godeWait(gctx)"} {
		if !bytes.Contains([]byte(goSrc), []byte(want)) {
			t.Errorf("generated Go lacks %q", want)
		}
	}
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module run\n\ngo 1.22\n\nrequire golang.org/x/sync v0.0.0\n\nreplace golang.org/x/sync => ./xsync\n")
	writeFile(t, filepath.Join(root, "xsync", "go.mod"), "module golang.org/x/sync\n\ngo 1.22\n")
	writeFile(t, filepath.Join(root, "xsync", "errgroup", "errgroup.go"), errgroupStub)
	src := goSrc + heldMain
	for _, imp := range []string{"fmt", "sync", "time"} {
		if !bytes.Contains([]byte(goSrc), []byte("\t\""+imp+"\"\n")) {
			src = bytes.NewBuffer(nil).String() + src
			src = string(bytes.Replace([]byte(src), []byte("import (\n"), []byte("import (\n\t\""+imp+"\"\n"), 1))
		}
	}
	writeFile(t, filepath.Join(root, "main.go"), src)
	args := []string{"build", "-o", "prog", "."}
	if raceSupported() {
		args = []string{"build", "-race", "-o", "prog", "."}
	}
	build := exec.Command("go", args...)
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s\n%s", err, out, src)
	}
	got, err := exec.Command(filepath.Join(root, "prog")).CombinedOutput()
	if err != nil {
		t.Fatalf("program: %v\n%s", err, got)
	}
	want := "during the waits: 10 0\nafter: 10 10\nall saw the 10 calls: true\ncount: 20\n"
	if string(got) != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func raceSupported() bool {
	out, err := exec.Command("go", "env", "CGO_ENABLED").Output()
	return err == nil && bytes.Equal(bytes.TrimSpace(out), []byte("1")) && os.Getenv("GODE_NO_RACE") == ""
}
