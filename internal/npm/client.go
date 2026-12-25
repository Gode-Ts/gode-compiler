package npm

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/evanw/esbuild/pkg/api"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// ServerActions are the server actions of the program's "use server"
// files: by file, the name the program serves each by, at the line and
// column it is declared at.
type ServerActions map[string]map[[2]int]string

// actionsPlugin loads a "use server" file a client component imports as
// Next.js does: each action it exports is a function that calls it on the
// server, as one given as a prop is.
func actionsPlugin(actions ServerActions) api.Plugin {
	byFile := map[string]map[[2]int]string{}
	for file, ids := range actions {
		byFile[canonicalPath(file)] = ids
	}
	return api.Plugin{
		Name: "gonext-actions",
		Setup: func(b api.PluginBuild) {
			b.OnLoad(api.OnLoadOptions{Filter: `\.[cm]?[jt]sx?$`}, func(args api.OnLoadArgs) (api.OnLoadResult, error) {
				ids := byFile[canonicalPath(args.Path)]
				if ids == nil {
					return api.OnLoadResult{}, nil
				}
				src, err := os.ReadFile(args.Path)
				if err != nil {
					return api.OnLoadResult{}, err
				}
				f, _ := syntax.Parse(args.Path, src)
				var out strings.Builder
				stub := func(name, id string) {
					fmt.Fprintf(&out, "export const %s = function () { return globalThis.__gonextServerAction({ id: %q, args: [] }).apply(this, arguments); };\n", name, id)
				}
				for _, fd := range f.Funcs {
					if id := ids[[2]int{fd.Pos.Line, fd.Pos.Col}]; fd.ServerAction && fd.Exported && id != "" {
						stub(fd.Name, id)
					}
				}
				for _, s := range f.Stmts {
					if v, ok := s.(*syntax.VarStmt); ok && v.ServerAction {
						if id := ids[[2]int{v.Pos.Line, v.Pos.Col}]; id != "" {
							stub(v.Name, id)
						}
					}
				}
				js := out.String()
				return api.OnLoadResult{Contents: &js, Loader: api.LoaderJS}, nil
			})
		},
	}
}

