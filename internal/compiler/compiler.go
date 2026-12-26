package compiler

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/config"
	"github.com/Gode-Ts/gode-compiler/internal/diagnostics"
	"github.com/Gode-Ts/gode-compiler/internal/dts"
	"github.com/Gode-Ts/gode-compiler/internal/gen"
	"github.com/Gode-Ts/gode-compiler/internal/goimport"
	"github.com/Gode-Ts/gode-compiler/internal/npm"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
	"github.com/Gode-Ts/gode-compiler/internal/tailwind"
)

type Result struct {
	Go          string
	Metadata    string
	Diagnostics diagnostics.List
	// NPMModules are the npm packages the program imports; the generated
	// Go embeds them bundled as gen.NPMBundle.
	NPMModules []string
	// GoRequires are Go modules the generated code imports besides the
	// framework's, by version.
	GoRequires map[string]string
	// Client are the client components ("use client") of a Next.js app, in
	// the order the generated Go numbers them: React renders them, from
	// the bundles gen.ClientSSR and gen.ClientJS.
	Client []npm.Component
	// ClientActions are the server actions of the app, for the client
	// components that import a "use server" file.
	ClientActions npm.ServerActions
	// Gonext is set for a Next.js app: the Go has BuildGonextApp, and
	// imports github.com/Gode-Ts/gonext.
	Gonext bool
	// NPMPaths are the directories of the workspace packages compiled with
	// the program, whose node_modules hold npm packages they import.
	NPMPaths []string
	// Workspace are the TypeScript files of those packages, which a
	// rebuild watches.
	Workspace []string
	// GoFiles are other files, by name, the Go builds with next to it
	// (gen.GoroutineFiles).
	GoFiles map[string]string
}

// SQLiteGoModule is the SQLite driver of gode:sqlite, pure Go; this version
// builds with Go 1.23.
const (
	SQLiteGoModule  = "modernc.org/sqlite"
	SQLiteGoVersion = "v1.38.2"
)

func CompileFile(path string, src []byte, cfg config.Config) Result {
	if isGopressSource(src, cfg) && cfg.Compiler == "legacy" {
		return CompileGopress(path, src, cfg)
	}
	return compileTyped([]sourceFile{{path, src}}, cfg, filepath.Dir(path))
}

func CompileDir(path string, cfg config.Config) Result {
	files, err := collectTSFiles(path)
	if err != nil {
		return Result{Diagnostics: diagnostics.List{diagnostics.Errorf(path, diagnostics.Position{Line: 1, Column: 1}, "GODE_PARSE_001", "%s", err)}}
	}
	if cfg.Framework == "gonext" || cfg.Framework == "" {
		if app := appDir(path); app != "" {
			// A Next.js app: the files it serves.
			files = reachableFiles(path, app, files)
		}
	}
	var sources []sourceFile
	for _, file := range files {
		src, err := os.ReadFile(file)
		if err != nil {
			return Result{Diagnostics: diagnostics.List{diagnostics.Errorf(file, diagnostics.Position{Line: 1, Column: 1}, "GODE_PARSE_001", "%s", err)}}
		}
		sources = append(sources, sourceFile{file, src})
	}
	if cfg.Framework == "gopress" && cfg.Compiler == "legacy" {
		var combined []byte
		for _, f := range sources {
			combined = append(combined, f.src...)
			combined = append(combined, '\n')
		}
		return CompileGopress(path, combined, cfg)
	}
	return compileTyped(sources, cfg, path)
}

type sourceFile struct {
	path string
	src  []byte
}

