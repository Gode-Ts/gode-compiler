package compiler

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"unicode"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/diagnostics"
	"github.com/Gode-Ts/gode-compiler/internal/gen"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// A Next.js app's files under app/ follow its conventions: page, layout,
// not-found and route files, in folders that make the routes. Each such
// file's names are its own, so the compiler renames them apart (all the
// files of a program share their names), writes a function that renders
// each one from the request's handle, and lists them for
// BuildGonextApp.

// GonextFile is the file the compiler writes the app's functions in.
const GonextFile = check.GonextAppFile

// appDir returns the app/ folder of the program in srcDir, "" when there
// is none.
func appDir(srcDir string) string {
	for _, dir := range []string{filepath.Join(srcDir, "app"), filepath.Join(srcDir, "src", "app")} {
		if st, err := os.Stat(dir); err == nil && st.IsDir() && hasConventionFile(dir) {
			return dir
		}
	}
	return ""
}

// hasConventionFile reports whether dir holds a page or a layout of
// Next.js, somewhere under it.
func hasConventionFile(dir string) bool {
	found := false
	filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || found {
			return filepath.SkipAll
		}
		switch d.Name() {
		case "page.tsx", "page.ts", "layout.tsx", "route.ts":
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

var routeMethods = []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}

// appFile is a file of app/ that Next.js gives a meaning by its name.
type appFile struct {
	file *syntax.File
	kind string // page, layout, not-found, route, loading, default, slot, slot-default, intercept
	dir  string // its folder under app/, slash-separated, "" for the root
	// In a parallel route (an @slot folder): the folder of the layout it
	// is a slot of, its name, and its folder inside the slot.
	owner, slot, inner string
}

// A slot page, default or intercept carries the segments of its actual
// file, even when another branch supplies the URL.
type slotPage struct {
	render  string
	layouts []string
}

// Route groups contribute layouts but no URL segments when matching
// pages across parallel branches.
func slotRoutePath(dir string) string {
	if !strings.Contains(dir, "(") {
		return dir
	}
	var parts []string
	for _, part := range strings.Split(dir, "/") {
		if !strings.HasPrefix(part, "(") || !strings.HasSuffix(part, ")") {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, "/")
}

// interceptTarget is the route an intercepting folder in a slot of the
// layout in owner intercepts: (.)photo/[id] in inner is owner's
// photo/[id], (..) one segment up, (...) from the root. Route groups and
// slots are no segments. ok is false when inner intercepts nothing.
func interceptTarget(owner, inner string) (string, bool) {
	var base []string
	for _, s := range strings.Split(owner, "/") {
		if s != "" && !(strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")")) {
			base = append(base, s)
		}
	}
	segs := strings.Split(inner, "/")
	for i, s := range segs {
		up, marked := 0, false
		switch {
		case strings.HasPrefix(s, "(...)"):
			base, s, marked = nil, s[5:], true
		case strings.HasPrefix(s, "(.)"):
			s, marked = s[3:], true
		default:
			for strings.HasPrefix(s, "(..)") {
				s, up, marked = s[4:], up+1, true
			}
		}
		if !marked {
			if !(strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")")) {
				base = append(base, s)
			}
			continue
		}
		if up > len(base) {
			up = len(base)
		}
		route := append(append([]string{}, base[:len(base)-up]...), s)
		route = append(route, segs[i+1:]...)
		return "/" + strings.Join(route, "/"), true
	}
	return "", false
}

