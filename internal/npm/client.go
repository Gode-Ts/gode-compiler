package npm

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/evanw/esbuild/pkg/api"
)

// Component is a client component: the file of a "use client" module, and
// the name it is exported as ("default" for its default export).
type Component struct {
	File, Export string
}

// ssrShims give React's server renderer, in goja, the few Web APIs it
// reads: renderToString finishes in one call, so the scheduling ones need
// only exist.
const ssrShims = `var global = globalThis, self = globalThis, window = undefined;
var process = { env: { NODE_ENV: "production" } };
(function (g) {
  function Port() { this.onmessage = null; this.other = null; }
  Port.prototype.postMessage = function (data) { var o = this.other; Promise.resolve().then(function () { if (o.onmessage) o.onmessage({ data: data }); }); };
  Port.prototype.close = function () {};
  Port.prototype.start = function () {};
  g.MessageChannel = function () { this.port1 = new Port(); this.port2 = new Port(); this.port1.other = this.port2; this.port2.other = this.port1; };
  if (!g.setTimeout) { g.setTimeout = function (f) { var a = Array.prototype.slice.call(arguments, 2); Promise.resolve().then(function () { f.apply(null, a); }); return 0; }; g.clearTimeout = function () {}; }
  if (!g.queueMicrotask) g.queueMicrotask = function (f) { Promise.resolve().then(f); };
  if (!g.TextEncoder) {
    g.TextEncoder = function () {};
    g.TextEncoder.prototype.encode = function (s) {
      s = unescape(encodeURIComponent(String(s === undefined ? "" : s)));
      var a = new Uint8Array(s.length);
      for (var i = 0; i < s.length; i++) a[i] = s.charCodeAt(i);
      return a;
    };
    g.TextEncoder.prototype.encodeInto = function (s, dest) { var b = this.encode(s); dest.set(b.subarray(0, dest.length)); return { read: s.length, written: Math.min(b.length, dest.length) }; };
  }
})(globalThis);`

// nextClient are the next modules client components may import, as
// gonext gives them in the browser.
var nextClient = map[string]string{
	"next/link": `import { createElement } from "react";
function hrefOf(href) {
  if (typeof href === "string") return href;
  const q = href.query ? "?" + new URLSearchParams(href.query).toString() : "";
  return (href.pathname || "") + q + (href.hash ? "#" + href.hash : "");
}
export default function Link({ href, children, prefetch, replace, scroll, ...rest }) {
  return createElement("a", { href: hrefOf(href), ...rest }, children);
}`,
	"next/navigation": `export function useRouter() {
  return {
    push(url) { location.assign(url); },
    replace(url) { location.replace(url); },
    back() { history.back(); },
    forward() { history.forward(); },
    refresh() { location.reload(); },
    prefetch() {},
  };
}`,
}

// nextPlugin resolves the next modules of client code to gonext's.
var nextPlugin = api.Plugin{
	Name: "gonext",
	Setup: func(b api.PluginBuild) {
		b.OnResolve(api.OnResolveOptions{Filter: `^next/(link|navigation)$`}, func(args api.OnResolveArgs) (api.OnResolveResult, error) {
			return api.OnResolveResult{Path: args.Path, Namespace: "gonext"}, nil
		})
		b.OnLoad(api.OnLoadOptions{Filter: `.*`, Namespace: "gonext"}, func(args api.OnLoadArgs) (api.OnLoadResult, error) {
			src := nextClient[args.Path]
			return api.OnLoadResult{Contents: &src, Loader: api.LoaderJS, ResolveDir: resolveDirOf(b)}, nil
		})
	},
}

func resolveDirOf(b api.PluginBuild) string {
	if b.InitialOptions.Stdin != nil {
		return b.InitialOptions.Stdin.ResolveDir
	}
	return ""
}

