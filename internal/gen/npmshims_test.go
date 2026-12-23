package gen

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/npm"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// TestNPMShimsMatchNode compiles testdata/npmshims, whose npm package reads
// Web APIs goja lacks (URL, URLSearchParams, Intl) and Node's timers
// (setTimeout, setInterval, setImmediate, in steps as bcryptjs hashes):
// the program prints what Node prints.
func TestNPMShimsMatchNode(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	t.Setenv("TZ", "America/New_York")
	dir := filepath.Join("testdata", "npmshims")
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
	main := "\nfunc main() {\n\tif err := Main(context.Background()); err != nil {\n\t\tpanic(err)\n\t}\n}\n"
	if !strings.Contains(goSrc, "\"context\"") {
		goSrc = strings.Replace(goSrc, "import (", "import (\n\t\"context\"", 1)
	}
	writeFile(t, filepath.Join(root, "main.go"), goSrc+main)
	writeFile(t, filepath.Join(root, NPMBundle), string(bundle))
	build := exec.Command("go", "build", "-mod=mod", "-o", "prog", ".")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		if bytes.Contains(out, []byte("dial tcp")) || bytes.Contains(out, []byte("no such host")) {
			t.Skipf("goja is not in the module cache and the network is unreachable:\n%s", out)
		}
		t.Fatalf("go build: %v\n%s", err, out)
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
	if !bytes.Equal(got, want) {
		t.Errorf("output differs\n--- node\n%s--- go\n%s", want, got)
	}
}
