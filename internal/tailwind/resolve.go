package tailwind

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// resolveFile is the file id names from the directory base: a relative or
// absolute path, or a package's, by its package.json's exports (the
// conditions in order) or the subpath itself; "" if none exists.
func resolveFile(id, base string, opts Options, conditions []string) string {
	if strings.HasPrefix(id, "./") || strings.HasPrefix(id, "../") || filepath.IsAbs(id) {
		path := id
		if !filepath.IsAbs(path) {
			path = filepath.Join(base, id)
		}
		return existingFile(path, conditions)
	}
	name, sub := splitPackagePath(id)
	if name == "" {
		return ""
	}
	dir := resolvePackageDir(name, base, opts)
	if dir == "" {
		return ""
	}
	if f := exportedFile(dir, sub, conditions); f != "" {
		return f
	}
	if sub == "." {
		return packageMain(dir, conditions)
	}
	return existingFile(filepath.Join(dir, filepath.FromSlash(strings.TrimPrefix(sub, "./"))), conditions)
}

// existingFile is path, or it with a JavaScript or CSS extension, or its
// index, if a file.
func existingFile(path string, conditions []string) string {
	if isFile(path) {
		return path
	}
	exts := []string{".js", ".cjs", ".mjs", ".ts"}
	if conditions[0] == "style" {
		exts = []string{".css"}
	}
	for _, ext := range exts {
		if isFile(path + ext) {
			return path + ext
		}
	}
	for _, ext := range exts {
		if f := filepath.Join(path, "index"+ext); isFile(f) {
			return f
		}
	}
	return ""
}

func isFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

// packageMain is the entry of the package in dir without exports: its
// "style" for a stylesheet, else "main".
func packageMain(dir string, conditions []string) string {
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return ""
	}
	var pkg struct {
		Style string `json:"style"`
		Main  string `json:"main"`
	}
	json.Unmarshal(data, &pkg)
	entry := pkg.Main
	if conditions[0] == "style" {
		entry = pkg.Style
		if entry == "" {
			return existingFile(filepath.Join(dir, "index"), conditions)
		}
	}
	if entry == "" {
		entry = "index"
	}
	return existingFile(filepath.Join(dir, filepath.FromSlash(entry)), conditions)
}

// resolvePackageDir is the directory of the package name: the sources the
// options give for it, else node_modules from base up, then the roots';
// symbolic links resolved.
func resolvePackageDir(name, base string, opts Options) string {
	if opts.SourceDir != nil {
		if dir := opts.SourceDir(name); dir != "" {
			if real, err := filepath.EvalSymlinks(dir); err == nil && isDir(real) {
				return real
			}
		}
	}
	for _, start := range append([]string{base}, opts.Roots...) {
		if start == "" {
			continue
		}
		abs, err := filepath.Abs(start)
		if err != nil {
			continue
		}
		for d := abs; ; d = filepath.Dir(d) {
			if real, err := filepath.EvalSymlinks(filepath.Join(d, "node_modules", filepath.FromSlash(name))); err == nil && isDir(real) {
				return real
			}
			if filepath.Dir(d) == d {
				break
			}
		}
	}
	return ""
}

func isDir(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

// splitPackagePath is the package name of a bare import and its subpath,
// "." for the package itself.
func splitPackagePath(path string) (name, sub string) {
	parts := strings.Split(path, "/")
	n := 1
	if strings.HasPrefix(path, "@") {
		if len(parts) < 2 || parts[1] == "" {
			return "", ""
		}
		n = 2
	}
	name = strings.Join(parts[:n], "/")
	if len(parts) == n {
		return name, "."
	}
	return name, "./" + strings.Join(parts[n:], "/")
}

// exportedFile is the file the package in dir exports for sub, "" if its
// package.json has no exports for it: subpaths, "*" patterns included,
// to paths or conditions.
func exportedFile(dir, sub string, conditions []string) string {
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return ""
	}
	var pkg struct {
		Exports json.RawMessage `json:"exports"`
	}
	if json.Unmarshal(data, &pkg) != nil || len(pkg.Exports) == 0 {
		return ""
	}
	var subs map[string]json.RawMessage
	target := pkg.Exports
	star := ""
	if json.Unmarshal(pkg.Exports, &subs) == nil && hasSubpaths(subs) {
		t, ok := subs[sub]
		if !ok {
			best := ""
			for k := range subs {
				pre, post, wild := strings.Cut(k, "*")
				if !wild || !strings.HasPrefix(sub, pre) || !strings.HasSuffix(sub, post) || len(sub) < len(pre)+len(post) {
					continue
				}
				if len(pre) > len(best) || best == "" {
					best = k
					star = sub[len(pre) : len(sub)-len(post)]
				}
			}
			if best == "" {
				return ""
			}
			t = subs[best]
		}
		target = t
	} else if sub != "." {
		return ""
	}
	rel := conditionTarget(target, conditions)
	if rel == "" {
		return ""
	}
	rel = strings.ReplaceAll(rel, "*", star)
	file := filepath.Join(dir, filepath.FromSlash(rel))
	if !isFile(file) {
		return ""
	}
	return file
}

func hasSubpaths(m map[string]json.RawMessage) bool {
	for k := range m {
		if strings.HasPrefix(k, ".") {
			return true
		}
	}
	return false
}

// conditionTarget is the path an exports target gives: a string, or of
// its conditions the first of conditions that gives one.
func conditionTarget(t json.RawMessage, conditions []string) string {
	var s string
	if json.Unmarshal(t, &s) == nil {
		return s
	}
	var conds map[string]json.RawMessage
	if json.Unmarshal(t, &conds) != nil {
		return ""
	}
	for _, c := range conditions {
		if v, ok := conds[c]; ok {
			if s := conditionTarget(v, conditions); s != "" {
				return s
			}
		}
	}
	return ""
}