// imports is the entry's imports of the components, as C0, C1, ...
func imports(comps []Component) string {
	var b strings.Builder
	b.WriteString("import { createElement } from \"react\";\n")
	for i, c := range comps {
		file, err := filepath.Abs(c.File)
		if err != nil {
			file = c.File
		}
		file = filepath.ToSlash(file)
		if c.Export == "default" {
			fmt.Fprintf(&b, "import C%d from %q;\n", i, file)
		} else {
			fmt.Fprintf(&b, "import { %s as C%d } from %q;\n", c.Export, i, file)
		}
	}
	b.WriteString("const comps = [")
	for i := range comps {
		fmt.Fprintf(&b, "C%d, ", i)
	}
	b.WriteString("];\n")
	// A prop holding server HTML (JSX a server component gave) shows it as
	// it is.
	b.WriteString(`function props(json, slots) {
  const p = JSON.parse(json);
  if (slots) for (const name of slots.split(",")) {
    if (typeof p[name] === "string") p[name] = createElement("gode-slot", { style: { display: "contents" }, dangerouslySetInnerHTML: { __html: p[name] } });
  }
  return p;
}
`)
	return b.String()
}

// ClientBundles bundles the client components, with React from
// node_modules above resolveDir: ssr renders them in the generated Go's
// JavaScript runtime, as __godeRender(i, propsJSON, slots); browser
// hydrates the elements the server rendered them in.
func ClientBundles(comps []Component, resolveDir string) (ssr, browser []byte, err error) {
	ssrEntry := imports(comps) + `import { renderToString } from "react-dom/server.browser";
globalThis.__godeRender = function (i, json, slots) { return renderToString(createElement(comps[i], props(json, slots))); };
`
	browserEntry := imports(comps) + `import { hydrateRoot } from "react-dom/client";
function hydrate() {
  for (const el of document.querySelectorAll("gode-island")) {
    if (el.__gode) continue;
    el.__gode = true;
    hydrateRoot(el, createElement(comps[+el.dataset.c], props(el.dataset.p, el.dataset.s)));
  }
}
if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", hydrate); else hydrate();
`
	build := func(entry string, browser bool) ([]byte, error) {
		opts := api.BuildOptions{
			Stdin: &api.StdinOptions{
				Contents:   entry,
				ResolveDir: resolveDir,
				Sourcefile: "gode-client-entry.jsx",
				Loader:     api.LoaderJSX,
			},
			Bundle:   true,
			Format:   api.FormatIIFE,
			Platform: api.PlatformBrowser,
			JSX:      api.JSXAutomatic,
			Define:   map[string]string{"process.env.NODE_ENV": `"production"`},
			LogLevel: api.LogLevelSilent,
			Write:    false,
			Plugins:  []api.Plugin{nextPlugin},
		}
		if browser {
			opts.Target = api.ES2020
			opts.MinifySyntax, opts.MinifyWhitespace, opts.MinifyIdentifiers = true, true, true
		} else {
			opts.Target = api.ES2017
			opts.MinifySyntax = true
			opts.Banner = map[string]string{"js": ssrShims}
		}
		res := api.Build(opts)
		if len(res.Errors) > 0 {
			msgs := make([]string, 0, len(res.Errors))
			for _, e := range res.Errors {
				msgs = append(msgs, explainClient(e))
			}
			return nil, fmt.Errorf("bundling the client components:\n%s", strings.Join(msgs, "\n"))
		}
		return res.OutputFiles[0].Contents, nil
	}
	if ssr, err = build(ssrEntry, false); err != nil {
		return nil, nil, err
	}
	if browser, err = build(browserEntry, true); err != nil {
		return nil, nil, err
	}
	return ssr, browser, nil
}

func explainClient(e api.Message) string {
	if strings.Contains(e.Text, `"react`) && strings.Contains(e.Text, "Could not resolve") {
		return "  client components need React: npm install react react-dom (" + e.Text + ")"
	}
	if strings.Contains(e.Text, "No matching export") && strings.Contains(e.Text, "next/") {
		return "  " + e.Text + ": client components get Link from next/link and useRouter from next/navigation"
	}
	return explain(e)
}
