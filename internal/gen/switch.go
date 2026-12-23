package gen

import (
	"fmt"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// loopCtx is a loop being written. next is the label of a do...while's
// condition, which continue jumps to.
type loopCtx struct {
	next string
	used bool
	// label and goLabel are the loop's label in the program and in Go.
	label, goLabel string
}

// loopCtxFor is the context of the loop s.
func (g *gen) loopCtxFor(s syntax.Stmt) *loopCtx {
	return &loopCtx{label: g.jsLabels[s], goLabel: g.goLabels[s]}
}

// loopHead writes the first line of the loop s, after its label.
func (g *gen) loopHead(s syntax.Stmt, format string, args ...any) {
	if l := g.goLabels[s]; l != "" {
		g.line("%s:", l)
	}
	g.line(format, args...)
}

// labeledLoop is the loop around with the label.
func (g *gen) labeledLoop(label string) *loopCtx {
	for i := len(g.loops) - 1; i >= 0; i-- {
		if g.loops[i].label == label {
			return g.loops[i]
		}
	}
	panic("gen: no loop labeled " + label)
}

// goLabel is a label as Go may spell it.
func goLabel(name string) string { return strings.ReplaceAll(name, "$", "_S") }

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
	l := g.loopCtxFor(s)
	l.next = fmt.Sprintf("godeNext%d", g.temps)
	g.loopHead(s, "for {")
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
	if s.Exhaustive && check.AlwaysExits([]syntax.Stmt{s}) {
		// A case for each member of a union: Go does not know it.
		g.line(`panic("unreachable")`)
	}
}

// unionGetter names a function reading the property f of a value of the
// union u, which each member has: a type switch on the member.
func (g *gen) unionGetter(u *check.Type, f *check.Field) string {
	var key strings.Builder
	key.WriteString(f.GoName)
	for _, m := range u.Members {
		if m.Kind == check.KLib {
			key.WriteString(",Result")
			continue
		}
		key.WriteString("," + m.Struct.GoName)
	}
	if name, ok := g.unionGetters[key.String()]; ok {
		return name
	}
	name := fmt.Sprintf("godeUnion%d%s", len(g.unionGetters)+1, f.GoName)
	g.unionGetters[key.String()] = name
	t := f.Type
	if f.Optional {
		t = check.NullableOf(t)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\nfunc %s(x any) %s {\n\tswitch x := x.(type) {\n", name, g.goType(t))
	result := false
	for _, m := range u.Members {
		if m.Kind == check.KLib {
			// A Result: isErr() or isOk() of it.
			if !result {
				g.helper("godeResult")
				ok := "x.ok"
				if f.Name == "isErr" {
					ok = "!x.ok"
				}
				fmt.Fprintf(&b, "\tcase *godeResult:\n\t\treturn func() bool { return %s }\n", ok)
				result = true
			}
			continue
		}
		mf := check.FieldOf(m.Struct, f.Name)
		switch {
		case mf == nil || mf.Type.Kind == check.KNull:
			// A union told apart by f: undefined on this member.
			fmt.Fprintf(&b, "\tcase %s:\n\t\treturn %s\n", g.goType(m), g.zero(t))
		case mf.Optional == f.Optional && check.Identical(mf.Type, f.Type):
			fmt.Fprintf(&b, "\tcase %s:\n\t\treturn x.%s\n", g.goType(m), f.GoName)
		default:
			fmt.Fprintf(&b, "\tcase %s:\n\t\treturn %s\n", g.goType(m), g.convert("x."+mf.GoName, mf.Type, t))
		}
	}
	b.WriteString("\t}\n\tpanic(\"unreachable\")\n}\n")
	g.unionCode = append(g.unionCode, b.String())
	return name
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
