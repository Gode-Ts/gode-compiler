package check

import (
	"fmt"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/names"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// A generic class of the program, class Stack<T>, is checked and written
// once for each list of type arguments it is used with, as generic
// functions are: Stack<number> is the class Stack_1, a copy of the
// declaration with T bound to number. console.log shows its instances
// as Stack.
type genericClass struct {
	decl   *syntax.ClassDecl
	path   string
	goName string
	insts  map[string]*ClassInfo
}

func (c *Checker) declareGenericClass(path string, cd *syntax.ClassDecl) {
	gc := &genericClass{decl: cd, path: path, goName: c.typeGoName(cd.Name), insts: map[string]*ClassInfo{}}
	c.genericClasses[cd.Name] = gc
	c.module.syms[cd.Name] = &Symbol{Name: cd.Name, GoName: gc.goName, Kind: SymClass, Type: Invalid, Const: true}
}

// genericStatics declares the static methods of a generic class, which its
// type parameters do not reach: they are the class's once, as a class's
// that is not generic are, and read Box.made, not Box<T>.made. The static
// fields are declared with the others.
func (c *Checker) genericStatics(gc *genericClass) {
	cd := gc.decl
	seen := map[string]bool{}
	for _, m := range cd.Methods {
		if !m.Static {
			continue
		}
		key := m.Kind + " " + m.Name
		if seen[key] {
			c.errorf(m.Pos, "GODE_BIND_001", "duplicate member %q", m.Name)
			continue
		}
		seen[key] = true
		display := cd.Name + "." + m.Name
		goName := gc.goName + "_" + names.Exported(goLocal(m.Name))
		switch {
		case m.Kind == "set":
			c.errorf(m.Pos, "GODE_SUBSET_001", "static setters are not supported")
			continue
		case m.Kind == "get" && len(m.Params) != 0:
			c.errorf(m.Pos, "GODE_TYPE_002", "a getter takes no parameters")
			continue
		case m.Generator:
			c.errorf(m.Pos, "GODE_SUBSET_001", "a static generator of a generic class is not supported")
			continue
		case m.Body == nil:
			c.errorf(m.Pos, "GODE_SUBSET_001", "method %q needs a body", m.Name)
			continue
		case len(m.TypeParams) > 0 && !m.StaticBlock && m.Kind == "method":
			fd := &syntax.FuncDecl{Pos: m.Pos, Name: display, Async: m.Async, Params: m.Params, Result: m.Result, Body: m.Body, TypeParams: m.TypeParams}
			c.declareGenericAs(fd, goName)
			continue
		}
		decl := &syntax.FuncDecl{Pos: m.Pos, Name: display, Async: m.Async, Params: m.Params, Result: m.Result, Body: m.Body}
		fi := &FuncInfo{Decl: decl, Name: display, GoName: goName, path: gc.path}
		fi.Type = c.signature(m.Pos, display, m.Params, m.Result, m.Async, false)
		c.params(fi, m.Params)
		c.Info.Funcs = append(c.Info.Funcs, fi)
		if m.StaticBlock {
			c.Info.StaticInits = append(c.Info.StaticInits, fi)
		}
		c.funcs[display] = fi
		c.module.syms[display] = &Symbol{Name: display, GoName: fi.GoName, Kind: SymFunc, Type: &Type{Kind: KFunc, Func: fi.Type}, Const: true, Func: fi}
	}
}

// classInstance is the instance of gc for args, made on first use:
// its members are typed with the type parameters bound, and its bodies
// checked once the program's are.
func (c *Checker) classInstance(pos syntax.Pos, gc *genericClass, args []*Type) *ClassInfo {
	params := gc.decl.TypeParams
	if len(args) > len(params) {
		c.errorf(pos, "GODE_TYPE_001", "%s takes %d type argument(s), got %d", gc.decl.Name, len(params), len(args))
		return nil
	}
	bind := map[string]*Type{}
	var key, shown []string
	for i, tp := range params {
		var t *Type
		switch {
		case i < len(args):
			t = args[i]
		case tp.Default != nil:
			c.withTypeArgs(bind, func() { t = c.resolveType(tp.Default) })
		default:
			c.errorf(pos, "GODE_TYPE_001", "%s needs %d type argument(s), as %s<number>", gc.decl.Name, len(params), gc.decl.Name)
			return nil
		}
		if t.Kind == KInvalid {
			return nil
		}
		bind[tp.Name] = t
		key = append(key, typeID(t))
		shown = append(shown, t.String())
	}
	k := strings.Join(key, ";")
	if ci, ok := gc.insts[k]; ok {
		return ci
	}
	if len(gc.insts) >= maxInstances || instanceKeyDepth(k) > maxInstanceDepth {
		c.errorf(pos, "GODE_SUBSET_001", "%s has too many instances: does it use itself with ever larger types?", gc.decl.Name)
		return nil
	}
	decl := syntax.Clone(gc.decl)
	decl.TypeParams = nil
	ci := &ClassInfo{Name: gc.decl.Name, GoName: fmt.Sprintf("%s_%d", gc.goName, len(gc.insts)+1), Decl: decl, path: gc.path, generic: gc,
		Methods: map[string]*FuncInfo{}, Getters: map[string]*FuncInfo{}, Setters: map[string]*FuncInfo{}, Abstract: decl.Abstract}
	for _, tp := range params {
		ci.TypeArgs = append(ci.TypeArgs, bind[tp.Name])
	}
	ci.Struct = &Struct{Name: gc.decl.Name + "<" + strings.Join(shown, ", ") + ">", GoName: ci.GoName, Class: ci}
	ci.Type = &Type{Kind: KStruct, Struct: ci.Struct}
	gc.insts[k] = ci
	c.Info.Structs = append(c.Info.Structs, ci.Struct)
	c.Info.Classes = append(c.Info.Classes, ci)
	saved, savedLoc := c.path, c.typeModule
	c.path, c.typeModule = gc.path, ""
	if decl.Extends != "" {
		// class JobError<T> extends AppError: each instance extends it.
		switch p := c.classes[decl.Extends]; {
		case c.genericClasses[decl.Extends] != nil:
			// class B<T> extends A<T>: B<number> extends A<number>.
			var args []*Type
			c.withTypeArgs(bind, func() {
				for _, te := range decl.ExtendsArgs {
					args = append(args, c.resolveType(te))
				}
			})
			if p := c.classInstance(decl.ExtendsPos, c.genericClasses[decl.Extends], args); p != nil {
				ci.Parent = p
				p.Children = append(p.Children, ci)
			}
		case p != nil:
			if len(decl.ExtendsArgs) > 0 {
				c.errorf(decl.ExtendsPos, "GODE_TYPE_002", "%s takes no type arguments", decl.Extends)
			}
			ci.Parent = p
			p.Children = append(p.Children, ci)
		case decl.Extends == "Error":
			ci.ErrorBase = true
		default:
			c.errorf(decl.ExtendsPos, "GODE_SUBSET_001", "class %s can only extend a class of the program", decl.Name)
		}
	}
	c.withTypeArgs(bind, func() { c.programClassMembers(ci, decl) })
	c.path, c.typeModule = saved, savedLoc
	if ci.Ctor != nil {
		ci.Ctor.TypeArgs = bind
	}
	for _, fi := range c.Info.Funcs {
		if fi.Owner == ci {
			fi.TypeArgs = bind
		}
	}
	c.pendingClasses = append(c.pendingClasses, ci)
	if c.implementsDone {
		// Made in a function's body, after the classes' implements
		// clauses were read: its own, with its type arguments.
		c.classInterfaces(ci)
	}
	return ci
}

// newGeneric checks new Stack<number>(...), or new Stack(...) where a
// Stack<number> is expected or the arguments tell the type arguments.
func (c *Checker) newGeneric(e *syntax.NewExpr, gc *genericClass, expected *Type) *Type {
	var ci *ClassInfo
	switch exp := classOf(NonNull(orInvalid(expected))); {
	case len(e.TypeArgs) > 0:
		args := make([]*Type, len(e.TypeArgs))
		for i, a := range e.TypeArgs {
			args[i] = c.resolveType(a)
		}
		ci = c.classInstance(e.Pos, gc, args)
	case exp != nil && exp.generic == gc:
		ci = exp
	default:
		ci = c.inferInstance(e, gc)
	}
	if ci == nil {
		c.args(e.Args)
		return Invalid
	}
	return c.newClass(e, ci)
}

func orInvalid(t *Type) *Type {
	if t == nil {
		return Invalid
	}
	return t
}

// inferInstance infers the type arguments of new Box(5) from the
// constructor's parameters typed T or T[].
func (c *Checker) inferInstance(e *syntax.NewExpr, gc *genericClass) *ClassInfo {
	bind := map[string]*Type{}
	if ctor := gc.decl.Ctor; ctor != nil {
		for i, p := range ctor.Params {
			if i >= len(e.Args) || p.Type == nil {
				continue
			}
			te, elem := p.Type, false
			if te.Kind == syntax.TypeArray && te.Elem != nil {
				te, elem = te.Elem, true
			}
			if te.Kind != syntax.TypeName || len(te.Args) > 0 || !isTypeParam(gc.decl.TypeParams, te.Name) || bind[te.Name] != nil {
				continue
			}
			t := c.expr(e.Args[i], nil)
			if elem {
				if t.Kind != KArray {
					continue
				}
				t = t.Elem
			}
			if t.Kind == KInvalid || t.Kind == KNull {
				continue
			}
			bind[te.Name] = widen(t)
		}
	}
	if ctor := gc.decl.Ctor; ctor != nil {
		// new Consumer({ unitOfWork }) of a parameter of Deps<T>: each
		// argument typed with what is not inferred yet left open, then
		// inferred from, as of a generic function; T of a property that
		// holds an instance of a class implementing Port<X> is X.
		vars := map[string]bool{}
		for _, tp := range gc.decl.TypeParams {
			vars[tp.Name] = true
		}
		for i, p := range ctor.Params {
			if i >= len(e.Args) || p.Type == nil || p.Rest || !unbound(p.Type, vars, bind) {
				continue
			}
			if p.Type.Kind == syntax.TypeName && len(p.Type.Args) == 0 || p.Type.Kind == syntax.TypeArray {
				continue
			}
			open := map[string]*Type{}
			for name := range vars {
				open[name] = Invalid
				if t := bind[name]; t != nil {
					open[name] = t
				}
			}
			var expected *Type
			mark := len(c.diags)
			c.withTypeArgs(open, func() { expected = c.resolveType(p.Type) })
			t := c.expr(e.Args[i], expected)
			c.diags = c.diags[:mark]
			c.inferFrom(p.Type, e.Args[i], t, bind, vars)
		}
	}
	args := make([]*Type, 0, len(gc.decl.TypeParams))
	for _, tp := range gc.decl.TypeParams {
		t := bind[tp.Name]
		if t == nil {
			if tp.Default != nil {
				break
			}
			c.errorf(e.Pos, "GODE_TYPE_001", "cannot infer the type arguments of %s: write them, as new %s<number>(...), or give the variable a type", gc.decl.Name, gc.decl.Name)
			return nil
		}
		args = append(args, t)
	}
	return c.classInstance(e.Pos, gc, args)
}

func isTypeParam(params []*syntax.TypeParam, name string) bool {
	for _, tp := range params {
		if tp.Name == name {
			return true
		}
	}
	return false
}

// widen is the type a value of t is kept as: a string literal type is a
// string.
func widen(t *Type) *Type {
	if t.Kind == KString && t.Keys != nil {
		return String
	}
	return t
}

// genericMethod declares map<U>(...), a generic method of ci: a template
// whose calls make instances, as those of a generic function, with the
// type parameters of ci's generic class bound as they are in ci.
func (c *Checker) genericMethod(ci *ClassInfo, m *syntax.ClassMethod, display string, this, super *Symbol) *FuncInfo {
	abstract := m.Abstract && m.Body == nil && ci.Abstract && m.Result != nil
	if m.Static || m.Kind != "method" || (m.Abstract || m.Body == nil) && !abstract {
		c.errorf(m.Pos, "GODE_SUBSET_001", "only methods with a body, or abstract ones with a return type, can be generic")
	}
	decl := &syntax.FuncDecl{Pos: m.Pos, Name: display, Async: m.Async, Params: m.Params, Result: m.Result, Body: m.Body, TypeParams: m.TypeParams}
	if decl.Body == nil {
		decl.Body = &syntax.Block{Pos: m.Pos}
	}
	outer := c.typeArgs
	fi := &FuncInfo{Decl: decl, Name: display, GoName: methodGoName(m.Name), path: c.path, checked: true, Owner: ci,
		Recv: ci, This: this, Super: super,
		progGeneric: &progGeneric{decl: decl, insts: map[string]*FuncInfo{}, outer: outer}, Abstract: abstract}
	unknown := map[string]*Type{}
	for name, t := range outer {
		unknown[name] = t
	}
	for _, tp := range m.TypeParams {
		unknown[tp.Name] = Unknown
	}
	c.withTypeArgs(unknown, func() {
		mark := len(c.diags) // as for generic functions: each instance reports
		c.inTemplate++
		fi.Type = c.signature(m.Pos, display, m.Params, m.Result, m.Async, false)
		c.inTemplate--
		c.diags = c.diags[:mark]
	})
	if fi.Type.Result == nil {
		fi.Type.Result = Unknown
	}
	return fi
}

// InstanceOf reports whether ci is an instance of the generic class g of
// Info.InstanceOfGeneric.
func (ci *ClassInfo) InstanceOf(g any) bool {
	return ci.generic != nil && any(ci.generic) == g
}
