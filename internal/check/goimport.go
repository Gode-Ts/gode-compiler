package check

import (
	"go/constant"
	"go/types"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/goimport"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// GoPackages are the Go packages the program imports as "go:path", by
// path, as the compiler loaded them. Check takes them as a library.
type GoPackages map[string]*types.Package

func (GoPackages) Bind(*Checker, *syntax.Import) bool  { return false }
func (GoPackages) TypeNamed(string) (*Type, bool)      { return nil, false }
func (GoPackages) TopLevel(*Checker, syntax.Stmt) bool { return false }
func (GoPackages) Finish(*Checker)                     {}
func (GoPackages) Member(*Checker, *syntax.MemberExpr, *Type) (*Type, bool) {
	return nil, false
}
func (GoPackages) Call(*Checker, *syntax.CallExpr, *Type, string) (*Type, bool) {
	return nil, false
}

// GoCall is a call of a Go function or method.
type GoCall struct {
	Func *types.Func
	// Method marks a method, called on the receiver.
	Method bool
	// CommaOK marks a (T, bool) result, read as T | undefined.
	CommaOK bool
}

var errorType = types.Universe.Lookup("error").Type()

// bindGo binds an import of a Go package.
func (c *Checker) bindGo(imp *syntax.Import) {
	path, _ := goimport.Split(imp.Source)
	pkg := c.goPkgs[path]
	if pkg == nil {
		c.errorf(imp.Pos, "GODE_BIND_003", "the Go package %s was not loaded", path)
		return
	}
	if imp.Default != "" {
		c.errorf(imp.Pos, "GODE_BIND_003", "a Go package has no default export; import its names, as import { %s } from %q", "Name", imp.Source)
	}
	for i, name := range imp.Names {
		local := name
		if i < len(imp.Locals) && imp.Locals[i] != "" {
			local = imp.Locals[i]
		}
		obj := pkg.Scope().Lookup(name)
		if obj == nil || !obj.Exported() {
			c.errorf(imp.Pos, "GODE_BIND_003", "the Go package %s has no exported %s", path, name)
			continue
		}
		switch o := obj.(type) {
		case *types.Func:
			fn, why := c.goSignature(o.Type().(*types.Signature))
			if fn == nil {
				c.errorf(imp.Pos, "GODE_SUBSET_001", "%s.%s cannot be used yet: %s", pkg.Name(), name, why)
				continue
			}
			c.Declare(&Symbol{Name: local, GoName: name, Kind: SymGo, Type: &Type{Kind: KFunc, Func: fn}, Const: true, GoObj: o})
		case *types.Const, *types.Var:
			t := c.goType(o.Type())
			if t == nil {
				c.errorf(imp.Pos, "GODE_SUBSET_001", "%s.%s cannot be used yet: its type %s has no TypeScript counterpart", pkg.Name(), name, o.Type())
				continue
			}
			sym := &Symbol{Name: local, GoName: name, Kind: SymGo, Type: t, Const: true, GoObj: o}
			if k, ok := o.(*types.Const); ok && k.Val().Kind() == constant.String {
				sym.Key = constant.StringVal(k.Val())
			}
			c.Declare(sym)
		case *types.TypeName:
			t := goNamedType(o)
			if c.goTypeNames == nil {
				c.goTypeNames = map[string]*Type{}
			}
			c.goTypeNames[local] = t
		}
	}
}

// goNamedType is the type a program names by a Go type's name: *T when
// its package passes *T more often than T (as *sql.DB), else T (as
// time.Time).
func goNamedType(o *types.TypeName) *Type {
	t := o.Type()
	if mapped := goBasic(t); mapped != nil {
		return mapped
	}
	if _, isStruct := t.Underlying().(*types.Struct); isStruct && pointerUse(o) {
		return &Type{Kind: KGo, GoT: types.NewPointer(t)}
	}
	return &Type{Kind: KGo, GoT: t}
}

// pointerUse reports whether the exported functions and methods of the
// package of o take and return *T more often than T.
func pointerUse(o *types.TypeName) bool {
	ptr, val := 0, 0
	count := func(tuple *types.Tuple) {
		for i := 0; i < tuple.Len(); i++ {
			switch x := tuple.At(i).Type().(type) {
			case *types.Pointer:
				if types.Identical(x.Elem(), o.Type()) {
					ptr++
				}
			default:
				if types.Identical(x, o.Type()) {
					val++
				}
			}
		}
	}
	sig := func(f *types.Func) {
		if f.Exported() {
			s := f.Type().(*types.Signature)
			count(s.Params())
			count(s.Results())
		}
	}
	scope := o.Pkg().Scope()
	for _, name := range scope.Names() {
		switch obj := scope.Lookup(name).(type) {
		case *types.Func:
			sig(obj)
		case *types.TypeName:
			if named, ok := obj.Type().(*types.Named); ok {
				for i := 0; i < named.NumMethods(); i++ {
					sig(named.Method(i))
				}
			}
		}
	}
	if ptr != val {
		return ptr > val
	}
	// Not passed at all: by its methods' receivers.
	named, ok := o.Type().(*types.Named)
	if !ok || named.NumMethods() == 0 {
		return false
	}
	for i := 0; i < named.NumMethods(); i++ {
		if _, isPtr := named.Method(i).Type().(*types.Signature).Recv().Type().(*types.Pointer); !isPtr {
			return false
		}
	}
	return true
}

// goBasic maps a Go type that is a string, a boolean or a number, named
// or not, to the program's.
func goBasic(t types.Type) *Type {
	b, ok := t.Underlying().(*types.Basic)
	if !ok {
		return nil
	}
	switch {
	case b.Info()&types.IsString != 0:
		return String
	case b.Info()&types.IsBoolean != 0:
		return Bool
	case b.Info()&(types.IsInteger|types.IsFloat) != 0:
		return Number
	}
	return nil
}

// goType maps a Go type to the program's, nil when gode cannot use it.
func (c *Checker) goType(t types.Type) *Type {
	if b := goBasic(t); b != nil {
		return b
	}
	if hasMethods(t) {
		// A named slice or array with methods, as uuid.UUID: a Go value.
		return &Type{Kind: KGo, GoT: t}
	}
	switch u := t.Underlying().(type) {
	case *types.Slice:
		if b, ok := u.Elem().Underlying().(*types.Basic); ok && b.Kind() == types.Byte {
			return String // []byte: the bytes of a string
		}
		if e := c.goType(u.Elem()); e != nil {
			return ArrayOf(e)
		}
		return nil
	case *types.Array:
		if b, ok := u.Elem().Underlying().(*types.Basic); ok && b.Kind() == types.Byte {
			return String // [32]byte, as sha256.Sum256 returns: its bytes
		}
		if e := c.goType(u.Elem()); e != nil {
			return ArrayOf(e)
		}
		return nil
	case *types.Interface:
		if u.Empty() {
			return Unknown
		}
		if types.Identical(t, errorType) {
			return ErrorT
		}
	case *types.Signature, *types.Chan, *types.Map:
		if _, named := t.(*types.Named); !named {
			return nil
		}
	}
	return &Type{Kind: KGo, GoT: t}
}

// goSignature maps a Go function's signature; nil, and why, when gode
// cannot call it yet.
func (c *Checker) goSignature(sig *types.Signature) (*Func, string) {
	fn := &Func{Rest: sig.Variadic()}
	for i := 0; i < sig.Params().Len(); i++ {
		p := sig.Params().At(i)
		pt := p.Type()
		if fn.Rest && i == sig.Params().Len()-1 {
			pt = pt.(*types.Slice).Elem()
		}
		t := c.goType(pt)
		if t == nil {
			return nil, "its parameter " + p.Name() + " is a " + pt.String()
		}
		if fn.Rest && i == sig.Params().Len()-1 {
			t = ArrayOf(t)
		}
		fn.Params = append(fn.Params, t)
		fn.Names = append(fn.Names, p.Name())
	}
	res := sig.Results()
	n := res.Len()
	if n > 0 && types.Identical(res.At(n-1).Type(), errorType) {
		fn.Throws = true
		n--
	}
	switch {
	case n == 0:
		fn.Result = Void
	case n == 1:
		fn.Result = c.goType(res.At(0).Type())
	case n == 2 && types.Identical(res.At(1).Type(), types.Typ[types.Bool]):
		if t := c.goType(res.At(0).Type()); t != nil {
			fn.Result = UndefOf(t)
		}
	case n <= MaxTuple:
		// (a, b string, found bool): a tuple, as [a, b, found].
		var members []*Type
		for i := 0; i < n; i++ {
			t := c.goType(res.At(i).Type())
			if t == nil {
				return nil, "it returns " + res.String()
			}
			members = append(members, t)
		}
		fn.Result = TupleOf(members...)
	default:
		return nil, "it returns " + res.String()
	}
	if fn.Result == nil {
		return nil, "it returns " + res.String()
	}
	return fn, ""
}

func commaOK(sig *types.Signature) bool {
	res := sig.Results()
	n := res.Len()
	if n > 0 && types.Identical(res.At(n-1).Type(), errorType) {
		n--
	}
	return n == 2
}

// goCall checks a call of a Go function the program imports.
func (c *Checker) goCall(e *syntax.CallExpr, sym *Symbol) *Type {
	f := sym.GoObj.(*types.Func)
	fn := sym.Type.Func
	c.argsFor(e.Pos, e.Args, fn)
	c.Info.Calls[e] = &CallInfo{Kind: CallGo, Go: &GoCall{Func: f, CommaOK: commaOK(f.Type().(*types.Signature))}}
	if fn.Throws {
		c.noteCall(e.Pos, &FuncInfo{Name: f.FullName(), GoName: f.Name(), Type: fn, checked: true})
	}
	return fn.Result
}

// goMethodCall checks x.M(...) on a Go value.
func (c *Checker) goMethodCall(e *syntax.CallExpr, m *syntax.MemberExpr, recv *Type) *Type {
	obj, _, _ := types.LookupFieldOrMethod(recv.GoT, true, nil, m.Name)
	f, ok := obj.(*types.Func)
	if !ok || !f.Exported() {
		c.errorf(m.Pos, "GODE_TYPE_002", "%s has no method %s", recv, m.Name)
		c.args(e.Args)
		return Invalid
	}
	sig := f.Type().(*types.Signature)
	fn, why := c.goSignature(sig)
	if fn == nil {
		c.errorf(m.Pos, "GODE_SUBSET_001", "%s.%s() cannot be used yet: %s", recv, m.Name, why)
		c.args(e.Args)
		return Invalid
	}
	c.argsFor(e.Pos, e.Args, fn)
	c.Info.Calls[e] = &CallInfo{Kind: CallGo, Recv: recv, Go: &GoCall{Func: f, Method: true, CommaOK: commaOK(sig)}}
	if fn.Throws {
		c.noteCall(e.Pos, &FuncInfo{Name: f.FullName(), GoName: f.Name(), Type: fn, checked: true})
	}
	return fn.Result
}

// goField checks x.F, an exported field of a Go struct.
func (c *Checker) goField(e *syntax.MemberExpr, recv *Type) *Type {
	obj, _, _ := types.LookupFieldOrMethod(recv.GoT, true, nil, e.Name)
	v, ok := obj.(*types.Var)
	if !ok || !v.Exported() {
		if _, isMethod := obj.(*types.Func); isMethod {
			c.errorf(e.Pos, "GODE_SUBSET_001", "%s.%s is a method: call it", recv, e.Name)
		} else {
			c.errorf(e.Pos, "GODE_TYPE_002", "%s has no field %s", recv, e.Name)
		}
		return Invalid
	}
	t := c.goType(v.Type())
	if t == nil {
		c.errorf(e.Pos, "GODE_SUBSET_001", "%s.%s cannot be read yet: its type is %s", recv, e.Name, v.Type())
		return Invalid
	}
	c.Info.Members[e] = &MemberInfo{GoField: v}
	return t
}

// IsGoImport reports whether source is a Go package's import.
func IsGoImport(source string) bool { return strings.HasPrefix(source, goimport.Prefix) }

// GoType is the program's type of a Go type gode maps.
func (info *Info) GoType(t types.Type) *Type {
	c := &Checker{}
	if r := c.goType(t); r != nil {
		return r
	}
	return Invalid
}

// hasMethods reports whether t is a named type, not a struct or an
// interface, with methods.
func hasMethods(t types.Type) bool {
	if _, ok := t.(*types.Named); !ok {
		return false
	}
	switch t.Underlying().(type) {
	case *types.Basic, *types.Struct, *types.Interface:
		return false
	}
	return types.NewMethodSet(types.NewPointer(t)).Len() > 0
}

// HasGoMethods reports whether the Go type t stays a Go value although
// its underlying type is a slice or an array.
func HasGoMethods(t types.Type) bool { return hasMethods(t) }

// newGo checks new T() of an imported Go struct type: its zero value, or a
// pointer to one when the program names T as *T.
func (c *Checker) newGo(e *syntax.NewExpr, t *Type) *Type {
	c.args(e.Args)
	st := t.GoT
	if p, ok := st.(*types.Pointer); ok {
		st = p.Elem()
	}
	if t.Kind != KGo || len(e.Args) > 0 {
		c.errorf(e.Pos, "GODE_SUBSET_001", "new %s() makes a Go struct's zero value, with no arguments; call the package's constructor function", e.Name)
		return Invalid
	}
	if _, ok := st.Underlying().(*types.Struct); !ok {
		c.errorf(e.Pos, "GODE_SUBSET_001", "new %s(): %s is not a struct; call the package's constructor function", e.Name, st)
		return Invalid
	}
	c.Info.GoNews[e] = t
	return t
}
