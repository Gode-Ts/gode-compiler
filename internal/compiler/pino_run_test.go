package compiler_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Gode-Ts/gode-compiler/internal/compiler"
	"github.com/Gode-Ts/gode-compiler/internal/config"
)

// runPino compiles the program src, which imports pino, builds it and
// returns what it prints.
func runPino(t *testing.T, src string) string {
	t.Helper()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "main.ts"), []byte(src), 0o644)
	result := compiler.CompileDir(dir, config.Default().WithPackage("main"))
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	run := t.TempDir()
	os.WriteFile(filepath.Join(run, "main.go"), []byte(result.Go+"\nfunc main() {\n\tMain()\n}\n"), 0o644)
	os.WriteFile(filepath.Join(run, "go.mod"), []byte("module app\n\ngo 1.23.0\n"), 0o644)
	build := exec.Command("go", "build", "-o", "app", ".")
	build.Dir = run
	build.Env = append(os.Environ(), "GOTOOLCHAIN=local")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	prog := exec.Command(filepath.Join(run, "app"))
	got, err := prog.CombinedOutput()
	if err != nil {
		t.Fatalf("program: %v\n%s", err, got)
	}
	return string(got)
}

// TestPinoMatchesNode runs programs that log with pino; the .out files
// are what Node prints with pino 10.3.1, less the stacks' frames.
func TestPinoMatchesNode(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go programs")
	}
	for _, name := range []string{"logger", "options", "redact"} {
		t.Run(name, func(t *testing.T) {
			src, err := os.ReadFile(filepath.Join("testdata", "pino", name+".ts"))
			if err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile(filepath.Join("testdata", "pino", name+".out"))
			if err != nil {
				t.Fatal(err)
			}
			if got := runPino(t, string(src)); got != string(want) {
				t.Errorf("output differs\n--- node\n%s--- go\n%s", want, got)
			}
		})
	}
}

// TestPinoDefaults checks what varies from run to run: the time, the pid
// and the hostname pino writes by default.
func TestPinoDefaults(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	got := runPino(t, "import pino from \"pino\"\nexport function main(): void {\n  pino().info({ a: 1 }, \"hola\")\n  pino({ name: \"svc\" }).child({ b: 2 }).warn(\"x\")\n}\n")
	host, _ := os.Hostname()
	lines := strings.Split(strings.TrimSpace(got), "\n")
	if len(lines) != 2 {
		t.Fatalf("want 2 lines, got %q", got)
	}
	for i, want := range [][]string{{"level", "time", "pid", "hostname", "a", "msg"}, {"level", "time", "pid", "hostname", "name", "b", "msg"}} {
		dec := json.NewDecoder(strings.NewReader(lines[i]))
		dec.Token()
		var keys []string
		values := map[string]any{}
		for dec.More() {
			k, _ := dec.Token()
			var v any
			dec.Decode(&v)
			keys = append(keys, k.(string))
			values[k.(string)] = v
		}
		if strings.Join(keys, ",") != strings.Join(want, ",") {
			t.Errorf("line %d: keys %v, want %v", i, keys, want)
		}
		if pid, ok := values["pid"].(float64); !ok || pid <= 0 || values["hostname"] != host {
			t.Errorf("line %d: pid %v, hostname %v", i, values["pid"], values["hostname"])
		}
		if ms, ok := values["time"].(float64); !ok || ms < 1.7e12 {
			t.Errorf("line %d: time %v", i, values["time"])
		}
	}
}

func TestPinoExports(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "main.ts"), []byte("import pino, { destination } from \"pino\"\nexport function main(): void {\n  pino().info(\"x\")\n}\n"), 0o644)
	result := compiler.CompileDir(dir, config.Default().WithPackage("main"))
	if !strings.Contains(result.Diagnostics.String(), `pino has no export "destination" gode supports`) {
		t.Errorf("want an error for destination, got %s", result.Diagnostics)
	}
}