func canonicalPath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	if real, err := filepath.EvalSymlinks(p); err == nil {
		p = real
	}
	return p
}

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
  // A render that reads the time or random numbers is not kept: these
  // mark it.
  (function () {
    var mark = function (f) { return function () { g.__godeImpure = true; return f.apply(this, arguments); }; };
    var RealDate = g.Date;
    var GodeDate = function Date() {
      if (arguments.length === 0) g.__godeImpure = true;
      if (!new.target) return RealDate();
      return Reflect.construct(RealDate, arguments, new.target);
    };
    GodeDate.prototype = RealDate.prototype;
    Object.defineProperty(RealDate.prototype, "constructor", { value: GodeDate, writable: true, configurable: true });
    GodeDate.UTC = RealDate.UTC;
    GodeDate.parse = RealDate.parse;
    GodeDate.now = mark(RealDate.now);
    g.Date = GodeDate;
    Math.random = mark(Math.random);
    if (g.performance && g.performance.now) g.performance.now = mark(g.performance.now);
    if (g.crypto) {
      if (g.crypto.getRandomValues) g.crypto.getRandomValues = mark(g.crypto.getRandomValues);
      if (g.crypto.randomUUID) g.crypto.randomUUID = mark(g.crypto.randomUUID);
    }
  })();
  if (!g.URLSearchParams) {
    // As the WHATWG URL standard reads and writes form encoding.
    var dec = function (s) { return decodeURIComponent(s.replace(/\+/g, " ")); };
    var enc = function (s) {
      return encodeURIComponent(String(s)).replace(/[!'()~]/g, function (c) { return "%" + c.charCodeAt(0).toString(16).toUpperCase(); }).replace(/%20/g, "+");
    };
    var P = function (init) {
      this._l = [];
      if (init == null) return;
      if (typeof init === "object") {
        var pairs = typeof init[Symbol.iterator] === "function" ? Array.from(init) : Object.keys(init).map(function (k) { return [k, init[k]]; });
        for (var i = 0; i < pairs.length; i++) this._l.push([String(pairs[i][0]), String(pairs[i][1])]);
        return;
      }
      var s = String(init);
      if (s.charAt(0) === "?") s = s.slice(1);
      var parts = s.split("&");
      for (var j = 0; j < parts.length; j++) {
        if (parts[j] === "") continue;
        var k = parts[j].indexOf("=");
        this._l.push(k < 0 ? [dec(parts[j]), ""] : [dec(parts[j].slice(0, k)), dec(parts[j].slice(k + 1))]);
      }
    };
    P.prototype.get = function (n) { for (var i = 0; i < this._l.length; i++) if (this._l[i][0] === n) return this._l[i][1]; return null; };
    P.prototype.getAll = function (n) { return this._l.filter(function (p) { return p[0] === n; }).map(function (p) { return p[1]; }); };
    P.prototype.has = function (n) { return this.get(n) !== null; };
    P.prototype.append = function (n, v) { this._l.push([String(n), String(v)]); };
    P.prototype.delete = function (n) { this._l = this._l.filter(function (p) { return p[0] !== n; }); };
    P.prototype.set = function (n, v) {
      var i = this._l.findIndex(function (p) { return p[0] === n; });
      if (i < 0) { this.append(n, v); return; }
      this._l[i][1] = String(v);
      this._l = this._l.filter(function (p, j) { return j <= i || p[0] !== n; });
    };
    P.prototype.sort = function () { this._l.sort(function (a, b) { return a[0] < b[0] ? -1 : a[0] > b[0] ? 1 : 0; }); };
    P.prototype.forEach = function (f, t) { var l = this._l.slice(); for (var i = 0; i < l.length; i++) f.call(t, l[i][1], l[i][0], this); };
    P.prototype.entries = function () { return this._l.map(function (p) { return [p[0], p[1]]; })[Symbol.iterator](); };
    P.prototype.keys = function () { return this._l.map(function (p) { return p[0]; })[Symbol.iterator](); };
    P.prototype.values = function () { return this._l.map(function (p) { return p[1]; })[Symbol.iterator](); };
    P.prototype[Symbol.iterator] = P.prototype.entries;
    P.prototype.toString = function () { return this._l.map(function (p) { return enc(p[0]) + "=" + enc(p[1]); }).join("&"); };
    Object.defineProperty(P.prototype, "size", { get: function () { return this._l.length; } });
    g.URLSearchParams = P;
  }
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
  return createElement("a", { href: hrefOf(href), ...rest, "data-gode-link": (replace ? "replace" : "") + (scroll === false ? " noscroll" : "") + (prefetch === false ? " noprefetch" : "") }, children);
}`,
	// On the server a component reading the URL renders with the
	// request's, which __godeRender sets; in the browser it is location's.
	// next/image: the <img> gonext writes on the server (check's next
	// library), which the browser hydrates as it is. Next.js's own is
	// CommonJS, whose default an ES module package imports as the module.
	"next/image": `import { createElement } from "react";
export default function Image(props) {
  const { src, alt, width, height, className, priority, fill, sizes, quality, placeholder, blurDataURL, loader, unoptimized, onLoadingComplete, style, ...rest } = props;
  const s = typeof src === "object" && src !== null ? src.src : src;
  return createElement("img", { ...rest, alt, loading: priority === true ? undefined : "lazy", width, height, decoding: "async", "data-nimg": "1", className, style: { color: "transparent", ...style }, src: s });
}
`,
	"next/navigation": `function serverURL(hook) {
  const u = globalThis.__godeURL;
  if (u == null) throw new Error(hook + " is read in a component gonext did not render with the request's URL");
  return u;
}
export function usePathname() {
  if (typeof window !== "undefined") return location.pathname;
  return serverURL("usePathname").split("?")[0];
}
export function useSearchParams() {
  if (typeof window !== "undefined") return new URLSearchParams(location.search);
  const u = serverURL("useSearchParams"), i = u.indexOf("?");
  return new URLSearchParams(i < 0 ? "" : u.slice(i));
}
export function useParams() {
  if (typeof window !== "undefined") return globalThis.__godeParams || (globalThis.__godeParams = {});
  const p = globalThis.__godeParams;
  if (p == null) throw new Error("useParams is read in a component gonext did not render with the request's route");
  return p;
}
export function useRouter() {
  return {
    push(url, opts) { if (globalThis.__godeNavigate) globalThis.__godeNavigate(url, { scroll: !opts || opts.scroll !== false }); else location.assign(url); },
    replace(url, opts) { if (globalThis.__godeNavigate) globalThis.__godeNavigate(url, { replace: true, scroll: !opts || opts.scroll !== false }); else location.replace(url); },
    back() { history.back(); },
    forward() { history.forward(); },
    refresh() { if (globalThis.__godeRefresh) globalThis.__godeRefresh(); else location.reload(); },
    prefetch(url) { if (globalThis.__godePrefetch) globalThis.__godePrefetch(url); },
  };
}`,
}

// nextPlugin resolves the next modules of client code to gonext's.
var nextPlugin = api.Plugin{
	Name: "gonext",
	Setup: func(b api.PluginBuild) {
		b.OnResolve(api.OnResolveOptions{Filter: `^next/(link|navigation|image)$`}, func(args api.OnResolveArgs) (api.OnResolveResult, error) {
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
		if head, member, ok := strings.Cut(c.Export, "."); ok {
			// Table.Cell: a member of the component, or of the object of
			// components, the file exports.
			if head == "default" {
				fmt.Fprintf(&b, "import C%d_ from %q;\nconst C%d = C%d_.%s;\n", i, file, i, i, member)
			} else {
				fmt.Fprintf(&b, "import { %s as C%d_ } from %q;\nconst C%d = C%d_.%s;\n", head, i, file, i, i, member)
			}
		} else if c.Export == "default" {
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
	b.WriteString(`const entities = { amp: "&", lt: "<", gt: ">", quot: "\"", apos: "'", nbsp: "\u00a0" };
function unescapeHTML(s) {
  if (s.indexOf("&") < 0) return s;
  return s.replace(/&(#x[0-9a-fA-F]+|#[0-9]+|[a-zA-Z]+);/g, (m, e) => {
    if (e[0] === "#") return String.fromCodePoint(e[1] === "x" || e[1] === "X" ? parseInt(e.slice(2), 16) : parseInt(e.slice(1), 10));
    return entities[e] !== undefined ? entities[e] : m;
  });
}
// A client component given as a value, as icon={Star}: the component.
function revive(v) {
  if (v === null || typeof v !== "object") return v;
  if (typeof v.__godeC === "number") return comps[v.__godeC];
  if (Array.isArray(v)) { for (let i = 0; i < v.length; i++) v[i] = revive(v[i]); return v; }
  for (const k in v) v[k] = revive(v[k]);
  return v;
}
// props are the props of a client component, from their JSON (or the
// object read from it): server HTML a server component gave is shown as
// it is; server HTML holding client components, as React elements, those
// components with the rest, so that they are one tree, sharing context.
function props(json, slots) {
  const p = revive(typeof json === "string" ? JSON.parse(json) : json);
  if (slots) for (const name of slots.split(",")) {
    if (name[0] === "!") {
      const n = name.slice(1);
      if (typeof p[n] === "string") p[n] = serverAction(JSON.parse(p[n]));
      continue;
    }
    const v = p[name];
    if (typeof v === "string") p[name] = v.indexOf("<") < 0 ? unescapeHTML(v) : createElement("gode-slot", { style: { display: "contents" }, dangerouslySetInnerHTML: { __html: v }, suppressHydrationWarning: true });
    else if (v !== null && typeof v === "object" && Array.isArray(v.$t)) p[name] = v.$t.length === 1 ? toReact(v.$t[0], undefined) : v.$t.map(toReact);
  }
  return p;
}
// toReact is the React element of a node of compacted server HTML: text;
// a client component, {i, p, s}; an element holding client components,
// {t, a, c}; or one holding none, {t, a, h}, its HTML as it is.
function toReact(n, key) {
  if (typeof n === "string") return n;
  if (n.i !== undefined) {
    const p = props(n.p, n.s);
    p.key = key;
    return createElement(comps[n.i], p);
  }
  const p = htmlProps(n.t, n.a);
  p.key = key;
  if (n.h) {
    // The server's HTML stays as it is: React is not to warn of it.
    p.dangerouslySetInnerHTML = { __html: n.h };
    p.suppressHydrationWarning = true;
  }
  return createElement(n.t, p, ...(n.c ? n.c.map(toReact) : []));
}
const htmlNames = { class: "className", for: "htmlFor", tabindex: "tabIndex", readonly: "readOnly", maxlength: "maxLength",
  minlength: "minLength", colspan: "colSpan", rowspan: "rowSpan", autocomplete: "autoComplete", autofocus: "autoFocus",
  enctype: "encType", crossorigin: "crossOrigin", srcset: "srcSet", "accept-charset": "acceptCharset", "http-equiv": "httpEquiv",
  contenteditable: "contentEditable", spellcheck: "spellCheck", inputmode: "inputMode", novalidate: "noValidate",
  formnovalidate: "formNoValidate", allowfullscreen: "allowFullScreen", playsinline: "playsInline", datetime: "dateTime",
  enterkeyhint: "enterKeyHint", usemap: "useMap", cellpadding: "cellPadding", cellspacing: "cellSpacing", charset: "charSet",
  "fill-rule": "fillRule", "clip-rule": "clipRule", "stroke-width": "strokeWidth", "stroke-linecap": "strokeLinecap",
  "stroke-linejoin": "strokeLinejoin", "stroke-dasharray": "strokeDasharray", "stroke-dashoffset": "strokeDashoffset",
  "stroke-opacity": "strokeOpacity", "fill-opacity": "fillOpacity", "stop-color": "stopColor", "stop-opacity": "stopOpacity",
  "clip-path": "clipPath", "font-size": "fontSize", "font-weight": "fontWeight", "text-anchor": "textAnchor",
  "xlink:href": "xlinkHref", "xml:space": "xmlSpace" };
const htmlBool = new Set(["disabled", "checked", "selected", "readOnly", "required", "hidden", "multiple", "autoFocus", "open",
  "noValidate", "formNoValidate", "allowFullScreen", "async", "defer", "loop", "muted", "playsInline", "controls", "default",
  "reversed", "inert", "itemScope"]);
// htmlProps are the props of an element of server HTML, by its attributes.
function htmlProps(tag, attrs) {
  const p = {};
  for (const k in attrs) {
    let name = htmlNames[k] || k;
    let v = attrs[k];
    if (name === "style") {
      const style = {};
      for (const decl of v.split(";")) {
        const c = decl.indexOf(":");
        if (c < 0) continue;
        const prop = decl.slice(0, c).trim();
        if (!prop) continue;
        style[prop.startsWith("--") ? prop : prop.replace(/-([a-z])/g, (_, ch) => ch.toUpperCase())] = decl.slice(c + 1).trim();
      }
      v = style;
    } else if (htmlBool.has(name)) {
      v = true;
    }
    if (name === "value" && (tag === "input" || tag === "select" || tag === "textarea")) name = "defaultValue";
    if (name === "checked" && tag === "input") name = "defaultChecked";
    p[name] = v;
  }
  return p;
}
// samePage reports whether url is the page the browser shows.
function samePage(url) {
  const u = new URL(url, location.href);
  return u.pathname === location.pathname && u.search === location.search;
}
// serverAction is the function a client component calls a server action
// by: it posts the FormData it is given, and the other arguments after
// those bound, as gonext's forms do. An action returning a value gives it
// (the state of useActionState) and the page stays; else the browser
// shows the page the action redirected to, or the page again, rendered
// after it.
function serverAction(ref) {
  return async function () {
    let body = null;
    const args = ref.args.slice();
    for (const a of arguments) {
      if (typeof FormData !== "undefined" && a instanceof FormData) body = a;
      else args.push(a === undefined ? null : a);
    }
    const url = "/_gonext/action/" + encodeURIComponent(ref.id) + (args.length ? "?args=" + encodeURIComponent(JSON.stringify(args)) : "");
    const res = await fetch(url, { method: "POST", body: body || new FormData(), headers: { "x-gonext-action": "1", "x-gonext-refresh": "1" } });
    if (!res.ok) throw new Error("the server action " + ref.id + " failed: " + res.status);
    const refresh = globalThis.__godeRefresh, show = globalThis.__godeShow;
    if (!res.redirected && (res.headers.get("content-type") || "").startsWith("application/json")) {
      const result = await res.json();
      if (refresh) await refresh();
      return result;
    }
    if (res.headers.get("x-gonext-reload") || !refresh) {
      location.assign(res.url);
      // The page is going: what called the action waits for it.
      return new Promise(function () {});
    }
    if (res.redirected && !samePage(res.url)) {
      // To another page, which the browser goes to as by a Link.
      show(res.url, await res.text(), {});
      return;
    }
    // Sent back to this page, which the redirect gave rendered after it.
    await refresh(await res.text());
  };
}
// A server action a client component imports calls this, as it runs.
globalThis.__gonextServerAction = serverAction;
`)
	return b.String()
}

// clientDefines are the values client components read of process.env, as
// Next.js gives them: NODE_ENV, and each NEXT_PUBLIC_ variable the build's
// environment has, its value then; any other is undefined, process.env
// an empty object.
func clientDefines() map[string]string {
	d := map[string]string{"process.env.NODE_ENV": `"production"`, "process.env": "{}"}
	for _, kv := range os.Environ() {
		k, v, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(k, "NEXT_PUBLIC_") && validIdent(k) {
			b, _ := json.Marshal(v)
			d["process.env."+k] = string(b)
		}
	}
	return d
}

func validIdent(s string) bool {
	for i, c := range s {
		if !(c == '_' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || i > 0 && c >= '0' && c <= '9') {
			return false
		}
	}
	return s != ""
}

// ClientBundles bundles the client components, with React from
// node_modules above resolveDir: ssr renders them in the generated Go's
// JavaScript runtime, as __godeRender(i, propsJSON, slots, url, params); browser
// hydrates the elements the server rendered them in.
//
// actions are the program's server actions: a client component importing
// a "use server" file calls them on the server.
func ClientBundles(comps []Component, actions ServerActions, resolveDir string) (ssr, browser []byte, err error) {
	return ClientBundlesWith(comps, actions, resolveDir, ClientOptions{})
}

// ClientBundlesWith is ClientBundles, with the packages options gives
// taken from their sources.
func ClientBundlesWith(comps []Component, actions ServerActions, resolveDir string, options ClientOptions) (ssr, browser []byte, err error) {
	ssrEntry := imports(comps) + `import { renderToString } from "react-dom/server.browser";
const voidTags = new Set(["area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "param", "source", "track", "wbr"]);
const rawTags = new Set(["script", "style", "textarea", "title"]);
// parseHTML reads the HTML gode and React write: elements, as
// {t, a, c, inner}, and text.
// isSpace says whether the character of code c is one /\s/ matches, as a
// regular expression's test, run for each character, costs in goja.
function isSpace(c) {
  if (c <= 32) return c === 32 || (c >= 9 && c <= 13);
  return c === 0xa0 || c === 0x1680 || (c >= 0x2000 && c <= 0x200a) || c === 0x2028 || c === 0x2029 || c === 0x202f || c === 0x205f || c === 0x3000 || c === 0xfeff;
}
// closeRaw is where, in s from j, the end tag of the raw element tag (a
// script, a style) starts, in any case, or -1.
function closeRaw(s, tag, j) {
  for (let e = s.indexOf("</", j); e >= 0; e = s.indexOf("</", e + 2)) {
    if (s.slice(e + 2, e + 2 + tag.length).toLowerCase() === tag) return e;
  }
  return -1;
}
function parseHTML(s) {
  const root = { c: [] };
  const stack = [root];
  let i = 0;
  const text = (t) => { if (t) stack[stack.length - 1].c.push(unescapeHTML(t)); };
  while (i < s.length) {
    const lt = s.indexOf("<", i);
    if (lt < 0) { text(s.slice(i)); break; }
    text(s.slice(i, lt));
    if (s.startsWith("<!--", lt)) { const e = s.indexOf("-->", lt + 4); i = e < 0 ? s.length : e + 3; continue; }
    if (s[lt + 1] === "!" || s[lt + 1] === "?") { const e = s.indexOf(">", lt); i = e < 0 ? s.length : e + 1; continue; }
    if (s[lt + 1] === "/") {
      const gt = s.indexOf(">", lt);
      const tag = s.slice(lt + 2, gt < 0 ? s.length : gt).trim().toLowerCase();
      for (let k = stack.length - 1; k > 0; k--) {
        if (stack[k].t === tag) {
          stack[k].end = gt < 0 ? s.length : gt + 1;
          for (let m = k; m < stack.length; m++) if (stack[m].inner === undefined) stack[m].inner = s.slice(stack[m].start, lt);
          stack.length = k;
          break;
        }
      }
      i = gt < 0 ? s.length : gt + 1;
      continue;
    }
    let j = lt + 1;
    for (let c; j < s.length && (c = s.charCodeAt(j)) !== 47 && c !== 62 && !isSpace(c); ) j++;
    const tag = s.slice(lt + 1, j).toLowerCase();
    if (!tag) { text("<"); i = lt + 1; continue; }
    const a = {};
    let selfClosing = false;
    for (;;) {
      while (j < s.length && isSpace(s.charCodeAt(j))) j++;
      if (j >= s.length) break;
      if (s[j] === ">") { j++; break; }
      if (s[j] === "/" ) { selfClosing = s[j + 1] === ">"; j++; continue; }
      let k = j;
      for (let c; k < s.length && (c = s.charCodeAt(k)) !== 61 && c !== 47 && c !== 62 && !isSpace(c); ) k++;
      const name = s.slice(j, k);
      j = k;
      let value = "";
      while (j < s.length && isSpace(s.charCodeAt(j))) j++;
      if (s[j] === "=") {
        j++;
        while (j < s.length && isSpace(s.charCodeAt(j))) j++;
        const q = s[j];
        if (q === '"' || q === "'") {
          const e = s.indexOf(q, j + 1);
          value = s.slice(j + 1, e < 0 ? s.length : e);
          j = e < 0 ? s.length : e + 1;
        } else {
          let e = j;
          for (let c; e < s.length && (c = s.charCodeAt(e)) !== 62 && !isSpace(c); ) e++;
          value = s.slice(j, e);
          j = e;
        }
      }
      if (name) a[name] = unescapeHTML(value);
    }
    const node = { t: tag, a, c: [], start: j, open: lt };
    stack[stack.length - 1].c.push(node);
    if (voidTags.has(tag) || selfClosing) { node.inner = ""; node.end = j; i = j; continue; }
    if (rawTags.has(tag)) {
      const e = closeRaw(s, tag, j);
      const end = e < 0 ? s.length : e;
      node.inner = s.slice(j, end);
      node.c.push(unescapeHTML(node.inner));
      const gt = e < 0 ? s.length : s.indexOf(">", e);
      i = gt < 0 ? s.length : gt + 1;
      continue;
    }
    stack.push(node);
    i = j;
  }
  for (let m = 1; m < stack.length; m++) if (stack[m].inner === undefined) stack[m].inner = s.slice(stack[m].start);
  return root.c;
}
function holdsIsland(n) {
  return typeof n !== "string" && (n.t === "gode-island" || n.c.some(holdsIsland));
}
// compact is server HTML holding client components as the nodes toReact
// makes React elements of: each client component by its props, not the
// HTML it was rendered to, which the render of the one holding it
// renders again.
function compact(nodes) {
  const out = [];
  for (const n of nodes) {
    if (typeof n === "string") { out.push(n); continue; }
    if (n.t === "gode-island") {
      out.push({ i: +n.a["data-c"], p: JSON.parse(n.a["data-p"] || "null") || {}, s: n.a["data-s"] || "" });
      continue;
    }
    if (n.t === "gode-slot") { out.push(...compact(n.c)); continue; }
    const a = n.a;
    if (holdsIsland(n)) out.push({ t: n.t, a, c: compact(n.c) });
    else out.push(n.inner ? { t: n.t, a, h: n.inner } : { t: n.t, a });
  }
  return out;
}
// recompose renders again, in the page gonext composed (body), the client
// components of layouts whose children (gonext's marker, in their props)
// hold client components: with the children, so that the page's
// components are of one tree with the layouts', reading the context of a
// provider a layout has, as in Next.js.
const childrenMarker = "<!--gonext:children-->";
function layoutIslands(nodes, out) {
  for (const n of nodes) {
    if (typeof n === "string") continue;
    if (n.t === "gode-island") { if ((n.a["data-k"] || "").startsWith("l:")) out.push(n); continue; }
    layoutIslands(n.c, out);
  }
  return out;
}
function ownSlots(nodes, out) {
  for (const n of nodes) {
    if (typeof n === "string" || n.t === "gode-island") continue;
    if (n.t === "gode-slot") { out.push(n); continue; }
    ownSlots(n.c, out);
  }
  return out;
}
// nested: s is the children of a layout's component being recomposed,
// which renders the components in it: those of layouts in it get their
// props, not a render of their own.
function recomposeIn(s, nested) {
  let out = "", pos = 0;
  for (const n of layoutIslands(parseHTML(s), [])) {
    if (n.end === undefined) continue;
    out += s.slice(pos, n.open) + recomposeIsland(n, nested);
    pos = n.end;
  }
  return out + s.slice(pos);
}
function recomposeIsland(n, nested) {
  const p = JSON.parse(n.a["data-p"] || "null");
  const slots = ownSlots(n.c, []);
  let next = 0, changed = false;
  // Each marker in the props, in order, is where gonext put the content
  // of a slot it rendered: that content, its layouts recomposed, as
  // React elements.
  function fill(v) {
    if (typeof v === "string") {
      const at = v.indexOf(childrenMarker);
      if (at < 0) return v;
      const before = v.slice(0, at), after = v.slice(at + childrenMarker.length);
      while (next < slots.length) {
        const inner = slots[next++].inner || "";
        if (inner.startsWith(before) && inner.endsWith(after) && inner.length >= before.length + after.length) {
          const child = recomposeIn(inner.slice(before.length, inner.length - after.length), true);
          if (child.indexOf("<gode-island") < 0) return v.slice(0, at) + child + after;
          changed = true;
          return { $t: compact(parseHTML(before + child + after)) };
        }
      }
      return v;
    }
    if (Array.isArray(v)) return v.map(fill);
    if (v !== null && typeof v === "object") { const o = {}; for (const k in v) o[k] = fill(v[k]); return o; }
    return v;
  }
  const filled = fill(p);
  const s = n.a["data-s"] || "";
  if (!changed) {
    // Its own HTML, its slots' layouts recomposed.
    return n.inner === undefined ? "" : "<gode-island" + attrsOf(n.a) + ">" + recomposeIn(n.inner, nested) + "</gode-island>";
  }
  const a = Object.assign({}, n.a, { "data-p": JSON.stringify(filled) });
  if (nested) return "<gode-island" + attrsOf(a) + "></gode-island>";
  const html = renderToString(createElement(comps[+n.a["data-c"]], props(filled, s)));
  return "<gode-island" + attrsOf(a) + ">" + html + "</gode-island>";
}
function attrsOf(a) {
  let out = "";
  for (const k in a) out += " " + k + "=\"" + String(a[k]).replace(/&/g, "&amp;").replace(/"/g, "&#34;").replace(/</g, "&lt;").replace(/>/g, "&gt;") + "\"";
  return out;
}
// renderDeferred renders alone, in s, the client components gonext's
// code did not, for having thrown so (data-gode-defer), that no layout's
// component holds: as it would have, with the URL and params it had, or
// marked with what they throw.
const deferMark = " data-gode-defer=\"", islandEnd = "></gode-island>";
function renderDeferred(s) {
  let at = s.indexOf(deferMark);
  if (at < 0) return s;
  let out = "", pos = 0;
  while (at >= 0) {
    const open = s.lastIndexOf("<gode-island", at), close = s.indexOf(islandEnd, at);
    out += s.slice(pos, open) + renderAlone(parseHTML(s.slice(open, close + islandEnd.length))[0].a);
    pos = close + islandEnd.length;
    at = s.indexOf(deferMark, pos);
  }
  return out + s.slice(pos);
}
// goEscape escapes as Go's html.EscapeString, which gonext's code gives
// the element of a component rendered alone.
function goEscape(v) {
  return String(v).replace(/&/g, "&amp;").replace(/'/g, "&#39;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&#34;");
}
function goAttrs(a) {
  let out = "";
  for (const k in a) out += " " + k + "=\"" + goEscape(a[k]) + "\"";
  return out;
}
function renderAlone(a) {
  const d = JSON.parse(a["data-gode-defer"]);
  const own = Object.assign({}, a);
  delete own["data-gode-defer"];
  delete own["data-gode-err"];
  const url = globalThis.__godeURL, params = globalThis.__godeParams;
  globalThis.__godeURL = d.u || null;
  globalThis.__godeParams = d.r ? JSON.parse(d.r) : null;
  try {
    const html = renderToString(createElement(comps[+a["data-c"]], props(a["data-p"] || "null", a["data-s"] || "")));
    globalThis.__godeAloneOK.push(+a["data-c"]);
    return "<gode-island" + goAttrs(own) + ">" + html + "</gode-island>";
  } catch (e) {
    return "<gode-island" + goAttrs(own) + " data-gode-err=\"" + goEscape(String(e)) + "\"></gode-island>";
  } finally {
    globalThis.__godeURL = url;
    globalThis.__godeParams = params;
  }
}
globalThis.__godeRecompose = function (body, url, params) {
  globalThis.__godeURL = url || null;
  globalThis.__godeParams = params ? JSON.parse(params) : null;
  globalThis.__godeImpure = false;
  globalThis.__godeAloneOK = [];
  return renderDeferred(recomposeIn(body, false));
};
globalThis.__godeRender = function (i, json, slots, url, params) {
  globalThis.__godeURL = url || null;
  globalThis.__godeParams = params ? JSON.parse(params) : null;
  globalThis.__godeImpure = false;
  globalThis.__godeProps = null;
  const p = JSON.parse(json);
  if (slots && p !== null) {
    let compacted = false;
    for (const name of slots.split(",")) {
      const v = p[name];
      if (name[0] !== "!" && typeof v === "string" && v.indexOf("<gode-island") >= 0) {
        p[name] = { $t: compact(parseHTML(v)) };
        compacted = true;
      }
    }
    // The props the browser gets: the client components given, by
    // their props.
    if (compacted) globalThis.__godeProps = JSON.stringify(p);
  }
  return renderToString(createElement(comps[i], props(p, slots)));
};
`
	browserEntry := imports(comps) + `import { hydrateRoot } from "react-dom/client";
// served are the nodes of the body the server's HTML gave: refresh and
// navigation leave the others, as a portal React put there (a tooltip, a
// modal) or a map's, to whoever put them.
const served = new WeakSet();
let servedSeen = false;
function hydrate() {
  if (!servedSeen) {
    servedSeen = true;
    for (const n of document.body.childNodes) served.add(n);
  }
  for (const el of document.querySelectorAll("gode-island")) {
    // One that threw rendered alone on the server, reading a layout's
    // provider, comes in the page refreshed (gonext's streamRefresh).
    if (el.__gode || el.hasAttribute("data-gode-err")) continue;
    el.__gode = hydrateRoot(el, createElement(comps[+el.dataset.c], props(el.dataset.p, el.dataset.s)));
    if (el.dataset.r && !globalThis.__godeParams) globalThis.__godeParams = JSON.parse(el.dataset.r);
  }
}
if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", hydrate); else hydrate();

// refresh puts the page as the server renders it now in place of what
// changed, as Next.js does after a server action or router.refresh(): the
// client components keep their state, and get the props it gives them.
// html is the page, when the browser has it; else it is asked for.
async function refresh(html) {
  // A page an intercepting route showed is asked for again from the page
  // it was shown over: the render the server gave is of the route's own.
  if (fromOf(history.state)) html = null;
  if (html == null) {
    const seq = ++navSeq;
    const res = await fetch(location.href, { headers: pageHeaders(fromOf(history.state)) });
    if (seq !== navSeq) return;
    if (res.headers.get("X-Gonext-Reload")) { location.assign(res.url); return; }
    html = await res.text();
    if (seq !== navSeq) return;
    if (res.redirected && !samePage(res.url)) { show(res.url, html, {}); return; }
  }
  render(html, false);
}
globalThis.__godeRefresh = refresh;
if (globalThis.__godeRefreshSoon) { globalThis.__godeRefreshSoon = 0; setTimeout(function () { refresh(); }, 0); }

// Navigation, as Next.js's router: a click on a Link (an <a> with
// data-gode-link), router.push and router.replace, and the browser's back
// and forward, ask the server for the page and put it in place of the one
// shown, as refresh does. The client components of the layouts the pages
// share keep their state; those of the page are made anew (see keyOf). A
// plain <a> loads the page, as in Next.js.
let navSeq = 0, shown = location.pathname + location.search;
// The headers of the request for a page: X-Gonext-From says the page shown,
// for the intercepting routes, as Next.js's Next-Url.
function pageHeaders(from) {
  const h = { "X-Gonext-Refresh": "1" };
  if (from) h["X-Gonext-From"] = from;
  return h;
}
function fromOf(state) { return state && state.from || ""; }
// The page under what is shown: an intercepting route's is the one it is
// over, as Next.js's nextUrl.
function under() { return fromOf(history.state) || shown; }
async function navigate(url, opts) {
  const u = new URL(url, location.href), seq = ++navSeq, from = under();
  // The page's loading state (its loading.tsx), prefetched or asked for
  // now, shows until the page comes, as in Next.js.
  let arrived = false, painted = false;
  loadingOf(u.href).then(function (shell) {
    if (shell == null || arrived || seq !== navSeq) return;
    painted = true;
    show(u.href, shell, opts);
  });
  let res, html;
  try {
    res = await fetch(u.href, { headers: pageHeaders(from) });
    arrived = true;
    if (seq !== navSeq) return;
    if (res.headers.get("X-Gonext-Reload") || !(res.headers.get("content-type") || "").startsWith("text/html")) {
      // Not a page (a route handler, a file): the browser loads it.
      location.assign(res.redirected ? res.url : u.href);
      return;
    }
    html = await res.text();
  } catch (e) {
    location.assign(u.href);
    return;
  }
  if (seq !== navSeq) return;
  const href = res.redirected ? res.url : u.href;
  // Shown by an intercepting route, over the page it came from.
  const over = res.headers.get("X-Gonext-Intercepted") || "";
  if (!painted) { show(href, html, Object.assign({}, opts, { from: over })); return; }
  // In place of the loading state, at the history entry it made.
  history.replaceState(Object.assign({}, history.state, { from: over || undefined }), "", href);
  shown = location.pathname + location.search;
  render(html, true);
}
globalThis.__godeNavigate = navigate;

// Prefetch, as Next.js's Link: the loading state of the page a Link goes
// to, when the Link shows or the pointer is on it, kept for 5 minutes (a
// page without a loading.tsx has none: the server answers 204). The page
// itself, dynamic, is asked for on the click.
const loadings = new Map();
function loadingOf(href) {
  // By the page shown too: an intercepting route has none.
  const u = new URL(href, location.href), from = under(), key = from + " " + u.pathname + u.search;
  const had = loadings.get(key);
  if (had && Date.now() - had.at < 300000) return had.p;
  const p = fetch(u.href, { headers: Object.assign(pageHeaders(from), { "X-Gonext-Loading": "1" }) }).then(function (res) {
    const page = res.status === 200 && !res.redirected && (res.headers.get("content-type") || "").startsWith("text/html");
    return page ? res.text() : null;
  }).catch(function () { return null; });
  loadings.set(key, { at: Date.now(), p: p });
  return p;
}
globalThis.__godePrefetch = loadingOf;
function prefetchable(a) {
  if (!a || !a.hasAttribute("data-gode-link") || a.getAttribute("data-gode-link").split(/\s+/).includes("noprefetch")) return false;
  if (a.target && a.target !== "_self" || a.hasAttribute("download")) return false;
  const u = new URL(a.href, location.href);
  return u.origin === location.origin && !(u.pathname === location.pathname && u.search === location.search);
}
const seen = typeof IntersectionObserver === "function" ? new IntersectionObserver(function (entries) {
  for (const e of entries) {
    if (!e.isIntersecting) continue;
    seen.unobserve(e.target);
    if (prefetchable(e.target)) loadingOf(e.target.href);
  }
}) : null;
function watchLinks() {
  if (!seen) return;
  for (const a of document.querySelectorAll("a[data-gode-link]")) if (!a.__godeSeen) { a.__godeSeen = true; seen.observe(a); }
}
function onPointer(e) {
  const a = e.target.closest && e.target.closest("a[data-gode-link]");
  if (prefetchable(a)) loadingOf(a.href);
}
if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", watchLinks); else watchLinks();
document.addEventListener("pointerenter", onPointer, true);
document.addEventListener("touchstart", onPointer, { capture: true, passive: true });
// show puts page html, of href, in place of the one shown; opts.pop for
// the browser's back or forward, to the scroll position opts.y.
function show(href, html, opts) {
  if (!opts.pop) {
    saveScroll();
    const state = opts.from ? { gode: 1, from: opts.from } : { gode: 1 };
    if (opts.replace) history.replaceState(state, "", href);
    else history.pushState(state, "", href);
  }
  shown = location.pathname + location.search;
  render(html, true);
  if (opts.pop) scrollTo(0, opts.y || 0);
  else if (opts.scroll !== false) {
    const target = location.hash && document.getElementById(decodeURIComponent(location.hash.slice(1)));
    if (target) target.scrollIntoView(); else scrollTo(0, 0);
  }
}
globalThis.__godeShow = show;
// render puts page html in place of the one shown. On a navigation, the
// client components kept render again: they may read the URL.
let navigating = false;
function render(html, nav) {
  const doc = new DOMParser().parseFromString(html, "text/html");
  for (const s of doc.body.querySelectorAll("script")) if (!s.closest("gode-island")) s.remove();
  const r = doc.querySelector("gode-island[data-r]");
  globalThis.__godeParams = r ? JSON.parse(r.dataset.r) : null;
  document.title = doc.title;
  syncHead(doc);
  syncAttrs(document.body, doc.body);
  navigating = nav;
  try {
    morphChildren(document.body, doc.body);
  } finally {
    navigating = false;
  }
  hydrate();
  watchLinks();
}
// syncHead puts the metadata of the new page in the head, and its
// stylesheets not there yet.
function syncHead(doc) {
  const meta = 'meta[name]:not([name="viewport"]), meta[property], link[rel="canonical"]';
  for (const m of document.head.querySelectorAll(meta)) m.remove();
  for (const m of doc.head.querySelectorAll(meta)) document.head.appendChild(document.importNode(m, true));
  const have = new Set(Array.from(document.head.querySelectorAll('link[rel="stylesheet"]'), (l) => l.getAttribute("href")));
  for (const l of doc.head.querySelectorAll('link[rel="stylesheet"]')) if (!have.has(l.getAttribute("href"))) document.head.appendChild(document.importNode(l, true));
}
let scrollTimer = 0;
function saveScroll() {
  clearTimeout(scrollTimer);
  history.replaceState(Object.assign({}, history.state, { gode: 1, y: scrollY }), "");
}
if ("scrollRestoration" in history) history.scrollRestoration = "manual";
history.replaceState(Object.assign({}, history.state, { gode: 1 }), "");
addEventListener("scroll", function () {
  clearTimeout(scrollTimer);
  scrollTimer = setTimeout(saveScroll, 150);
}, { passive: true });
addEventListener("popstate", function (e) {
  // Only the hash changed: the browser's.
  if (location.pathname + location.search === shown) return;
  const y = e.state && e.state.y;
  navSeq++;
  const seq = navSeq;
  fetch(location.href, { headers: pageHeaders(fromOf(e.state)) }).then(async function (res) {
    if (seq !== navSeq) return;
    if (res.headers.get("X-Gonext-Reload")) { location.reload(); return; }
    const html = await res.text();
    if (seq === navSeq) show(location.href, html, { pop: true, y: y });
  }).catch(function () { location.reload(); });
});
document.addEventListener("click", function (e) {
  if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
  const a = e.target.closest && e.target.closest("a[data-gode-link]");
  if (!a || a.target && a.target !== "_self" || a.hasAttribute("download")) return;
  const u = new URL(a.href, location.href);
  if (u.origin !== location.origin) return;
  // A hash of this page: the browser's.
  if (u.hash && u.pathname === location.pathname && u.search === location.search) return;
  e.preventDefault();
  const mode = a.getAttribute("data-gode-link").split(/\s+/);
  navigate(u.href, { replace: mode.includes("replace"), scroll: !mode.includes("noscroll") });
});
// A form posting to a server action, as a server component writes it,
// posts without loading the page, as Next.js's: the browser then shows
// the page the action redirected to, or this one again.
document.addEventListener("submit", function (e) {
  if (e.defaultPrevented) return;
  const f = e.target, by = e.submitter;
  const action = by && by.getAttribute("formaction") || f.getAttribute("action") || "";
  if (!action.startsWith("/_gonext/action/") || f.method !== "post" || f.target && f.target !== "_self") return;
  e.preventDefault();
  let body;
  try { body = new FormData(f, by); } catch (err) { body = new FormData(f); }
  const seq = ++navSeq;
  fetch(action, { method: "POST", body: body, headers: { "X-Gonext-Refresh": "1" } }).then(async function (res) {
    if (seq !== navSeq) return;
    if (res.headers.get("X-Gonext-Reload")) { location.assign(res.url); return; }
    const html = await res.text();
    if (seq !== navSeq) return;
    if (res.redirected && !samePage(res.url)) show(res.url, html, {});
    else refresh(html);
  }).catch(function () { f.submit(); });
});
// keyOf matches the nodes of the page and of its new render: an island
// by its component and the segment it is of (the layout or the page that
// rendered it), an element by its id.
function keyOf(n) {
  if (n.nodeType !== 1) return "";
  if (n.nodeName === "GODE-ISLAND") return "island:" + n.dataset.c + ":" + (n.dataset.k || "");
  return n.id ? "#" + n.id : "";
}
function syncAttrs(old, nu) {
  for (const a of Array.from(old.attributes)) if (!nu.hasAttribute(a.name)) old.removeAttribute(a.name);
  for (const a of Array.from(nu.attributes)) if (old.getAttribute(a.name) !== a.value) old.setAttribute(a.name, a.value);
}
function morph(old, nu) {
  if (old.nodeType !== 1) {
    if (old.nodeValue !== nu.nodeValue) old.nodeValue = nu.nodeValue;
    return;
  }
  if (old.nodeName === "GODE-ISLAND") {
    // React's: new props, if any, rendered by its root.
    if (navigating || old.dataset.p !== nu.dataset.p || old.dataset.s !== nu.dataset.s) {
      syncAttrs(old, nu);
      old.__gode.render(createElement(comps[+old.dataset.c], props(old.dataset.p, old.dataset.s)));
    }
    return;
  }
  syncAttrs(old, nu);
  morphChildren(old, nu);
}
function morphChildren(old, nu) {
  // At the body, only what the server gave is the page's.
  const was = Array.from(old.childNodes).filter((o) => old !== document.body || served.has(o)), used = new Set();
  let j = 0;
  const out = [];
  for (const n of Array.from(nu.childNodes)) {
    const key = keyOf(n);
    let match = null;
    if (key) {
      match = was.find((o) => !used.has(o) && keyOf(o) === key) || null;
    } else {
      while (j < was.length && (used.has(was[j]) || keyOf(was[j]))) j++;
      if (j < was.length && was[j].nodeType === n.nodeType && was[j].nodeName === n.nodeName) match = was[j++];
    }
    if (match) {
      used.add(match);
      morph(match, n);
      out.push(match);
    } else {
      const fresh = document.importNode(n, true);
      if (old === document.body) served.add(fresh);
      out.push(fresh);
    }
  }
  for (const o of was) {
    if (used.has(o)) continue;
    if (o.nodeType === 1) for (const el of [o, ...o.querySelectorAll("gode-island")]) if (el.__gode && el.__gode.unmount) el.__gode.unmount();
    o.remove();
  }
  out.forEach((n, i) => {
    if (old.childNodes[i] !== n) old.insertBefore(n, old.childNodes[i] || null);
  });
}
`
	build := func(entry string, browser bool) ([]byte, error) {
		opts := api.BuildOptions{
			AbsWorkingDir: resolveDir,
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
			Define:   clientDefines(),
			LogLevel: api.LogLevelSilent,
			Write:    false,
			Plugins:  []api.Plugin{nextPlugin, actionsPlugin(actions)},
		}
		if options.SourceDir != nil {
			opts.Plugins = append(opts.Plugins, sourcesPlugin(options.SourceDir))
		}
		if browser {
			opts.Target = api.ES2020
			opts.MinifySyntax, opts.MinifyWhitespace, opts.MinifyIdentifiers = true, true, true
		} else {
			opts.Target = api.ES2017
			// goja spreads and rests objects itself ({...a}, {a, ...rest}),
			// as Node does, and much faster than the functions esbuild
			// writes for them for ES2017, which a page's render of React
			// components spent a fifth of its time in.
			opts.Supported = map[string]bool{"object-rest-spread": true}
			// Drop esbuild source labels containing the temporary worker directory.
			opts.MinifySyntax, opts.MinifyWhitespace = true, true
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
	ssr = joinedRenderToString(ssr)
	if browser, err = build(browserEntry, true); err != nil {
		return nil, nil, err
	}
	return ssr, browser, nil
}

// stringPush is React's renderToString writing its HTML: each chunk
// added to the result, result += chunk.
var stringPush = regexp.MustCompile(`startFlowing\((\w+),\{push:function\((\w+)\)\{return (\w+)!==null&&\((\w+)\+=(\w+)\),!0\}`)

// joinedRenderToString makes React's renderToString, in the bundle the
// server renders client components with, keep its chunks in an array it
// joins at the end, rather than add each to the string: V8 adds strings
// in constant time, but goja copies the string each time, so that the
// HTML of a page of a few dozen kilobytes, of thousands of chunks, made
// hundreds of megabytes to collect. A bundle of a React that writes it
// otherwise is left as it is.
func joinedRenderToString(ssr []byte) []byte {
	src := string(ssr)
	m := stringPush.FindStringSubmatchIndex(src)
	if m == nil {
		return ssr
	}
	request, chunk, nonNull, result, added := src[m[2]:m[3]], src[m[4]:m[5]], src[m[6]:m[7]], src[m[8]:m[9]], src[m[10]:m[11]]
	if chunk != nonNull || chunk != added {
		return ssr
	}
	ret := "return " + result + "}"
	at := strings.Index(src[m[1]:], ret)
	if at < 0 || at > 400 {
		return ssr
	}
	at += m[1]
	push := "(" + result + "=[]),startFlowing(" + request + ",{push:function(" + chunk + "){return " + chunk + "!==null&&" + result + ".push(" + chunk + "),!0}"
	return []byte(src[:m[0]] + push + src[m[1]:at] + "return " + result + ".join(\"\")}" + src[at+len(ret):])
}

func explainClient(e api.Message) string {
	if strings.Contains(e.Text, `"react`) && strings.Contains(e.Text, "Could not resolve") {
		return "  client components need React: npm install react react-dom (" + e.Text + ")"
	}
	if strings.Contains(e.Text, "No matching export") && strings.Contains(e.Text, "next/") {
		return "  " + e.Text + ": client components get Link from next/link, and useRouter, usePathname, useSearchParams and useParams from next/navigation"
	}
	return explain(e)
}
