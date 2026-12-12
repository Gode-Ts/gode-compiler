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
const GonextFile = "gode_gonext_app.tsx"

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
	kind string // page, layout, not-found, route
	dir  string // its folder under app/, slash-separated, "" for the root
}

// prepareGonext renames the names of the app's convention files, drops the
// files gonext does not use (error, loading, ... which run in the
// browser), reads the stylesheets the program imports, and returns the
// file of wrapper functions and the routes.
func prepareGonext(files []*syntax.File, app string) ([]*syntax.File, *syntax.File, []gen.GonextRoute, map[string]string, diagnostics.List) {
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
			rel, _ := filepath.Rel(filepath.Dir(app), path)
			routes = append(routes, gen.GonextRoute{Kind: "css", Path: filepath.ToSlash(rel), CSS: string(css)})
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
		private := false
		for _, seg := range strings.Split(dir, "/") {
			// _folders are private: not routes. @slots are parallel
			// routes, which gonext does not support yet.
			if strings.HasPrefix(seg, "_") || strings.HasPrefix(seg, "@") {
				private = true
			}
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
		case base == "error" || base == "global-error" || base == "template" || base == "default":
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
	// layoutsOf lists the layouts around a page in dir, outermost first,
	// each folder's loading boundary inside its layout.
	layoutsOf := func(dir string, loading bool) []string {
		var out []string
		segs := []string{""}
		if dir != "" {
			parts := strings.Split(dir, "/")
			for i := range parts {
				segs = append(segs, strings.Join(parts[:i+1], "/"))
			}
		}
		for _, d := range segs {
			if layouts[d] {
				out = append(out, layoutID(d))
			}
			if loading && loadings[d] {
				out = append(out, loadingID(d))
			}
		}
		return out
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
		w := fmt.Sprintf("__gonext%s%d", map[string]string{"page": "Page", "layout": "Layout", "not-found": "NotFound", "loading": "Loading"}[sf.kind], n)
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
			routes = append(routes, gen.GonextRoute{Kind: "page", Path: route, Layouts: layoutsOf(sf.dir, true), Func: w, Meta: meta})
		case "layout":
			routes = append(routes, gen.GonextRoute{Kind: "layout", Path: layoutID(sf.dir), Func: w, Meta: meta})
		case "loading":
			routes = append(routes, gen.GonextRoute{Kind: "loading", Path: loadingID(sf.dir), Func: w})
		case "not-found":
			if sf.dir == "" {
				routes = append(routes, gen.GonextRoute{Kind: "notfound", Layouts: layoutsOf("", false), Func: w, Meta: meta})
			}
		}
	}
	hasNotFound := false
	for _, r := range routes {
		hasNotFound = hasNotFound || r.Kind == "notfound"
	}
	if !hasNotFound {
		routes = append(routes, gen.GonextRoute{Kind: "notfound", Layouts: layoutsOf("", false)})
	}
	// The server actions, called with the form's data and the arguments
	// bound to them.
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
	add := func(n string) {
		if n != "" {
			names[n] = n + suffix
		}
	}
	for _, fd := range f.Funcs {
		add(fd.Name)
	}
	for _, td := range f.Types {
		add(td.Name)
	}
	for _, cd := range f.Classes {
		add(cd.Name)
	}
	for _, ed := range f.Enums {
		add(ed.Name)
	}
	for _, s := range f.Stmts {
		if v, ok := s.(*syntax.VarStmt); ok {
			add(v.Name)
			for _, n := range v.Names {
				add(n)
			}
		}
	}
	re := func(s *string) {
		if n, ok := names[*s]; ok {
			*s = n
		}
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
				if n.Kind == syntax.TypeName {
					re(&n.Name)
				}
			case *syntax.FuncDecl:
				re(&n.Name)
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
				re(&n.Tag)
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
	f.DefaultExport = names[f.DefaultExport]
	return names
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
