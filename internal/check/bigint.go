package check

import "github.com/Gode-Ts/gode-compiler/internal/syntax"

// bigBinary types x op y where one of them is a bigint: arithmetic of two
// bigints is a bigint, as their comparison, and with a number, a bool.
func (c *Checker) bigBinary(e *syntax.BinaryExpr, x, y *Type) (*Type, bool) {
	switch e.Op {
	case "+", "-", "*", "/", "%", "**", "&", "|", "^", "<<", ">>":
		if x.Kind == KBigInt && y.Kind == KBigInt {
			if e.Op == "/" || e.Op == "%" || e.Op == "**" {
				// Division by zero and a negative exponent are RangeErrors.
				c.markThrow(e.Pos)
			}
			return BigIntT, true
		}
		if e.Op == "+" && (x.Kind == KString || y.Kind == KString) {
			return nil, false
		}
		c.errorf(e.Pos, "GODE_TYPE_002", "cannot mix BigInt and other types, use explicit conversions: %s %s %s", x, e.Op, y)
		return Invalid, true
	case "<", "<=", ">", ">=":
		if (x.Kind == KBigInt || x.Kind == KNumber) && (y.Kind == KBigInt || y.Kind == KNumber) {
			return Bool, true
		}
	case "==", "!=", "===", "!==":
		if x.Kind == KBigInt && y.Kind == KBigInt {
			return Bool, true
		}
		if NonNull(x).Kind == KBigInt && NonNull(y).Kind == KBigInt {
			return Bool, true
		}
	}
	return nil, false
}

// IsBigInt reports whether t is a bigint.
func IsBigInt(t *Type) bool { return t != nil && t.Kind == KBigInt }
