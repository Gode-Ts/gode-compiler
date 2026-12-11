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
	writeFile(t, filepath.Join(root, "go.mod"), "module run\n\ngo 1.22\n\nrequire "+npm.GojaModule+" "+npm.GojaVersion+"\n")
	writeFile(t, filepath.Join(root, "main.go"), goSrc+"\nfunc main() {\nif err := Main(context.Background()); err != nil {\npanic(err)\n}\n}\n")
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
}
