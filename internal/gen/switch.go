package gen

import (
	"fmt"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// loopCtx is a loop being written. next is the label of a do...while's
// condition, which continue jumps to.
type loopCtx struct {
	next string
	used bool
}

// loopBody writes a loop's statements with the loop around them.
func (g *gen) loopBody(l *loopCtx, stmts []syntax.Stmt) {
	if l == nil {
		l = &loopCtx{}
	}
	g.loops = append(g.loops, l)
	g.stmts(stmts)
	g.loops = g.loops[:len(g.loops)-1]
}

// doWhile writes do { body } while (cond): the body in a block of its
// own, so that continue can jump past it to the condition.
func (g *gen) doWhile(s *syntax.WhileStmt) {
	g.temps++
	l := &loopCtx{next: fmt.Sprintf("godeNext%d", g.temps)}
	g.line("for {")
	g.line("{")
	g.loopBody(l, s.Body.Stmts)
	g.line("}")
	if l.used {
		g.line("%s:", l.next)
	}
	var cond string
	pre := g.capture(func() { cond = g.cond(s.Cond) })
	g.out.WriteString(pre)
	g.line("if !(%s) {\nbreak\n}", cond)
	g.line("}")
}

// switchStmt writes a JavaScript switch as a Go switch without a tag:
// cases are tried in order with ===, default when none matches, and a case
// that does not end in break, return, throw or continue falls through.
func (g *gen) switchStmt(s *syntax.SwitchStmt) {
	disc := g.temp()
	g.line("%s := %s", disc, g.expr(s.Disc))
	g.line("_ = %s", disc)
	if g.subst == nil {
		g.subst = map[syntax.Expr]substitute{}
	}
	g.subst[s.Disc] = substitute{disc, g.typeOf(s.Disc)}
	conds := make([]string, len(s.Cases))
	pres := make([]string, len(s.Cases))
	simple := true
	for i, sc := range s.Cases {
		if sc.Cond == nil {
			continue
		}
		pres[i] = g.capture(func() { conds[i] = g.expr(sc.Cond) })
		simple = simple && pres[i] == ""
	}
	delete(g.subst, s.Disc)
	label := func(i int) string {
		if s.Cases[i].Cond == nil {
			return "default:"
		}
		return "case " + conds[i] + ":"
	}
	if !simple {
		// A test needs statements of its own: pick the case first, trying
		// the tests in order.
		which := g.temp()
		g.line("%s := -1", which)
		def := -1
		closing := 0
		for i, sc := range s.Cases {
			if sc.Cond == nil {
				def = i
				continue
			}
			g.out.WriteString(pres[i])
			g.line("if %s {\n%s = %d\n} else {", conds[i], which, i)
			closing++
		}
		if def >= 0 {
			g.line("%s = %d", which, def)
		}
		g.line("%s", strings.Repeat("}\n", closing))
		for i := range s.Cases {
			conds[i] = fmt.Sprintf("%s == %d", which, i)
		}
		label = func(i int) string { return "case " + conds[i] + ":" }
	}
	g.line("switch {")
	for i, sc := range s.Cases {
		g.line("%s", label(i))
		g.stmts(sc.Body)
		if i < len(s.Cases)-1 && !endsCase(sc.Body) {
			g.line("fallthrough")
		}
	}
	g.line("}")
}

// endsCase reports whether a case's last statement leaves it.
func endsCase(stmts []syntax.Stmt) bool {
	if len(stmts) == 0 {
		return false
	}
	switch s := stmts[len(stmts)-1].(type) {
	case *syntax.BreakStmt, *syntax.ReturnStmt, *syntax.ThrowStmt, *syntax.ContinueStmt:
		return true
	case *syntax.Block:
		return endsCase(s.Stmts)
	}
	return false
}
