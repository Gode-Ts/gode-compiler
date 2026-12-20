package compiler

import (
	"path/filepath"
	"sort"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// A module's object, import("./x") read as a value and typeof
// import("./x") as a type, is the object of the module's exports: its
// functions, classes, enums and variables, as properties named as they
// are exported. A program loads its modules when it starts (gode compiles
// them with it), so loading one later, as a lazy facade does, gives that
// object at once: (): Promise<Api> => import("./api") is an async
// function giving it.

// moduleField is a property of a module's object: the name it is
// exported as, and the name the program knows it by.
type moduleField struct {
	name, local string
}

// moduleObjects makes f's module objects the objects of their modules'
// exports, loading the files that declare them; it returns the files of
// packages it loaded.
func (w *workspace) moduleObjects(f *syntax.File) []*syntax.File {
	var sources []string
	seen := map[string]bool{}
	note := func(s string) {
		if !seen[s] {
			seen[s] = true
			sources = append(sources, s)
		}
	}
	syntax.Walk(f, func(x any) bool {
		if m, ok := x.(*syntax.ModuleExpr); ok {
			note(m.Source)
		}
		return true
	})
	syntax.EachTypeExpr(f, func(t *syntax.TypeExpr) {
		if t.Kind == syntax.TypeModule {
			note(t.Name)
		}
	})
	if len(sources) == 0 {
		return nil
	}
	var pkg *workspacePkg
	for _, p := range w.pkgs {
		if p.byPath[f.Path] == f {
			pkg = p
			break
		}
	}
	var added []*syntax.File
	fields := map[string][]moduleField{}
	for _, s := range sources {
		fs, more, ok := w.moduleExports(f, pkg, s)
		added = append(added, more...)
		if ok {
			fields[s] = fs
		}
	}
	syntax.Rewrite(f, func(e syntax.Expr) syntax.Expr {
		m, ok := e.(*syntax.ModuleExpr)
		if !ok {
			return e
		}
		fs, ok := fields[m.Source]
		if !ok {
			return e
		}
		obj := &syntax.ObjectLit{Pos: m.Pos}
		for _, fl := range fs {
			obj.Props = append(obj.Props, &syntax.Prop{Pos: m.Pos, Key: fl.name, Value: &syntax.Ident{Pos: m.Pos, Name: fl.local}})
		}
		return obj
	})
	syntax.EachTypeExpr(f, func(t *syntax.TypeExpr) {
		if t.Kind != syntax.TypeModule {
			return
		}
		fs, ok := fields[t.Name]
		if !ok {
			return
		}
		t.Kind, t.Name = syntax.TypeObject, ""
		for _, fl := range fs {
			t.Fields = append(t.Fields, &syntax.Field{Pos: t.Pos, Name: fl.name, Readonly: true, Type: &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeQuery, Name: fl.local}})
		}
	})
	return added
}

// moduleExports are the values the module source exports, imported by
// f, a file of pkg or of the program (pkg nil).
func (w *workspace) moduleExports(f *syntax.File, pkg *workspacePkg, source string) (fields []moduleField, added []*syntax.File, ok bool) {
	switch {
	case bareImport(source):
		p, entry, isNew, found := w.packageFor(f.Path, &syntax.Import{Pos: syntax.Pos{Line: 1, Col: 1}, Source: source})
		if !found || entry == "" {
			return nil, nil, false
		}
		if isNew {
			added = append(added, p.files...)
		}
		fs, more := w.packageModule(p, entry)
		return fs, append(added, more...), true
	case pkg != nil && relativeSource(source):
		target := sourcePath(filepath.Join(filepath.Dir(f.Path), source))
		if target == "" {
			return nil, nil, false
		}
		fs, more := w.packageModule(pkg, target)
		return fs, more, true
	case pkg == nil:
		t := resolveImport(f.Path, source, w.srcDir, w.program)
		if t == nil {
			return nil, nil, false
		}
		return w.programModule(t, map[string]bool{}), nil, true
	}
	return nil, nil, false
}