// prepareGonext renames the names of the app's convention files, drops the
// files gonext does not use (error, loading, ... which run in the
// browser), reads the stylesheets the program imports, and returns the
// file of wrapper functions and the routes.
//
// compileCSS is the CSS of a stylesheet as the browser gets it, from its
// source: Tailwind CSS's compiled.
func prepareGonext(files []*syntax.File, app string, compileCSS func(path, css string) (string, error)) ([]*syntax.File, *syntax.File, []gen.GonextRoute, map[string]string, diagnostics.List) {
	var diags diagnostics.List
	original := map[string]string{} // the renamed names, to the ones written
	var kept []*syntax.File
	var special []*appFile
	var routes []gen.GonextRoute
	cssSeen := map[string]bool{}
	for _, f := range files {
		// import "./globals.css": a stylesheet every page links.
		var imports []*syntax.Import
		for _, imp := range f.Imports {
			if !strings.HasSuffix(imp.Source, ".css") {
				imports = append(imports, imp)
				continue
			}
			path := imp.Source
			if strings.HasPrefix(path, "@/") {
				path = filepath.Join(filepath.Dir(app), path[2:])
			} else {
				path = filepath.Join(filepath.Dir(f.Path), path)
			}
			if cssSeen[path] {
				continue
			}
			cssSeen[path] = true
			css, err := os.ReadFile(path)
			if err != nil {
				diags = append(diags, diagnostics.Errorf(f.Path, diagnostics.Position{Line: imp.Pos.Line, Column: imp.Pos.Col}, "GODE_BIND_003", "reading the stylesheet %s: %v", imp.Source, err))
				continue
			}
			out := string(css)
			if compileCSS != nil {
				if out, err = compileCSS(path, out); err != nil {
					diags = append(diags, diagnostics.Errorf(f.Path, diagnostics.Position{Line: imp.Pos.Line, Column: imp.Pos.Col}, "GODE_BIND_003", "compiling the stylesheet %s: %v", imp.Source, err))
					continue
				}
			}
			rel, _ := filepath.Rel(filepath.Dir(app), path)
			routes = append(routes, gen.GonextRoute{Kind: "css", Path: filepath.ToSlash(rel), CSS: out})
		}
		f.Imports = imports

		if filepath.Dir(f.Path) == filepath.Dir(app) {
			// middleware.ts (proxy.ts in Next.js 16), next to app/.
			if b := strings.TrimSuffix(filepath.Base(f.Path), filepath.Ext(f.Path)); b == "middleware" || b == "proxy" {
				special = append(special, &appFile{file: f, kind: "middleware"})
				kept = append(kept, f)
				continue
			}
		}
		rel, err := filepath.Rel(app, f.Path)
		if err != nil || strings.HasPrefix(rel, "..") {
			kept = append(kept, f)
			continue
		}
		rel = filepath.ToSlash(rel)
		dir, base := filepath.Dir(rel), strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel))
		if dir == "." {
			dir = ""
		}
		private, slotAt := false, -1
		segs := strings.Split(dir, "/")
		for i, seg := range segs {
			// _folders are private: not routes. @slots are parallel
			// routes: props of the layout above them.
			if strings.HasPrefix(seg, "_") {
				private = true
			}
			if strings.HasPrefix(seg, "@") && slotAt < 0 {
				slotAt = i
			}
		}
		if !private && slotAt >= 0 {
			af := &appFile{file: f, dir: dir, owner: strings.Join(segs[:slotAt], "/"), slot: segs[slotAt][1:], inner: strings.Join(segs[slotAt+1:], "/")}
			kept = append(kept, f)
			pos := diagnostics.Position{Line: 1, Column: 1}
			switch {
			case strings.Contains("/"+af.inner, "/@"):
				diags = append(diags, diagnostics.Errorf(f.Path, pos, "GODE_SUBSET_001", "a parallel route inside another (%s) is not supported yet", dir))
			case base == "page":
				af.kind = "slot"
				if _, ok := interceptTarget(af.owner, af.inner); ok {
					af.kind = "intercept"
				}
				special = append(special, af)
			case base == "default" && af.inner == "":
				af.kind = "slot-default"
				special = append(special, af)
			case (base == "layout" || base == "loading") && filepath.Ext(rel) == ".tsx":
				af.kind = base
				special = append(special, af)
			case base == "layout" || base == "loading" || base == "route" || base == "not-found":
				diags = append(diags, diagnostics.Errorf(f.Path, pos, "GODE_SUBSET_001", "a %s inside a parallel route (@%s) is not supported yet", filepath.Base(rel), af.slot))
			}
			continue
		}
		switch {
		case private:
			kept = append(kept, f)
		case base == "page" || base == "layout" || base == "not-found" || base == "route":
			special = append(special, &appFile{file: f, kind: base, dir: dir})
			kept = append(kept, f)
		case base == "loading":
			// A Suspense boundary around the folder's page and nested
			// layouts, streamed.
			special = append(special, &appFile{file: f, kind: base, dir: dir})
			kept = append(kept, f)
		case base == "default":
			// What a layout shows in its children when only a parallel
			// route matches the URL.
			special = append(special, &appFile{file: f, kind: base, dir: dir})
			kept = append(kept, f)
		case base == "error" || base == "global-error" || base == "template":
			// Client components and streaming fallbacks: a page renders
			// whole on the server, and an error is the runtime's.
		default:
			kept = append(kept, f)
		}
	}
	// Deeper folders after their parents; then by name, for the same
	// output each time.
	sort.SliceStable(special, func(i, j int) bool {
		if special[i].dir != special[j].dir {
			return special[i].dir < special[j].dir
		}
		return special[i].kind < special[j].kind
	})

	used := map[string]bool{}
	layouts := map[string]bool{}
	loadings := map[string]bool{}
	for _, sf := range special {
		switch sf.kind {
		case "layout":
			layouts[sf.dir] = true
		case "loading":
			loadings[sf.dir] = true
		}
	}
	// A branch starts at app/ or @slot/. Each segment's loading
	// boundary wraps its descendants, inside its own layout.
	layoutsOf := func(root, inner string, loading bool) []string {
		var out []string
		d := root
		for {
			if layouts[d] {
				out = append(out, layoutID(d))
			}
			if loading && loadings[d] {
				out = append(out, loadingID(d))
			}
			if inner == "" {
				break
			}
			var segment string
			segment, inner, _ = strings.Cut(inner, "/")
			d = filepath.ToSlash(filepath.Join(d, segment))
		}
		return out
	}
	// The parallel routes: by the folder of their layout, by name, the
	// render of each of their pages, by folder inside the slot.
	slotPages := map[string]map[string]map[string]slotPage{}
	slotDefaults := map[string]map[string]slotPage{}
	childDefaults := map[string]string{}
	var intercepts []gen.GonextRoute
	slotNames := map[string][]string{}
	for _, sf := range special {
		if sf.slot == "" {
			continue
		}
		if !layouts[sf.owner] {
			diags = append(diags, diagnostics.Errorf(sf.file.Path, diagnostics.Position{Line: 1, Column: 1}, "GODE_BIND_003", "the parallel route @%s needs a layout.tsx in %s, which it is a prop of", sf.slot, "app/"+sf.owner))
			continue
		}
		if !contains(slotNames[sf.owner], sf.slot) {
			slotNames[sf.owner] = append(slotNames[sf.owner], sf.slot)
			sort.Strings(slotNames[sf.owner])
		}
	}
	var src strings.Builder
	src.WriteString("// The functions that render the files of src/app, written by gode.\n")
	n := 0
	for _, sf := range special {
		n++
		suffix := "_" + routeIdent(sf.dir, sf.kind, used)
		names := renameFile(sf.file, suffix)
		for old, renamed := range names {
			original[renamed] = old
		}
		pos := func() diagnostics.Position { return diagnostics.Position{Line: 1, Column: 1} }
		route := "/" + sf.dir
		switch sf.kind {
		case "route":
			found := false
			for _, m := range routeMethods {
				fd := funcNamed(sf.file, names[m])
				if fd == nil || names[m] == "" || !fd.Exported {
					// export const GET = async (request) => ..., or
					// export const { GET, POST } = handlers.
					v := exportedVar(sf.file, names[m])
					if v == nil || names[m] == "" {
						continue
					}
					found = true
					w := fmt.Sprintf("__gonextRoute%d_%s", n, m)
					args := []string{"NextRequest.gonextOfNext(h)", "__gonextProps(h)"}
					if a, ok := v.Value.(*syntax.ArrowFunc); ok {
						args = args[:min(len(a.Params), 2)]
					}
					// Another handler, as a package's, gets (request,
					// context), as Next.js calls it; one that takes fewer
					// leaves the rest.
					fmt.Fprintf(&src, "export async function %s(h: number): Promise<void> {\n  const res = await %s(%s)\n  res.gonextSend(h)\n}\n", w, v.Name, strings.Join(args, ", "))
					routes = append(routes, gen.GonextRoute{Kind: "route", Method: m, Path: route, Func: w})
					continue
				}
				found = true
				w := fmt.Sprintf("__gonextRoute%d_%s", n, m)
				args := []string{}
				if len(fd.Params) >= 1 {
					args = append(args, "NextRequest.gonextOfNext(h)")
				}
				if len(fd.Params) >= 2 {
					args = append(args, "__gonextProps(h)")
				}
				fmt.Fprintf(&src, "export async function %s(h: number): Promise<void> {\n  const res = %s%s(%s)\n  res.gonextSend(h)\n}\n", w, awaitIf(fd), fd.Name, strings.Join(args, ", "))
				routes = append(routes, gen.GonextRoute{Kind: "route", Method: m, Path: route, Func: w})
			}
			if !found {
				diags = append(diags, diagnostics.Errorf(sf.file.Path, pos(), "GODE_BIND_003", "a route.ts exports functions named for HTTP methods, as export async function GET(request: Request)"))
			}
			continue
		case "middleware":
			fd := funcNamed(sf.file, names["middleware"])
			if fd == nil {
				fd = funcNamed(sf.file, names["proxy"])
			}
			if fd == nil {
				fd = funcNamed(sf.file, sf.file.DefaultExport)
			}
			if fd == nil {
				diags = append(diags, diagnostics.Errorf(sf.file.Path, pos(), "GODE_BIND_003", "a middleware.ts exports its function, as export function middleware(request: NextRequest)"))
				continue
			}
			matchers, d := matchersOf(sf.file, names["config"])
			diags = append(diags, d...)
			w := fmt.Sprintf("__gonextMiddleware%d", n)
			arg := ""
			if len(fd.Params) > 0 {
				arg = "NextRequest.gonextOfNext(h)"
			}
			if returnsValue(fd) {
				fmt.Fprintf(&src, "export async function %s(h: number): Promise<void> {\n  const res = %s%s(%s)\n  if (res) {\n    res.gonextSend(h)\n  }\n}\n", w, awaitIf(fd), fd.Name, arg)
			} else {
				fmt.Fprintf(&src, "export async function %s(h: number): Promise<void> {\n  %s%s(%s)\n}\n", w, awaitIf(fd), fd.Name, arg)
			}
			routes = append(routes, gen.GonextRoute{Kind: "middleware", Func: w, Matchers: matchers})
			continue
		}
		fd := funcNamed(sf.file, sf.file.DefaultExport)
		if fd == nil {
			diags = append(diags, diagnostics.Errorf(sf.file.Path, pos(), "GODE_BIND_003", "a %s exports its component as export default function", sf.kind))
			continue
		}
		props := ""
		if len(fd.Params) > 0 {
			props = "__gonextProps(h)"
		}
		w := fmt.Sprintf("__gonext%s%d", map[string]string{"page": "Page", "layout": "Layout", "not-found": "NotFound", "loading": "Loading", "default": "Default", "slot": "Slot", "slot-default": "SlotDefault", "intercept": "Intercept"}[sf.kind], n)
		switch sf.kind {
		case "default", "slot", "slot-default", "intercept":
			fmt.Fprintf(&src, "export async function %s(h: number): Promise<React.ReactNode> {\n  return %s%s(%s)\n}\n", w, awaitIf(fd), fd.Name, props)
			if sf.kind == "default" {
				childDefaults[sf.dir] = w
				continue
			}
			root := filepath.ToSlash(filepath.Join(sf.owner, "@"+sf.slot))
			leaf := slotPage{render: w, layouts: layoutsOf(root, sf.inner, true)}
			switch sf.kind {
			case "slot":
				if slotPages[sf.owner] == nil {
					slotPages[sf.owner] = map[string]map[string]slotPage{}
				}
				if slotPages[sf.owner][sf.slot] == nil {
					slotPages[sf.owner][sf.slot] = map[string]slotPage{}
				}
				matches := slotPages[sf.owner][sf.slot]
				path := slotRoutePath(sf.inner)
				if _, exists := matches[path]; exists {
					diags = append(diags, diagnostics.Errorf(sf.file.Path, pos(), "GODE_BIND_003", "two pages in @%s match the same route /%s", sf.slot, path))
				}
				matches[path] = leaf
			case "slot-default":
				if slotDefaults[sf.owner] == nil {
					slotDefaults[sf.owner] = map[string]slotPage{}
				}
				slotDefaults[sf.owner][sf.slot] = leaf
			case "intercept":
				target, _ := interceptTarget(sf.owner, sf.inner)
				intercepts = append(intercepts, gen.GonextRoute{Kind: "intercept", Path: target, Layout: layoutID(sf.owner), Name: sf.slot, Func: w, Layouts: leaf.layouts})
			}
			continue
		}
		fmt.Fprintf(&src, "export async function %s(h: number): Promise<React.ReactNode> {\n  return %s%s(%s)\n}\n", w, awaitIf(fd), fd.Name, props)
		meta := ""
		if m := names["metadata"]; m != "" && varNamed(sf.file, m) {
			meta = w + "Meta"
			fmt.Fprintf(&src, "export async function %s(h: number): Promise<string> {\n  return JSON.stringify(%s)\n}\n", meta, m)
		} else if g := funcNamed(sf.file, names["generateMetadata"]); g != nil {
			meta = w + "Meta"
			arg := ""
			if len(g.Params) > 0 {
				arg = "__gonextProps(h)"
			}
			fmt.Fprintf(&src, "export async function %s(h: number): Promise<string> {\n  return JSON.stringify(%s%s(%s))\n}\n", meta, awaitIf(g), g.Name, arg)
		}
		switch sf.kind {
		case "page":
			routes = append(routes, gen.GonextRoute{Kind: "page", Path: route, Layouts: layoutsOf("", sf.dir, true), Func: w, Meta: meta})
		case "layout":
			routes = append(routes, gen.GonextRoute{Kind: "layout", Path: layoutID(sf.dir), Func: w, Meta: meta})
		case "loading":
			routes = append(routes, gen.GonextRoute{Kind: "loading", Path: loadingID(sf.dir), Func: w})
		case "not-found":
			if sf.dir == "" {
				routes = append(routes, gen.GonextRoute{Kind: "notfound", Layouts: layoutsOf("", "", false), Func: w, Meta: meta})
			}
		}
	}
	routes = append(routes, slotRoutes(routes, slotNames, slotPages, slotDefaults, childDefaults, layoutsOf)...)
	routes = append(routes, intercepts...)
	hasNotFound := false
	for _, r := range routes {
		hasNotFound = hasNotFound || r.Kind == "notfound"
	}
	if !hasNotFound {
		routes = append(routes, gen.GonextRoute{Kind: "notfound", Layouts: layoutsOf("", "", false)})
	}
	// The server actions, called with the form's data and the arguments
	// bound to them. A const of one, as createAction(...) makes, is
	// called with the arguments its type takes.
	for _, f := range kept {
		for _, s := range f.Stmts {
			if v, ok := s.(*syntax.VarStmt); ok && v.ServerAction {
				fmt.Fprintf(&src, "export async function __gonextAction_%s(h: number): Promise<void> {\n  const result = await __gonextCallAction(%s, h, FormData.gonextOf(h))\n  __gonextActionResult(h, JSON.stringify(result) ?? \"null\")\n}\n", v.Name, v.Name)
			}
		}
	}
	for _, f := range kept {
		for _, fd := range f.Funcs {
			if !fd.ServerAction {
				continue
			}
			var args []string
			for i, p := range fd.Params {
				if i == len(fd.Params)-1 && p.Type != nil && p.Type.Kind == syntax.TypeName && p.Type.Name == "FormData" {
					args = append(args, "FormData.gonextOf(h)")
					continue
				}
				args = append(args, fmt.Sprintf("__gonextArg(h, %d)", i))
			}
			if actionReturns(fd) {
				// What it returns goes to the browser, as JSON: the state
				// of useActionState.
				fmt.Fprintf(&src, "export async function __gonextAction_%s(h: number): Promise<void> {\n  const result = %s%s(%s)\n  __gonextActionResult(h, JSON.stringify(result) ?? \"null\")\n}\n", fd.Name, awaitIf(fd), fd.Name, strings.Join(args, ", "))
				continue
			}
			fmt.Fprintf(&src, "export async function __gonextAction_%s(h: number): Promise<void> {\n  %s%s(%s)\n}\n", fd.Name, awaitIf(fd), fd.Name, strings.Join(args, ", "))
		}
	}
	synth, d := syntax.Parse(filepath.Join(filepath.Dir(app), GonextFile), []byte(src.String()))
	if d.HasErrors() {
		panic(fmt.Sprintf("gonext: the app's functions do not parse: %v\n%s", d, src.String()))
	}
	return kept, synth, routes, original, diags
}

