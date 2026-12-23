// Package tailwind compiles stylesheets that use Tailwind CSS v4, as
// @tailwindcss/postcss does in a Next.js app, without Node: the compiler
// of the tailwindcss package the app installs (JavaScript with no native
// part) runs in goja, the plugins a stylesheet names with it; the class
// names it is given are read from the app's files here, as Tailwind's
// scanner (oxide, native code) reads them; and esbuild writes the CSS
// for the browsers Tailwind supports, its nesting flattened.
package tailwind

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"sync"

	"github.com/dop251/goja"
	"github.com/evanw/esbuild/pkg/api"
)

// Options are where Compile finds packages.
type Options struct {
	// SourceDir is the directory of a package's sources, by its name, ""
	// if none: the config's sources, which a stylesheet a package exports
	// is read from, as its components are.
	SourceDir func(name string) string
	// Roots are directories whose node_modules (and those above) are
	// looked in after the stylesheet's own: the npm root.
	Roots []string
	// Base is the directory Tailwind detects the sources of class names
	// in, unless the stylesheet says otherwise: the app's, as the
	// working directory of next build.
	Base string
}

// Uses reports whether css is a stylesheet Tailwind CSS v4 compiles: one
// importing tailwindcss (or a part of it), or using its directives.
func Uses(css string) bool {
	return tailwindImport.MatchString(css) || tailwindDirective.MatchString(css)
}

var (
	tailwindImport    = regexp.MustCompile(`@import\s+(?:url\()?["']tailwindcss(?:/[^"']*)?["']`)
	tailwindDirective = regexp.MustCompile(`(?m)^\s*@(?:tailwind|theme|plugin|source|utility|custom-variant|apply)\b`)
)

var compiled sync.Map // the CSS by the hash of its input, its files' included

// Compile is css, the stylesheet at file, as Tailwind CSS v4 compiles it
// for the class names its sources hold.
func Compile(css, file string, opts Options) (string, error) {
	dir := filepath.Dir(file)
	tw := resolvePackageDir("tailwindcss", dir, opts)
	if tw == "" {
		return "", errors.New(`the stylesheet uses Tailwind CSS, but the package "tailwindcss" is not installed`)
	}
	lib, err := bundleLib(tw)
	if err != nil {
		return "", err
	}
	base := opts.Base
	if base == "" {
		base = dir
	}
	c := &compiler{opts: opts, files: map[string]bool{}}
	vm := goja.New()
	c.vm = vm
	vm.Set("__godeTWRead", c.readStylesheet)
	vm.Set("__godeTWModule", c.loadModule)
	if _, err := vm.RunString(jsPrelude + lib); err != nil {
		return "", fmt.Errorf("starting Tailwind CSS: %v", err)
	}
	compile, _ := goja.AssertFunction(vm.Get("__godeTWCompile"))
	res, err := compile(goja.Undefined(), vm.ToValue(css), vm.ToValue(dir), vm.ToValue(base))
	if err != nil {
		return "", jsError("compiling the stylesheet with Tailwind CSS", err)
	}
	p, ok := res.Export().(*goja.Promise)
	if !ok {
		return "", errors.New("Tailwind CSS did not return a compiler")
	}
	switch p.State() {
	case goja.PromiseStateRejected:
		return "", fmt.Errorf("compiling the stylesheet with Tailwind CSS: %s", p.Result().String())
	case goja.PromiseStatePending:
		return "", errors.New("compiling the stylesheet with Tailwind CSS: it did not finish")
	}
	tc := p.Result().ToObject(vm)
	var sources []source
	var raw []map[string]any
	if err := vm.ExportTo(tc.Get("sources"), &raw); err != nil {
		return "", fmt.Errorf("reading Tailwind CSS's sources: %v", err)
	}
	for _, r := range raw {
		b, _ := r["base"].(string)
		pat, _ := r["pattern"].(string)
		neg, _ := r["negated"].(bool)
		sources = append(sources, source{Base: b, Pattern: pat, Negated: neg})
	}
	// root: null, the base, its sources detected; "none" (source(none)),
	// none; else the directory source(...) names.
	switch root := tc.Get("root"); {
	case root == nil || goja.IsNull(root) || goja.IsUndefined(root):
		sources = append(sources, source{Base: base, Pattern: "**/*", auto: true})
	case root.ExportType() != nil && root.ExportType().Kind().String() == "string":
		// "none"
	default:
		var r map[string]any
		if vm.ExportTo(root, &r) == nil {
			b, _ := r["base"].(string)
			pattern, _ := r["pattern"].(string)
			if pattern == "" {
				pattern = "**/*"
			}
			if b != "" {
				sources = append(sources, source{Base: b, Pattern: pattern, auto: true})
			}
		}
	}
	candidates, scanned := scan(sources)
	key := cacheKey(css, file, c.files, scanned, candidates)
	if out, ok := compiled.Load(key); ok {
		return out.(string), nil
	}
	build, _ := goja.AssertFunction(tc.Get("build"))
	out, err := build(tc, vm.ToValue(candidates))
	if err != nil {
		return "", jsError("building the stylesheet with Tailwind CSS", err)
	}
	lowered := api.Transform(out.String(), api.TransformOptions{
		Loader:            api.LoaderCSS,
		Engines:           engines,
		MinifyWhitespace:  true,
		MinifySyntax:      true,
		LogLevel:          api.LogLevelSilent,
		LegalComments:     api.LegalCommentsInline,
		Sourcefile:        file,
		MinifyIdentifiers: false,
	})
	if len(lowered.Errors) > 0 {
		return "", fmt.Errorf("writing the stylesheet Tailwind CSS built: %s", lowered.Errors[0].Text)
	}
	result := string(lowered.Code)
	compiled.Store(key, result)
	return result, nil
}