// compileTyped runs the typed pipeline: parse every file, check them as one
// package, and generate Go.
//
// A package linked from another checkout is compiled with the program, but
// it was written for Node, not for gode, and may use what gode does not
// compile yet: then the program is compiled again with that package run in
// goja, as an npm package, and a warning says why. Before, it ran so, and a
// program that used it compiled; it still does.
func compileTyped(sources []sourceFile, cfg config.Config, srcDir string) Result {
	npmDirs := map[string]bool{}
	warnings := map[string]diagnostics.Diagnostic{}
	for {
		result, linked, asked := compileOnce(sources, cfg, srcDir, npmDirs)
		if os.Getenv("GODE_LINKED_ERRORS") != "" {
			// GODE_LINKED_ERRORS=1 shows a linked package's errors
			// rather than running it in goja.
			return result
		}
		dirs := make([]string, 0, len(linked))
		for dir := range linked {
			dirs = append(dirs, dir)
		}
		sort.Strings(dirs)
		failed := false
		for _, dir := range dirs {
			first := linkedError(result.Diagnostics, dir)
			if first == nil {
				continue
			}
			failed = true
			npmDirs[dir] = true
			warnings[dir] = diagnostics.Diagnostic{
				Code:     "GODE_BIND_006",
				Severity: diagnostics.Warning,
				File:     filepath.Join(dir, "package.json"),
				Start:    diagnostics.Position{Line: 1, Column: 1},
				Message: fmt.Sprintf("%s, linked from another checkout, does not compile as Go, so it runs in goja as an npm package: %s:%d:%d: %s",
					linked[dir], first.File, first.Start.Line, first.Start.Column, first.Message),
			}
		}
		if !failed {
			// Only the packages the program still imports: those that
			// only a package run in goja imported are not compiled.
			var shown diagnostics.List
			for _, dir := range slices.Sorted(maps.Keys(asked)) {
				shown = append(shown, warnings[dir])
			}
			result.Diagnostics = append(shown, result.Diagnostics...)
			return result
		}
	}
}

// linkedError is the first error in a file of the package in dir.
func linkedError(diags diagnostics.List, dir string) *diagnostics.Diagnostic {
	prefix := dir + string(filepath.Separator)
	for i, d := range diags {
		if d.Severity == diagnostics.Error && strings.HasPrefix(d.File, prefix) {
			return &diags[i]
		}
	}
	return nil
}

