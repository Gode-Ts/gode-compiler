package gen

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// Classes as types (check.KCtor): Go holds one as a *godeCtor, the class
// and a new that makes what the type's new (...) makes, as the class's
// instances pass as it.

// toCtor is expr, a class or a class type, as the class type to.
func (g *gen) toCtor(expr string, from, to *check.Type) string {
	g.helper("godeClass")
	key := ""
	if to.Func != nil {
		key = g.goType(to.Func.Result)
	}
	if from.Kind == check.KClassRef {
		return fmt.Sprintf("godeCtorFor(%s, %q, %s)", expr, key, g.classNew(from.Ref, to))
	}
	if len(from.Classes) > 0 && !check.Identical(from, to) {
		// A class of a list as another class type: the class it is, as
		// that type.
		var b strings.Builder
		b.WriteString("func(c *godeCtor) *godeCtor {\nif c == nil {\nreturn nil\n}\nswitch c.class {\n")
		for _, r := range from.Classes {
			fmt.Fprintf(&b, "case %s:\nreturn %s\n", r.GoName, g.toCtor(r.GoName, &check.Type{Kind: check.KClassRef, Ref: r}, to))
		}
		fmt.Fprintf(&b, "}\nreturn c\n}(%s)", expr)
		return b.String()
	}
	if to.Func == nil || from.Func == nil || check.Identical(from.Func.Result, to.Func.Result) {
		return expr
	}
	// The instances new makes, as the other type reads them.
	var body string
	g.withFn(&fnState{result: check.Unknown, hasErr: true}, func() {
		body = g.capture(func() {
			g.line("v, err := c.new(a)")
			g.line("if err != nil {\nreturn nil, err\n}")
			g.line("return %s, nil", g.toAny(g.convert(g.fromAny("v", from.Func.Result), from.Func.Result, to.Func.Result), to.Func.Result))
		})
	})
	return fmt.Sprintf("func(c *godeCtor) *godeCtor {\nif c == nil || c.new == nil {\nreturn c\n}\nreturn godeCtorFor(c.class, %q, func(a []any) (any, error) {\n%s})\n}(%s)", key, body, expr)
}

// classNew is the new of the class r as the class type to: it calls the
// constructor on the arguments, read as its parameters, and gives the
// instance as to's new (...) makes it.
func (g *gen) classNew(r *check.ClassRef, to *check.Type) string {
	ci := r.Class
	if to.Func == nil || to.Abstract || ci == nil || ci.Abstract {
		return "nil"
	}
	var body string
	g.withFn(&fnState{result: check.Unknown, hasErr: true}, func() {
		body = g.capture(func() {
			fn := check.ClassNew(ci)
			var args []string
			for i, p := range fn.Params {
				if fn.Rest && i == len(fn.Params)-1 {
					rest := g.temp()
					g.line("var %s %s", rest, g.goType(p))
					g.line("for _, x := range godeArgsFrom(a, %d) {\n%s = append(%s, %s)\n}", i, rest, rest, g.fromAny("x", p.Elem))
					args = append(args, rest+"...")
					continue
				}
				if u := check.NonNull(p); u.Kind == check.KStruct && u.Struct.Class == nil && !u.Struct.External && check.JSONReadable(u) && !check.HasMethods(u) {
					// new config.Client({ datasourceUrl } as Record<string,
					// unknown>): an object of the options, or a Record
					// of them, read as the options.
					g.helper("godeArgAs")
					args = append(args, fmt.Sprintf("godeArgAs[%s](godeArgAt(a, %d))", g.goType(p), i))
					continue
				}
				args = append(args, g.fromAny(fmt.Sprintf("godeArgAt(a, %d)", i), p))
			}
			call := ci.Ctor.GoName + "(" + strings.Join(args, ", ") + ")"
			if ci.Ctor.Type.Throws {
				g.line("v, err := %s", call)
				g.line("if err != nil {\nreturn nil, err\n}")
			} else {
				g.line("v := %s", call)
			}
			g.line("return %s, nil", g.toAny(g.convert("v", ci.Type, to.Func.Result), to.Func.Result))
		})
	})
	return fmt.Sprintf("func(a []any) (any, error) {\n%s}", body)
}

// withFn generates f as the body of a function of state fn.
func (g *gen) withFn(fn *fnState, f func()) {
	saved := g.fn
	g.fn = fn
	defer func() { g.fn = saved }()
	f()
}

