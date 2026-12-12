package gen

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/npm"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// TestNPMProgramMatchesNode compiles testdata/npm, which imports two local
// npm packages, runs it with the bundle in goja and compares its output with
// Node.
func TestNPMProgramMatchesNode(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	dir := filepath.Join("testdata", "npm")
	var files []*syntax.File
	for _, name := range []string{"main.ts", "types.d.ts"} {
		src, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		f, diags := syntax.Parse(name, src)
		if diags.HasErrors() {
			t.Fatal(diags.String())
		}
		files = append(files, f)
	}
	info, diags := check.Check(files)
	if diags.HasErrors() {
		t.Fatal(diags.String())
	}
	goSrc, err := Generate(files, info, Options{Package: "main"})
	if err != nil {
		t.Fatal(err)
	}
	abs, _ := filepath.Abs(dir)
	bundle, err := npm.Bundle(info.NPMModules, abs, NPMGlobal)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module run\n\ngo 1.22\n\nrequire (\n"+npm.GojaModule+" "+npm.GojaVersion+"\ngolang.org/x/sync v0.0.0\n)\n\nreplace golang.org/x/sync => ./xsync\n")
	writeFile(t, filepath.Join(root, "xsync", "go.mod"), "module golang.org/x/sync\n\ngo 1.22\n")
	writeFile(t, filepath.Join(root, "xsync", "errgroup", "errgroup.go"), errgroupStub)
	// POOL=1: each runtime of the pool, as a request served by it would,
	// has the settings the top-level calls left.
	writeFile(t, filepath.Join(root, "main.go"), goSrc+`
func main() {
	if os.Getenv("POOL") != "" {
		for _, rt := range godeJSPool {
			rt.Lock()
			s, err := npmGreetTagHeld(rt, "pool")
			rt.Unlock()
			fmt.Println(rt.id, s, err)
		}
		return
	}
	if err := Main(context.Background()); err != nil {
		panic(err)
	}
}
`)
	writeFile(t, filepath.Join(root, NPMBundle), string(bundle))
	build := exec.Command("go", "build", "-mod=mod", "-o", "prog", ".")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		if bytes.Contains(out, []byte("dial tcp")) || bytes.Contains(out, []byte("no such host")) {
			t.Skipf("goja is not in the module cache and the network is unreachable:\n%s", out)
		}
		t.Fatalf("go build: %v\n%s\n%s", err, out, goSrc)
	}
	got, err := exec.Command(filepath.Join(root, "prog")).CombinedOutput()
	if err != nil {
		t.Fatalf("go program: %v\n%s", err, got)
	}
	src, _ := os.ReadFile(filepath.Join(dir, "main.ts"))
	script := filepath.Join(abs, "main_node_test.ts")
	if err := os.WriteFile(script, append(src, []byte("\nawait main()\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(script)
	want, err := exec.Command(node, "--no-warnings", script).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, want)
	}
	t.Logf("go output:\n%s", got)
	if !bytes.Equal(got, want) {
		t.Errorf("output differs\n--- node\n%s--- go\n%s", want, got)
	}
	// With a pool of runtimes, as GODE_JS_RUNTIMES sets, the same.
	pooled := exec.Command(filepath.Join(root, "prog"))
	pooled.Env = append(os.Environ(), "GODE_JS_RUNTIMES=3")
	if got, err := pooled.CombinedOutput(); err != nil || !bytes.Equal(got, want) {
		t.Errorf("with 3 runtimes: %v\n--- node\n%s--- go\n%s", err, want, got)
	}
	// One by default, as Node runs: the same.
	single := exec.Command(filepath.Join(root, "prog"))
	single.Env = append(os.Environ(), "GODE_JS_RUNTIMES=1")
	if got, err := single.CombinedOutput(); err != nil || !bytes.Equal(got, want) {
		t.Errorf("with 1 runtime: %v\n--- node\n%s--- go\n%s", err, want, got)
	}
	pool := exec.Command(filepath.Join(root, "prog"))
	pool.Env = append(os.Environ(), "GODE_JS_RUNTIMES=3", "POOL=1")
	if got, err := pool.CombinedOutput(); err != nil || string(got) != "0 » pool <nil>\n1 » pool <nil>\n2 » pool <nil>\n" {
		t.Errorf("top-level settings in each runtime: %v\n%s", err, got)
	}
}
