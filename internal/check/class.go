package check

import (
	"slices"
	"sort"
	"strings"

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
	// Written is the name as the source wrote it, where the compiler
	// gave the class another in the program (ZentraError, named
	// ZentraError_runtimeErrors as a class of a workspace package); ""
	// when it is Name.
	Written string
	// generic is the generic class this is an instance of, and TypeArgs
	// the arguments of its type parameters.
	generic  *genericClass
	TypeArgs []*Type
	Decl     *syntax.ClassDecl
	Struct   *Struct
	Type     *Type
	Ctor     *FuncInfo
	// Methods, Getters and Setters are the instance members by name.
	Methods map[string]*FuncInfo
	Getters map[string]*FuncInfo
	Setters map[string]*FuncInfo
	// Statics are its static methods by name (not generic ones), which
	// the class as a value holds.
	Statics map[string]*FuncInfo
	// Parent is the class it extends, and Children the classes that
	// extend it.
	Parent   *ClassInfo
	Children []*ClassInfo
	// Interfaces are the object types of implements I, which an
	// instance passes as.
	Interfaces []*Struct
	implPos    []syntax.Pos
	Abstract   bool
	// ErrorBase marks a class that extends Error: its instances have a
	// message and a name and can be thrown.
	ErrorBase bool
	// below holds the members ("method m", "get m", "set m") a class
	// under this one declares: a call through this class runs the
	// instance's own.
	below           map[string]bool
	membersDone     bool
	interfacesDone  bool
	membersChecking bool
	path            string
}

// IsA reports whether instances of ci are instances of other.
func (ci *ClassInfo) IsA(other *ClassInfo) bool {
	for k := ci; k != nil; k = k.Parent {
		if k == other {
			return true
		}
	}
	return false
}

// Root is the class at the top of ci's hierarchy.
func (ci *ClassInfo) Root() *ClassInfo {
	k := ci
	for k.Parent != nil {
		k = k.Parent
	}
	return k
}

// Hierarchy reports whether ci extends or is extended: its instances
// then know their own class.
func (ci *ClassInfo) Hierarchy() bool {
	r := ci.Root()
	return len(r.Children) > 0 || r.ErrorBase
}

// IsError reports whether ci extends Error.
func (ci *ClassInfo) IsError() bool {
	return ci.Root().ErrorBase
}

// Dispatches reports whether a call of the member key ("method m",
// "get m", "set m") through ci must find the instance's own: a class
// under ci declares it.
func (ci *ClassInfo) Dispatches(key string) bool {
	return ci.below[key]
}

// Method, Getter and Setter find a member in ci or the classes it
// extends.
func (ci *ClassInfo) Method(name string) *FuncInfo {
	for k := ci; k != nil; k = k.Parent {
		if fi := k.Methods[name]; fi != nil {
			return fi
		}
	}
	return nil
}

// settleResults infers the results of the methods of t's class, and its
// parents', that declare none and are not checked yet: an instance passed
// as a port is read method by method, as new Repository(db) where its
// getFacts(input) { return ResultAsync.fromPromise(...) } is a port's.
func (c *Checker) settleResults(t *Type) {
	t = NonNull(t)
	if t.Kind != KStruct || t.Struct == nil || t.Struct.Class == nil {
		return
	}
	for k := t.Struct.Class; k != nil; k = k.Parent {
		names := make([]string, 0, len(k.Methods))
		for name := range k.Methods {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			if fi := k.Methods[name]; fi.Type != nil && fi.Type.Result == nil && !fi.checking {
				c.funcResult(fi)
			}
		}
	}
}

// A getter and a setter come from the nearest class that declares
// either: declaring only the getter again hides the setter.
func (ci *ClassInfo) accessors(name string) *ClassInfo {
	for k := ci; k != nil; k = k.Parent {
		if k.Getters[name] != nil || k.Setters[name] != nil {
			return k
		}
	}
	return nil
}

func (ci *ClassInfo) Getter(name string) *FuncInfo {
	if k := ci.accessors(name); k != nil {
		return k.Getters[name]
	}
	return nil
}

func (ci *ClassInfo) Setter(name string) *FuncInfo {
	if k := ci.accessors(name); k != nil {
		return k.Setters[name]
	}
	return nil
}

// member finds the member key ("method m", "get m", "set m").
func (ci *ClassInfo) member(key string) *FuncInfo {
	kind, name, _ := strings.Cut(key, " ")
	switch kind {
	case "get":
		return ci.Getter(name)
	case "set":
		return ci.Setter(name)
	}
	return ci.Method(name)
}

// own lists the members ci declares, by key, in order.
func (ci *ClassInfo) own() ([]string, []*FuncInfo) {
	var keys []string
	var fis []*FuncInfo
	for _, m := range ci.Decl.Methods {
		if m.Static || m.Kind == "constructor" {
			continue
		}
		key := m.Kind + " " + m.Name
		if fi := ci.member(key); fi != nil && fi.Owner == ci && !slices.Contains(keys, key) {
			keys = append(keys, key)
			fis = append(fis, fi)
		}
	}
	return keys, fis
}

// goMethodNames are the Go method names the runtime reads on values: a
// method of a class must not take one by accident.
var goMethodNames = map[string]bool{
	"Error": true, "String": true, "MarshalJSON": true, "UnmarshalJSON": true,
	"Keys": true, "GetAny": true, "ISO": true, "GodeClass": true,
}

