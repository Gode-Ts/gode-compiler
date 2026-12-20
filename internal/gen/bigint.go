package gen

import (
	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// bigBinary writes x op y of bigints, and their comparisons with numbers.
func (g *gen) bigBinary(e *syntax.BinaryExpr) (string, bool) {
	xt, yt := g.typeOf(e.X), g.typeOf(e.Y)
	if !check.IsBigInt(check.NonNull(xt)) && !check.IsBigInt(check.NonNull(yt)) {
		return "", false
	}
	if e.Op == "+" && (xt.Kind == check.KString || yt.Kind == check.KString) {
		return "", false
	}
	switch e.Op {
	case "+", "-", "*", "/", "%", "**", "&", "|", "^", "<<", ">>":
	case "<", "<=", ">", ">=", "==", "!=", "===", "!==":
	default:
		return "", false
	}
	g.helper("godeBig")
	v := g.seq(2, func(i int) string { return g.expr([]syntax.Expr{e.X, e.Y}[i]) })
	x, y := v[0], v[1]
	switch e.Op {
	case "+", "-", "*", "&", "|", "^", "<<", ">>":
		return "godeBigOp(" + quoteOp(e.Op) + ", " + x + ", " + y + ")", true
	case "/", "%", "**":
		return g.checkErr("godeBigDiv("+quoteOp(e.Op)+", "+x+", "+y+")", &check.Func{Result: check.BigIntT, Throws: true}), true
	case "==", "===":
		return "godeBigEq(" + x + ", " + y + ")", true
	case "!=", "!==":
		return "!godeBigEq(" + x + ", " + y + ")", true
	}
	// A comparison: of two bigints, or of a bigint and a number.
	cmp := "godeBigCmp(" + x + ", " + y + ")"
	switch {
	case xt.Kind == check.KNumber:
		cmp = "-godeBigCmpNum(" + y + ", " + x + ")"
	case yt.Kind == check.KNumber:
		cmp = "godeBigCmpNum(" + x + ", " + y + ")"
	}
	// godeBigCmpNum is 2 where a number is NaN: every comparison is false.
	switch e.Op {
	case "<":
		return "func(c int) bool { return c == -1 }(" + cmp + ")", true
	case "<=":
		return "func(c int) bool { return c == -1 || c == 0 }(" + cmp + ")", true
	case ">":
		return "func(c int) bool { return c == 1 }(" + cmp + ")", true
	}
	return "func(c int) bool { return c == 1 || c == 0 }(" + cmp + ")", true
}

func quoteOp(op string) string { return "\"" + op + "\"" }

func init() {
	helperDefs["godeBig"] = helperDef{imports: []string{"math", "math/big", "strconv", "strings"}, deps: []string{"godeNamedError"}, code: `
// godeBig is a JavaScript bigint: never changed, as a bigint is a value.
type godeBig struct{ i big.Int }

func godeBigLit(digits string) *godeBig {
	b := &godeBig{}
	b.i.SetString(digits, 10)
	return b
}

func godeBigOfInt(n int64) *godeBig {
	b := &godeBig{}
	b.i.SetInt64(n)
	return b
}

func (b *godeBig) String() string {
	if b == nil {
		return "undefined"
	}
	return b.i.String()
}

// GodeBig is how console.log writes it: 12n.
func (b *godeBig) GodeBig() string { return b.i.String() + "n" }

func godeBigRangeError(msg string) error {
	return &godeNamedError{name: "RangeError", msg: msg}
}

// godeBigOf is BigInt(n) of a number: an integer.
func godeBigOf(n float64) (*godeBig, error) {
	if math.IsNaN(n) || math.IsInf(n, 0) || n != math.Trunc(n) {
		s := strconv.FormatFloat(n, 'f', -1, 64)
		if math.IsNaN(n) {
			s = "NaN"
		} else if math.IsInf(n, 1) {
			s = "Infinity"
		} else if math.IsInf(n, -1) {
			s = "-Infinity"
		}
		return nil, godeBigRangeError("The number " + s + " cannot be converted to a BigInt because it is not an integer")
	}
	b := &godeBig{}
	new(big.Float).SetFloat64(n).Int(&b.i)
	return b, nil
}

// godeBigParse is BigInt(s) of a string: its integer, "" being 0.
func godeBigParse(s string) (*godeBig, error) {
	t := strings.TrimSpace(s)
	b := &godeBig{}
	if t == "" {
		return b, nil
	}
	base := 10
	digits := t
	if len(t) > 2 && t[0] == '0' {
		switch t[1] {
		case 'x', 'X':
			base, digits = 16, t[2:]
		case 'o', 'O':
			base, digits = 8, t[2:]
		case 'b', 'B':
			base, digits = 2, t[2:]
		}
	}
	if base != 10 && (strings.HasPrefix(digits, "+") || strings.HasPrefix(digits, "-")) {
		digits = "!"
	}
	if _, ok := b.i.SetString(digits, base); !ok || strings.Contains(digits, "_") {
		return nil, &godeNamedError{name: "SyntaxError", msg: "Cannot convert " + s + " to a BigInt"}
	}
	return b, nil
}

// godeBigNum is Number(b): the nearest number.
func godeBigNum(b *godeBig) float64 {
	if b == nil {
		return math.NaN()
	}
	f, _ := new(big.Float).SetInt(&b.i).Float64()
	return f
}

func godeBigNeg(a *godeBig) *godeBig {
	b := &godeBig{}
	b.i.Neg(&a.i)
	return b
}

func godeBigOp(op string, a, c *godeBig) *godeBig {
	b := &godeBig{}
	switch op {
	case "+":
		b.i.Add(&a.i, &c.i)
	case "-":
		b.i.Sub(&a.i, &c.i)
	case "*":
		b.i.Mul(&a.i, &c.i)
	case "&":
		b.i.And(&a.i, &c.i)
	case "|":
		b.i.Or(&a.i, &c.i)
	case "^":
		b.i.Xor(&a.i, &c.i)
	case "<<", ">>":
		n := c.i.Int64()
		if op == ">>" {
			n = -n
		}
		if n >= 0 {
			b.i.Lsh(&a.i, uint(n))
		} else {
			// >> rounds toward minus infinity, as Rsh does.
			b.i.Rsh(&a.i, uint(-n))
		}
	}
	return b
}

// godeBigDiv is a / c (truncated), a % c (of a's sign) and a ** c.
func godeBigDiv(op string, a, c *godeBig) (*godeBig, error) {
	b := &godeBig{}
	switch op {
	case "/", "%":
		if c.i.Sign() == 0 {
			return nil, godeBigRangeError("Division by zero")
		}
		if op == "/" {
			b.i.Quo(&a.i, &c.i)
		} else {
			b.i.Rem(&a.i, &c.i)
		}
	case "**":
		if c.i.Sign() < 0 {
			return nil, godeBigRangeError("Exponent must be non-negative")
		}
		b.i.Exp(&a.i, &c.i, nil)
	}
	return b, nil
}

func godeBigCmp(a, c *godeBig) int { return a.i.Cmp(&c.i) }

// godeBigCmpNum compares a bigint with a number: 2 when the number is NaN.
func godeBigCmpNum(a *godeBig, n float64) int {
	if math.IsNaN(n) {
		return 2
	}
	if math.IsInf(n, 1) {
		return -1
	}
	if math.IsInf(n, -1) {
		return 1
	}
	return new(big.Float).SetInt(&a.i).Cmp(new(big.Float).SetFloat64(n))
}

func godeBigEq(a, c *godeBig) bool {
	if a == nil || c == nil {
		return a == c
	}
	return a.i.Cmp(&c.i) == 0
}
`}
}
