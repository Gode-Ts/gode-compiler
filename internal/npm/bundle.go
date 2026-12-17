// Package npm bundles the npm packages a program imports into the script
// that the generated Go runs with goja.
package npm

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/evanw/esbuild/pkg/api"
)

// GojaModule and GojaVersion are the JavaScript engine the generated Go
// requires when the program imports npm packages. This version supports Go
// 1.20 and later.
const (
	GojaModule  = "github.com/dop251/goja"
	GojaVersion = "v0.0.0-20250309171923-bcd7cc6bf64c"
)

// prelude gives npm code the few Node globals that pure JavaScript packages
// commonly read.
const prelude = `var global = globalThis; var self = globalThis;
var process = globalThis.process || { env: { NODE_ENV: "production" }, argv: [], platform: "linux", version: "v20.0.0", versions: {}, nextTick: function (f) { var args = Array.prototype.slice.call(arguments, 1); Promise.resolve().then(function () { f.apply(null, args); }); } };`

// Bundle bundles modules, resolved from node_modules above resolveDir, into
// one script that assigns their module namespaces to global.m0, global.m1,
// ... in order. A module not found there is looked for in the node_modules
// of each of pkgDirs: the workspace packages that import it.
func Bundle(modules []string, resolveDir, global string, pkgDirs ...string) ([]byte, error) {
	var nodePaths []string
	for _, d := range pkgDirs {
		nodePaths = append(nodePaths, filepath.Join(d, "node_modules"))
	}
	var entry strings.Builder
	for i, m := range modules {
		fmt.Fprintf(&entry, "export * as m%d from %q;\n", i, m)
	}
	res := api.Build(api.BuildOptions{
		AbsWorkingDir: resolveDir,
		Stdin: &api.StdinOptions{
			Contents:   entry.String(),
			ResolveDir: resolveDir,
			Sourcefile: "gode-npm-entry.js",
		},
		NodePaths:  nodePaths,
		Bundle:     true,
		Format:     api.FormatIIFE,
		GlobalName: global,
		// Browser builds rely on Web APIs (which the runtime provides in
		// part) rather than Node's (Buffer, fs), which goja lacks.
		Platform:     api.PlatformBrowser,
		MainFields:   []string{"browser", "module", "main"},
		Conditions:   []string{"browser", "import", "default"},
		Target:       api.ES2017,
		Banner:       map[string]string{"js": prelude},
		Define:       map[string]string{"process.env.NODE_ENV": `"production"`},
		MinifySyntax: true,
		LogLevel:     api.LogLevelSilent,
		Write:        false,
	})
	if len(res.Errors) > 0 {
		msgs := make([]string, 0, len(res.Errors))
		for _, e := range res.Errors {
			msgs = append(msgs, explain(e))
		}
		return nil, fmt.Errorf("bundling npm packages:\n%s", strings.Join(msgs, "\n"))
	}
	return res.OutputFiles[0].Contents, nil
}

// explain words an esbuild error for a gode user.
func explain(e api.Message) string {
	text := e.Text
	if strings.HasPrefix(text, "Could not resolve ") {
		name := strings.Trim(strings.TrimPrefix(text, "Could not resolve "), `"`)
		where := ""
		if e.Location != nil && e.Location.File != "gode-npm-entry.js" {
			where = " (imported by " + e.Location.File + ")"
		}
		if nodeBuiltin(name) {
			return fmt.Sprintf("  %s: the package needs Node's built-in module %q%s, which gode cannot run yet", name, name, where)
		}
		return fmt.Sprintf("  cannot find npm package %q%s; run npm install %s", name, where, name)
	}
	if e.Location != nil {
		return fmt.Sprintf("  %s:%d: %s", e.Location.File, e.Location.Line, text)
	}
	return "  " + text
}

func nodeBuiltin(name string) bool {
	name = strings.TrimPrefix(name, "node:")
	if i := strings.Index(name, "/"); i >= 0 {
		name = name[:i]
	}
	switch name {
	case "assert", "async_hooks", "buffer", "child_process", "cluster", "crypto", "dgram", "dns", "events", "fs", "http", "http2", "https", "net", "os", "path", "perf_hooks", "process", "querystring", "readline", "stream", "string_decoder", "timers", "tls", "tty", "url", "util", "v8", "vm", "worker_threads", "zlib":
		return true
	}
	return false
}

// Manifest is gode_npm.json: what the Go build needs for the bundle.
type Manifest struct {
	Modules []string          `json:"modules"`
	Require map[string]string `json:"require"`
}

// ManifestJSON returns gode_npm.json for modules.
func ManifestJSON(modules []string) []byte {
	b, _ := json.MarshalIndent(Manifest{Modules: modules, Require: map[string]string{GojaModule: GojaVersion}}, "", "  ")
	return append(b, '\n')
}
