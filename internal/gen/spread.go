package gen

import (
	"fmt"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

func isSpread(x syntax.Expr) bool {
	_, ok := x.(*syntax.SpreadExpr)
	return ok
}

// elemList writes the elements of an array literal, or the arguments of
// push or Math.max, as a new []elem. A spread ...xs adds the elements of
// xs, copied, or the characters of a string.
func (g *gen) elemList(elems []syntax.Expr, elem *check.Type) string {
	typ := "[]" + g.goType(elem)
	if !hasSpread(elems) {
		vals := g.seq(len(elems), func(i int) string { return g.valueAs(elems[i], elem) })
		return typ + "{" + strings.Join(vals, ", ") + "}"
	}
	vals := g.seq(len(elems), func(i int) string {
		sp, ok := elems[i].(*syntax.SpreadExpr)
		if !ok {
			return g.valueAs(elems[i], elem)
		}
		from := g.typeOf(sp.X)
		switch from.Kind {
		case check.KString:
			g.helper("godeChars")
			return "godeChars(" + g.expr(sp.X) + ")"
		case check.KMap:
			return g.collectionElems(g.expr(sp.X), from)
		case check.KSet, check.KIter:
			return g.collectionElems(g.expr(sp.X), from)
		}
		xs := g.expr(sp.X)
		if g.goType(from) == typ && (from.Elem == nil || check.Identical(from.Elem, elem) || !check.IsClassList(from.Elem)) {
			return xs
		}
		// number[] spread into (number | null)[]: each element converted.
		return fmt.Sprintf("func(xs %s) %s {\nout := make(%s, len(xs))\nfor i, v := range xs {\nout[i] = %s\n}\nreturn out\n}(%s)",
			g.goType(from), typ, typ, g.convert("v", from.Elem, elem), xs)
	})
	// Runs of plain elements become one slice each.
	var parts, run []string
	flush := func() {
		if len(run) > 0 {
			parts = append(parts, typ+"{"+strings.Join(run, ", ")+"}")
			run = nil
		}
	}
	for i, v := range vals {
		if isSpread(elems[i]) {
			flush()
			parts = append(parts, v)
		} else {
			run = append(run, v)
		}
	}
	flush()
	g.helper("godeSpread")
	return "godeSpread(" + strings.Join(parts, ", ") + ")"
}

func hasSpread(elems []syntax.Expr) bool {
	for _, x := range elems {
		if isSpread(x) {
			return true
		}
	}
	return false
}

func init() {
	helperDefs["godeSpread"] = helperDef{code: `
// godeSpread joins the parts of [a, ...xs, b] into a new slice.
func godeSpread[T any](parts ...[]T) []T {
	n := 0
	for _, p := range parts {
		n += len(p)
	}
	out := make([]T, 0, n)
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}`}
	helperDefs["godeChars"] = helperDef{code: `
// godeChars splits a string into its characters, as [...s] does: by code
// point, so a character outside the BMP stays whole.
func godeChars(s string) []string {
	out := make([]string, 0, len(s))
	for _, r := range s {
		out = append(out, string(r))
	}
	return out
}`}
}
