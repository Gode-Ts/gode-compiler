package check

import "github.com/Gode-Ts/gode-compiler/internal/syntax"

// topLevelGuards moves a module's guards, as
//
//	const manifest = defineManifest(Module)
//	if (manifest.isErr()) { throw manifest.error }
//	export const zentraModule = manifest.value
//
// into the variables after them that read what they check, which they
// narrow: zentraModule = (() => { if (...) { throw ... }; return
// manifest.value })(). A guard is an if of no else whose block only
// throws, its condition reading names, properties and isErr() or isOk():
// it throws where Node's would, as the first of them is set. A guard no
// variable after it reads is kept for the first one after it; one with no
// variable after it stays, an error the checker reports.
func topLevelGuards(files []*syntax.File) {
	for _, f := range files {
		var guards []*syntax.IfStmt
		var reads []map[string]bool
		placed := map[*syntax.IfStmt]bool{}
		for _, s := range f.Stmts {
			if g, ok := s.(*syntax.IfStmt); ok && isGuard(g) {
				guards = append(guards, g)
				reads = append(reads, identsOf(g.Cond))
				continue
			}
			v, ok := s.(*syntax.VarStmt)
			if !ok || v.Value == nil || v.Names != nil || len(guards) == 0 {
				continue
			}
			read := identsOf(v.Value)
			var wrap []syntax.Stmt
			for i, g := range guards {
				if !placed[g] || overlaps(reads[i], read) {
					wrap = append(wrap, g)
					placed[g] = true
				}
			}
			if len(wrap) > 0 {
				body := append(wrap, &syntax.ReturnStmt{Pos: v.Pos, Value: v.Value})
				v.Value = &syntax.CallExpr{Pos: v.Pos, Fn: &syntax.ArrowFunc{Pos: v.Pos, Body: &syntax.Block{Pos: v.Pos, Stmts: body}}}
			}
		}
		if len(placed) == 0 {
			continue
		}
		// A guard no variable comes after stays where it was.
		var out []syntax.Stmt
		for _, s := range f.Stmts {
			if g, ok := s.(*syntax.IfStmt); ok && placed[g] {
				continue
			}
			out = append(out, s)
		}
		f.Stmts = out
	}
}

// isGuard reports an if of no else whose block only throws, of a
// condition that reads and calls nothing but isErr() and isOk().
func isGuard(g *syntax.IfStmt) bool {
	if g.Else != nil || g.Then == nil || len(g.Then.Stmts) != 1 {
		return false
	}
	if _, ok := g.Then.Stmts[0].(*syntax.ThrowStmt); !ok {
		return false
	}
	return pureCond(g.Cond)
}

func pureCond(e syntax.Expr) bool {
	switch e := e.(type) {
	case *syntax.Ident, *syntax.StringLit, *syntax.NumberLit, *syntax.BoolLit, *syntax.NullLit:
		return true
	case *syntax.MemberExpr:
		return pureCond(e.X)
	case *syntax.UnaryExpr:
		return e.Op == "!" && pureCond(e.X)
	case *syntax.BinaryExpr:
		switch e.Op {
		case "&&", "||", "===", "!==", "==", "!=", "<", "<=", ">", ">=":
			return pureCond(e.X) && pureCond(e.Y)
		}
	case *syntax.CallExpr:
		if m, ok := e.Fn.(*syntax.MemberExpr); ok && len(e.Args) == 0 && (m.Name == "isErr" || m.Name == "isOk") {
			return pureCond(m.X)
		}
	}
	return false
}

// identsOf are the names e reads.
func identsOf(e syntax.Expr) map[string]bool {
	names := map[string]bool{}
	syntax.Walk(e, func(n any) bool {
		if id, ok := n.(*syntax.Ident); ok {
			names[id.Name] = true
		}
		return true
	})
	return names
}

func overlaps(a, b map[string]bool) bool {
	for n := range a {
		if b[n] {
			return true
		}
	}
	return false
}
