package gen

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/goimport"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// TestProgramsMatchNode compiles each program in testdata/run, runs it, and
// compares its output with Node running the same TypeScript.
func TestProgramsMatchNode(t *testing.T) {
	// Dates read in local time follow TZ, the same for both runs.
	t.Setenv("TZ", "America/New_York")
	if testing.Short() {
		t.Skip("builds Go programs")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go not on PATH")
	}
	cases, err := filepath.Glob(filepath.Join("testdata", "run", "*.ts"))
	if err != nil {
		t.Fatal(err)
	}
	// JSX programs: their output is React's, kept in name.out (made by
	// running the program with react-dom/server).
	tsx, _ := filepath.Glob(filepath.Join("testdata", "run", "*.tsx"))
	cases = append(cases, tsx...)
	root := t.TempDir()
	// A minimal errgroup keeps the test offline.
	gomod := "module run\n\ngo 1.22\n\nrequire golang.org/x/sync v0.0.0\n\nreplace golang.org/x/sync => ./xsync\n"
	writeFile(t, filepath.Join(root, "go.mod"), gomod)
	writeFile(t, filepath.Join(root, "xsync", "go.mod"), "module golang.org/x/sync\n\ngo 1.22\n")
	writeFile(t, filepath.Join(root, "xsync", "errgroup", "errgroup.go"), errgroupStub)
	var built []string
	for _, path := range cases {
		name := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(path), ".tsx"), ".ts")
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		goSrc, err := compileProgram(path, src)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		writeFile(t, filepath.Join(root, name, "main.go"), goSrc)
		built = append(built, name)
	}
	cmd := exec.Command("go", "build", "-o", filepath.Join(root, "bin")+string(filepath.Separator), "./...")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	for _, name := range built {
		t.Run(name, func(t *testing.T) {
			got, err := exec.Command(filepath.Join(root, "bin", name)).CombinedOutput()
			if err != nil {
				t.Fatalf("go program: %v\n%s", err, got)
			}
			if golden, err := os.ReadFile(filepath.Join("testdata", "run", name+".out")); err == nil {
				if !bytes.Equal(got, golden) {
					t.Errorf("output differs\n--- react\n%s--- go\n%s", golden, got)
				}
				return
			}
			script := filepath.Join(root, name+".ts")
			src, _ := os.ReadFile(filepath.Join("testdata", "run", name+".ts"))
			call := "\nmain()\n"
			if bytes.Contains(src, []byte("async function main")) {
				call = "\nawait main()\n"
			}
			os.WriteFile(script, append(src, []byte(call)...), 0o644)
			want, err := exec.Command(node, "--no-warnings", "--experimental-transform-types", script).CombinedOutput()
			if err != nil {
				t.Fatalf("node: %v\n%s", err, want)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("output differs\n--- node\n%s--- go\n%s", want, got)
			}
		})
	}
}

func compileProgram(path string, src []byte) (string, error) {
	file, diags := syntax.Parse(path, src)
	if diags.HasErrors() {
		return "", diagError(diags.String())
	}
	libs := []check.Library{check.Zod{}, check.Neverthrow{}, check.NodeCrypto{}, check.UUID{}}
	wanted := map[string]string{}
	for _, imp := range file.Imports {
		if check.IsGoImport(imp.Source) {
			path, version := goimport.Split(imp.Source)
			wanted[path] = version
		}
	}
	if len(wanted) > 0 {
		// Programs that import Go packages (the standard library's, to
		// stay offline) keep their output in name.out.
		pkgs, err := goimport.Load(wanted)
		if err != nil {
			return "", err
		}
		libs = append(libs, check.GoPackages(pkgs.ByPath))
	}
	info, diags := check.Check([]*syntax.File{file}, libs...)
	if diags.HasErrors() {
		return "", diagError(diags.String())
	}
	goSrc, err := Generate([]*syntax.File{file}, info, Options{Package: "main"})
	if err != nil {
		return "", diagError(err.Error() + "\n" + goSrc)
	}
	var mainFn *check.FuncInfo
	for _, fi := range info.Funcs {
		if fi.Name == "main" {
			mainFn = fi
		}
	}
	switch {
	case mainFn == nil:
		return "", diagError("no main function")
	case mainFn.Type.Async:
		goSrc += "\nfunc main() {\nif err := Main(context.Background()); err != nil {\npanic(err)\n}\n}\n"
		if !strings.Contains(goSrc, "\"context\"") {
			goSrc = strings.Replace(goSrc, "package main\n", "package main\n\nimport \"context\"\n", 1)
		}
	case mainFn.Type.Throws:
		goSrc += "\nfunc main() {\nif err := Main(); err != nil {\npanic(err)\n}\n}\n"
	default:
		goSrc += "\nfunc main() { Main() }\n"
	}
	return goSrc, nil
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

const errgroupStub = `package errgroup

import (
	"context"
	"sync"
)

type Group struct {
	wg     sync.WaitGroup
	once   sync.Once
	err    error
	cancel func()
}

func WithContext(ctx context.Context) (*Group, context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	return &Group{cancel: cancel}, ctx
}

func (g *Group) Go(f func() error) {
	g.wg.Add(1)
	go func() {
		defer g.wg.Done()
		if err := f(); err != nil {
			g.once.Do(func() {
				g.err = err
				g.cancel()
			})
		}
	}()
}

func (g *Group) Wait() error {
	g.wg.Wait()
	g.cancel()
	return g.err
}
`

type diagError string

func (e diagError) Error() string { return string(e) }