// packageModule is the object of the module path of the package p: its
// exported values, whose files it loads.
func (w *workspace) packageModule(p *workspacePkg, path string) ([]moduleField, []*syntax.File) {
	table := p.exportsOf(path, map[string]bool{})
	names := make([]string, 0, len(table))
	for n := range table {
		names = append(names, n)
	}
	sort.Strings(names)
	var fields []moduleField
	var missing []string
	for _, n := range names {
		ref := table[n]
		if ref.npmSource != "" || ref.file == "" || !p.exportsValue(ref) {
			continue
		}
		if ref.dormant {
			missing = append(missing, p.wake(ref.file, p.writtenName(ref.local))...)
		}
		if p.byPath[ref.file] == nil {
			missing = append(missing, ref.file)
		}
		fields = append(fields, moduleField{name: n, local: ref.local})
	}
	var added []*syntax.File
	if len(p.woken) > 0 {
		w.rename(p, len(p.files))
	}
	if len(missing) > 0 {
		before := len(p.files)
		w.diags = append(w.diags, w.load(p, missing...)...)
		if len(p.files) > before {
			w.rename(p, before)
			added = append(added, p.files[before:]...)
		}
	}
	return fields, added
}

// exportsValue reports whether ref, an export of the package, is a value
// a module's object holds: a function or class that is not generic, an
// enum or a variable.
func (p *workspacePkg) exportsValue(ref exportRef) bool {
	pf := p.parse(ref.file)
	if pf.f == nil {
		return false
	}
	name := p.writtenName(ref.local)
	if ref.dormant || pf.dormant[name] != nil {
		return true
	}
	for _, fd := range pf.f.Funcs {
		if p.writtenName(fd.Name) == name {
			return len(fd.TypeParams) == 0 && !fd.Declare && fd.Body != nil
		}
	}
	for _, cd := range pf.f.Classes {
		if p.writtenName(cd.Name) == name {
			return len(cd.TypeParams) == 0
		}
	}
	for _, ed := range pf.f.Enums {
		if p.writtenName(ed.Name) == name {
			return true
		}
	}
	for _, s := range pf.f.Stmts {
		if v, ok := s.(*syntax.VarStmt); ok {
			if p.writtenName(v.Name) == name {
				return true
			}
			for _, n := range v.Names {
				if p.writtenName(n) == name {
					return true
				}
			}
		}
	}
	return false
}

// programModule is the object of t, a file of the program, whose names
// the program's files share: its exported values, and those it
// re-exports.
func (w *workspace) programModule(t *syntax.File, seen map[string]bool) []moduleField {
	if seen[t.Path] {
		return nil
	}
	seen[t.Path] = true
	var fields []moduleField
	add := func(name, local string) {
		fields = append(fields, moduleField{name: name, local: local})
	}
	for _, fd := range t.Funcs {
		if fd.Exported && len(fd.TypeParams) == 0 && !fd.Declare && fd.Body != nil {
			add(fd.Name, fd.Name)
		}
	}
	for _, cd := range t.Classes {
		if cd.Exported && len(cd.TypeParams) == 0 {
			add(cd.Name, cd.Name)
		}
	}
	for _, ed := range t.Enums {
		if ed.Exported {
			add(ed.Name, ed.Name)
		}
	}
	for _, s := range t.Stmts {
		if v, ok := s.(*syntax.VarStmt); ok && v.Exported {
			if v.Name != "" {
				add(v.Name, v.Name)
			}
			for _, n := range v.Names {
				if n != "" {
					add(n, n)
				}
			}
		}
	}
	for _, re := range t.ReExports {
		if re.Source == "" {
			continue
		}
		next := resolveImport(t.Path, re.Source, w.srcDir, w.program)
		if next == nil {
			continue
		}
		inner := w.programModule(next, seen)
		if re.All {
			fields = append(fields, inner...)
			continue
		}
		for i, n := range re.Names {
			for _, fl := range inner {
				if fl.name == n {
					add(re.As[i], fl.local)
				}
			}
		}
	}
	sort.Slice(fields, func(i, j int) bool { return fields[i].name < fields[j].name })
	return fields
}
