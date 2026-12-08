package gen

import (
	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// countReads records how often each symbol is read. Go rejects a local that
// is declared and only assigned, so those get a blank use.
func (g *gen) countReads(files []*syntax.File) {
	w := &reader{g: g, loopVars: map[*check.Symbol]bool{}}
	for _, f := range files {
		for _, fd := range f.Funcs {
			if fd.Body != nil && len(fd.TypeParams) == 0 {
				w.stmts(fd.Body.Stmts)
			}
		}
		for _, s := range f.Stmts {
			w.stmt(s)
		}
	}
	// The members of classes and the instances of generic functions.
	for _, fi := range g.info.Funcs {
		if (fi.Owner != nil || fi.TypeArgs != nil) && fi.Decl.Body != nil {
			w.stmts(fi.Decl.Body.Stmts)
		}
	}
}

type reader struct {
	g        *gen
	loopVars map[*check.Symbol]bool
}

func (w *reader) read(id *syntax.Ident) {
	sym := w.g.info.Uses[id]
	if sym == nil {
		return
	}
	if sym.NarrowedFrom != nil {
		sym = sym.NarrowedFrom
	}
	w.g.reads[sym]++
}

func (w *reader) stmts(list []syntax.Stmt) {
	for _, s := range list {
		w.stmt(s)
	}
}

func (w *reader) block(b *syntax.Block) {
	if b != nil {
		w.stmts(b.Stmts)
	}
}

func (w *reader) stmt(s syntax.Stmt) {
	switch s := s.(type) {
	case *syntax.Block:
		w.block(s)
	case *syntax.VarStmt:
		w.expr(s.Value)
	case *syntax.ExprStmt:
		w.expr(s.X)
	case *syntax.AssignStmt:
		if id, isIdent := s.Target.(*syntax.Ident); !isIdent {
			w.expr(s.Target)
		} else if sym := w.g.info.Uses[id]; s.Op == "+=" && sym != nil && sym.Kind == check.SymLocal && sym.Type.Kind == check.KString && sym.NarrowedFrom == nil && !w.loopVars[sym] {
			// Strings grown with += become strings.Builder values, which
			// append in place; Go string concatenation copies every time.
			w.g.builders[sym] = true
		}
		w.expr(s.Value)
	case *syntax.IfStmt:
		w.expr(s.Cond)
		w.block(s.Then)
		if s.Else != nil {
			w.stmt(s.Else)
		}
	case *syntax.ForStmt:
		if v, ok := s.Init.(*syntax.VarStmt); ok {
			for _, sym := range w.g.info.Defs[v] {
				w.loopVars[sym] = true
			}
		}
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
			w.expr(sc.Test)
			w.stmts(sc.Body)
		}
	case *syntax.ReturnStmt:
		w.expr(s.Value)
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

func (w *reader) expr(e syntax.Expr) {
	switch e := e.(type) {
	case nil:
	case *syntax.Ident:
		w.read(e)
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
		w.expr(e.Then)
		w.expr(e.Else)
	case *syntax.MemberExpr:
		w.expr(e.X)
	case *syntax.IndexExpr:
		w.expr(e.X)
		w.expr(e.Index)
	case *syntax.CallExpr:
		w.expr(e.Fn)
		for _, a := range e.Args {
			w.expr(a)
		}
	case *syntax.NewExpr:
		for _, a := range e.Args {
			w.expr(a)
		}
	case *syntax.AwaitExpr:
		w.expr(e.X)
	case *syntax.ObjectLit:
		for _, p := range e.Props {
			if p.KeyExpr != nil {
				w.expr(p.KeyExpr)
			}
			w.expr(p.Value)
		}
	case *syntax.ArrayLit:
		for _, x := range e.Elems {
			w.expr(x)
		}
	case *syntax.SpreadExpr:
		w.expr(e.X)
	case *syntax.AssignExpr:
		w.expr(e.Assign.Target) // its value
		w.stmt(e.Assign)
	case *syntax.AssertExpr:
		w.expr(e.X)
	case *syntax.ArrowFunc:
		if e.Ref != nil && e.Expr == nil {
			w.expr(e.Ref)
		}
		w.block(e.Body)
		w.expr(e.Expr)
	}
}

// visitor calls visit on every expression of the statements it walks.
type visitor struct{ visit func(syntax.Expr) }

func (w *visitor) stmts(list []syntax.Stmt) {
	for _, s := range list {
		w.stmt(s)
	}
}

func (w *visitor) block(b *syntax.Block) {
	if b != nil {
		w.stmts(b.Stmts)
	}
}

func (w *visitor) stmt(s syntax.Stmt) {
	switch s := s.(type) {
	case *syntax.Block:
		w.block(s)
	case *syntax.VarStmt:
		w.expr(s.Value)
	case *syntax.ExprStmt:
		w.expr(s.X)
	case *syntax.AssignStmt:
		w.expr(s.Target)
		w.expr(s.Value)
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
			w.expr(sc.Test)
			w.stmts(sc.Body)
		}
	case *syntax.ReturnStmt:
		w.expr(s.Value)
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

func (w *visitor) expr(e syntax.Expr) {
	if e == nil {
		return
	}
	w.visit(e)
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
		w.expr(e.Then)
		w.expr(e.Else)
	case *syntax.MemberExpr:
		w.expr(e.X)
	case *syntax.IndexExpr:
		w.expr(e.X)
		w.expr(e.Index)
	case *syntax.CallExpr:
		w.expr(e.Fn)
		for _, a := range e.Args {
			w.expr(a)
		}
	case *syntax.NewExpr:
		for _, a := range e.Args {
			w.expr(a)
		}
	case *syntax.AwaitExpr:
		w.expr(e.X)
	case *syntax.ObjectLit:
		for _, p := range e.Props {
			if p.KeyExpr != nil {
				w.expr(p.KeyExpr)
			}
			w.expr(p.Value)
		}
	case *syntax.ArrayLit:
		for _, x := range e.Elems {
			w.expr(x)
		}
	case *syntax.SpreadExpr:
		w.expr(e.X)
	case *syntax.AssignExpr:
		w.stmt(e.Assign)
	case *syntax.AssertExpr:
		w.expr(e.X)
	case *syntax.ArrowFunc:
		if e.Ref != nil && e.Expr == nil {
			w.expr(e.Ref)
		}
		w.block(e.Body)
		w.expr(e.Expr)
	}
}
