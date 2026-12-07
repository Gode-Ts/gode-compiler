package check

import (
	"github.com/Gode-Ts/gode-compiler/internal/names"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// ClassInfo is a class of the program. Its instances are Go struct
// pointers with its fields; its methods, getters and setters are Go
// methods; its constructor is a function that makes an instance; its
// static fields are module variables and its static methods functions.
type ClassInfo struct {
	Name   string
	GoName string
	Decl   *syntax.ClassDecl
	Struct *Struct
	Type   *Type
	Ctor   *FuncInfo
	// Methods, Getters and Setters are the instance members by name.
	Methods map[string]*FuncInfo
	Getters map[string]*FuncInfo
	Setters map[string]*FuncInfo
	path    string
}

// goMethodNames are the Go method names the runtime reads on values: a
// method of a class must not take one by accident.
var goMethodNames = map[string]bool{
	"Error": true, "String": true, "MarshalJSON": true, "UnmarshalJSON": true,
	"Keys": true, "GetAny": true, "ISO": true, "GodeClass": true,
}

func methodGoName(name string) string {
	n := names.Exported(goLocal(name))
	if goMethodNames[n] {
		n += "_"
	}
	return n
}

func fieldGoName(name string) string {
	if len(name) > 0 && name[0] == '#' {
		return "Priv" + names.Exported(goLocal(name[1:]))
	}
	return names.Exported(goLocal(name))
}

// declareClasses names the classes of the program, so types can refer to
// them, and reads C.x for the static members of C as the names "C.x".
func (c *Checker) declareClasses(files []*syntax.File) {
	statics := map[string]map[string]bool{}
	for _, f := range files {
		c.path = f.Path
		for _, cd := range f.Classes {
			if cd.Name == "" {
				continue
			}
			if c.module.syms[cd.Name] != nil || c.named[cd.Name] != nil || c.classes[cd.Name] != nil {
				c.errorf(cd.Pos, "GODE_BIND_001", "duplicate symbol %q", cd.Name)
				continue
			}
			ci := &ClassInfo{Name: cd.Name, GoName: names.Exported(goLocal(cd.Name)), Decl: cd, path: f.Path,
				Methods: map[string]*FuncInfo{}, Getters: map[string]*FuncInfo{}, Setters: map[string]*FuncInfo{}}
			ci.Struct = &Struct{Name: cd.Name, GoName: ci.GoName, Class: ci}
			ci.Type = &Type{Kind: KStruct, Struct: ci.Struct}
			c.classes[cd.Name] = ci
			c.module.syms[cd.Name] = &Symbol{Name: cd.Name, GoName: ci.GoName, Kind: SymClass, Type: Invalid, Const: true}
			c.Info.Structs = append(c.Info.Structs, ci.Struct)
			c.Info.Classes = append(c.Info.Classes, ci)
			if cd.Extends != "" {
				c.errorf(cd.ExtendsPos, "GODE_SUBSET_001", "class inheritance (extends) is not supported yet")
			}
			if cd.Abstract {
				c.errorf(cd.Pos, "GODE_SUBSET_001", "abstract classes are not supported yet")
			}
			set := map[string]bool{}
			for _, fd := range cd.Fields {
				if fd.Static {
					set[fd.Name] = true
				}
			}
			for _, m := range cd.Methods {
				if m.Static {
					set[m.Name] = true
				}
			}
			statics[cd.Name] = set
		}
	}
	rewrite := func(e syntax.Expr) syntax.Expr {
		if m, ok := e.(*syntax.MemberExpr); ok && !m.Optional {
			if id, ok := m.X.(*syntax.Ident); ok && statics[id.Name][m.Name] {
				return &syntax.Ident{Pos: m.Pos, Name: id.Name + "." + m.Name}
			}
		}
		return e
	}
	for _, f := range files {
		for _, fd := range f.Funcs {
			syntax.Rewrite(fd, rewrite)
		}
		for _, s := range f.Stmts {
			syntax.Rewrite(s, rewrite)
		}
		for _, cd := range f.Classes {
			syntax.Rewrite(cd, rewrite)
		}
	}
}

// programClassMembers types the fields and declares the methods and constructor
// of a class.
func (c *Checker) programClassMembers(ci *ClassInfo, cd *syntax.ClassDecl) {
	if ci == nil || ci.Decl != cd {
		return
	}
	seen := map[string]bool{}
	this := &Symbol{Name: "this", GoName: "this", Kind: SymParam, Type: ci.Type, Const: true}
	for _, fd := range cd.Fields {
		if fd.Static {
			continue
		}
		if seen[fd.Name] {
			c.errorf(fd.Pos, "GODE_BIND_001", "duplicate property %q", fd.Name)
			continue
		}
		seen[fd.Name] = true
		var t *Type
		switch {
		case fd.Type != nil:
			t = c.resolveType(fd.Type)
		case fd.Value != nil:
			t = c.literalType(fd.Value)
		}
		if t == nil {
			c.errorf(fd.Pos, "GODE_TYPE_001", "property %q needs a type annotation", fd.Name)
			t = Invalid
		}
		ci.Struct.Fields = append(ci.Struct.Fields, &Field{Name: fd.Name, GoName: fieldGoName(fd.Name), Type: t, Optional: fd.Optional, Private: fd.Private})
	}
	method := func(m *syntax.ClassMethod, name, goName string) *FuncInfo {
		decl := &syntax.FuncDecl{Pos: m.Pos, Name: name, Async: m.Async, Params: m.Params, Result: m.Result, Body: m.Body}
		fi := &FuncInfo{Decl: decl, Name: name, GoName: goName, path: c.path, Owner: ci}
		fi.Type = c.signature(m.Pos, name, m.Params, m.Result, m.Async, false)
		for i, p := range m.Params {
			fi.Params = append(fi.Params, &Symbol{Name: p.Name, GoName: goLocal(p.Name), Kind: SymParam, Type: fi.Type.Params[i]})
		}
		if !m.Static {
			fi.Recv, fi.This = ci, this
		}
		if m.Body == nil {
			c.errorf(m.Pos, "GODE_SUBSET_001", "method %q needs a body", name)
			decl.Body = &syntax.Block{Pos: m.Pos}
		}
		c.Info.Funcs = append(c.Info.Funcs, fi)
		return fi
	}
	for _, m := range cd.Methods {
		key := m.Kind + " " + m.Name
		if seen[key] || m.Kind == "method" && (seen[m.Name] || seen["get "+m.Name]) {
			c.errorf(m.Pos, "GODE_BIND_001", "duplicate member %q", m.Name)
			continue
		}
		seen[key] = true
		display := ci.Name + "." + m.Name
		switch {
		case m.Static && m.Kind != "method":
			c.errorf(m.Pos, "GODE_SUBSET_001", "static getters and setters are not supported")
		case m.Static:
			fi := method(m, display, ci.GoName+"_"+names.Exported(goLocal(m.Name)))
			c.funcs[display] = fi
			c.module.syms[display] = &Symbol{Name: display, GoName: fi.GoName, Kind: SymFunc, Type: &Type{Kind: KFunc, Func: fi.Type}, Const: true, Func: fi}
		case m.Kind == "get":
			if len(m.Params) != 0 {
				c.errorf(m.Pos, "GODE_TYPE_002", "a getter takes no parameters")
			}
			ci.Getters[m.Name] = method(m, display, "GodeGet"+names.Exported(goLocal(m.Name)))
		case m.Kind == "set":
			if len(m.Params) != 1 {
				c.errorf(m.Pos, "GODE_TYPE_002", "a setter takes one parameter")
			}
			fi := method(m, display, "GodeSet"+names.Exported(goLocal(m.Name)))
			fi.Type.Result = Void
			ci.Setters[m.Name] = fi
		default:
			ci.Methods[m.Name] = method(m, display, methodGoName(m.Name))
		}
	}
	// The constructor: the parameter properties, then the field
	// initializers, then its body.
	ctor := &syntax.ClassMethod{Pos: cd.Pos, Name: "constructor", Kind: "constructor", Body: &syntax.Block{Pos: cd.Pos}}
	if cd.Ctor != nil {
		ctor = cd.Ctor
	}
	var body []syntax.Stmt
	set := func(pos syntax.Pos, name string, value syntax.Expr) {
		body = append(body, &syntax.AssignStmt{Pos: pos, Op: "=", Target: &syntax.MemberExpr{Pos: pos, X: &syntax.Ident{Pos: pos, Name: "this"}, Name: name}, Value: value})
	}
	for _, p := range ctor.Params {
		if p.Property {
			set(p.Pos, p.Name, &syntax.Ident{Pos: p.Pos, Name: p.Name})
		}
	}
	for _, fd := range cd.Fields {
		if !fd.Static && fd.Value != nil {
			set(fd.Pos, fd.Name, fd.Value)
		}
	}
	if ctor.Body != nil {
		body = append(body, ctor.Body.Stmts...)
	}
	full := *ctor
	full.Body = &syntax.Block{Pos: ctor.Pos, Stmts: body}
	if ctor.Async {
		c.errorf(ctor.Pos, "GODE_TYPE_002", "a constructor cannot be async")
	}
	fi := method(&full, ci.Name, "GodeNew"+ci.GoName)
	fi.Ctor = true
	fi.Type.Result = Void
	ci.Ctor = fi
}

// staticFields declares the static fields of the classes of f as module
// variables named C.x, in order.
func (c *Checker) staticFields(f *syntax.File) {
	for _, cd := range f.Classes {
		ci := c.classes[cd.Name]
		if ci == nil || ci.Decl != cd {
			continue
		}
		for _, fd := range cd.Fields {
			if !fd.Static {
				continue
			}
			name := cd.Name + "." + fd.Name
			c.moduleVar(&syntax.VarStmt{Pos: fd.Pos, Name: name, Type: fd.Type, Value: fd.Value, Const: fd.Readonly})
			if sym := c.module.syms[name]; sym != nil {
				sym.GoName = "mod" + ci.GoName + "_" + names.Exported(goLocal(fd.Name))
			}
		}
	}
}

// classBodies checks the bodies of a class's constructor and methods.
func (c *Checker) classBodies(ci *ClassInfo) {
	if ci == nil {
		return
	}
	c.path = ci.path
	c.ensureBody(ci.Ctor)
	for _, fi := range c.Info.Funcs {
		if fi.Owner == ci {
			c.ensureBody(fi)
		}
	}
}

// literalType is the type of a field initializer written without a type:
// a literal, or new C().
func (c *Checker) literalType(e syntax.Expr) *Type {
	switch e := e.(type) {
	case *syntax.NumberLit:
		return Number
	case *syntax.StringLit, *syntax.TemplateLit:
		return String
	case *syntax.BoolLit:
		return Bool
	case *syntax.UnaryExpr:
		if e.Op == "-" || e.Op == "+" {
			return Number
		}
		if e.Op == "!" {
			return Bool
		}
	case *syntax.RegexLit:
		return RegExpT
	case *syntax.NewExpr:
		if ci := c.classes[e.Name]; ci != nil {
			return ci.Type
		}
		switch e.Name {
		case "Date":
			return DateT
		case "RegExp":
			return RegExpT
		case "Map":
			if len(e.TypeArgs) == 2 {
				return MapOf(c.resolveType(e.TypeArgs[0]), c.resolveType(e.TypeArgs[1]))
			}
		case "Set":
			if len(e.TypeArgs) == 1 {
				return SetOf(c.resolveType(e.TypeArgs[0]))
			}
		}
	case *syntax.ArrayLit:
		if len(e.Elems) > 0 {
			if t := c.literalType(e.Elems[0]); t != nil {
				return ArrayOf(t)
			}
		}
	}
	return nil
}

// classOf returns the class whose instances t holds.
func classOf(t *Type) *ClassInfo {
	if t.Kind == KStruct && t.Struct.Class != nil {
		return t.Struct.Class
	}
	return nil
}

// classMember reads p.name of a class instance that is not a field: a
// getter.
func (c *Checker) classMember(e *syntax.MemberExpr, ci *ClassInfo) (*Type, bool) {
	if g := ci.Getters[e.Name]; g != nil {
		c.Info.Members[e] = &MemberInfo{ClassGetter: g}
		c.noteCall(e.Pos, g)
		return c.funcResult(g), true
	}
	if ci.Setters[e.Name] != nil {
		c.Info.Members[e] = &MemberInfo{}
		c.errorf(e.Pos, "GODE_TYPE_002", "property %q of %s has a setter but no getter", e.Name, ci.Name)
		return Invalid, true
	}
	if ci.Methods[e.Name] != nil {
		c.errorf(e.Pos, "GODE_SUBSET_001", "method %s.%s can only be called; wrap it in an arrow function to pass it", ci.Name, e.Name)
		return Invalid, true
	}
	return nil, false
}

// classMethodCall checks p.method(...) on a class instance.
func (c *Checker) classMethodCall(e *syntax.CallExpr, fn *syntax.MemberExpr, ci *ClassInfo, awaited bool) (*Type, bool) {
	fi := ci.Methods[fn.Name]
	if fi == nil {
		return nil, false
	}
	t := c.userCall(e, fi, awaited)
	return t, true
}

// newClass checks new C(...).
func (c *Checker) newClass(e *syntax.NewExpr, ci *ClassInfo) *Type {
	if len(e.TypeArgs) > 0 {
		c.errorf(e.Pos, "GODE_TYPE_002", "%s takes no type arguments", ci.Name)
	}
	c.Info.News[e] = ci.Ctor
	c.noteCall(e.Pos, ci.Ctor)
	c.argsFor(e.Pos, e.Args, ci.Ctor.Type)
	return ci.Type
}
