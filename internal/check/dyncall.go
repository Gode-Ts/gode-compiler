package check

import (
	"fmt"

	"github.com/Gode-Ts/gode-compiler/internal/diagnostics"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// DynCall is x[k](args) of an instance of a class, with k a string: a
// call of the method k names, logger[level](msg). gode holds a union of
// string literals as a string, so the call may be of each method that
// takes the arguments; a key that names none throws a TypeError, as
// JavaScript does.
type DynCall struct {
	// Syms hold x, k and then the arguments, each evaluated once, in
	// order; Values are what they hold.
	Syms   []*Symbol
	Values []syntax.Expr
	// Names are the methods, and Calls x.name(args) of each.
	Names []string
	Calls []*syntax.CallExpr
}

func (c *Checker) dynCall(e *syntax.CallExpr, ix *syntax.IndexExpr, awaited bool) (*Type, bool) {
	if ix.Optional {
		return nil, false
	}
	mark := len(c.diags)
	xt := c.expr(ix.X, nil)
	if xt.Kind != KStruct || xt.Struct.Class == nil {
		c.diags = c.diags[:mark]
		return nil, false
	}
	ci := xt.Struct.Class
	kt := c.expr(ix.Index, nil)
	if kt.Kind != KString {
		c.diags = c.diags[:mark]
		return nil, false
	}
	c.hoists++
	n := c.hoists
	dc := &DynCall{}
	hold := func(what string, x syntax.Expr, t *Type) *syntax.Ident {
		sym := &Symbol{Name: fmt.Sprintf("gode_dyn%d_%s", n, what), GoName: fmt.Sprintf("godeDyn%d%s", n, what), Kind: SymLocal, Type: t, Const: true}
		c.scope.syms[sym.Name] = sym
		dc.Syms = append(dc.Syms, sym)
		dc.Values = append(dc.Values, x)
		return &syntax.Ident{Pos: x.ExprPos(), Name: sym.Name}
	}
	recv := hold("x", ix.X, xt)
	hold("k", ix.Index, kt)
	var args []syntax.Expr
	for i, a := range e.Args {
		if _, ok := a.(*syntax.ArrowFunc); ok {
			c.errorf(a.ExprPos(), "GODE_SUBSET_001", "a method called by a computed name takes no arrow function; declare it first, with its type")
			return Invalid, true
		}
		if _, ok := a.(*syntax.SpreadExpr); ok {
			c.errorf(a.ExprPos(), "GODE_SUBSET_001", "a method called by a computed name takes no ...spread arguments")
			return Invalid, true
		}
		args = append(args, hold(fmt.Sprint("a", i), a, c.expr(a, nil)))
	}
	// Each method of the class, and of those it extends, that takes the
	// arguments.
	var result *Type
	seen := map[string]bool{}
	for k := ci; k != nil; k = k.Parent {
		for _, m := range k.Decl.Methods {
			if m.Static || m.Kind != "method" || m.StaticBlock || len(m.TypeParams) > 0 || seen[m.Name] {
				continue
			}
			seen[m.Name] = true
			call := &syntax.CallExpr{Pos: e.Pos, Fn: &syntax.MemberExpr{Pos: ix.Pos, X: recv, Name: m.Name}, Args: args}
			at := len(c.diags)
			t := c.call(call, awaited)
			if c.errorsSince(at) {
				c.diags = c.diags[:at]
				continue
			}
			if result != nil && !Identical(result, t) {
				c.errorf(e.Pos, "GODE_SUBSET_001", "the methods of %s that %s[...] may call return %s and %s; a method called by a computed name returns one type", ci.Name, ci.Name, result, t)
				return Invalid, true
			}
			result = t
			dc.Names = append(dc.Names, m.Name)
			dc.Calls = append(dc.Calls, call)
		}
	}
	if result == nil {
		c.errorf(e.Pos, "GODE_TYPE_002", "no method of %s takes these arguments", ci.Name)
		return Invalid, true
	}
	// A key that names no method: a TypeError.
	c.markThrow(e.Pos)
	c.Info.DynCalls[e] = dc
	return result, true
}

// errorsSince reports whether an error was reported since the mark.
func (c *Checker) errorsSince(mark int) bool {
	for _, d := range c.diags[mark:] {
		if d.Severity == diagnostics.Error {
			return true
		}
	}
	return false
}

// spreadTuples writes f(...args) of a tuple args, [A, B], as f(args[0],
// args[1]): its elements, each an argument.
func (c *Checker) spreadTuples(e *syntax.CallExpr) {
	var out []syntax.Expr
	changed := false
	for _, a := range e.Args {
		sp, ok := a.(*syntax.SpreadExpr)
		if !ok {
			out = append(out, a)
			continue
		}
		id, ok := sp.X.(*syntax.Ident)
		sym := (*Symbol)(nil)
		if ok {
			sym = c.scope.lookup(id.Name)
		}
		if sym == nil || sym.Type == nil || sym.Type.Kind != KTuple {
			out = append(out, a)
			continue
		}
		changed = true
		for k := range sym.Type.Members {
			out = append(out, &syntax.IndexExpr{Pos: sp.Pos, X: &syntax.Ident{Pos: id.Pos, Name: id.Name}, Index: &syntax.NumberLit{Pos: sp.Pos, Text: fmt.Sprint(k), Value: float64(k)}})
		}
	}
	if changed {
		e.Args = out
	}
}
