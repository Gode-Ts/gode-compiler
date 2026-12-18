package gen

import (
	"fmt"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// dynCall is x[k](args) of a class's instance: a switch over the methods
// k may name, after x, k and the arguments, in order. stmt is set for a
// call whose value is not read.
func (g *gen) dynCall(e *syntax.CallExpr, dc *check.DynCall, stmt bool) string {
	for i, sym := range dc.Syms {
		g.line("var %s %s = %s", sym.GoName, g.goType(sym.Type), g.expr(dc.Values[i]))
	}
	out := ""
	if t := g.typeOf(e); !stmt && t.Kind != check.KVoid {
		out = g.temp()
		g.line("var %s %s", out, g.goType(t))
	}
	key := dc.Syms[1].GoName
	g.line("switch %s {", key)
	for i, name := range dc.Names {
		g.line("case %q:", name)
		if out != "" {
			g.line("%s = %s", out, g.expr(dc.Calls[i]))
		} else {
			g.exprStmt(dc.Calls[i])
		}
	}
	g.line("default:")
	g.helper("godeNamedError")
	class := check.NonNull(g.typeOf(dc.Values[0])).Struct.Class
	g.fail(fmt.Sprintf(`&godeNamedError{"TypeError", %q + %s + %q}`, class.JSName()+"[\"", key, "\"] is not a function"))
	g.line("}")
	return out
}
