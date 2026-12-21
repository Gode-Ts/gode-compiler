package check

import (
	"slices"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// settledParams reads a function's parameter declared Promise<T> as the
// promise it is: what the call made of it, its value or its error, read
// where the function reads it. ignore(load(), null), with a try around
// ignore's await of it, catches load's error, as in JavaScript, where an
// argument read as T was the value or the error raised where the call
// was made.
//
// The parameter becomes () => Promise<T>, and each name of it in the body
// a call of it; the checker writes each argument given to it as
// async () => arg, which gen runs where the call is made, holding its
// result for the function to read.
func settledParams(files []*syntax.File) map[*syntax.Param]bool {
	settled := map[*syntax.Param]bool{}
	// A function read as a value is called where its type is all that is
	// known, as a function of a promise: it stays one of T.
	calls, names := map[*syntax.Ident]bool{}, map[string]int{}
	for _, f := range files {
		syntax.Walk(f, func(n any) bool {
			switch n := n.(type) {
			case *syntax.CallExpr:
				if id, ok := n.Fn.(*syntax.Ident); ok {
					calls[id] = true
				}
			case *syntax.Ident:
				if !calls[n] {
					names[n.Name]++
				}
			}
			return true
		})
	}
	for _, f := range files {
		for _, d := range f.Funcs {
			if d.Body == nil || names[d.Name] > 0 {
				continue
			}
			for _, p := range d.Params {
				if settleParam(p, d.Body) {
					settled[p] = true
				}
			}
		}
	}
	return settled
}

// settleParam rewrites p: Promise<T> as () => Promise<T>, its names in
// body as calls of it, when no name in body is declared as p's.
func settleParam(p *syntax.Param, body *syntax.Block) bool {
	t := p.Type
	if p.Rest || p.Optional || p.Default != nil || p.Property || p.Name == "" || t == nil || t.Kind != syntax.TypeName ||
		t.Name != "Promise" && t.Name != "PromiseLike" || len(t.Args) != 1 {
		return false
	}
	shadowed := false
	syntax.Walk(body, func(n any) bool {
		switch n := n.(type) {
		case *syntax.Param:
			shadowed = shadowed || n.Name == p.Name
		case *syntax.VarStmt:
			shadowed = shadowed || n.Name == p.Name || slices.Contains(n.Names, p.Name)
		case *syntax.ForOfStmt:
			shadowed = shadowed || n.Name == p.Name || slices.Contains(n.Names, p.Name)
		case *syntax.TryStmt:
			shadowed = shadowed || n.CatchName == p.Name
		case *syntax.FuncDecl:
			shadowed = shadowed || n.Name == p.Name
		}
		return !shadowed
	})
	if shadowed {
		return false
	}
	p.Type = &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeFunc, Result: &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeName, Name: "Promise", Args: t.Args}}
	made := map[*syntax.Ident]bool{}
	syntax.Rewrite(body, func(e syntax.Expr) syntax.Expr {
		if id, ok := e.(*syntax.Ident); ok && id.Name == p.Name && !made[id] {
			fn := &syntax.Ident{Pos: id.Pos, Name: id.Name}
			made[fn] = true
			return &syntax.CallExpr{Pos: id.Pos, Fn: fn}
		}
		return e
	})
	return true
}

// settleArgs writes each argument of a settled parameter as
// async () => arg, which gen runs where the call is made.
func (c *Checker) settleArgs(e *syntax.CallExpr, fi *FuncInfo) {
	if fi.Decl == nil || len(c.settled) == 0 {
		return
	}
	for i, p := range fi.Decl.Params {
		if i >= len(e.Args) || !c.settled[p] {
			continue
		}
		if a, ok := e.Args[i].(*syntax.ArrowFunc); ok && c.Info.Settled[a] {
			continue
		}
		a := &syntax.ArrowFunc{Pos: e.Args[i].ExprPos(), Async: true, Expr: e.Args[i]}
		c.Info.Settled[a] = true
		e.Args[i] = a
	}
}
