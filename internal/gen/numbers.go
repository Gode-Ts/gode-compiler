package gen

import (
	"fmt"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

func init() {
	helperDefs["godeExactDigits"] = helperDef{imports: []string{"math", "math/big", "strings"}, code: `
// godeExactDigits returns the decimal digits of |x|, exactly, and where
// the point goes: |x| is 0.d1d2... × 10^point.
func godeExactDigits(x float64) (string, int) {
	s := new(big.Float).SetFloat64(math.Abs(x)).Text('f', 1100)
	i := strings.IndexByte(s, '.')
	digits, point := s[:i]+s[i+1:], i
	j := 0
	for j < len(digits)-1 && digits[j] == '0' {
		j++
		point--
	}
	digits = strings.TrimRight(digits[j:], "0")
	if digits == "" {
		return "0", 1
	}
	return digits, point
}

// godeRoundDigits keeps n digits, rounding a half up as toFixed and
// toPrecision do; a carry moves the point.
func godeRoundDigits(d string, point, n int) (string, int) {
	if n < 0 {
		return "", point
	}
	if len(d) <= n {
		return d + strings.Repeat("0", n-len(d)), point
	}
	b := []byte(d[:n])
	if d[n] >= '5' {
		i := n - 1
		for i >= 0 && b[i] == '9' {
			b[i] = '0'
			i--
		}
		if i < 0 {
			b = append([]byte{'1'}, b...)[:max(n, 1)]
			point++
		} else {
			b[i]++
		}
	}
	return string(b), point
}`}
	helperDefs["godeToFixed"] = helperDef{deps: []string{"godeExactDigits", "godeNumStr"}, imports: []string{"math", "strings"}, code: `
// godeToFixed is Number.prototype.toFixed.
func godeToFixed(x float64, f float64) string {
	if math.IsNaN(x) {
		return "NaN"
	}
	if math.Abs(x) >= 1e21 {
		return godeNumStr(x)
	}
	n := int(f)
	digits, point := godeExactDigits(x)
	r, p := godeRoundDigits(digits, point, point+n)
	k := p + n
	r += strings.Repeat("0", max(0, k-len(r)))
	if r == "" || p+n <= 0 && strings.Trim(r, "0") == "" {
		r = ""
	}
	if len(r) <= n {
		r = strings.Repeat("0", n-len(r)+1) + r
	}
	s := r[:len(r)-n]
	if n > 0 {
		s += "." + r[len(r)-n:]
	}
	if x < 0 {
		s = "-" + s
	}
	return s
}`}
	helperDefs["godeToPrecision"] = helperDef{deps: []string{"godeExactDigits", "godeNumStr"}, imports: []string{"math", "strconv", "strings"}, code: `
// godeToPrecision is Number.prototype.toPrecision.
func godeToPrecision(x float64, prec ...float64) string {
	if len(prec) == 0 || math.IsNaN(x) || math.IsInf(x, 0) {
		return godeNumStr(x)
	}
	p := int(prec[0])
	sign := ""
	if x < 0 {
		sign = "-"
	}
	var r string
	var e int
	if x == 0 {
		r, e = strings.Repeat("0", p), 0
	} else {
		digits, point := godeExactDigits(x)
		var p2 int
		r, p2 = godeRoundDigits(digits, point, p)
		e = p2 - 1
	}
	if e < -6 || e >= p {
		m := r[:1]
		if p > 1 {
			m += "." + r[1:]
		}
		exp := "+" + strconv.Itoa(e)
		if e < 0 {
			exp = strconv.Itoa(e)
		}
		return sign + m + "e" + exp
	}
	if e >= 0 {
		s := r[:e+1]
		if p > e+1 {
			s += "." + r[e+1:]
		}
		return sign + s
	}
	return sign + "0." + strings.Repeat("0", -(e+1)) + r
}`}
	helperDefs["godeToExponential"] = helperDef{deps: []string{"godeExactDigits", "godeNumStr"}, imports: []string{"math", "strconv", "strings"}, code: `
// godeToExponential is Number.prototype.toExponential: digits after the
// point, rounded as toFixed rounds, or as many as the number needs.
func godeToExponential(x float64, fd ...float64) string {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return godeNumStr(x)
	}
	sign := ""
	if x < 0 {
		sign, x = "-", -x
	}
	var r string
	var e int
	switch {
	case len(fd) == 0:
		s := strconv.FormatFloat(x, 'e', -1, 64)
		m, exp, _ := strings.Cut(s, "e")
		r = strings.Replace(m, ".", "", 1)
		e, _ = strconv.Atoi(exp)
	case x == 0:
		r = strings.Repeat("0", int(fd[0])+1)
	default:
		digits, point := godeExactDigits(x)
		var p int
		r, p = godeRoundDigits(digits, point, int(fd[0])+1)
		e = p - 1
	}
	m := r[:1]
	if len(r) > 1 {
		m += "." + r[1:]
	}
	if e < 0 {
		return sign + m + "e" + strconv.Itoa(e)
	}
	return sign + m + "e+" + strconv.Itoa(e)
}`}
	helperDefs["godeToRadix"] = helperDef{deps: []string{"godeNumStr"}, imports: []string{"math"}, code: `
// godeToRadix is Number.prototype.toString(radix), V8's
// DoubleToRadixCString.
func godeToRadix(value float64, radixes ...float64) string {
	if len(radixes) == 0 || radixes[0] == 10 || math.IsNaN(value) || math.IsInf(value, 0) {
		return godeNumStr(value)
	}
	radix := int(radixes[0])
	const chars = "0123456789abcdefghijklmnopqrstuvwxyz"
	const size = 2200
	var buf [size]byte
	ic, fc := size/2, size/2
	negative := value < 0
	if negative {
		value = -value
	}
	integer := math.Floor(value)
	fraction := value - integer
	delta := 0.5 * (math.Nextafter(value, math.Inf(1)) - value)
	delta = math.Max(math.Nextafter(0, 1), delta)
	if fraction >= delta {
		buf[fc] = '.'
		fc++
		for {
			fraction *= float64(radix)
			delta *= float64(radix)
			digit := int(fraction)
			buf[fc] = chars[digit]
			fc++
			fraction -= float64(digit)
			if fraction > 0.5 || (fraction == 0.5 && digit&1 == 1) {
				if fraction+delta > 1 {
					for {
						fc--
						if fc == size/2 {
							integer++
							break
						}
						c := buf[fc]
						d := int(c - '0')
						if c > '9' {
							d = int(c-'a') + 10
						}
						if d+1 < radix {
							buf[fc] = chars[d+1]
							fc++
							break
						}
					}
					break
				}
			}
			if !(fraction >= delta) {
				break
			}
		}
	}
	for {
		_, exp := math.Frexp(integer / float64(radix))
		if exp-53 <= 0 {
			break
		}
		integer /= float64(radix)
		ic--
		buf[ic] = '0'
	}
	for {
		rem := math.Mod(integer, float64(radix))
		ic--
		buf[ic] = chars[int(rem)]
		integer = (integer - rem) / float64(radix)
		if !(integer > 0) {
			break
		}
	}
	if negative {
		ic--
		buf[ic] = '-'
	}
	return string(buf[ic:fc])
}`}
	helperDefs["godeHypot"] = helperDef{imports: []string{"math"}, code: `
// godeHypot is Math.hypot, summed as V8 does.
func godeHypot(xs ...float64) float64 {
	m, nan := 0.0, false
	for _, x := range xs {
		a := math.Abs(x)
		if math.IsNaN(a) {
			nan = true
		} else if a > m {
			m = a
		}
	}
	switch {
	case math.IsInf(m, 1):
		return m
	case nan:
		return math.NaN()
	case m == 0:
		return 0
	}
	sum, comp := 0.0, 0.0
	for _, x := range xs {
		n := math.Abs(x) / m
		s := n*n - comp
		p := sum + s
		comp = (p - sum) - s
		sum = p
	}
	return math.Sqrt(sum) * m
}`}
	helperDefs["godeNumChecks"] = helperDef{imports: []string{"math"}, code: `
func godeIsInteger(x float64) bool     { return !math.IsInf(x, 0) && math.Trunc(x) == x }
func godeIsSafeInteger(x float64) bool { return godeIsInteger(x) && math.Abs(x) <= 9007199254740991 }
func godeIsFinite(x float64) bool      { return !math.IsInf(x, 0) && !math.IsNaN(x) }`}
	helperDefs["godeAt"] = helperDef{code: `
// godeAt is xs.at(i): nil past either end.
func godeAt[T any](xs []T, i float64) *T {
	n := float64(len(xs))
	if i < 0 {
		i = float64(int64(i)) + n
	}
	if !(i >= 0 && i < n) {
		return nil
	}
	return &xs[int(i)]
}

// godeAtRef is xs.at(i) for elements that are nil-able themselves.
func godeAtRef[T any](xs []T, i float64) T {
	var zero T
	if p := godeAt(xs, i); p != nil {
		return *p
	}
	return zero
}`}
	helperDefs["godeStrAt"] = helperDef{deps: []string{"godeStrLen", "godeCharAt"}, code: `
func godeStrAt(s string, i float64) *string {
	n := godeStrLen(s)
	if i < 0 {
		i = float64(int64(i)) + n
	}
	if !(i >= 0 && i < n) {
		return nil
	}
	c := godeCharAt(s, float64(int64(i)))
	return &c
}`}
	helperDefs["godeArrayFrom"] = helperDef{deps: []string{"godeChars"}, code: `
// godeFromLen is Array.from({ length: n }, f).
func godeFromLen[R any](n float64, f func(any, float64) R) []R {
	out := make([]R, 0, max(0, int(n)))
	for i := 0; float64(i) < n; i++ {
		out = append(out, f(nil, float64(i)))
	}
	return out
}`}
	helperDefs["godeIsArray"] = helperDef{imports: []string{"reflect"}, code: `
// godeIsArray reports an array in an unknown: one JSON gave ([]any) or one
// of the program's (a []float64, a []*Item).
func godeIsArray(v any) bool {
	if _, ok := v.([]any); ok {
		return true
	}
	return v != nil && reflect.TypeOf(v).Kind() == reflect.Slice
}`}
}

// numberMethod writes toFixed, toPrecision and toString on a number.
func (g *gen) numberMethod(e *syntax.CallExpr, method string) string {
	if method == "toLocaleString" {
		x := g.expr(e.Fn.(*syntax.MemberExpr).X)
		if len(e.Args) > 0 && !isSimple(x) {
			tmp := g.temp()
			g.line("%s := %s", tmp, x)
			x = tmp
		}
		locales, opts := g.numberFormatArgs(e.Args)
		return fmt.Sprintf("godeNumFormat(%s, %s, %s)", x, locales, opts)
	}
	all := append([]syntax.Expr{e.Fn.(*syntax.MemberExpr).X}, e.Args...)
	v := g.seq(len(all), func(i int) string { return g.expr(all[i]) })
	switch method {
	case "unref", "ref", "refresh", "hasRef":
		g.helper("godeTimers")
		return "godeTimer" + strings.ToUpper(method[:1]) + method[1:] + "(" + v[0] + ")"
	case "toFixed":
		g.helper("godeToFixed")
		if len(v) == 1 {
			v = append(v, "0")
		}
		return "godeToFixed(" + strings.Join(v, ", ") + ")"
	case "toPrecision":
		g.helper("godeToPrecision")
		return "godeToPrecision(" + strings.Join(v, ", ") + ")"
	case "toExponential":
		g.helper("godeToExponential")
		return "godeToExponential(" + strings.Join(v, ", ") + ")"
	}
	g.helper("godeToRadix")
	return "godeToRadix(" + strings.Join(v, ", ") + ")"
}

// atMethod writes xs.at(i) and s.at(i).
func (g *gen) atMethod(recv, i string, recvType, result *check.Type) string {
	if recvType.Kind == check.KString {
		g.helper("godeStrAt")
		return fmt.Sprintf("godeStrAt(%s, %s)", recv, i)
	}
	g.helper("godeAt")
	if g.goType(result) == g.goType(recvType.Elem) {
		return fmt.Sprintf("godeAtRef(%s, %s)", recv, i)
	}
	return fmt.Sprintf("godeAt(%s, %s)", recv, i)
}

// numberFormatArgs writes (locales?, options?) as Go: the locales a
// []string, the options a godeNumOpts.
func (g *gen) numberFormatArgs(args []syntax.Expr) (string, string) {
	g.helper("godeNumFormat")
	locales := "nil"
	if len(args) > 0 {
		switch t := g.typeOf(args[0]); t.Kind {
		case check.KString:
			locales = "[]string{" + g.expr(args[0]) + "}"
		case check.KArray:
			locales = g.expr(args[0])
		default:
			if v := g.expr(args[0]); !isSimple(v) && v != "nil" {
				g.line("_ = %s", v)
			}
		}
		if len(args) > 1 && !isSimple(locales) {
			tmp := g.temp()
			g.line("%s := %s", tmp, locales)
			locales = tmp
		}
	}
	fields := map[string]string{"MinFD": "-1", "MaxFD": "-1", "MinInt": "-1", "MinSig": "-1", "MaxSig": "-1"}
	if len(args) > 1 {
		names := map[string]string{
			"style": "Style", "currency": "Currency", "useGrouping": "Grouping",
			"minimumFractionDigits": "MinFD", "maximumFractionDigits": "MaxFD", "minimumIntegerDigits": "MinInt",
			"minimumSignificantDigits": "MinSig", "maximumSignificantDigits": "MaxSig",
		}
		for _, p := range args[1].(*syntax.ObjectLit).Props {
			v := g.expr(p.Value)
			if g.typeOf(p.Value).Kind == check.KNullable {
				// An option that may be undefined: unset when it is.
				g.helper("godeOptUnset")
				unset := map[string]string{"style": `""`, "currency": `""`, "useGrouping": "0"}[p.Key]
				conv := map[string]string{"useGrouping": "godeBoolOpt"}[p.Key]
				if p.Key != "style" && p.Key != "currency" && p.Key != "useGrouping" {
					unset, conv = "-1", "int"
				}
				if conv == "godeBoolOpt" {
					g.helper("godeBoolOpt")
				}
				fields[names[p.Key]] = fmt.Sprintf("godeOptUnset(%s, %s, %s)", v, unset, map[string]string{"": "func(v string) string { return v }", "int": "func(v float64) int { return int(v) }", "godeBoolOpt": "godeBoolOpt"}[conv])
				continue
			}
			switch p.Key {
			case "style", "currency":
			case "useGrouping":
				v = "godeBoolOpt(" + v + ")"
				g.helper("godeBoolOpt")
			default:
				v = "int(" + v + ")"
			}
			if !isSimple(v) && !strings.HasPrefix(v, "int(") && !strings.HasPrefix(v, "godeBoolOpt(") {
				tmp := g.temp()
				g.line("%s := %s", tmp, v)
				v = tmp
			}
			fields[names[p.Key]] = v
		}
	}
	keys := []string{"Style", "Currency", "MinFD", "MaxFD", "MinInt", "MinSig", "MaxSig", "Grouping"}
	var parts []string
	for _, k := range keys {
		if v, ok := fields[k]; ok {
			parts = append(parts, k+": "+v)
		}
	}
	return locales, "godeNumOpts{" + strings.Join(parts, ", ") + "}"
}