func methodGoName(name string) string {
	if len(name) > 0 && name[0] == '#' {
		return fieldGoName(name)
	}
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
	staticGets := map[string]bool{}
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
				if m.Static && m.Kind == "get" {
					staticGets[cd.Name+"."+m.Name] = true
				}
			}
			statics[cd.Name] = set
			if len(cd.TypeParams) > 0 {
				c.declareGenericClass(f.Path, cd)
				continue
			}
			ci := &ClassInfo{Name: cd.Name, GoName: c.typeGoName(cd.Name), Decl: cd, path: f.Path,
				Methods: map[string]*FuncInfo{}, Getters: map[string]*FuncInfo{}, Setters: map[string]*FuncInfo{}}
			ci.Struct = &Struct{Name: cd.Name, GoName: ci.GoName, Class: ci}
			ci.Type = &Type{Kind: KStruct, Struct: ci.Struct}
			c.classes[cd.Name] = ci
			c.module.syms[cd.Name] = &Symbol{Name: cd.Name, GoName: ci.GoName, Kind: SymClass, Type: Invalid, Const: true}
			c.Info.Structs = append(c.Info.Structs, ci.Struct)
			c.Info.Classes = append(c.Info.Classes, ci)
			ci.Abstract = cd.Abstract
		}
	}
	// Class.member is written as the name it is declared as before any
	// instance of a generic class copies the declaration.
	rewrite := func(e syntax.Expr) syntax.Expr {
		if m, ok := e.(*syntax.MemberExpr); ok && !m.Optional {
			if id, ok := m.X.(*syntax.Ident); ok && statics[id.Name][m.Name] {
				name := &syntax.Ident{Pos: m.Pos, Name: id.Name + "." + m.Name}
				if staticGets[name.Name] {
					// A static getter: a call of it.
					return &syntax.CallExpr{Pos: m.Pos, Fn: name}
				}
				return name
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
	// The classes that extend a class (or Error) first, then those that
	// extend an instance of a generic class: making the instance types
	// the members of the classes it extends, which have their parents
	// then.
	ordered := make([]*ClassInfo, 0, len(c.Info.Classes))
	for _, generic := range []bool{false, true} {
		for _, ci := range c.Info.Classes {
			if (c.genericClasses[ci.Decl.Extends] != nil) == generic {
				ordered = append(ordered, ci)
			}
		}
	}
	for _, ci := range ordered {
		cd := ci.Decl
		if cd.Extends == "" {
			continue
		}
		c.path = ci.path
		p := c.classes[cd.Extends]
		if gc := c.genericClasses[cd.Extends]; gc != nil {
			// extends Store<Product>: that instance of the generic class.
			var args []*Type
			for _, te := range cd.ExtendsArgs {
				args = append(args, c.resolveType(te))
			}
			if p = c.classInstance(cd.ExtendsPos, gc, args); p == nil {
				continue
			}
		} else if len(cd.ExtendsArgs) > 0 {
			c.errorf(cd.ExtendsPos, "GODE_TYPE_002", "%s takes no type arguments", cd.Extends)
		}
		if p == nil && cd.Extends == "Error" {
			ci.ErrorBase = true
			continue
		}
		if p == nil {
			c.errorf(cd.ExtendsPos, "GODE_SUBSET_001", "class %s can only extend a class of the program", cd.Name)
			continue
		}
		if p.IsA(ci) {
			c.errorf(cd.ExtendsPos, "GODE_TYPE_002", "class %s extends itself", cd.Name)
			continue
		}
		ci.Parent = p
		p.Children = append(p.Children, ci)
	}
}

// programClassMembers types the fields and declares the methods and constructor
// of a class.
func (c *Checker) programClassMembers(ci *ClassInfo, cd *syntax.ClassDecl) {
	if ci == nil || ci.Decl != cd || ci.membersDone || ci.membersChecking {
		return
	}
	ci.membersChecking = true
	savedThis := c.thisClass
	c.thisClass = ci
	defer func() { ci.membersDone, c.thisClass = true, savedThis }()
	if p := ci.Parent; p != nil {
		saved := c.path
		c.path = p.path
		c.programClassMembers(p, p.Decl)
		c.path = saved
		// The instance has the parent's properties first.
		ci.Struct.Fields = append(ci.Struct.Fields, p.Struct.Fields...)
	}
	if ci.ErrorBase {
		// Error's: written by neither console.log nor JSON.stringify here.
		ci.Struct.Fields = append(ci.Struct.Fields,
			&Field{Name: "message", GoName: "Message", Type: String, Private: true},
			&Field{Name: "name", GoName: "Name", Type: String, Private: true},
			&Field{Name: "cause", GoName: "Cause", Type: Unknown, Optional: true, Private: true})
	}
	seen := map[string]bool{}
	inherited := map[string]*Field{}
	for _, f := range ci.Struct.Fields {
		inherited[f.Name] = f
	}
	this := &Symbol{Name: "this", GoName: "this", Kind: SymParam, Type: ci.Type, Const: true}
	var super *Symbol
	if ci.Parent != nil {
		super = &Symbol{Name: "super", GoName: "this." + ci.Parent.GoName, Kind: SymParam, Type: ci.Parent.Type, Const: true}
	}
	for _, fd := range cd.Fields {
		if fd.Static {
			continue
		}
		if seen[fd.Name] {
			c.errorf(fd.Pos, "GODE_BIND_001", "duplicate property %q", fd.Name)
			continue
		}
		seen[fd.Name] = true
		if f := inherited[fd.Name]; f != nil {
			// sound = "woof" again in the class that extends: the same
			// property, set by this constructor.
			if fd.Type != nil && !Identical(c.resolveType(fd.Type), f.Type) {
				c.errorf(fd.Pos, "GODE_TYPE_002", "property %q must keep the type %s of the class it extends", fd.Name, f.Type)
			}
			continue
		}
		var t *Type
		switch {
		case fd.Type != nil:
			t = c.resolveType(fd.Type)
		case fd.Value != nil:
			t = c.literalType(fd.Value)
		case fd.Default != nil:
			t = c.literalType(fd.Default)
		}
		if t == nil {
			c.errorf(fd.Pos, "GODE_TYPE_001", "property %q needs a type annotation", fd.Name)
			t = Invalid
		}
		ci.Struct.Fields = append(ci.Struct.Fields, &Field{Name: fd.Name, GoName: fieldGoName(fd.Name), Type: t, Optional: fd.Optional, Private: fd.Private, Unset: fd.Unset})
	}
	method := func(m *syntax.ClassMethod, name, goName string) *FuncInfo {
		decl := &syntax.FuncDecl{Pos: m.Pos, Name: name, Async: m.Async, Params: m.Params, Result: m.Result, Body: m.Body, Generator: m.Generator}
		fi := &FuncInfo{Decl: decl, Name: name, GoName: goName, path: c.path, Owner: ci}
		fi.Type = c.signature(m.Pos, name, m.Params, m.Result, m.Async, false)
		if m.Generator {
			switch {
			case m.Async:
				c.errorf(m.Pos, "GODE_SUBSET_001", "async generators are not supported yet")
			case m.Kind != "method":
				c.errorf(m.Pos, "GODE_SUBSET_001", "a getter, setter or constructor cannot be a generator")
			case fi.Type.Result == nil || fi.Type.Result.Kind != KIter:
				c.errorf(m.Pos, "GODE_TYPE_001", "generator %q needs its type, as Generator<T>", name)
				fi.Type.Result = IterOf(Invalid)
			}
		}
		c.params(fi, m.Params)
		if !m.Static {
			fi.Recv, fi.This, fi.Super = ci, this, super
		}
		if m.Body == nil {
			switch {
			case m.Abstract && !ci.Abstract:
				c.errorf(m.Pos, "GODE_TYPE_002", "abstract method %q of a class that is not abstract", name)
			case m.Abstract:
				fi.Abstract = true
				if m.Result == nil {
					c.errorf(m.Pos, "GODE_TYPE_001", "abstract method %q needs a return type annotation", name)
					fi.Type.Result = Invalid
				}
			default:
				c.errorf(m.Pos, "GODE_SUBSET_001", "method %q needs a body", name)
			}
			decl.Body = &syntax.Block{Pos: m.Pos}
			fi.checked = fi.Abstract
		}
		c.Info.Funcs = append(c.Info.Funcs, fi)
		return fi
	}
	for _, m := range cd.Methods {
		key := m.Kind + " " + m.Name
		if m.Static {
			// A static member and an instance member may share a name,
			// as Response.json() and response.json().
			key = "static " + key
		}
		if seen[key] || !m.Static && m.Kind == "method" && (seen[m.Name] || seen["get "+m.Name]) {
			c.errorf(m.Pos, "GODE_BIND_001", "duplicate member %q", m.Name)
			continue
		}
		seen[key] = true
		display := ci.Name + "." + m.Name
		switch {
		case m.Static && m.Kind == "set":
			c.errorf(m.Pos, "GODE_SUBSET_001", "static setters are not supported")
		case m.Static && m.Kind == "get" && len(m.Params) != 0:
			c.errorf(m.Pos, "GODE_TYPE_002", "a getter takes no parameters")
		case m.Static && len(m.TypeParams) > 0 && !m.StaticBlock && m.Kind == "method":
			// A generic static method is a generic function of the
			// program named Class.method.
			fd := &syntax.FuncDecl{Pos: m.Pos, Name: display, Async: m.Async, Params: m.Params, Result: m.Result, Body: m.Body, TypeParams: m.TypeParams, ThisType: m.ThisType}
			c.declareGenericAs(fd, ci.GoName+"_"+names.Exported(goLocal(m.Name)))
		case m.Static:
			fi := method(m, display, ci.GoName+"_"+names.Exported(goLocal(m.Name)))
			if m.StaticBlock {
				c.Info.StaticInits = append(c.Info.StaticInits, fi)
			} else if m.Kind == "method" {
				if ci.Statics == nil {
					ci.Statics = map[string]*FuncInfo{}
				}
				ci.Statics[m.Name] = fi
			}
			c.funcs[display] = fi
			c.module.syms[display] = &Symbol{Name: display, GoName: fi.GoName, Kind: SymFunc, Type: &Type{Kind: KFunc, Func: fi.Type}, Const: true, Func: fi}
		case m.Kind == "get":
			if len(m.Params) != 0 {
				c.errorf(m.Pos, "GODE_TYPE_002", "a getter takes no parameters")
			}
			ci.Getters[m.Name] = method(m, display, "GodeGet"+fieldGoName(m.Name))
		case m.Kind == "set":
			if len(m.Params) != 1 {
				c.errorf(m.Pos, "GODE_TYPE_002", "a setter takes one parameter")
			}
			fi := method(m, display, "GodeSet"+fieldGoName(m.Name))
			fi.Type.Result = Void
			ci.Setters[m.Name] = fi
		case len(m.TypeParams) > 0:
			ci.Methods[m.Name] = c.genericMethod(ci, m, display, this, super)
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
	// before runs ahead of the properties: in a class that extends
	// another, the statements up to super(...).
	var before []syntax.Stmt
	if p := ci.Parent; p != nil && p.Ctor != nil || ci.ErrorBase {
		var parentParams []*syntax.Param
		if p != nil {
			parentParams = p.Ctor.Decl.Params
		} else {
			// Error(message?: string)
			parentParams = []*syntax.Param{{Pos: cd.Pos, Name: "message", Optional: true, Type: &syntax.TypeExpr{Pos: cd.Pos, Kind: syntax.TypeName, Name: "string"}}}
		}
		if cd.Ctor == nil {
			// constructor(...args) { super(...args) }
			call := &syntax.CallExpr{Pos: cd.Pos, Fn: &syntax.Ident{Pos: cd.Pos, Name: "super"}}
			for _, pp := range parentParams {
				q := *pp
				q.Property, q.Readonly = false, false
				ctor.Params = append(ctor.Params, &q)
				call.Args = append(call.Args, &syntax.Ident{Pos: cd.Pos, Name: pp.Name})
			}
			before = []syntax.Stmt{&syntax.ExprStmt{Pos: cd.Pos, X: call}}
		} else {
			at := -1
			for i, s := range ctor.Body.Stmts {
				if es, ok := s.(*syntax.ExprStmt); ok {
					if call, ok := es.X.(*syntax.CallExpr); ok {
						if id, ok := call.Fn.(*syntax.Ident); ok && id.Name == "super" {
							at = i
							break
						}
					}
				}
			}
			if at < 0 {
				c.errorf(ctor.Pos, "GODE_SUBSET_001", "the constructor of %s must call super(...) as a statement of its own", ci.Name)
			} else {
				before = ctor.Body.Stmts[:at+1]
				rest := *ctor.Body
				rest.Stmts = ctor.Body.Stmts[at+1:]
				copied := *ctor
				copied.Body = &rest
				ctor = &copied
			}
		}
	}
	body := append([]syntax.Stmt(nil), before...)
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

// classOverrides notes, for each class, the members a class under it
// declares again, and checks that a class that is not abstract has a
// body for every method.
func (c *Checker) classOverrides() {
	for _, ci := range c.Info.Classes {
		if !ci.membersDone {
			continue
		}
		keys, _ := ci.own()
		for _, key := range keys {
			for a := ci.Parent; a != nil; a = a.Parent {
				if a.below == nil {
					a.below = map[string]bool{}
				}
				a.below[key] = true
			}
		}
	}
	for _, ci := range c.Info.Classes {
		if ci.Abstract || !ci.membersDone {
			continue
		}
		for a := ci; a != nil; a = a.Parent {
			_, fis := a.own()
			for _, fi := range fis {
				name := strings.TrimPrefix(fi.Name, a.Name+".")
				if fi.Abstract && ci.Method(name).Abstract {
					c.path = ci.path
					c.errorf(ci.Decl.Pos, "GODE_TYPE_002", "class %s must implement the abstract method %s", ci.Name, name)
				}
			}
		}
	}
}

// linkOverrides checks that a member declared again keeps its type, and
// joins the two in the call graph: a call of either may run the other,
// so both throw, and lock, if either does.
func (c *Checker) linkOverrides() {
	for _, ci := range c.Info.Classes {
		if ci.Parent == nil || !ci.membersDone {
			continue
		}
		keys, fis := ci.own()
		for i, key := range keys {
			fi := fis[i]
			base := ci.Parent.member(key)
			if base == nil {
				continue
			}
			c.path = ci.path
			c.funcResult(base)
			c.funcResult(fi)
			if !Identical(&Type{Kind: KFunc, Func: fi.Type}, &Type{Kind: KFunc, Func: base.Type}) && !resultOverride(fi.Type, base.Type) {
				c.errorf(fi.Decl.Pos, "GODE_TYPE_002", "%s must have the type of %s, which it overrides: %s", fi.Name, base.Name, &Type{Kind: KFunc, Func: base.Type})
				continue
			}
			base.calls = append(base.calls, fi)
			base.throwCalls = append(base.throwCalls, fi)
			fi.calls = append(fi.calls, base)
			fi.throwCalls = append(fi.throwCalls, base)
		}
	}
}

// superCall checks super(...) in the constructor of a class that extends
// another.
func (c *Checker) superCall(e *syntax.CallExpr) *Type {
	var fi *FuncInfo
	if c.fn != nil && c.fn.arrow == nil {
		fi = c.fn.info
	}
	if fi != nil && fi.Ctor && fi.Recv.ErrorBase {
		// super(message): Error's constructor.
		c.Info.ErrorSupers[e] = true
		if len(e.Args) > 2 {
			c.errorf(e.Pos, "GODE_SUBSET_001", "super(...) of Error takes the message and the options")
		}
		for i, a := range e.Args {
			if i == 1 {
				// super(message, options): options of ErrorOptions, or
				// of an interface that extends it, whose cause is kept.
				t := c.expr(a, c.errorOptionsType())
				if st := NonNull(t); st.Kind != KStruct {
					c.errorf(a.ExprPos(), "GODE_TYPE_002", "the options of Error are an object, as { cause }, not %s", t)
				}
				continue
			}
			c.want(a, c.expr(a, String), UndefOf(String))
		}
		return Void
	}
	if fi == nil || !fi.Ctor || fi.Recv.Parent == nil || fi.Recv.Parent.Ctor == nil {
		c.errorf(e.Pos, "GODE_TYPE_002", "super(...) can only be called in the constructor of a class that extends another")
		c.args(e.Args)
		return Invalid
	}
	p := fi.Recv.Parent.Ctor
	c.Info.Supers[e] = p
	c.noteCall(e.Pos, p)
	c.argsFor(e.Pos, e.Args, p.Type)
	return Void
}

// instanceOf checks x instanceof C.
func (c *Checker) instanceOf(e *syntax.BinaryExpr) *Type {
	x := c.expr(e.X, nil)
	if m, ok := e.Y.(*syntax.MemberExpr); ok {
		if y := c.expr(m, nil); y.Kind == KLib && y.Lib == LibZodErrorID {
			// e instanceof z.ZodError: the error parse throws.
			if x.Kind != KError && x.Kind != KUnknown && x.Kind != KInvalid {
				c.errorf(e.Pos, "GODE_SUBSET_001", "instanceof z.ZodError needs an error on the left, not %s", x)
			}
			c.Info.InstanceOf[e] = nil
			c.Info.ErrorNames[e] = "ZodError"
			c.Info.NarrowTypes[e] = LibType(LibZodError)
			return Bool
		}
	}
	id, ok := e.Y.(*syntax.Ident)
	if ok && NativeErrors[id.Name] && c.classes[id.Name] == nil {
		// e instanceof RangeError: an error of that name.
		if from := classOf(NonNull(x)); x.Kind != KError && x.Kind != KUnknown && x.Kind != KInvalid && (from == nil || !from.IsError()) {
			c.errorf(e.Pos, "GODE_SUBSET_001", "instanceof %s needs an error on the left, not %s", id.Name, x)
		}
		c.Info.InstanceOf[e] = nil
		c.Info.ErrorNames[e] = id.Name
		if x.Kind == KUnknown {
			c.Info.NarrowTypes[e] = ErrorT
		}
		return Bool
	}
	if ok && id.Name == "Error" && c.classes["Error"] == nil {
		// Any error is an Error: InstanceOf maps e to nil.
		if et := MixedError(NonNull(x)); et != nil && IsMixedUnion(NonNull(x)) {
			// client instanceof Error, of PrismaClient | Error: the error.
			c.Info.InstanceOf[e] = nil
			c.Info.NarrowTypes[e] = et
			return Bool
		}
		if from := classOf(NonNull(x)); x.Kind != KError && x.Kind != KInvalid && x.Kind != KUnknown && (from == nil || !from.IsError()) {
			c.errorf(e.Pos, "GODE_SUBSET_001", "instanceof Error needs an error on the left, not %s", x)
		}
		c.Info.InstanceOf[e] = nil
		if x.Kind == KUnknown {
			// error: unknown, as a catch's in strict TypeScript: an Error
			// where it is one.
			c.Info.NarrowTypes[e] = ErrorT
		}
		return Bool
	}
	if ok && id.Name == "Promise" && c.classes["Promise"] == nil {
		// result instanceof Promise, of T | Promise<T>: a promise the
		// program holds is settled, its value, so never.
		c.Info.InstanceOf[e] = nil
		c.Info.ErrorNames[e] = "Promise"
		return Bool
	}
	if ok && id.Name == "Date" && c.classes["Date"] == nil {
		// value instanceof Date, of string | Date or unknown: a Date.
		u := NonNull(x)
		if x.Kind != KInvalid && x.Kind != KUnknown && x.Kind != KDate && !(IsMixedUnion(u) && slices.ContainsFunc(u.Members, func(m *Type) bool { return m.Kind == KDate })) {
			c.errorf(e.Pos, "GODE_SUBSET_001", "instanceof Date needs a Date, an unknown or a union with Date on the left, not %s", x)
		}
		c.Info.InstanceOf[e] = nil
		c.Info.NarrowTypes[e] = DateT
		return Bool
	}
	if ok && c.genericClasses[id.Name] != nil {
		gc := c.genericClasses[id.Name]
		if sym := c.scope.lookup(id.Name); sym != nil && sym.Kind == SymClass {
			// handler instanceof ZentraCommandHandlerBase, of a generic
			// class: an instance of any of its instances.
			if !instanceOfOperand(x) {
				c.errorf(e.Pos, "GODE_SUBSET_001", "instanceof needs an instance of a class of the program on the left, not %s", x)
			}
			c.Info.InstanceOfGeneric[e] = gc
			return Bool
		}
	}
	var ci *ClassInfo
	if ok {
		ci = c.classes[id.Name]
		if sym := c.scope.lookup(id.Name); sym == nil || sym.Kind != SymClass {
			ci = nil
		}
	}
	if ci == nil {
		c.errorf(e.Y.ExprPos(), "GODE_SUBSET_001", "instanceof needs a class of the program on the right")
		return Bool
	}
	from := classOf(NonNull(x))
	if u := NonNull(x); IsMixedUnion(u) {
		// client instanceof PrismaClient, of PrismaClient | Error, init
		// instanceof Headers, of Headers | Record<string, string>, or
		// entry instanceof File, of string | File.
		for _, m := range u.Members {
			if k := classOf(m); k != nil && (ci.IsA(k) || k.IsA(ci)) {
				c.Info.InstanceOf[e] = ci
				c.Info.NarrowTypes[e] = m
				if ci != k {
					c.Info.NarrowTypes[e] = ci.Type
				}
				return Bool
			}
		}
	}
	switch {
	case x.Kind == KInvalid:
	case x.Kind == KError && ci.IsError():
		// catch (e) { if (e instanceof HttpError) ... }
		c.Info.InstanceOf[e] = ci
	case x.Kind == KUnknown && len(x.Members) == 0:
		// failure(error: unknown) { if (error instanceof DomainError) ... }
		c.Info.InstanceOf[e] = ci
	case from == nil && implementedView(x):
		// handler instanceof CreateTaskHandler, of a port a class
		// implements: the instance it was made of.
		c.Info.InstanceOf[e] = ci
	case from == nil:
		c.errorf(e.Pos, "GODE_SUBSET_001", "instanceof needs an instance of a class of the program on the left, not %s", x)
	case !ci.IsA(from) && !from.IsA(ci):
		c.errorf(e.Pos, "GODE_TYPE_002", "a %s is never a %s", from.Name, ci.Name)
	default:
		c.Info.InstanceOf[e] = ci
	}
	return Bool
}

// earlyStatic declares, of Class.member read in code checked before the
// classes' members and their static fields (a function another file's
// type reads first), that class's methods, or that static field; nil if
// it is no such member.
func (c *Checker) earlyStatic(name string) *Symbol {
	class, member, ok := strings.Cut(name, ".")
	if !ok || c.varsPhase && c.staticsDone {
		return nil
	}
	ci := c.classes[class]
	if ci == nil || ci.Decl == nil {
		return nil
	}
	saved := c.path
	defer func() { c.path = saved }()
	c.path = ci.path
	if ci.Ctor == nil {
		// Envelope.create(input): the class's methods, statics among
		// them, now, as classMethodCall reads its methods.
		c.programClassMembers(ci, ci.Decl)
		if sym := c.scope.lookup(name); sym != nil {
			return sym
		}
	}
	for _, fd := range ci.Decl.Fields {
		if fd.Static && fd.Name == member && c.module.syms[name] == nil {
			// Envelope.instance: the static field, as staticFields
			// declares it, which then leaves it.
			savedScope, savedFn := c.scope, c.fn
			c.scope, c.fn = c.module, nil
			c.staticField(ci.Decl, ci.GoName, fd)
			c.scope, c.fn = savedScope, savedFn
			return c.module.syms[name]
		}
	}
	return nil
}

// staticFields declares the static fields of the classes of f as module
// variables named C.x, in order.
func (c *Checker) staticFields(f *syntax.File) {
	for _, cd := range f.Classes {
		goName := ""
		if ci := c.classes[cd.Name]; ci != nil && ci.Decl == cd {
			goName = ci.GoName
		} else if gc := c.genericClasses[cd.Name]; gc != nil && gc.decl == cd {
			goName = gc.goName
		} else {
			continue
		}
		for _, fd := range cd.Fields {
			if !fd.Static || c.module.syms[cd.Name+"."+fd.Name] != nil {
				// Not static, or declared already, by a function read
				// first (earlyStatic).
				continue
			}
			c.staticField(cd, goName, fd)
		}
	}
	c.staticsDone = true
}

// staticField declares a static field of a class as the module variable
// C.x.
func (c *Checker) staticField(cd *syntax.ClassDecl, goName string, fd *syntax.ClassField) {
	name := cd.Name + "." + fd.Name
	if fd.Value != nil {
		c.declareLiteralConsts(fd.Value)
	}
	c.moduleVar(&syntax.VarStmt{Pos: fd.Pos, Name: name, Type: fd.Type, Value: fd.Value, Const: fd.Readonly})
	if sym := c.module.syms[name]; sym != nil {
		sym.GoName = "mod" + goName + "_" + names.Exported(goLocal(fd.Name))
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
	case *syntax.AssertExpr:
		if e.Op == "const" {
			// version = 2 as const: the literal's type, kept as its kind.
			return c.literalType(e.X)
		}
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
		case "WeakSet":
			// seen = new WeakSet<object>(), as a parameter's default.
			if len(e.TypeArgs) == 1 && c.scope.lookup("WeakSet") == nil {
				return c.weakSetType(e.Pos, c.resolveType(e.TypeArgs[0]))
			}
		}
	case *syntax.ArrayLit:
		if len(e.Elems) > 0 {
			if t := c.literalType(e.Elems[0]); t != nil {
				return ArrayOf(t)
			}
		}
	case *syntax.CallExpr:
		// pricing = pricingFor(serviceType): what a function of the
		// program says it returns.
		if id, ok := e.Fn.(*syntax.Ident); ok && c.scope.lookup(id.Name) == c.module.syms[id.Name] {
			if tf, ok := c.topFuncs[id.Name]; ok && tf.decl.Result != nil && len(tf.decl.TypeParams) == 0 && !tf.decl.Async {
				return c.resolveType(tf.decl.Result)
			}
		}
	case *syntax.Ident:
		// fallback = DEFAULT_MESSAGE: the type of a top-level constant
		// given a literal, or one written.
		if top := c.topVars[e.Name]; top != nil && top.stmt.Const && c.scope.lookup(e.Name) == c.module.syms[e.Name] {
			if top.stmt.Type != nil {
				return c.resolveType(top.stmt.Type)
			}
			if top.stmt.Value != nil && top.stmt.Value != syntax.Expr(e) {
				return c.literalType(top.stmt.Value)
			}
		}
	}
	return nil
}

// ClassOf returns the class whose instances t, or t | null, holds.
func ClassOf(t *Type) *ClassInfo {
	return classOf(NonNull(t))
}

// MemberKey names a member for Dispatches: "method m", "get m", "set m".
func (fi *FuncInfo) MemberKey() string {
	name := fi.Name
	if fi.Owner != nil {
		name = strings.TrimPrefix(name, fi.Owner.Name+".")
	}
	switch {
	case strings.HasPrefix(fi.GoName, "GodeGet"):
		return "get " + name
	case strings.HasPrefix(fi.GoName, "GodeSet"):
		return "set " + name
	}
	return "method " + name
}

// Own lists the instance members ci declares.
func (ci *ClassInfo) Own() []*FuncInfo {
	_, fis := ci.own()
	return fis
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
	if g := ci.Getter(e.Name); g != nil {
		c.Info.Members[e] = &MemberInfo{ClassGetter: g}
		c.noteCall(e.Pos, g)
		return c.funcResult(g), true
	}
	if ci.Setter(e.Name) != nil {
		c.Info.Members[e] = &MemberInfo{}
		c.errorf(e.Pos, "GODE_TYPE_002", "property %q of %s has a setter but no getter", e.Name, ci.Name)
		return Invalid, true
	}
	if ci.Method(e.Name) != nil {
		c.errorf(e.Pos, "GODE_SUBSET_001", "method %s.%s can only be called; wrap it in an arrow function to pass it", ci.Name, e.Name)
		return Invalid, true
	}
	return nil, false
}

// classMethodCall checks p.method(...) on a class instance.
func (c *Checker) classMethodCall(e *syntax.CallExpr, fn *syntax.MemberExpr, ci *ClassInfo, awaited bool) (*Type, bool) {
	fi := ci.Method(fn.Name)
	if fi == nil && ci.Ctor == nil && ci.Decl != nil {
		// x.toString() in code checked before the classes' members (a
		// getter a type reads): x's class's, now, as newClass does.
		saved := c.path
		c.path = ci.path
		c.programClassMembers(ci, ci.Decl)
		c.path = saved
		fi = ci.Method(fn.Name)
	}
	if fi == nil {
		return nil, false
	}
	t := c.userCall(e, fi, awaited)
	return t, true
}

// newClass checks new C(...).
func (c *Checker) newClass(e *syntax.NewExpr, ci *ClassInfo) *Type {
	if len(e.TypeArgs) > 0 && ci.generic == nil {
		c.errorf(e.Pos, "GODE_TYPE_002", "%s takes no type arguments", ci.Name)
	}
	if ci.Abstract {
		c.errorf(e.Pos, "GODE_TYPE_002", "cannot create an instance of the abstract class %s", ci.Name)
	}
	if ci.Ctor == nil && ci.Decl != nil {
		// new C(...) in a function whose result a type reads (typeof f),
		// checked before the classes' members: C's, now.
		saved := c.path
		c.path = ci.path
		c.programClassMembers(ci, ci.Decl)
		c.path = saved
	}
	if ci.Ctor == nil {
		c.errorf(e.Pos, "GODE_TYPE_001", "new %s, of a class not known yet here (a function a type reads with typeof); give the function a return type", ci.Name)
		c.args(e.Args)
		return ci.Type
	}
	c.Info.News[e] = ci.Ctor
	c.noteCall(e.Pos, ci.Ctor)
	c.argsFor(e.Pos, e.Args, ci.Ctor.Type)
	return ci.Type
}

// Implements reports whether ci, or a class it extends, implements the
// interface st.
func (ci *ClassInfo) Implements(st *Struct) bool {
	for k := ci; k != nil; k = k.Parent {
		if slices.Contains(k.Interfaces, st) {
			return true
		}
	}
	return ci.ErasedOf(st) != nil
}

// ErasedOf is, for st a generic interface of type arguments all unknown,
// as Handler<unknown, unknown>, the instance of it ci, or a class it
// extends, implements, as Handler<string, number>: its instances pass as
// st, as TypeScript's methods take their parameters bivariantly. Nil
// for another.
func (ci *ClassInfo) ErasedOf(st *Struct) *Struct {
	if st.Of == nil || len(st.Args) == 0 {
		return nil
	}
	for _, a := range st.Args {
		if a.Kind != KUnknown || len(a.Members) > 0 {
			return nil
		}
	}
	for k := ci; k != nil; k = k.Parent {
		for _, it := range k.Interfaces {
			if it.Of == st.Of && it != st {
				return it
			}
		}
	}
	return nil
}

// ImplMember is what an instance of a class gives for a property of an
// interface it implements: a property (Field) or a method (Method), nil
// for an optional one it does not have.
type ImplMember struct {
	Field  *Field
	Method *FuncInfo
}

// ImplMembers is, for each property of the interface st, what an
// instance of ci gives for it.
func (ci *ClassInfo) ImplMembers(st *Struct) []ImplMember {
	out := make([]ImplMember, len(st.Fields))
	for i, f := range st.Fields {
		if m := ci.Method(f.Name); m != nil {
			out[i].Method = m
			continue
		}
		out[i].Field = fieldOf(ci.Struct, f.Name)
	}
	return out
}

// classImplements resolves the interfaces of implements clauses, which
// an instance passes as: as an object of its methods, bound to it, and a
// copy of its properties. An interface gode cannot hold as an object
// type (one with async methods) is left to TypeScript.
func (c *Checker) classImplements() {
	for _, ci := range c.Info.Classes {
		c.classInterfaces(ci)
	}
	c.implementsDone = true
}

// classInterfaces resolves ci's implements clauses: of an instance of a
// generic class, made after classImplements ran (new Box<Tx>(...) in a
// function), with its type arguments.
func (c *Checker) classInterfaces(ci *ClassInfo) {
	if ci.Decl == nil || !ci.membersDone || ci.interfacesDone {
		return
	}
	ci.interfacesDone = true
	saved := c.path
	defer func() { c.path = saved }()
	c.path = ci.path
	params := ci.Decl.TypeParams
	if ci.generic != nil {
		params = ci.generic.decl.TypeParams
	}
	if len(params) != len(ci.TypeArgs) {
		return // a generic class, checked by its instances
	}
	bind := map[string]*Type{}
	for i, tp := range params {
		bind[tp.Name] = ci.TypeArgs[i]
	}
	for _, te := range ci.Decl.Implements {
		if !c.holdableInterface(te, map[string]bool{}) {
			continue
		}
		var t *Type
		c.withTypeArgs(bind, func() { t = c.resolveType(te) })
		if t.Kind != KStruct || t.Struct.External || t.Struct.Class != nil {
			continue
		}
		ci.Interfaces = append(ci.Interfaces, t.Struct)
		ci.implPos = append(ci.implPos, te.Pos)
		t.Struct.Implemented = true
	}
}

// holdableInterface reports whether the interface te names is one gode
// holds as an object type: none of its methods is async.
func (c *Checker) holdableInterface(te *syntax.TypeExpr, seen map[string]bool) bool {
	if te.Kind != syntax.TypeName {
		return false
	}
	nt := c.named[te.Name]
	if nt == nil || nt.decl.Type == nil || nt.decl.Type.Kind != syntax.TypeObject || seen[te.Name] {
		return false
	}
	seen[te.Name] = true
	for _, ext := range nt.decl.Extends {
		if !c.holdableInterface(ext, seen) {
			return false
		}
	}
	return true
}

func mentionsPromise(te *syntax.TypeExpr) bool {
	if te == nil {
		return false
	}
	if te.Kind == syntax.TypeName && te.Name == "Promise" {
		return true
	}
	for _, a := range te.Args {
		if mentionsPromise(a) {
			return true
		}
	}
	for _, m := range te.Members {
		if mentionsPromise(m) {
			return true
		}
	}
	for _, f := range te.Fields {
		if mentionsPromise(f.Type) {
			return true
		}
	}
	for _, p := range te.Params {
		if mentionsPromise(p.Type) {
			return true
		}
	}
	return mentionsPromise(te.Elem) || mentionsPromise(te.Result)
}

// markErased marks the generic interfaces of type arguments unknown a
// class implements an instance of (ErasedOf): a value of one may stand
// for an instance too.
func (c *Checker) markErased() {
	for _, st := range c.Info.Structs {
		if st.Implemented || st.Of == nil {
			continue
		}
		for _, ci := range c.Info.Classes {
			if ci.Struct != nil && ci.ErasedOf(st) != nil {
				st.Implemented = true
				break
			}
		}
	}
}

// checkImplements checks, once the bodies are checked, that each class
// gives what the interfaces it implements need.
func (c *Checker) checkImplements() {
	for _, ci := range c.Info.Classes {
		c.path = ci.path
		for k, st := range ci.Interfaces {
			pos := ci.implPos[k]
			t := &Type{Kind: KStruct, Struct: st}
			if ci.Struct != nil && slices.ContainsFunc(st.Fields, func(f *Field) bool {
				return NonNull(f.Type).Kind == KFunc && NonNull(f.Type).Func.Generic != nil
			}) {
				// A port's generic function, $transaction<T>: the class's
				// generic method, of its instance of unknown types.
				c.eraseMethods(pos, &Type{Kind: KStruct, Struct: ci.Struct})
			}
			for i, m := range ci.ImplMembers(st) {
				f := st.Fields[i]
				want := f.Type
				if m.Method != nil && m.Method.Erased != nil {
					m.Method = m.Method.Erased
				}
				switch {
				case m.Method != nil:
					got := &Type{Kind: KFunc, Func: m.Method.Type}
					if NonNull(want).Kind == KFunc && !MethodImplements(m.Method.Type, NonNull(want).Func) && MethodAdapts(m.Method.Type, NonNull(want).Func) && (!m.Method.Type.Throws || NonNull(want).Func.Async) {
						// Of parameters of the same properties as the
						// interface's: Go reads them as the method's.
						break
					}
					if NonNull(want).Kind != KFunc || !MethodImplements(m.Method.Type, NonNull(want).Func) {
						c.errorf(pos, "GODE_SUBSET_001", "%s.%s cannot be %s's %s: it is %s, not %s; a method there must have the same type and not throw", ci.Name, f.Name, t, f.Name, got, want)
					}
				case m.Field != nil:
					if !Assignable(m.Field.Type, want) && !(f.Optional && Assignable(m.Field.Type, NonNull(want))) {
						c.errorf(pos, "GODE_TYPE_002", "%s.%s is %s, not %s as %s needs", ci.Name, f.Name, m.Field.Type, want, t)
					}
					c.implFields = append(c.implFields, implField{class: ci, field: m.Field, iface: st, ifield: f})
				case ci.Getter(f.Name) != nil:
					c.errorf(pos, "GODE_SUBSET_001", "%s's %s comes from a getter of %s; gode passes the instance as %s with a copy of its properties, so it must be a property", t, f.Name, ci.Name, t)
				case !f.Optional:
					c.errorf(pos, "GODE_TYPE_002", "%s lacks %s's %s", ci.Name, t, f.Name)
				}
			}
		}
	}
	c.implCopies()
}

// implCopies reports a property an instance passes as an interface with
// a copy of, set after the instance is made.
func (c *Checker) implCopies() {
	saved := c.path
	defer func() { c.path = saved }()
	for _, f := range c.implFields {
		for _, w := range append(c.fieldWrites[f.field], c.fieldWrites[f.ifield]...) {
			c.path = w.path
			c.errorf(w.pos, "GODE_SUBSET_001", "%s passes as %s with a copy of %s, so it cannot be set once the instance is made", f.class.Name, f.iface.Name, f.field.Name)
		}
	}
}

// findWrites records the module variables written through, as x.f = v or
// x[i] = v, and the classes whose methods other than the constructor
// assign this.f.
func (c *Checker) findWrites(files []*syntax.File) {
	c.writtenVars = map[string]bool{}
	c.writtenFields = map[string]bool{}
	c.writingClasses = map[string]bool{}
	target := func(a *syntax.AssignStmt) syntax.Expr {
		switch t := a.Target.(type) {
		case *syntax.MemberExpr:
			return t.X
		case *syntax.IndexExpr:
			return t.X
		}
		return nil
	}
	// Uses of a name that only read through it, as xs.includes(x),
	// xs.length, xs[i], for (const x of xs) and [...xs].
	safe := map[*syntax.Ident]bool{}
	uses := map[string][]*syntax.Ident{}
	readOnly := func(e syntax.Expr) {
		if id, ok := e.(*syntax.Ident); ok {
			safe[id] = true
		}
	}
	// this.origin = ... of a constructor sets the property of an object
	// nothing else holds yet: not a write a copy would miss. One of a
	// function in it may run later, and is.
	initial := map[*syntax.AssignStmt]bool{}
	for _, f := range files {
		for _, cd := range f.Classes {
			if cd.Ctor == nil || cd.Ctor.Body == nil {
				continue
			}
			syntax.Walk(cd.Ctor.Body, func(n any) bool {
				switch n := n.(type) {
				case *syntax.ArrowFunc, *syntax.FuncDecl:
					return false
				case *syntax.AssignStmt:
					if m, ok := n.Target.(*syntax.MemberExpr); ok && n.Op == "=" {
						if id, ok := m.X.(*syntax.Ident); ok && id.Name == "this" {
							initial[n] = true
						}
					}
				}
				return true
			})
		}
	}
	for _, f := range files {
		syntax.Walk(f, func(n any) bool {
			switch n := n.(type) {
			case *syntax.AssignStmt:
				if id, ok := target(n).(*syntax.Ident); ok {
					c.writtenVars[id.Name] = true
				}
				// The fields the program writes, of any object.
				switch t := n.Target.(type) {
				case *syntax.MemberExpr:
					if !initial[n] {
						c.writtenFields[t.Name] = true
					}
				case *syntax.IndexExpr:
					if k, ok := t.Index.(*syntax.StringLit); ok {
						c.writtenFields[k.Value] = true
					}
				}
			case *syntax.UnaryExpr:
				// delete r[k] and delete o.f write r and o.
				if n.Op == "delete" {
					var x syntax.Expr
					switch t := n.X.(type) {
					case *syntax.MemberExpr:
						x = t.X
					case *syntax.IndexExpr:
						x = t.X
					}
					if id, ok := x.(*syntax.Ident); ok {
						c.writtenVars[id.Name] = true
					}
				}
			case *syntax.Ident:
				uses[n.Name] = append(uses[n.Name], n)
			case *syntax.CallExpr:
				if m, ok := n.Fn.(*syntax.MemberExpr); ok && readingMethods[m.Name] {
					readOnly(m.X)
				}
				if m, ok := n.Fn.(*syntax.MemberExpr); ok && mutatingMethods[m.Name] {
					// x.tags.push(t): the field tags changes; xs[i].push(t),
					// an array in an array.
					switch r := m.X.(type) {
					case *syntax.MemberExpr:
						c.writtenFields[r.Name] = true
					case *syntax.IndexExpr:
						c.writtenFields["[]"] = true
					}
				}
				if m, ok := n.Fn.(*syntax.MemberExpr); ok && m.Name == "assign" && len(n.Args) >= 1 {
					if _, lit := n.Args[0].(*syntax.ObjectLit); !lit {
						// Object.assign(x, { parseResult }): the properties
						// of its sources, any when one is not a literal.
						for _, a := range n.Args[1:] {
							o, ok := a.(*syntax.ObjectLit)
							if !ok {
								c.writtenFields["*"] = true
								break
							}
							for _, p := range o.Props {
								if p.Spread || p.KeyExpr != nil {
									c.writtenFields["*"] = true
									continue
								}
								c.writtenFields[p.Key] = true
							}
						}
						if len(n.Args) == 1 {
							c.writtenFields["*"] = true
						}
					}
				}
				if m, ok := n.Fn.(*syntax.MemberExpr); ok && m.Name == "stringify" && len(n.Args) >= 1 {
					if id, ok := m.X.(*syntax.Ident); ok && id.Name == "JSON" {
						readOnly(n.Args[0]) // JSON.stringify(metadata)
					}
				}
			case *syntax.MemberExpr:
				if n.Name == "length" {
					readOnly(n.X)
				}
			case *syntax.IndexExpr:
				readOnly(n.X)
			case *syntax.ForOfStmt:
				readOnly(n.Iter)
			case *syntax.SpreadExpr:
				readOnly(n.X)
			}
			return true
		})
		for _, cd := range f.Classes {
			for _, m := range cd.Methods {
				syntax.Walk(m, func(n any) bool {
					if a, ok := n.(*syntax.AssignStmt); ok {
						if id, ok := target(a).(*syntax.Ident); ok && id.Name == "this" {
							c.writingClasses[cd.Name] = true
						}
					}
					return true
				})
			}
		}
	}
	c.readOnlyVars = map[string]bool{}
	for name, ids := range uses {
		all := true
		for _, id := range ids {
			if !safe[id] {
				all = false
				break
			}
		}
		c.readOnlyVars[name] = all && !c.writtenVars[name]
	}
}

// mutatingMethods are the array methods that change the array.
var mutatingMethods = map[string]bool{
	"push": true, "pop": true, "shift": true, "unshift": true, "splice": true, "sort": true,
	"reverse": true, "fill": true, "copyWithin": true,
}

// readingMethods are the array methods that neither change the array nor
// return it.
var readingMethods = map[string]bool{
	"includes": true, "indexOf": true, "lastIndexOf": true, "join": true, "map": true, "filter": true,
	"some": true, "every": true, "find": true, "findIndex": true, "findLast": true, "findLastIndex": true,
	"forEach": true, "reduce": true, "slice": true, "concat": true, "at": true, "flatMap": true,
	"toSorted": true, "toReversed": true, "entries": true, "keys": true, "values": true,
}

// immutableInstance reports whether an instance of ci held in the const
// name never changes after its constructor: its fields are strings,
// numbers or booleans that only the constructor assigns, in a class that
// extends none.
func (c *Checker) immutableInstance(ci *ClassInfo, name string) bool {
	return !c.writtenVars[name] && c.immutableClass(ci, map[*ClassInfo]bool{})
}

// immutableClass reports whether instances of ci never change after their
// constructor: no method assigns a field, and each field is a string,
// number or boolean, an instance of such a class, or a port (an interface
// of methods) that only such classes implement, as a service holding its
// repository.
func (c *Checker) immutableClass(ci *ClassInfo, seen map[*ClassInfo]bool) bool {
	if seen[ci] {
		return true
	}
	seen[ci] = true
	if ci.Decl == nil || ci.Parent != nil || ci.Decl.Extends != "" || c.writingClasses[ci.Decl.Name] {
		return false
	}
	for _, f := range ci.Struct.Fields {
		switch t := f.Type; {
		case t.Kind == KString || t.Kind == KNumber || t.Kind == KBool:
		case t.Kind == KStruct && t.Struct.Class != nil:
			if !c.immutableClass(t.Struct.Class, seen) {
				return false
			}
		case t.Kind == KStruct && c.immutablePort(t.Struct, seen):
		default:
			return false
		}
	}
	return true
}

// immutablePort reports whether st is an interface of methods only, which
// classes of the program implement, each of them immutable.
func (c *Checker) immutablePort(st *Struct, seen map[*ClassInfo]bool) bool {
	if st.Class != nil || st.External || len(st.Fields) == 0 {
		return false
	}
	for _, f := range st.Fields {
		if f.Type.Kind != KFunc {
			return false
		}
	}
	impls := c.implementations(st)
	if len(impls) == 0 {
		return false
	}
	for _, ci := range impls {
		if !c.immutableClass(ci, seen) {
			return false
		}
	}
	return true
}

// implementations are the classes that implement the interface st, in
// name order.
func (c *Checker) implementations(st *Struct) []*ClassInfo {
	var out []*ClassInfo
	for _, ci := range c.classes {
		if ci.Implements(st) {
			out = append(out, ci)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// JSName is the name of the class as JavaScript knows it: C.name, and
// what console.log shows of its instances.
func (ci *ClassInfo) JSName() string {
	if ci.Written != "" {
		return ci.Written
	}
	return ci.Name
}

// importedVarsFirst checks the module variables of other files that v's
// value reads before v, as JavaScript runs a module's imports before it:
// a package's const read by the program's, or by another package's.
func (c *Checker) importedVarsFirst(v *syntax.VarStmt, busy map[*syntax.VarStmt]bool) {
	if v.Value == nil {
		return
	}
	c.varsFirst(v.Value, busy, false)
}

// varsFirst checks the module variables of other files that n reads, and
// those declared before them in their files, if they are not yet; of its
// own file too when sameFile (n is a function's body, checked early).
func (c *Checker) varsFirst(n any, busy map[*syntax.VarStmt]bool, sameFile bool, params ...*syntax.Param) {
	// A name n declares itself, as a local `auth` of a method, is not
	// the module variable of that name in another file.
	local := declaredNames(n)
	for _, p := range params {
		local[p.Name] = true
	}
	syntax.Walk(n, func(n any) bool {
		id, ok := n.(*syntax.Ident)
		if !ok || local[id.Name] {
			return true
		}
		top := c.topVars[id.Name]
		if top == nil || top.done || busy[top.stmt] || top.path == c.path && !sameFile || c.module.syms[id.Name] != nil {
			return true
		}
		// Its file's variables up to it, in order.
		for _, w := range c.fileVars[top.path] {
			wt := c.topVars[w.Name]
			if wt == nil || wt.stmt != w || wt.done || busy[w] {
				if w == top.stmt {
					break
				}
				continue
			}
			busy[w] = true
			savedPath, savedScope, savedFn := c.path, c.scope, c.fn
			c.path, c.scope, c.fn = top.path, c.module, nil
			c.importedVarsFirst(w, busy)
			c.moduleVar(w)
			c.path, c.scope, c.fn = savedPath, savedScope, savedFn
			wt.done = true
			if w == top.stmt {
				break
			}
		}
		return true
	})
}

// declaredNames are the names n declares: its variables, those of its
// loops and catch clauses, and the parameters of its functions.
func declaredNames(n any) map[string]bool {
	names := map[string]bool{}
	add := func(xs ...string) {
		for _, x := range xs {
			if x != "" {
				names[x] = true
			}
		}
	}
	syntax.Walk(n, func(n any) bool {
		switch n := n.(type) {
		case *syntax.VarStmt:
			add(n.Name)
			add(n.Names...)
		case *syntax.ForOfStmt:
			add(n.Name)
			add(n.Names...)
		case *syntax.TryStmt:
			add(n.CatchName)
		case *syntax.ArrowFunc:
			for _, p := range n.Params {
				add(p.Name)
			}
		}
		return true
	})
	return names
}

// declareLiteralConsts declares, before the static fields, the top-level
// constants of literal values an initializer reads, as
// static readonly message = MESSAGE.
func (c *Checker) declareLiteralConsts(e syntax.Expr) {
	syntax.Walk(e, func(n any) bool {
		id, ok := n.(*syntax.Ident)
		if !ok {
			return true
		}
		top := c.topVars[id.Name]
		if top == nil || top.done || !top.stmt.Const || top.stmt.Value == nil || top.stmt.Type != nil {
			return true
		}
		switch v := top.stmt.Value.(type) {
		case *syntax.StringLit, *syntax.NumberLit, *syntax.BoolLit:
		case *syntax.TemplateLit:
			if len(v.Exprs) > 0 {
				return true
			}
		default:
			return true
		}
		savedPath, savedScope, savedFn := c.path, c.scope, c.fn
		c.path, c.scope, c.fn = top.path, c.module, nil
		c.moduleVar(top.stmt)
		c.path, c.scope, c.fn = savedPath, savedScope, savedFn
		top.done = true
		return true
	})
}

// classRef is the class name as a value, typeof name: one for each class,
// generic ones too, as JavaScript has one function for Box<T>.
func (c *Checker) classRef(name string) *Type {
	if r := c.classRefs[name]; r != nil {
		return r.typ
	}
	var decl *syntax.ClassDecl
	goName := ""
	if ci := c.classes[name]; ci != nil {
		decl, goName = ci.Decl, ci.GoName
	} else if gc := c.genericClasses[name]; gc != nil {
		decl, goName = gc.decl, gc.goName
	} else {
		return Invalid
	}
	ci := c.classes[name]
	if gc := c.genericClasses[name]; ci == nil && gc != nil && !slices.ContainsFunc(gc.decl.TypeParams, func(tp *syntax.TypeParam) bool { return tp.Default == nil }) {
		// A generic class of defaults as a value, as a decorator or a
		// container takes it: its instance of the defaults, as
		// TypeScript, erasing them, has one class.
		ci = c.classInstance(gc.decl.Pos, gc, nil)
	}
	r := &ClassRef{Name: name, GoName: "godeClass" + goName, Extends: decl.Extends, Class: ci}
	r.typ = &Type{Kind: KClassRef, Ref: r}
	if c.classRefs == nil {
		c.classRefs = map[string]*ClassRef{}
	}
	c.classRefs[name] = r
	c.Info.ClassRefs = append(c.Info.ClassRefs, r)
	return r.typ
}

// resultOverride reports whether a method of type over may override one
// of type base that it differs from only in its Result: one that passes
// as base's (Result<string, never> for Result<string, Error> |
// ResultAsync<string, Error>), which Go holds as it holds base's.
func resultOverride(over, base *Func) bool {
	if over.Async != base.Async || over.Rest != base.Rest || len(over.Params) != len(base.Params) || !IsResultLike(over.Result) || !IsResultLike(base.Result) {
		return false
	}
	for i := range over.Params {
		if !Identical(over.Params[i], base.Params[i]) {
			return false
		}
	}
	return Assignable(over.Result, base.Result)
}

// Static is the static method name of the class, or of a class it
// extends, as JavaScript reads it on the class; nil if there is none.
func (ci *ClassInfo) Static(name string) *FuncInfo {
	for k := ci; k != nil; k = k.Parent {
		if f := k.Statics[name]; f != nil {
			return f
		}
	}
	return nil
}

// implementedView reports whether t is an object type that classes
// implement, whose value keeps the instance it was made of. An interface
// of methods that instanceof asks of, as ZentraCqrsHandler that classes
// implement without naming it, is made one: read from an unknown, it
// keeps the instance.
func implementedView(t *Type) bool {
	if t.Kind == KStruct && t.Struct.Class == nil && !t.Struct.External && !t.Struct.Implemented && HasMethods(t) {
		t.Struct.Implemented = true
	}
	return t.Kind == KStruct && t.Struct.Class == nil && t.Struct.Implemented
}

// instanceOfOperand reports whether x instanceof a class may be asked of
// t: an unknown, an instance, or a port a class implements.
func instanceOfOperand(t *Type) bool {
	t = NonNull(t)
	return t.Kind == KUnknown || t.Kind == KInvalid || t.Kind == KError || classOf(t) != nil || implementedView(t)
}

// MethodImplements reports whether a method of type m is, as Go holds
// it, the function f of an interface: the same type, an async method of
// a method returning a promise included, and not throwing.
func MethodImplements(m, f *Func) bool {
	got := &Type{Kind: KFunc, Func: m}
	bad := m.Throws || m.Async
	if m.Async && f.Async {
		// An async method, of a method returning a promise: Go's, of a
		// context, its result and an error, both.
		fn := *m
		fn.Throws = f.Throws
		got = &Type{Kind: KFunc, Func: &fn}
		bad = false
	}
	return !bad && Identical(got, &Type{Kind: KFunc, Func: f})
}

// MethodAdapts reports whether a method of type m stands for the function
// f of an interface through a function Go makes of it: one whose
// parameters or result are of other types of the same properties
// (methodAdapts), or, async or not, of the same.
func MethodAdapts(m, f *Func) bool {
	return methodAdapts(m, f)
}