// compileOnce is compileTyped with the linked packages in npmDirs run as
// npm packages. It returns the linked packages it compiled, by directory,
// and those of npmDirs the program imports.
func compileOnce(sources []sourceFile, cfg config.Config, srcDir string, npmDirs map[string]bool) (result Result, linked map[string]string, asked map[string]bool) {
	var files []*syntax.File
	for _, f := range sources {
		file, diags := syntax.Parse(f.path, f.src)
		result.Diagnostics = append(result.Diagnostics, diags...)
		files = append(files, file)
	}
	if result.Diagnostics.HasErrors() {
		return result, linked, asked
	}
	// Generated Prisma clients the program imports: gode's.
	files, prismaDiags := prismaProgramFiles(files)
	result.Diagnostics = append(result.Diagnostics, prismaDiags...)
	if prismaDiags.HasErrors() {
		return result, linked, asked
	}
	var gonextRoutes []gen.GonextRoute
	app := ""
	if cfg.Framework == "gonext" || cfg.Framework == "" {
		app = appDir(srcDir)
	}
	if diags := defaultImports(files, srcDir); len(diags) > 0 {
		result.Diagnostics = append(result.Diagnostics, diags...)
		return result, linked, asked
	}
	var client []npm.Component
	if app != "" {
		kept, comps, diags := splitClient(files, srcDir)
		result.Diagnostics = append(result.Diagnostics, diags...)
		if diags.HasErrors() {
			return result, linked, asked
		}
		files, client = kept, comps
		implicitAsync(files)
	}
	if diags := programReExports(files, false); len(diags) > 0 {
		result.Diagnostics = append(result.Diagnostics, diags...)
		return result, linked, asked
	}
	// What the program's files keep to themselves, named apart.
	private := privateClashes(files)
	defer func() { unrename(result.Diagnostics, private) }()
	// The monorepo's own packages are compiled with the program.
	nProgram := len(files)
	var gonextOriginal map[string]string
	clientFirst := -1
	if app != "" {
		clientFirst = len(client)
	}
	native := nativeWorkspace(files, cfg, srcDir, npmDirs, clientFirst)
	client = append(client, native.client...)
	files, npmPaths, wsNames, wsDiags := native.files, native.dirs, native.original, native.diags
	linked, asked = native.linked, native.npm
	result.Diagnostics = append(result.Diagnostics, wsDiags...)
	defer func() { unrename(result.Diagnostics, wsNames) }()
	if wsDiags.HasErrors() {
		return result, linked, asked
	}
	result.NPMPaths = npmPaths
	for _, f := range files[nProgram:] {
		result.Workspace = append(result.Workspace, f.Path)
	}
	if app != "" {
		kept, synth, routes, original, diags := prepareGonext(files, app, func(path, css string) (string, error) {
			if !tailwind.Uses(css) {
				return css, nil
			}
			// A stylesheet of Tailwind CSS v4: compiled as
			// @tailwindcss/postcss would, for the class names of the
			// project's files.
			var roots []string
			if cfg.NPMRoot != "" {
				roots = append(roots, cfg.NPMRoot)
			}
			return tailwind.Compile(css, cfg.Origin(path), tailwind.Options{SourceDir: cfg.SourceDir, Roots: roots, Base: cfg.Origin(filepath.Dir(app))})
		})
		gonextOriginal = original
		result.Diagnostics = append(result.Diagnostics, diags...)
		if diags.HasErrors() {
			return result, linked, asked
		}
		files = append(kept, synth)
		gonextRoutes = routes
		defer func() { unrename(result.Diagnostics, original) }()
	}
	if bound, original, diags := bindAuth(files, srcDir); bound != nil || len(diags) > 0 {
		// next-auth is TypeScript of its own, added to the program; the
		// files that import it name what it declares.
		result.Diagnostics = append(result.Diagnostics, diags...)
		if diags.HasErrors() {
			return result, linked, asked
		}
		defer func() { unrename(result.Diagnostics, original) }()
		files = append(files, bound)
	}
	if bound, original, diags := bindNative(files, srcDir, pubsubPackage); bound != nil || len(diags) > 0 {
		// @google-cloud/pubsub is TypeScript of its own too.
		result.Diagnostics = append(result.Diagnostics, diags...)
		if diags.HasErrors() {
			return result, linked, asked
		}
		defer func() { unrename(result.Diagnostics, original) }()
		files = append(files, bound)
	}
	if fonts, ok := nextFontPackage(files); ok {
		// next/font/google, which Next.js compiles, is TypeScript too.
		bound, original, diags := bindNative(files, srcDir, fonts)
		result.Diagnostics = append(result.Diagnostics, diags...)
		if diags.HasErrors() {
			return result, linked, asked
		}
		if bound != nil {
			defer func() { unrename(result.Diagnostics, original) }()
			files = append(files, bound)
		}
	}
	if readsImportMeta(files) || importsModule(files, check.NodeURLModule) || importsModule(files, "url") {
		// node:url and import.meta are TypeScript of their own, which
		// uses the Web API's URL.
		file, diags := syntax.Parse(filepath.Join(srcDir, check.NodeURLFile), []byte(check.NodeURLSource(entryModule(sources, srcDir))))
		if diags.HasErrors() {
			panic(fmt.Sprintf("node:url does not parse: %v", diags))
		}
		files = append(files, file)
	}
	localWeb := app == "" && !usesNext(files) && usesWeb(files)
	if app != "" || usesNext(files) || localWeb {
		// The next modules and the Web API are TypeScript of their own;
		// a program that is not a Next.js app uses the Web API with no
		// request to serve.
		file, diags := syntax.Parse(filepath.Join(srcDir, check.NextFile), []byte(check.NextSource))
		if diags.HasErrors() {
			panic(fmt.Sprintf("the next library does not parse: %v", diags))
		}
		files = append(files, file)
	}
	if check.ReadsProcess(files) {
		// Node's process is TypeScript of its own, added to the program.
		file, diags := syntax.Parse(filepath.Join(srcDir, check.ProcessFile), []byte(check.ProcessSource))
		if diags.HasErrors() {
			panic(fmt.Sprintf("process does not parse: %v", diags))
		}
		files = append(files, file)
	}
	if importsModule(files, check.AsyncHooksModule) || importsModule(files, "async_hooks") {
		// node:async_hooks' AsyncLocalStorage is TypeScript of its own.
		file, diags := syntax.Parse(filepath.Join(srcDir, check.AsyncHooksFile), []byte(check.AsyncHooksSource))
		if diags.HasErrors() {
			panic(fmt.Sprintf("node:async_hooks does not parse: %v", diags))
		}
		files = append(files, file)
	}
	if importsModule(files, check.SQLiteModule) {
		// gode:sqlite is TypeScript of its own, added to the program.
		file, diags := syntax.Parse(filepath.Join(srcDir, check.SQLiteFile), []byte(check.SQLiteSource))
		if diags.HasErrors() {
			panic(fmt.Sprintf("gode:sqlite does not parse: %v", diags))
		}
		files = append(files, file)
	}
	if original, diags := bindPino(files); original != nil || len(diags) > 0 {
		// pino is TypeScript of its own, added to the program; the files
		// that import it name what it declares.
		result.Diagnostics = append(result.Diagnostics, diags...)
		if diags.HasErrors() {
			return result, linked, asked
		}
		defer func() { unrename(result.Diagnostics, original) }()
		file, diags := syntax.Parse(filepath.Join(srcDir, check.PinoFile), []byte(check.PinoSource))
		if diags.HasErrors() {
			panic(fmt.Sprintf("pino does not parse: %v", diags))
		}
		files = append(files, file)
	}
	if typings, diags := packageTypings(files, cfg, srcDir, npmPaths); len(typings) > 0 || len(diags) > 0 {
		if app != "" {
			// The React components of npm packages: client components.
			if decl, comps := npmComponents(files, typings, len(client), srcDir); decl != nil {
				files = append(files, decl)
				client = append(client, comps...)
			}
		}
		files = append(files, typings...)
		result.Diagnostics = append(result.Diagnostics, diags...)
		if diags.HasErrors() {
			return result, linked, asked
		}
	}
	libs := []check.Library{check.Gopress{}, check.Zod{}, check.Neverthrow{}, check.NodeCrypto{}, check.UUID{}}
	goRequires := map[string]string{}
	if wanted := goImports(files); len(wanted) > 0 {
		// import { NewString } from "go:github.com/google/uuid": the
		// packages' types, read from what the go command builds.
		pkgs, err := goimport.Load(wanted)
		if err != nil {
			pos := diagnostics.Position{Line: 1, Column: 1}
			result.Diagnostics = append(result.Diagnostics, diagnostics.Errorf(sources[0].path, pos, "GODE_BIND_004", "loading the Go packages: %v", err))
			return result, linked, asked
		}
		libs = append(libs, check.GoPackages(pkgs.ByPath))
		goRequires = pkgs.Requires
	}
	info, diags := check.Check(files, libs...)
	result.Diagnostics = append(result.Diagnostics, diags...)
	// The classes of workspace packages, routes and files that keep them
	// to themselves, renamed in the program, keep their names for
	// JavaScript.
	written := func(n string) (string, bool) {
		w, ok := n, false
		for _, names := range []map[string]string{wsNames, gonextOriginal} {
			if o, found := names[w]; found {
				w, ok = o, true
			}
		}
		if o, found := private[w]; found {
			w, ok = o, true
		}
		return w, ok
	}
	for _, ci := range info.Classes {
		if w, ok := written(ci.Name); ok {
			ci.Written = w
		}
	}
	for _, r := range info.ClassRefs {
		if w, ok := written(r.Name); ok {
			r.Written = w
		}
		if w, ok := written(r.Extends); ok {
			r.ExtendsWritten = w
		}
	}
	if diags.HasErrors() && !cfg.EmitOnError {
		return result, linked, asked
	}
	defer func() {
		// After type errors the generator may meet invalid types; with
		// --emit-on-error it emits what it can. Otherwise a panic is a
		// compiler bug, reported as such.
		if r := recover(); r != nil {
			if os.Getenv("GODE_PANIC") != "" {
				panic(r) // GODE_PANIC=1 shows where a compiler bug is
			}
			result.Go = ""
			if !result.Diagnostics.HasErrors() {
				pos := diagnostics.Position{Line: 1, Column: 1}
				result.Diagnostics = append(result.Diagnostics, diagnostics.Errorf(sources[0].path, pos, "GODE_CODEGEN_001", "internal compiler error: %v", r))
			}
		}
	}()
	switch cfg.SSREngine {
	case "", "goja", "v8":
	default:
		pos := diagnostics.Position{Line: 1, Column: 1}
		result.Diagnostics = append(result.Diagnostics, diagnostics.Errorf(sources[0].path, pos, "GODE_CONFIG_001", "unknown ssrEngine %q: goja or v8", cfg.SSREngine))
		return result, linked, asked
	}
	goSrc, err := gen.Generate(files, info, gen.Options{Package: cfg.Package, Gonext: gonextRoutes, LocalWeb: localWeb, SSREngine: cfg.SSREngine})
	if err != nil {
		pos := diagnostics.Position{Line: 1, Column: 1}
		result.Diagnostics = append(result.Diagnostics, diagnostics.Errorf(sources[0].path, pos, "GODE_CODEGEN_001", "internal compiler error: %v", err))
		return result, linked, asked
	}
	result.Go = goSrc
	result.GoFiles = gen.GoroutineFiles(goSrc, cfg.Package)
	result.Gonext = gonextRoutes != nil
	result.NPMModules = info.NPMModules
	if len(client) > 0 {
		result.Client = client
		result.ClientActions = serverActions(files)
		if cfg.SSREngine == "v8" {
			goRequires[gen.V8Module] = gen.V8Version
		} else {
			goRequires[npm.GojaModule] = npm.GojaVersion
		}
	}
	if info.UsesPrisma {
		goRequires[gen.PrismaGoModule] = gen.PrismaGoVersion
	}
	if info.UsesSQLite {
		goRequires[SQLiteGoModule] = SQLiteGoVersion
	}
	if len(goRequires) > 0 {
		result.GoRequires = goRequires
	}
	if _, ok := info.Lib.(*check.GopressLib); ok {
		result.Metadata = typedRouteMetadata(files, info)
	}
	return result, linked, asked
}

