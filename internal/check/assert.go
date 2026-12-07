package check

import "github.com/Gode-Ts/gode-compiler/internal/syntax"

// assertExpr checks x as T, x as const, x satisfies T and x!.
func (c *Checker) assertExpr(e *syntax.AssertExpr, expected *Type) *Type {
	switch e.Op {
	case "const":
		return c.expr(e.X, expected)
	case "!":
		x := c.expr(e.X, nil)
		c.Info.Asserts[e] = "nonnull"
		return NonNull(x)
	case "satisfies":
		t := c.resolveType(e.Type)
		x := c.expr(e.X, t)
		c.want(e.X, x, t)
		c.Info.Asserts[e] = "same"
		return x
	}
	t := c.resolveType(e.Type)
	// JSON.parse(text) as T decodes T; an object or array literal takes
	// T's shape.
	x := c.expr(e.X, t)
	switch {
	case t.Kind == KInvalid || x.Kind == KInvalid:
		c.Info.Asserts[e] = "same"
	case Assignable(x, t):
		c.Info.Asserts[e] = "same"
		if x.Kind == KUnknown && t.Kind != KUnknown {
			c.Info.Asserts[e] = "dynamic"
		}
	case x.Kind == KNullable && Assignable(x.Elem, t):
		c.Info.Asserts[e] = "nonnull"
		return x.Elem
	case x.Kind == KUnknown || x.Kind == KOneOf:
		if !jsonReadable(NonNull(t), map[*Struct]bool{}) {
			c.errorf(e.Pos, "GODE_SUBSET_001", "an unknown value can be read as %s only when JSON can hold it", t)
		}
		c.Info.Asserts[e] = "dynamic"
	default:
		c.errorf(e.Pos, "GODE_TYPE_002", "cannot assert %s as %s", x, t)
		c.Info.Asserts[e] = "same"
		return t
	}
	return t
}
