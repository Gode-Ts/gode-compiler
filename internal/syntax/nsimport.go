package syntax

import (
	"reflect"
	"sort"
	"strings"
)

// ResolveNamespaceImports makes import * as ns from "./file", of a file of
// the program, an import of the names the file reads of it: ns.f, new
// ns.C, x instanceof ns.C and the type ns.T are f, C and T, as the files
// of a program share their names. An import whose name the file reads
// otherwise (as a value) stays as it is.
func ResolveNamespaceImports(file *File) {
	for _, imp := range file.Imports {
		if imp.Namespace != "" && relativeImport(imp.Source) {
			RewriteNamespace(file, imp, func(name string) string { return name })
		}
	}
}

// RewriteNamespace makes imp, import * as ns, an import of the names the
// file reads as ns.name, each named name(ns) in the file and in the module
// it imports; it reports whether it did, which it does not when the file
// reads ns as a value.
func RewriteNamespace(file *File, imp *Import, name func(string) string) bool {
	ns := imp.Namespace
	bare := false
	Walk(file, func(x any) bool {
		switch e := x.(type) {
		case *MemberExpr:
			if id, ok := e.X.(*Ident); ok && id.Name == ns {
				return false
			}
		case *Ident:
			bare = bare || e.Name == ns
		}
		return true
	})
	if bare {
		return false
	}
	used := map[string]bool{}
	use := func(n string) string {
		local := name(n)
		used[local] = true
		return local
	}
	Rewrite(file, func(e Expr) Expr {
		switch x := e.(type) {
		case *MemberExpr:
			if id, ok := x.X.(*Ident); ok && id.Name == ns && !x.Optional {
				return &Ident{Pos: x.Pos, Name: use(x.Name)}
			}
		case *NewExpr:
			if q, n, ok := strings.Cut(x.Name, "."); ok && q == ns && !strings.Contains(n, ".") {
				x.Name = use(n)
			}
		}
		return e
	})
	eachTypeExpr(reflect.ValueOf(file), func(t *TypeExpr) {
		if t.Kind != TypeName {
			return
		}
		if q, n, ok := strings.Cut(t.Name, "."); ok && q == ns && !strings.Contains(n, ".") {
			t.Name = use(n)
		}
	})
	names := make([]string, 0, len(used))
	for n := range used {
		names = append(names, n)
	}
	sort.Strings(names)
	imp.Namespace = ""
	imp.Names, imp.Locals = names, nil
	return true
}

func relativeImport(source string) bool {
	return strings.HasPrefix(source, "./") || strings.HasPrefix(source, "../")
}

var typeExprType = reflect.TypeOf((*TypeExpr)(nil))

// eachTypeExpr calls fn on every type under v.
func eachTypeExpr(v reflect.Value, fn func(*TypeExpr)) {
	switch v.Kind() {
	case reflect.Interface:
		if !v.IsNil() {
			eachTypeExpr(v.Elem(), fn)
		}
	case reflect.Pointer:
		if v.IsNil() {
			return
		}
		if v.Type() == typeExprType {
			fn(v.Interface().(*TypeExpr))
		}
		eachTypeExpr(v.Elem(), fn)
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).IsExported() {
				eachTypeExpr(v.Field(i), fn)
			}
		}
	case reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			eachTypeExpr(v.Index(i), fn)
		}
	case reflect.Map:
		for _, k := range v.MapKeys() {
			eachTypeExpr(v.MapIndex(k), fn)
		}
	}
}

// EachTypeExpr calls fn on every type written in n.
func EachTypeExpr(n any, fn func(*TypeExpr)) {
	eachTypeExpr(reflect.ValueOf(n), fn)
}
