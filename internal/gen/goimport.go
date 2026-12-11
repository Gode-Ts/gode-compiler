package gen

import (
	"fmt"
	"go/types"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// The Go packages a program imports as "go:path" are called directly:
// their values cross with a conversion where gode's representation
// differs (a number is a float64; []byte is a string).

// goPkg is the name the generated file imports pkg as.
func (g *gen) goPkg(pkg *types.Package) string {
	if g.goAliases == nil {
		g.goAliases = map[string]string{}
	}
	alias, ok := g.goAliases[pkg.Path()]
	if !ok {
		alias = "go_" + pkg.Name()
		for n := 2; g.goAliasUsed(alias); n++ {
			alias = fmt.Sprintf("go_%s%d", pkg.Name(), n)
		}
		g.goAliases[pkg.Path()] = alias
	}
	g.use(alias + " " + pkg.Path())
	return alias
}

func (g *gen) goAliasUsed(alias string) bool {
	for _, a := range g.goAliases {
		if a == alias {
			return true
		}
	}
	return false
}

// goTypeString spells a Go type in the generated file.
func (g *gen) goTypeString(t types.Type) string {
	return types.TypeString(t, func(p *types.Package) string { return g.goPkg(p) })
}

// goObj spells a function, constant or variable of a Go package.
func (g *gen) goObj(o types.Object) string {
	return g.goPkg(o.Pkg()) + "." + o.Name()
}

func isBytes(t types.Type) bool {
	if check.HasGoMethods(t) {
		return false
	}
	s, ok := t.Underlying().(*types.Slice)
	if !ok {
		return false
	}
	b, ok := s.Elem().Underlying().(*types.Basic)
	return ok && b.Kind() == types.Byte
}

func isByteArray(t types.Type) bool {
	if check.HasGoMethods(t) {
		return false
	}
	a, ok := t.Underlying().(*types.Array)
	if !ok {
		return false
	}
	b, ok := a.Elem().Underlying().(*types.Basic)
	return ok && b.Kind() == types.Byte
}

// fromGo converts x, a Go value of type t, to gode's representation.
func (g *gen) fromGo(x string, t types.Type) string {
	if b, ok := t.Underlying().(*types.Basic); ok {
		switch {
		case b.Info()&types.IsString != 0:
			if types.Identical(t, types.Typ[types.String]) {
				return x
			}
			return "string(" + x + ")"
		case b.Info()&types.IsBoolean != 0:
			if types.Identical(t, types.Typ[types.Bool]) {
				return x
			}
			return "bool(" + x + ")"
		case b.Info()&(types.IsInteger|types.IsFloat) != 0:
			if types.Identical(t, types.Typ[types.Float64]) {
				return x
			}
			return "float64(" + x + ")"
		}
	}
	if isBytes(t) {
		return "string(" + x + ")"
	}
	if isByteArray(t) {
		return "func(a " + g.goTypeString(t) + ") string { return string(a[:]) }(" + x + ")"
	}
	if check.HasGoMethods(t) {
		return x
	}
	var elem types.Type
	switch u := t.Underlying().(type) {
	case *types.Slice:
		elem = u.Elem()
		if g.fromGo("v", elem) == "v" {
			return x
		}
	case *types.Array:
		elem = u.Elem()
	default:
		return x
	}
	et := g.info.GoType(elem)
	return fmt.Sprintf("func(in %s) []%s {\nout := make([]%s, len(in))\nfor i, v := range in {\nout[i] = %s\n}\nreturn out\n}(%s)",
		g.goTypeString(t), g.goType(et), g.goType(et), g.fromGo("v", elem), x)
}

// toGo converts x, a value of gode's representation, to the Go type t.
func (g *gen) toGo(x string, t types.Type) string {
	if b, ok := t.Underlying().(*types.Basic); ok {
		switch {
		case b.Info()&types.IsString != 0 && types.Identical(t, types.Typ[types.String]),
			b.Info()&types.IsBoolean != 0 && types.Identical(t, types.Typ[types.Bool]),
			types.Identical(t, types.Typ[types.Float64]):
			return x
		case b.Info()&(types.IsString|types.IsBoolean|types.IsInteger|types.IsFloat) != 0:
			return g.goTypeString(t) + "(" + x + ")"
		}
	}
	if isBytes(t) {
		return g.goTypeString(t) + "(" + x + ")"
	}
	if isByteArray(t) {
		return "func(s string) (out " + g.goTypeString(t) + ") { copy(out[:], s); return out }(" + x + ")"
	}
	if check.HasGoMethods(t) {
		return x
	}
	switch u := t.Underlying().(type) {
	case *types.Slice:
		if g.toGo("v", u.Elem()) == "v" {
			return x
		}
		gt := g.goTypeString(t)
		et := g.goType(g.info.GoType(u.Elem()))
		return fmt.Sprintf("func(in []%s) %s {\nout := make(%s, len(in))\nfor i, v := range in {\nout[i] = %s\n}\nreturn out\n}(%s)", et, gt, gt, g.toGo("v", u.Elem()), x)
	case *types.Array:
		gt := g.goTypeString(t)
		et := g.goType(g.info.GoType(u.Elem()))
		return fmt.Sprintf("func(in []%s) (out %s) {\nfor i := 0; i < len(out) && i < len(in); i++ {\nout[i] = %s\n}\nreturn out\n}(%s)", et, gt, g.toGo("in[i]", u.Elem()), x)
	}
	return x
}

// goCall writes a call of a Go function or method.
func (g *gen) goCall(e *syntax.CallExpr, ci *check.CallInfo) string {
	gc := ci.Go
	sig := gc.Func.Type().(*types.Signature)
	fn := gc.Func.Name()
	if gc.Method {
		fn = paren(g.expr(e.Fn.(*syntax.MemberExpr).X)) + "." + fn
	} else {
		fn = g.goObj(gc.Func)
	}
	params := sig.Params()
	var args []string
	vals := g.seq(len(e.Args), func(i int) string {
		a := e.Args[i]
		if sp, ok := a.(*syntax.SpreadExpr); ok {
			return g.expr(sp.X)
		}
		return g.expr(a)
	})
	for i, a := range e.Args {
		var pt types.Type
		variadic := sig.Variadic() && i >= params.Len()-1
		if variadic {
			pt = params.At(params.Len() - 1).Type().(*types.Slice).Elem()
		} else {
			pt = params.At(i).Type()
		}
		if sp, ok := a.(*syntax.SpreadExpr); ok && variadic {
			args = append(args, g.toGo(vals[i], types.NewSlice(pt))+"...")
			_ = sp
			continue
		}
		args = append(args, g.toGo(vals[i], pt))
	}
	call := fn + "(" + strings.Join(args, ", ") + ")"
	res := sig.Results()
	n := res.Len()
	throws := n > 0 && types.Identical(res.At(n-1).Type(), types.Universe.Lookup("error").Type())
	if throws {
		n--
	}
	switch {
	case n == 0 && throws:
		g.line("if err := %s; err != nil {", call)
		g.fail("err")
		g.line("}")
		return ""
	case n == 0:
		return call
	case gc.CommaOK:
		v, ok := g.temp(), g.temp()
		if throws {
			g.line("%s, %s, err := %s", v, ok, call)
			g.line("if err != nil {")
			g.fail("err")
			g.line("}")
		} else {
			g.line("%s, %s := %s", v, ok, call)
		}
		t := g.typeOf(e)
		out := g.temp()
		g.line("var %s %s", out, g.goType(t))
		g.line("if %s {", ok)
		conv := g.fromGo(v, res.At(0).Type())
		if t.Elem.IsReference() {
			g.line("%s = %s", out, conv)
		} else {
			g.line("r := %s", conv)
			g.line("%s = &r", out)
		}
		g.line("}")
		return out
	case n > 1:
		// A tuple of the results.
		vs := make([]string, n)
		for i := range vs {
			vs[i] = g.temp()
		}
		lhs := strings.Join(vs, ", ")
		if throws {
			g.line("%s, err := %s", lhs, call)
			g.line("if err != nil {")
			g.fail("err")
			g.line("}")
		} else {
			g.line("%s := %s", lhs, call)
		}
		t := g.typeOf(e)
		g.helper(tupleHelper(n))
		fields := make([]string, n)
		for i, v := range vs {
			fields[i] = fmt.Sprintf("V%d: %s", i, g.fromGo(v, res.At(i).Type()))
		}
		return "&" + strings.TrimPrefix(g.goType(t), "*") + "{" + strings.Join(fields, ", ") + "}"
	case throws:
		v := g.temp()
		g.line("%s, err := %s", v, call)
		g.line("if err != nil {")
		g.fail("err")
		g.line("}")
		return g.fromGo(v, res.At(0).Type())
	}
	return g.fromGo(call, res.At(0).Type())
}