// slotRoutes registers the parallel routes: the slots of each layout; for
// each page (and each route only a slot has a page for, with the
// default.tsx of the folders above it as its children), what fills each
// slot of its layouts: the slot's page for the route, else its
// default.tsx, else nothing, a 404.
func slotRoutes(routes []gen.GonextRoute, slotNames map[string][]string, slotPages map[string]map[string]map[string]slotPage, slotDefaults map[string]map[string]slotPage, childDefaults map[string]string, layoutsOf func(string, string, bool) []string) []gen.GonextRoute {
	if len(slotNames) == 0 {
		return nil
	}
	var out []gen.GonextRoute
	owners := make([]string, 0, len(slotNames))
	for d := range slotNames {
		owners = append(owners, d)
	}
	sort.Strings(owners)
	for _, d := range owners {
		out = append(out, gen.GonextRoute{Kind: "slots", Path: layoutID(d), Names: slotNames[d]})
	}
	pages := map[string]bool{}
	var dirs []string
	for _, r := range routes {
		if r.Kind == "page" {
			dir := strings.TrimPrefix(r.Path, "/")
			pages[slotRoutePath(dir)] = true
			dirs = append(dirs, dir)
		}
	}
	for _, d := range owners {
		for _, byInner := range slotPages[d] {
			for inner := range byInner {
				dir := strings.Trim(d+"/"+inner, "/")
				url := slotRoutePath(dir)
				if !pages[url] {
					pages[url] = true
					dirs = append(dirs, dir)
					// No page of its own: the default.tsx of the nearest
					// folder above, or a 404.
					w := ""
					for up := dir; ; up = parentDir(up) {
						if cd, ok := childDefaults[up]; ok {
							w = cd
							break
						}
						if up == "" {
							break
						}
					}
					out = append(out, gen.GonextRoute{Kind: "page", Path: "/" + dir, Layouts: layoutsOf("", dir, true), Func: w})
				}
			}
		}
	}
	sort.Strings(dirs)
	for _, dir := range dirs {
		for _, d := range owners {
			rest, ok := within(dir, d)
			if !ok {
				continue
			}
			for _, name := range slotNames[d] {
				leaf, ok := slotPages[d][name][slotRoutePath(rest)]
				if !ok {
					leaf = slotDefaults[d][name]
				}
				out = append(out, gen.GonextRoute{Kind: "slot", Path: "/" + dir, Layout: layoutID(d), Name: name, Func: leaf.render, Layouts: leaf.layouts})
			}
		}
	}
	return out
}

