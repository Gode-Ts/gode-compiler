// Package goimport loads the Go packages a program imports as
// "go:path" (or "go:path@version"): their types, read from the export
// data the go command writes, and the modules they come from.
package goimport

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/importer"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Prefix marks a Go import in TypeScript.
const Prefix = "go:"

// Split reads "go:path@version" as path and version ("" for latest).
func Split(source string) (path, version string) {
	path = strings.TrimPrefix(source, Prefix)
	if i := strings.LastIndex(path, "@"); i > 0 {
		return path[:i], path[i+1:]
	}
	return path, ""
}

// IsStd reports whether path is a package of the standard library: its
// first element has no dot.
func IsStd(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return !strings.Contains(first, ".")
}

// Packages are the loaded packages, by import path, and the modules the
// program then requires, by version.
type Packages struct {
	ByPath   map[string]*types.Package
	Requires map[string]string
}

type listed struct {
	ImportPath string
	Export     string
	Standard   bool
	Error      *struct{ Err string }
	Module     *struct {
		Path    string
		Version string
		Main    bool
	}
}

// Load loads the packages, with their versions ("" for the latest), in a
// scratch module, so that the go command resolves and builds them.
func Load(wanted map[string]string) (*Packages, error) {
	dir, err := os.MkdirTemp("", "gode-goimport-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module gode.local/goimport\n\ngo 1.23.0\n"), 0o644); err != nil {
		return nil, err
	}
	var paths []string
	for path, version := range wanted {
		paths = append(paths, path)
		if IsStd(path) {
			continue
		}
		if err := get(dir, path, version); err != nil {
			return nil, err
		}
	}
	args := append([]string{"list", "-e", "-export", "-json=ImportPath,Export,Standard,Error,Module", "-deps"}, paths...)
	out, err := goCmd(dir, args...)
	if err != nil {
		return nil, fmt.Errorf("go list: %v\n%s", err, out)
	}
	exports := map[string]string{}
	pkgs := &Packages{ByPath: map[string]*types.Package{}, Requires: map[string]string{}}
	dec := json.NewDecoder(bytes.NewReader(out))
	for dec.More() {
		var p listed
		if err := dec.Decode(&p); err != nil {
			return nil, err
		}
		if p.Error != nil {
			if _, ok := wanted[p.ImportPath]; ok {
				return nil, fmt.Errorf("%s: %s", p.ImportPath, p.Error.Err)
			}
		}
		exports[p.ImportPath] = p.Export
		if m := p.Module; m != nil && !m.Main && !p.Standard && m.Version != "" {
			pkgs.Requires[m.Path] = m.Version
		}
	}
	fset := token.NewFileSet()
	imp := importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) {
		file, ok := exports[path]
		if !ok || file == "" {
			return nil, fmt.Errorf("no export data for %s", path)
		}
		return os.Open(file)
	})
	for _, path := range paths {
		p, err := imp.Import(path)
		if err != nil {
			return nil, fmt.Errorf("reading the types of %s: %v", path, err)
		}
		pkgs.ByPath[path] = p
	}
	return pkgs, nil
}

// get adds path's module to the scratch module, at version or at the
// latest one that builds with the go command there is.
func get(dir, path, version string) error {
	if version != "" {
		if out, err := goCmd(dir, "get", path+"@"+version); err != nil {
			return fmt.Errorf("go get %s@%s: %v\n%s", path, version, err, out)
		}
		return nil
	}
	out, err := goCmd(dir, "get", path+"@latest")
	if err == nil {
		return nil
	}
	if !bytes.Contains(out, []byte("requires go >=")) {
		return fmt.Errorf("go get %s: %v\n%s", path, err, out)
	}
	// The latest version needs a newer Go: the newest one before it that
	// does not.
	mod := modulePath(out, path)
	list, lerr := goCmd(dir, "list", "-m", "-versions", mod)
	if lerr != nil {
		return fmt.Errorf("go get %s: %v\n%s", path, err, out)
	}
	fields := strings.Fields(string(list))
	tried := 0
	for i := len(fields) - 1; i >= 1 && tried < 20; i-- {
		v := fields[i]
		if strings.Contains(v, "-") {
			continue // a pre-release
		}
		tried++
		if _, err := goCmd(dir, "get", mod+"@"+v); err == nil {
			if _, err := goCmd(dir, "get", path+"@"+v); err == nil || mod != path {
				return nil
			}
		}
	}
	return fmt.Errorf("go get %s: no version builds with this Go\n%s", path, out)
}

// modulePath reads the module of path from go get's message, as
// "golang.org/x/crypto@v0.61.0 requires go >= 1.26.0".
func modulePath(out []byte, path string) string {
	for _, line := range strings.Split(string(out), "\n") {
		if i := strings.Index(line, " requires go >="); i > 0 {
			head := line[:i]
			if j := strings.LastIndex(head, ": "); j >= 0 {
				head = head[j+2:]
			}
			if m, _, ok := strings.Cut(head, "@"); ok && strings.HasPrefix(path, m) {
				return m
			}
		}
	}
	return path
}

func goCmd(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOWORK=off")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return append(out, stderr.Bytes()...), err
	}
	return out, nil
}
