package check

import (
	"fmt"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// An npm function used as a value, as in filter(xs, isString) or
// const up = toUpper, becomes an arrow that calls it: (a) => isString(a).
// The arrow takes as many parameters as its context passes, up to the most
// the function takes, so overloads, generics and conversions work as in a
// call, and a type guard carries over.

// wrapFuncValues replaces the npm functions the program uses as values
// with arrows that call them.
func (c *Checker) wrapFuncValues(files []*syntax.File) {
	npm := map[string]bool{}
	for name, sym := range c.module.syms {
		if sym.Kind == SymFunc && sym.Func != nil && sym.Func.NPM != nil {
			npm[name] = true
		}
	}
	if len(npm) == 0 {
		return
	}
	w := &funcValues{names: npm}
	for _, f := range files {
		for _, fd := range f.Funcs {
			if fd.Body != nil {
				w.block(fd.Body)
			}
		}
		for _, s := range f.Stmts {
			w.stmt(s)
		}
	}
	for _, fi := range c.Info.Funcs {
		if fi.Owner != nil && fi.Decl.Body != nil {
			w.block(fi.Decl.Body)
		}
	}
}

type funcValues struct{ names map[string]bool }

// value returns e, or the arrow that wraps it when it names an npm
// function.
func (w *funcValues) value(e syntax.Expr) syntax.Expr {
	if id, ok := e.(*syntax.Ident); ok && w.names[id.Name] {
		return &syntax.ArrowFunc{Pos: id.Pos, Ref: id}
	}
	w.expr(e)
	return e
}

func (w *funcValues) block(b *syntax.Block) {
	if b != nil {
		for _, s := range b.Stmts {
			w.stmt(s)
		}
	}
}

func (w *funcValues) stmt(s syntax.Stmt) {
	switch s := s.(type) {
	case *syntax.Block:
		w.block(s)
	case *syntax.VarStmt:
		if s.Value != nil {
			s.Value = w.value(s.Value)
		}
	case *syntax.ExprStmt:
		w.expr(s.X)
	case *syntax.AssignStmt:
		w.expr(s.Target)
		if s.Value != nil {
			s.Value = w.value(s.Value)
		}
	case *syntax.IfStmt:
		w.expr(s.Cond)
		w.block(s.Then)
		if s.Else != nil {
			w.stmt(s.Else)
		}
	case *syntax.ForStmt:
		if s.Init != nil {
			w.stmt(s.Init)
		}
		w.expr(s.Cond)
		if s.Post != nil {
			w.stmt(s.Post)
		}
		w.block(s.Body)
	case *syntax.ForOfStmt:
		w.expr(s.Iter)
		w.block(s.Body)
	case *syntax.WhileStmt:
		w.expr(s.Cond)
		w.block(s.Body)
	case *syntax.LabeledStmt:
		w.stmt(s.Body)
	case *syntax.SwitchStmt:
		w.expr(s.Disc)
		for _, sc := range s.Cases {
			if sc.Test != nil {
				sc.Test = w.value(sc.Test)
			}
			for _, st := range sc.Body {
				w.stmt(st)
			}
		}
	case *syntax.ReturnStmt:
		if s.Value != nil {
			s.Value = w.value(s.Value)
		}
	case *syntax.ThrowStmt:
		w.expr(s.Value)
	case *syntax.TryStmt:
		w.block(s.Body)
		if s.Catch != nil {
			w.block(s.Catch)
		}
		if s.Finally != nil {
			w.block(s.Finally)
		}
	}
}

func (w *funcValues) expr(e syntax.Expr) {
	switch e := e.(type) {
	case *syntax.TemplateLit:
		for _, x := range e.Exprs {
			w.expr(x)
		}
	case *syntax.BinaryExpr:
		w.expr(e.X)
		w.expr(e.Y)
	case *syntax.UnaryExpr:
		w.expr(e.X)
	case *syntax.YieldExpr:
		w.expr(e.X)
	case *syntax.CondExpr:
		w.expr(e.Cond)
		e.Then = w.value(e.Then)
		e.Else = w.value(e.Else)
	case *syntax.MemberExpr:
		w.expr(e.X)
	case *syntax.IndexExpr:
		w.expr(e.X)
		w.expr(e.Index)
	case *syntax.CallExpr:
		w.expr(e.Fn)
		for i, a := range e.Args {
			e.Args[i] = w.value(a)
		}
	case *syntax.NewExpr:
		for i, a := range e.Args {
			e.Args[i] = w.value(a)
		}
	case *syntax.AwaitExpr:
		w.expr(e.X)
	case *syntax.ObjectLit:
		for _, p := range e.Props {
			if p.Value != nil {
				p.Value = w.value(p.Value)
			}
		}
	case *syntax.ArrayLit:
		for i, x := range e.Elems {
			e.Elems[i] = w.value(x)
		}
	case *syntax.SpreadExpr:
		w.expr(e.X)
	case *syntax.AssignExpr:
		w.stmt(e.Assign)
	case *syntax.AssertExpr:
		e.X = w.value(e.X)
	case *syntax.ArrowFunc:
		if e.Expr != nil {
			e.Expr = w.value(e.Expr)
		}
		w.block(e.Body)
	}
}

// refArrow fills in an arrow written for a function used as a value, once
// its context is known: want, the function type expected, or nil. It
// returns the type the arrow takes when nothing is expected, and false
// when Ref does not name a function: the arrow then stands for Ref itself.
func (c *Checker) refArrow(e *syntax.ArrowFunc, want *Func) (*Func, bool) {
	sym := c.scope.lookup(e.Ref.Name)
	if sym == nil || sym.Kind != SymFunc || sym.Func == nil {
		e.Params, e.Expr = nil, nil
		return nil, false
	}
	var own *Func
	if want == nil {
		if sym.Func.Type.Rest {
			c.errorf(e.Pos, "GODE_SUBSET_001", "%s has a rest parameter, so it is not supported as a value here; pass it where a function is expected, or wrap it in an arrow", e.Ref.Name)
			return nil, true
		}
		if len(sym.Overloads) > 1 || sym.Func.generic != nil {
			c.errorf(e.Pos, "GODE_TYPE_001", "%s is generic or overloaded, so its type needs a context: pass it where a function is expected, or declare it, as const f: (s: string) => string = %s", e.Ref.Name, e.Ref.Name)
			return nil, true
		}
		own = sym.Func.Type
	}
	// Each check fills it in anew: overloads and inference check an
	// argument against more than one type.
	e.Params, e.Expr = nil, nil
	most, fewest := 0, -1
	overloads := sym.Overloads
	if len(overloads) == 0 {
		overloads = []*FuncInfo{sym.Func}
	}
	for _, o := range overloads {
		most = max(most, len(o.Type.Params))
		if o.Type.Rest && want != nil {
			most = max(most, len(want.Params)) // the rest takes them all
		}
		required := requiredArgs(o.Type)
		if fewest < 0 || required < fewest {
			fewest = required
		}
	}
	n := most
	if want != nil {
		if fewest > len(want.Params) {
			c.errorf(e.Pos, "GODE_TYPE_002", "%s needs %d argument(s), but it is called with %d here", e.Ref.Name, fewest, len(want.Params))
			return nil, true
		}
		n = min(len(want.Params), most)
	}
	call := &syntax.CallExpr{Pos: e.Pos, Fn: &syntax.Ident{Pos: e.Ref.Pos, Name: e.Ref.Name}}
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("gode_arg%d", i)
		e.Params = append(e.Params, &syntax.Param{Pos: e.Pos, Name: name})
		call.Args = append(call.Args, &syntax.Ident{Pos: e.Pos, Name: name})
	}
	e.Expr = call
	return own, true
}