func parentDir(dir string) string {
	if i := strings.LastIndex(dir, "/"); i >= 0 {
		return dir[:i]
	}
	return ""
}

// within is dir relative to d, when d is dir or a folder above it.
func within(dir, d string) (string, bool) {
	switch {
	case d == "":
		return dir, true
	case dir == d:
		return "", true
	case strings.HasPrefix(dir, d+"/"):
		return dir[len(d)+1:], true
	}
	return "", false
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// unrename writes the names diagnostics give as the program wrote them.
func unrename(diags diagnostics.List, original map[string]string) {
	if len(original) == 0 {
		return
	}
	pairs := make([]string, 0, 2*len(original))
	keys := make([]string, 0, len(original))
	for k := range original {
		keys = append(keys, k)
	}
	// Longer names first, so that one is not read as part of another.
	sort.Slice(keys, func(i, j int) bool { return len(keys[i]) > len(keys[j]) })
	for _, k := range keys {
		pairs = append(pairs, k, original[k])
	}
	r := strings.NewReplacer(pairs...)
	for i := range diags {
		diags[i].Message = r.Replace(diags[i].Message)
		diags[i].Hint = r.Replace(diags[i].Hint)
	}
}

func layoutID(dir string) string {
	if dir == "" {
		return "app/layout"
	}
	return "app/" + dir + "/layout"
}

// matchersOf reads config.matcher of a middleware: a string or an array of
// them, written as literals, as Next.js requires.
func matchersOf(f *syntax.File, config string) ([]string, diagnostics.List) {
	var v *syntax.VarStmt
	for _, st := range f.Stmts {
		if vs, ok := st.(*syntax.VarStmt); ok && config != "" && vs.Name == config {
			v = vs
		}
	}
	if v == nil {
		return nil, nil
	}
	bad := func(pos syntax.Pos) diagnostics.List {
		return diagnostics.List{diagnostics.Errorf(f.Path, diagnostics.Position{Line: pos.Line, Column: pos.Col}, "GODE_SUBSET_001", "config.matcher of a middleware is a string or an array of strings, written as literals")}
	}
	obj, ok := v.Value.(*syntax.ObjectLit)
	if !ok {
		return nil, bad(v.Pos)
	}
	for _, p := range obj.Props {
		if p.Key != "matcher" {
			continue
		}
		switch m := p.Value.(type) {
		case *syntax.StringLit:
			return []string{m.Value}, nil
		case *syntax.ArrayLit:
			var out []string
			for _, e := range m.Elems {
				s, ok := e.(*syntax.StringLit)
				if !ok {
					return nil, bad(p.Pos)
				}
				out = append(out, s.Value)
			}
			return out, nil
		default:
			return nil, bad(p.Pos)
		}
	}
	return nil, nil
}

// actionReturns reports whether the server action fd returns a value: its
// type says so, or, with none, a return of it does.
func actionReturns(fd *syntax.FuncDecl) bool {
	r := fd.Result
	if r == nil {
		return returnsValue(fd)
	}
	if r.Kind == syntax.TypeName && r.Name == "Promise" && len(r.Args) == 1 {
		r = r.Args[0]
	}
	return !(r.Kind == syntax.TypeName && (r.Name == "void" || r.Name == "undefined"))
}

// returnsValue reports whether fd returns a value somewhere.
func returnsValue(fd *syntax.FuncDecl) bool {
	found := false
	syntax.Walk(fd.Body, func(x any) bool {
		switch x := x.(type) {
		case *syntax.ArrowFunc:
			return false
		case *syntax.ReturnStmt:
			found = found || x.Value != nil
		}
		return !found
	})
	return found
}

// loadingID is the id of the loading boundary of the folder dir.
func loadingID(dir string) string {
	if dir == "" {
		return "app/loading"
	}
	return "app/" + dir + "/loading"
}

func awaitIf(fd *syntax.FuncDecl) string {
	if fd.Async {
		return "await "
	}
	return ""
}

// routeIdent spells a route's folder and kind as a name: tasks/[id] and
// page give Page_tasks_id.
func routeIdent(dir, kind string, used map[string]bool) string {
	var b strings.Builder
	for _, part := range strings.Split(kind, "-") {
		b.WriteString(strings.ToUpper(part[:1]) + part[1:])
	}
	if dir == "" {
		b.WriteString("_root")
	}
	for _, r := range dir {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		case r == '/':
			b.WriteByte('_')
		}
	}
	name := b.String()
	for i := 2; used[name]; i++ {
		name = fmt.Sprintf("%s%d", b.String(), i)
	}
	used[name] = true
	return name
}

