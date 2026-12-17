package gen

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// callbackSrc changes module state only inside callbacks: an arrow kept as
// a value, a function passed by name, the callback of forEach, and an
// exported function kept in a module array, which a function that holds
// the lock calls.
const callbackSrc = `let hits = 0

const bump = (): number => {
  hits += 1
  return hits
}

function bumpNamed(): number {
  hits += 1
  return hits
}

function call(f: () => number): number {
  return f()
}

export function viaArrow(): number {
  return call(bump)
}

export function viaName(): number {
  return call(bumpNamed)
}

export function viaForEach(xs: number[]): void {
  xs.forEach((x) => {
    hits += x
  })
}

export function bumpExported(): number {
  hits += 1
  return hits
}

const saved: Array<() => number> = [bumpExported]

export function viaSaved(): number {
  return saved[0]()
}

export function total(): number {
  return hits
}
`

// callbackMain calls them from 50 goroutines at once, as requests do.
const callbackMain = `
func main() {
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				ViaArrow()
				ViaName()
				ViaForEach([]float64{1, 1})
				ViaSaved()
				BumpExported()
			}
		}()
	}
	wg.Wait()
	fmt.Println("total:", Total())
}
`

func TestCallbacksTakeTheLock(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	f, diags := syntax.Parse("main.ts", []byte(callbackSrc))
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
	src := goSrc + callbackMain
	for _, imp := range []string{"fmt", "sync"} {
		if !strings.Contains(goSrc, "\t\""+imp+"\"\n") {
			src = strings.Replace(src, "import (\n", "import (\n\t\""+imp+"\"\n", 1)
		}
	}
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module run\n\ngo 1.22\n")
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
	// A function that holds the lock calling one that takes it again
	// would never end.
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	got, err := exec.CommandContext(ctx, filepath.Join(root, "prog")).CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("the program deadlocked:\n%s", got)
	}
	if err != nil {
		t.Fatalf("program: %v\n%s", err, got)
	}
	// 50 × 200 × (1 + 1 + 2 + 1 + 1), none lost.
	if want := "total: 60000\n"; string(got) != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