// engines are the browsers Tailwind CSS v4 supports: its CSS is written
// for them, nesting flattened for those without it.
var engines = []api.Engine{
	{Name: api.EngineChrome, Version: "111"},
	{Name: api.EngineSafari, Version: "16.4"},
	{Name: api.EngineFirefox, Version: "128"},
}

// cacheKey hashes what a compile depends on: the stylesheet, the files
// it read, and the class names found.
func cacheKey(css, file string, files map[string]bool, scanned int, candidates []string) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s\x00%s\x00%d\x00", file, css, scanned)
	names := make([]string, 0, len(files))
	for f := range files {
		names = append(names, f)
	}
	sort.Strings(names)
	for _, f := range names {
		b, _ := os.ReadFile(f)
		fmt.Fprintf(h, "%s\x00%x\x00", f, sha256.Sum256(b))
	}
	for _, c := range candidates {
		h.Write([]byte(c))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

type compiler struct {
	vm    *goja.Runtime
	opts  Options
	files map[string]bool // the stylesheets and modules read
}

// readStylesheet is the stylesheet id imports from base: its path and
// content.
func (c *compiler) readStylesheet(id, base string) (map[string]string, error) {
	path := resolveFile(id, base, c.opts, []string{"style", "import", "default"})
	if path == "" {
		return nil, fmt.Errorf("the stylesheet %q, imported from %s, was not found", id, base)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	c.files[path] = true
	return map[string]string{"path": path, "base": filepath.Dir(path), "content": string(b)}, nil
}

// loadModule is the JavaScript of the plugin (or config) id from base,
// bundled with what it requires, as a function of module and exports.
func (c *compiler) loadModule(id, base string) (map[string]string, error) {
	path := resolveFile(id, base, c.opts, []string{"require", "default", "import"})
	if path == "" {
		return nil, fmt.Errorf("the module %q, named from %s, was not found", id, base)
	}
	c.files[path] = true
	res := api.Build(api.BuildOptions{
		EntryPoints: []string{path},
		Bundle:      true,
		Format:      api.FormatCommonJS,
		Platform:    api.PlatformNode,
		Target:      api.ES2017,
		Write:       false,
		LogLevel:    api.LogLevelSilent,
		Define:      map[string]string{"process.env.NODE_ENV": `"production"`},
	})
	if len(res.Errors) > 0 {
		return nil, fmt.Errorf("bundling the module %q: %s", id, res.Errors[0].Text)
	}
	return map[string]string{"path": path, "base": filepath.Dir(path), "code": string(res.OutputFiles[0].Contents)}, nil
}

var libs sync.Map // the bundled compiler, by the tailwindcss directory

// bundleLib is the tailwindcss package in dir bundled as a script that
// sets __godeTW to its exports.
func bundleLib(dir string) (string, error) {
	if js, ok := libs.Load(dir); ok {
		return js.(string), nil
	}
	entry := filepath.Join(dir, "dist", "lib.mjs")
	if _, err := os.Stat(entry); err != nil {
		return "", fmt.Errorf("the tailwindcss package in %s is not version 4 (no dist/lib.mjs)", dir)
	}
	res := api.Build(api.BuildOptions{
		EntryPoints: []string{entry},
		Bundle:      true,
		Format:      api.FormatIIFE,
		GlobalName:  "__godeTW",
		Target:      api.ES2017,
		Platform:    api.PlatformNeutral,
		Write:       false,
		LogLevel:    api.LogLevelSilent,
	})
	if len(res.Errors) > 0 {
		return "", fmt.Errorf("bundling tailwindcss: %s", res.Errors[0].Text)
	}
	js := string(res.OutputFiles[0].Contents) + jsCompile
	libs.Store(dir, js)
	return js, nil
}

// jsPrelude gives the compiler and the plugins the Node globals they
// read.
const jsPrelude = `var process = { env: { NODE_ENV: "production" }, platform: "linux", cwd: function () { return "/"; } };
var global = globalThis;
// structuredClone of the plain data (theme values, plugin options) that
// the compiler clones.
if (typeof structuredClone === "undefined") globalThis.structuredClone = function clone(v) {
  if (v === null || typeof v !== "object") return v;
  if (v instanceof Date) return new Date(v.getTime());
  if (v instanceof RegExp) return new RegExp(v.source, v.flags);
  if (v instanceof Map) { var m = new Map(); v.forEach(function (x, k) { m.set(clone(k), clone(x)); }); return m; }
  if (v instanceof Set) { var s = new Set(); v.forEach(function (x) { s.add(clone(x)); }); return s; }
  if (Array.isArray(v)) return v.map(clone);
  var o = {};
  for (var k in v) if (Object.prototype.hasOwnProperty.call(v, k)) o[k] = clone(v[k]);
  return o;
};
`

// jsCompile calls the compiler, its stylesheets and modules read by Go.
const jsCompile = `
// __godeTWBuiltins are the parts of Node's modules plugins read.
var __godeTWBuiltins = (function () {
  function inherits(c, p) { c.super_ = p; c.prototype = Object.create(p.prototype, { constructor: { value: c, writable: true, configurable: true } }); }
  function format() { return Array.prototype.map.call(arguments, function (a) { return typeof a === "string" ? a : JSON.stringify(a); }).join(" "); }
  var util = { deprecate: function (f) { return f; }, inherits: inherits, format: format, inspect: function (v) { return typeof v === "string" ? v : JSON.stringify(v); },
    isDeepStrictEqual: function (a, b) { return JSON.stringify(a) === JSON.stringify(b); } };
  function norm(p) {
    var abs = p.charAt(0) === "/", out = [];
    p.split("/").forEach(function (s) { if (s === "..") out.pop(); else if (s && s !== ".") out.push(s); });
    return (abs ? "/" : "") + out.join("/");
  }
  var path = { sep: "/", delimiter: ":", normalize: norm,
    join: function () { return norm(Array.prototype.join.call(arguments, "/")); },
    resolve: function () { var p = ""; for (var i = 0; i < arguments.length; i++) { var a = arguments[i]; p = a.charAt(0) === "/" ? a : p + "/" + a; } return norm(p); },
    dirname: function (p) { var i = p.lastIndexOf("/"); return i <= 0 ? (i === 0 ? "/" : ".") : p.slice(0, i); },
    basename: function (p, ext) { var b = p.slice(p.lastIndexOf("/") + 1); return ext && b.slice(-ext.length) === ext ? b.slice(0, -ext.length) : b; },
    extname: function (p) { var b = p.slice(p.lastIndexOf("/") + 1), i = b.lastIndexOf("."); return i <= 0 ? "" : b.slice(i); },
    isAbsolute: function (p) { return p.charAt(0) === "/"; } };
  path.posix = path;
  return { util: util, path: path };
})();

function __godeTWCompile(css, base, root) {
  return __godeTW.compile(css, {
    base: base,
    from: base,
    loadStylesheet: function (id, from) {
      return Promise.resolve(__godeTWRead(id, from));
    },
    loadModule: function (id, from) {
      var m = __godeTWModule(id, from);
      var module = { exports: {} };
      (new Function("module", "exports", "require", m.code))(module, module.exports, function (name) {
        var b = __godeTWBuiltins[name.replace(/^node:/, "")];
        if (b) return b;
        throw new Error("the module " + id + " requires " + name + ", which was not bundled");
      });
      var exp = module.exports;
      if (exp && exp.__esModule && "default" in exp) exp = exp["default"];
      return Promise.resolve({ path: m.path, base: m.base, module: exp });
    }
  });
}
`

func jsError(what string, err error) error {
	var ex *goja.Exception
	if errors.As(err, &ex) {
		return fmt.Errorf("%s: %s", what, ex.Value().String())
	}
	return fmt.Errorf("%s: %v", what, err)
}