// ctorNew is new c(...) of c a class type, or Reflect.construct(c,
// args): the class's new on the arguments, each an any.
func (g *gen) ctorNew(cn *check.CtorNew) string {
	x := g.expr(cn.X)
	if cn.Ref != nil {
		x = g.toCtor(x, cn.Ref, cn.As)
	}
	fn := cn.Fn.Type
	param := func(i int) *check.Type {
		switch {
		case fn.Rest && i >= len(fn.Params)-1:
			return fn.Params[len(fn.Params)-1].Elem
		case i < len(fn.Params):
			return fn.Params[i]
		}
		return check.Unknown
	}
	var spread syntax.Expr
	args := cn.Args
	if n := len(args); n > 0 {
		if sp, ok := args[n-1].(*syntax.SpreadExpr); ok {
			spread, args = sp.X, args[:n-1]
		}
	}
	vals := g.seq(len(args), func(i int) string {
		return g.toAny(g.valueAs(args[i], param(i)), param(i))
	})
	list := "[]any{" + strings.Join(vals, ", ") + "}"
	if spread != nil {
		at := g.typeOf(spread)
		xs := g.expr(spread)
		p := param(len(args))
		if check.NonNull(at.Elem).Kind == check.KUnknown && len(vals) == 0 {
			list = xs
		} else {
			tmp := g.temp()
			g.line("%s := %s", tmp, list)
			var add string
			g.withFn(g.fn, func() {
				add = g.toAny(g.convert("x", at.Elem, p), p)
			})
			g.line("for _, x := range %s {\n%s = append(%s, %s)\n}", xs, tmp, tmp, add)
			list = tmp
		}
	}
	v := g.checkErr(paren(x)+".new("+list+")", &check.Func{Result: check.Unknown, Throws: true})
	return g.fromAny(v, fn.Result)
}

// ctorIndex is c[key] of c a class type.
func (g *gen) ctorIndex(e *syntax.IndexExpr) string {
	x := g.expr(e.X)
	key := g.expr(e.Index)
	t := g.typeOf(e)
	if t.Kind == check.KNullable && !t.Elem.IsReference() {
		return fmt.Sprintf("godeClassGetPtr[%s](%s.class, %s)", g.goType(t.Elem), paren(x), key)
	}
	return fmt.Sprintf("godeClassGet[%s](%s.class, %s)", g.goType(t), paren(x), key)
}

// defineProperty is Object.defineProperty(c, key, { value }) of c a
// class.
func (g *gen) defineProperty(e *syntax.CallExpr) string {
	g.helper("godeClass")
	t := g.typeOf(e.Args[0])
	x := g.expr(e.Args[0])
	class := x
	if t.Kind == check.KCtor {
		class = paren(x) + ".class"
	}
	key := g.expr(e.Args[1])
	value, configurable := "nil", "false"
	for _, p := range e.Args[2].(*syntax.ObjectLit).Props {
		switch p.Key {
		case "value":
			vt := g.typeOf(p.Value)
			value = g.toAny(g.expr(p.Value), vt)
		case "configurable":
			configurable = g.expr(p.Value)
		case "enumerable", "writable":
			if s := g.expr(p.Value); s != "true" && s != "false" {
				g.line("_ = %s", s)
			}
		}
	}
	g.checkErr(fmt.Sprintf("godeDefineProperty(%s, %s, %s, %s)", class, key, value, configurable), &check.Func{Result: check.Void, Throws: true})
	return x
}

// classRef declares the class r as a value: with its decorators, made
// by running them on it, the last one first.
func (g *gen) classRef(r *check.ClassRef) {
	g.helper("godeClass")
	made := fmt.Sprintf("&godeClass{name: %s, extends: %s}", strconv.Quote(r.JSName()), strconv.Quote(r.JSExtends()))
	defer g.classStatics(r)
	if len(r.Decorators) == 0 {
		g.line("var %s = %s", r.GoName, made)
		return
	}
	body := g.capture(func() {
		ds := make([]string, len(r.Decorators))
		for i, d := range r.Decorators {
			ds[i] = g.temp()
			g.line("%s := %s", ds[i], g.expr(d.Expr))
		}
		for i := len(r.Decorators) - 1; i >= 0; i-- {
			d := r.Decorators[i]
			if s := g.callFunc(ds[i], d.Type, []string{g.convert("c", r.Type(), d.Type.Params[0])}); s != "" {
				g.line("%s", s)
			}
		}
	})
	g.line("var %s = godeDecorate(%s, func(c *godeClass) {\n%s})", r.GoName, made, body)
}

// classStatics gives the class r as a value its static methods, and
// those of the classes it extends, which a class type or an unknown
// reads by name. They are set when the program starts, as a static
// method may read the class.
func (g *gen) classStatics(r *check.ClassRef) {
	if r.Class == nil {
		return
	}
	seen := map[string]bool{}
	var entries []string
	for k := r.Class; k != nil; k = k.Parent {
		names := make([]string, 0, len(k.Statics))
		for name := range k.Statics {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			if seen[name] {
				continue
			}
			seen[name] = true
			entries = append(entries, fmt.Sprintf("%q: %s", name, k.Statics[name].GoName))
		}
	}
	if len(entries) == 0 {
		return
	}
	g.line("func init() {\n%s.statics = map[string]any{%s}\n}", r.GoName, strings.Join(entries, ", "))
}