// packageTypings reads the declarations of imported npm packages that the
// program does not declare itself.
func packageTypings(files []*syntax.File, cfg config.Config, srcDir string, more []string) ([]*syntax.File, diagnostics.List) {
	declared := map[string]bool{"gopress": true, "gonext": true, check.SQLiteModule: true, "zod": true, "zod/v3": true, "neverthrow": true, "node:crypto": true, "node:util": true, check.NodeURLModule: true, "url": true, "uuid": true, check.PinoModule: true, check.AsyncHooksModule: true, "async_hooks": true}
	for _, f := range files {
		for _, m := range f.Modules {
			declared[m.Name] = true
		}
	}
	var dirs []string
	if cfg.NPMRoot != "" {
		dirs = append(dirs, cfg.NPMRoot)
	}
	if abs, err := filepath.Abs(srcDir); err == nil {
		dirs = append(dirs, abs)
	}
	dirs = append(dirs, more...)
	var out []*syntax.File
	var diags diagnostics.List
	// Only the names the program imports are read: a package such as
	// lodash declares hundreds.
	wanted := map[string][]string{}
	for _, f := range files {
		for _, imp := range f.Imports {
			if imp.Default != "" {
				wanted[imp.Source] = append(wanted[imp.Source], "default")
			}
			wanted[imp.Source] = append(wanted[imp.Source], imp.Names...)
		}
	}
	for _, f := range files {
		for _, imp := range f.Imports {
			if declared[imp.Source] || strings.HasPrefix(imp.Source, ".") || strings.HasPrefix(imp.Source, "/") || check.IsGoImport(imp.Source) ||
				check.IsNextModule(imp.Source) || check.IsReactModule(imp.Source) || strings.HasPrefix(imp.Source, "@/") || strings.HasSuffix(imp.Source, ".css") {
				continue
			}
			declared[imp.Source] = true
			// The program's imports of the package's other modules (its
			// plugins) may add to its types.
			var augmenters []string
			for other := range wanted {
				if other != imp.Source && strings.HasPrefix(other, packageOf(imp.Source)+"/") {
					augmenters = append(augmenters, other)
				}
			}
			sort.Strings(augmenters)
			md, err := dts.LoadAugmented(imp.Source, wanted[imp.Source], augmenters, dirs...)
			if err != nil {
				diags = append(diags, diagnostics.Errorf(f.Path, diagnostics.Position{Line: imp.Pos.Line, Column: imp.Pos.Col}, "GODE_BIND_004", "reading the types of %q: %v", imp.Source, err))
				continue
			}
			if md != nil {
				out = append(out, &syntax.File{Path: md.Typings, Modules: []*syntax.ModuleDecl{md}})
			}
		}
	}
	return out, diags
}

