package compiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// importSpec finds the sources a file imports: import ... from "x",
// export ... from "x", import "x" and import("x").
var importSpec = regexp.MustCompile(`(?:\b(?:import|export)\s[^;'"]*?\bfrom\s*|\bimport\s*\(\s*|\bimport\s+)["']([^"']+)["']`)

// reachableFiles are the files of a Next.js app, files, that it serves:
// those under app, its middleware (or proxy) and instrumentation, and the
// files of the program they import, and so on. Next.js leaves the others
// out of the build, as a script that starts the server under tsx, and so
// does gode.
func reachableFiles(root, app string, files []string) []string {
	known := map[string]bool{}
	for _, f := range files {
		known[f] = true
	}
	var queue []string
	seen := map[string]bool{}
	add := func(f string) {
		if known[f] && !seen[f] {
			seen[f] = true
			queue = append(queue, f)
		}
	}
	for _, f := range files {
		if strings.HasPrefix(f, app+string(filepath.Separator)) {
			add(f)
			continue
		}
		if strings.HasSuffix(f, ".d.ts") && declaresModules(f) {
			// declare module "next-auth" { ... }: declarations
			// TypeScript reads from every file of the project, imported
			// or not.
			add(f)
			continue
		}
		dir := filepath.Dir(f)
		if dir != root && dir != filepath.Join(root, "src") {
			continue
		}
		switch strings.TrimSuffix(filepath.Base(f), filepath.Ext(f)) {
		case "middleware", "proxy", "instrumentation":
			add(f)
		}
	}
	resolve := func(from, source string) string {
		var base string
		switch {
		case strings.HasPrefix(source, "./"), strings.HasPrefix(source, "../"):
			base = filepath.Join(filepath.Dir(from), source)
		case strings.HasPrefix(source, "@/"):
			base = filepath.Join(root, source[2:])
			if !strings.HasPrefix(app, filepath.Join(root, "app")) {
				// src/app: @/ is src.
				base = filepath.Join(root, "src", source[2:])
			}
		default:
			return ""
		}
		for _, ext := range []string{"", ".ts", ".tsx", "/index.ts", "/index.tsx"} {
			if known[base+ext] {
				return base + ext
			}
		}
		// import "./x.js" of x.ts.
		if trimmed := strings.TrimSuffix(base, filepath.Ext(base)); trimmed != base {
			for _, ext := range []string{".ts", ".tsx"} {
				if known[trimmed+ext] {
					return trimmed + ext
				}
			}
		}
		return ""
	}
	for len(queue) > 0 {
		f := queue[0]
		queue = queue[1:]
		src, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		for _, m := range importSpec.FindAllStringSubmatch(string(src), -1) {
			if r := resolve(f, m[1]); r != "" {
				add(r)
			}
		}
	}
	var out []string
	for _, f := range files {
		if seen[f] {
			out = append(out, f)
		}
	}
	return out
}

// declaresModules reports whether a declaration file has declare module
// blocks: next-env.d.ts, of references, does not.
func declaresModules(path string) bool {
	src, err := os.ReadFile(path)
	return err == nil && strings.Contains(string(src), "declare module")
}
