package npm

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/evanw/esbuild/pkg/api"
)

// ClientOptions are the options of ClientBundlesWith.
type ClientOptions struct {
	// SourceDir is the directory of a package's TypeScript sources, by
	// its name, "" if none: the config's sources, which the program is
	// compiled from. The client bundle takes the package from there too,
	// so that a module the server code and the client components share
	// is one, as each copy node_modules links (pnpm gives a package one
	// for each set of peers) would be a module of its own: a React
	// context a provider gives, read by a component of another copy,
	// would have no value.
	SourceDir func(name string) string
}

// sourcesPlugin resolves a bare import of a package SourceDir names to
// the file its package.json exports for the subpath.
func sourcesPlugin(sourceDir func(string) string) api.Plugin {
	return api.Plugin{
		Name: "gode-sources",
		Setup: func(b api.PluginBuild) {
			b.OnResolve(api.OnResolveOptions{Filter: `^@?[A-Za-z0-9]`}, func(args api.OnResolveArgs) (api.OnResolveResult, error) {
				name, sub := splitPackagePath(args.Path)
				if name == "" {
					return api.OnResolveResult{}, nil
				}
				dir := sourceDir(name)
				if dir == "" {
					return api.OnResolveResult{}, nil
				}
				if file := exportedFile(dir, sub); file != "" {
					return api.OnResolveResult{Path: file}, nil
				}
				return api.OnResolveResult{}, nil
			})
		},
	}
}

// splitPackagePath is the package name of a bare import and its subpath,
// "." for the package itself: "@scope/pkg/x" is "@scope/pkg", "./x".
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

// exportedFile is the file the package in dir exports for sub, by its
// package.json's "exports" (a string, or subpaths to strings or to
// conditions, "browser", "import" or "default" taken), "" if none
// exists.
func exportedFile(dir, sub string) string {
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
	var target json.RawMessage
	var one string
	if json.Unmarshal(pkg.Exports, &one) == nil {
		if sub != "." {
			return ""
		}
		target = pkg.Exports
	} else {
		var subs map[string]json.RawMessage
		if json.Unmarshal(pkg.Exports, &subs) != nil {
			return ""
		}
		if t, ok := subs[sub]; ok {
			target = t
		} else if t, ok := subs["."]; ok && sub == "." {
			target = t
		} else {
			// Conditions at the top: the package's own entry.
			if _, cond := subs["default"]; !cond || sub != "." {
				return ""
			}
			target = pkg.Exports
		}
	}
	rel := conditionTarget(target)
	if rel == "" {
		return ""
	}
	file := filepath.Join(dir, filepath.FromSlash(rel))
	if st, err := os.Stat(file); err != nil || st.IsDir() {
		return ""
	}
	return file
}

// conditionTarget is the path an exports target gives: a string, or of
// conditions the first of browser, import and default.
func conditionTarget(t json.RawMessage) string {
	var s string
	if json.Unmarshal(t, &s) == nil {
		return s
	}
	var conds map[string]json.RawMessage
	if json.Unmarshal(t, &conds) != nil {
		return ""
	}
	for _, c := range []string{"browser", "import", "default"} {
		if v, ok := conds[c]; ok {
			if s := conditionTarget(v); s != "" {
				return s
			}
		}
	}
	return ""
}