// packageOf is the package of an import: dayjs of dayjs/plugin/utc,
// @scope/pkg of @scope/pkg/sub.
func packageOf(source string) string {
	parts := strings.SplitN(source, "/", 3)
	if strings.HasPrefix(source, "@") && len(parts) >= 2 {
		return parts[0] + "/" + parts[1]
	}
	return parts[0]
}

// testDirs hold a project's tests, which its build leaves out.
var testDirs = map[string]bool{"__tests__": true, "__mocks__": true}

// isTestFile reports whether a file is a test (a.test.ts, a.spec.tsx) or a
// test runner's config (vitest.config.ts), which a project's build leaves
// out: Next.js serves none of them, and they import the runner.
func isTestFile(name string) bool {
	base := strings.TrimSuffix(strings.TrimSuffix(name, ".tsx"), ".ts")
	for _, suffix := range []string{".test", ".spec", ".integration.test", ".e2e"} {
		if strings.HasSuffix(base, suffix) {
			return true
		}
	}
	switch base {
	case "vitest.config", "vitest.setup", "jest.config", "jest.setup", "playwright.config", "stryker.config":
		return true
	}
	return false
}

func collectTSFiles(root string) ([]string, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return []string{root}, nil
	}
	var files []string
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if name == "node_modules" || strings.HasPrefix(name, ".") || path != root && testDirs[name] {
				return filepath.SkipDir
			}
			return nil
		}
		if (strings.HasSuffix(path, ".ts") || strings.HasSuffix(path, ".tsx")) && !isTestFile(d.Name()) {
			files = append(files, path)
		}
		return nil
	})
	sort.Strings(files)
	return files, err
}