func funcNamed(f *syntax.File, name string) *syntax.FuncDecl {
	if name == "" {
		return nil
	}
	for _, fd := range f.Funcs {
		if fd.Name == name {
			return fd
		}
	}
	return nil
}

// exportedVar is the top-level export const of the name, nil if there is
// none.
func exportedVar(f *syntax.File, name string) *syntax.VarStmt {
	if name == "" {
		return nil
	}
	for _, s := range f.Stmts {
		if v, ok := s.(*syntax.VarStmt); ok && v.Name == name && v.Exported {
			return v
		}
	}
	return nil
}

func varNamed(f *syntax.File, name string) bool {
	for _, s := range f.Stmts {
		if v, ok := s.(*syntax.VarStmt); ok && v.Name == name {
			return true
		}
	}
	return false
}

// renameFile gives every name the file declares at the top level the
// suffix, wherever the file uses it, and returns the new names by the old.
func renameFile(f *syntax.File, suffix string) map[string]string {
	names := map[string]string{}
	for n := range topNames(f) {
		names[n] = n + suffix
	}
	renameWith(f, names)
	return names
}

// renameWith writes each name of names, by the old, wherever f uses it:
// declarations, references, types (also typeof x), JSX tags.
func renameWith(f *syntax.File, names map[string]string) {
	re := func(s *string) {
		if n, ok := names[*s]; ok {
			*s = n
		}
	}
	// Table.Cell, a member component: Table is the name.
	reHead := func(s *string) {
		if head, rest, ok := strings.Cut(*s, "."); ok {
			if n, ok := names[head]; ok {
				*s = n + "." + rest
			}
			return
		}
		re(s)
	}
	seen := map[uintptr]bool{}
	var walk func(v reflect.Value)
	walk = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Interface:
			if !v.IsNil() {
				walk(v.Elem())
			}
		case reflect.Pointer:
			if v.IsNil() || seen[v.Pointer()] {
				return
			}
			seen[v.Pointer()] = true
			switch n := v.Interface().(type) {
			case *syntax.Ident:
				re(&n.Name)
			case *syntax.TypeExpr:
				switch n.Kind {
				case syntax.TypeName:
					re(&n.Name)
				case syntax.TypeQuery:
					// typeof Class.member: Class is the name.
					reHead(&n.Name)
				}
			case *syntax.Field:
				if n.Computed {
					// [metaKey]?: Meta, keyed by the const's symbol.
					re(&n.Name)
				}
			case *syntax.FuncDecl:
				reHead(&n.Name)
			case *syntax.Param:
				re(&n.Name)
			case *syntax.VarStmt:
				re(&n.Name)
				for i := range n.Names {
					re(&n.Names[i])
				}
			case *syntax.ForOfStmt:
				re(&n.Name)
				for i := range n.Names {
					re(&n.Names[i])
				}
			case *syntax.TryStmt:
				re(&n.CatchName)
			case *syntax.NewExpr:
				re(&n.Name)
			case *syntax.JSXElement:
				reHead(&n.Tag)
			case *syntax.TypeDecl:
				re(&n.Name)
			case *syntax.ClassDecl:
				re(&n.Name)
				re(&n.Extends)
			case *syntax.EnumDecl:
				re(&n.Name)
			}
			walk(v.Elem())
		case reflect.Struct:
			for i := 0; i < v.NumField(); i++ {
				if v.Type().Field(i).IsExported() {
					walk(v.Field(i))
				}
			}
		case reflect.Slice:
			for i := 0; i < v.Len(); i++ {
				walk(v.Index(i))
			}
		case reflect.Map:
			// Maps hold names, not nodes.
		}
	}
	walk(reflect.ValueOf(f))
	if n, ok := names[f.DefaultExport]; ok {
		f.DefaultExport = n
	}
}

// usesNext reports whether a file of the program imports a next module.
func usesNext(files []*syntax.File) bool {
	for _, f := range files {
		for _, imp := range f.Imports {
			if check.IsNextModule(imp.Source) {
				return true
			}
		}
	}
	return false
}