// goImports lists the Go packages the program imports, with the version
// an import names ("go:path@v1.2.3"), "" for the latest.
func goImports(files []*syntax.File) map[string]string {
	wanted := map[string]string{}
	for _, f := range files {
		for _, imp := range f.Imports {
			if !check.IsGoImport(imp.Source) {
				continue
			}
			path, version := goimport.Split(imp.Source)
			if wanted[path] == "" {
				wanted[path] = version
			}
		}
	}
	return wanted
}

// importsModule reports whether a file imports the module name.
// readsImportMeta reports whether a file reads import.meta.
func readsImportMeta(files []*syntax.File) bool {
	for _, f := range files {
		if f.ImportMeta {
			return true
		}
	}
	return false
}

// entryModule is the path of the program's entry module, as import.meta
// has it: the file compiled, or the index.ts (or main.ts) of the
// directory.
func entryModule(sources []sourceFile, srcDir string) string {
	abs := func(p string) string {
		if a, err := filepath.Abs(p); err == nil {
			p = a
		}
		return filepath.ToSlash(p)
	}
	if len(sources) == 1 {
		return abs(sources[0].path)
	}
	for _, name := range []string{"index.ts", "main.ts", "index.tsx", "main.tsx"} {
		want := abs(filepath.Join(srcDir, name))
		for _, s := range sources {
			if abs(s.path) == want {
				return want
			}
		}
	}
	return ""
}

func importsModule(files []*syntax.File, name string) bool {
	for _, f := range files {
		for _, imp := range f.Imports {
			if imp.Source == name {
				return true
			}
		}
	}
	return false
}

// bindPino takes the imports of pino out of the files, which then name
// what check.PinoSource declares: original maps those names back to the
// ones the files gave, for diagnostics, and is nil when no file imports
// pino.
func bindPino(files []*syntax.File) (original map[string]string, diags diagnostics.List) {
	for _, f := range files {
		var kept []*syntax.Import
		names := map[string]string{}
		for _, imp := range f.Imports {
			if imp.Source != check.PinoModule {
				kept = append(kept, imp)
				continue
			}
			if imp.Namespace != "" {
				diags = append(diags, diagnostics.Errorf(f.Path, diagnostics.Position{Line: imp.Pos.Line, Column: imp.Pos.Col}, "GODE_SUBSET_001", "import pino by its names, as import pino, { type Logger } from \"pino\""))
				continue
			}
			bind := func(name, as string) {
				to, ok := check.PinoExports[name]
				if !ok {
					diags = append(diags, diagnostics.Errorf(f.Path, diagnostics.Position{Line: imp.Pos.Line, Column: imp.Pos.Col}, "GODE_BIND_003", "pino has no export %q gode supports", name))
					return
				}
				names[as] = to
				if original == nil {
					original = map[string]string{}
				}
				original[to] = as
			}
			if imp.Default != "" {
				bind("default", imp.Default)
			}
			for i, name := range imp.Names {
				as := name
				if i < len(imp.Locals) && imp.Locals[i] != "" {
					as = imp.Locals[i]
				}
				bind(name, as)
			}
			if original == nil {
				original = map[string]string{}
			}
		}
		if len(kept) != len(f.Imports) {
			f.Imports = kept
			renameWith(f, names)
		}
	}
	return original, diags
}

// serverActions are the exported server actions of files, by the name the
// app serves each by.
func serverActions(files []*syntax.File) npm.ServerActions {
	out := npm.ServerActions{}
	add := func(f *syntax.File, pos syntax.Pos, name string) {
		if out[f.Path] == nil {
			out[f.Path] = map[[2]int]string{}
		}
		out[f.Path][[2]int{pos.Line, pos.Col}] = name
	}
	for _, f := range files {
		for _, fd := range f.Funcs {
			if fd.ServerAction && fd.Exported {
				add(f, fd.Pos, fd.Name)
			}
		}
		for _, s := range f.Stmts {
			if v, ok := s.(*syntax.VarStmt); ok && v.ServerAction {
				add(f, v.Pos, v.Name)
			}
		}
	}
	return out
}
