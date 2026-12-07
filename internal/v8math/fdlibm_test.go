package v8math

import (
	"bufio"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"testing"
)

var fdlFuncs = map[string]func(float64) float64{
	"sin": Sin, "cos": Cos, "tan": Tan, "asin": Asin, "acos": Acos, "atan": Atan,
	"sinh": Sinh, "cosh": Cosh, "tanh": Tanh, "asinh": Asinh, "acosh": Acosh, "atanh": Atanh,
	"exp": Exp, "expm1": Expm1, "log": Log, "log1p": Log1p, "log2": Log2, "log10": Log10, "cbrt": Cbrt,
}

// fdlJSString formats v like JavaScript's String(number).
func fdlJSString(v float64) string {
	switch {
	case math.IsNaN(v):
		return "NaN"
	case math.IsInf(v, 1):
		return "Infinity"
	case math.IsInf(v, -1):
		return "-Infinity"
	case v == 0:
		return "0"
	}
	// Shortest round-trip digits, then JS layout rules (ECMA-262 Number::toString).
	s := strconv.FormatFloat(math.Abs(v), 'e', -1, 64)
	mant, expStr, _ := strings.Cut(s, "e")
	digits := strings.Replace(mant, ".", "", 1)
	e, _ := strconv.Atoi(expStr)
	n := e + 1 // decimal point position
	k := len(digits)
	var out string
	switch {
	case k <= n && n <= 21:
		out = digits + strings.Repeat("0", n-k)
	case 0 < n && n <= 21:
		out = digits[:n] + "." + digits[n:]
	case -6 < n && n <= 0:
		out = "0." + strings.Repeat("0", -n) + digits
	default:
		m := digits[:1]
		if k > 1 {
			m += "." + digits[1:]
		}
		sign := "+"
		if n-1 < 0 {
			sign = "-"
		}
		out = m + "e" + sign + strconv.Itoa(fdlAbsInt(n-1))
	}
	if v < 0 {
		out = "-" + out
	}
	return out
}

func fdlAbsInt(i int) int {
	if i < 0 {
		return -i
	}
	return i
}

func fdlParseJS(s string) float64 {
	switch s {
	case "NaN":
		return math.NaN()
	case "Infinity":
		return math.Inf(1)
	case "-Infinity":
		return math.Inf(-1)
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		panic(err)
	}
	return v
}

// fdlSame compares bit patterns; any NaN equals any NaN, -0 != +0.
func fdlSame(a, b float64) bool {
	if math.IsNaN(a) || math.IsNaN(b) {
		return math.IsNaN(a) && math.IsNaN(b)
	}
	return math.Float64bits(a) == math.Float64bits(b)
}

type fdlStats struct {
	total, bad map[string]int
	examples   map[string][]string
}

func newFdlStats() *fdlStats {
	return &fdlStats{map[string]int{}, map[string]int{}, map[string][]string{}}
}

func (s *fdlStats) record(fn, in string, got, want float64, ok bool) {
	s.total[fn]++
	if !ok {
		s.bad[fn]++
		if len(s.examples[fn]) < 8 {
			s.examples[fn] = append(s.examples[fn], fmt.Sprintf("%s(%s): got %s (%016x) want %s (%016x)",
				fn, in, fdlJSString(got), math.Float64bits(got), fdlJSString(want), math.Float64bits(want)))
		}
	}
}

func (s *fdlStats) report(t *testing.T, name string) {
	var fns []string
	for f := range s.total {
		fns = append(fns, f)
	}
	sort.Strings(fns)
	for _, f := range fns {
		t.Logf("%s %-6s mismatches %d / %d", name, f, s.bad[f], s.total[f])
	}
	for _, f := range fns {
		if s.bad[f] > 0 {
			t.Errorf("%s: %s has %d mismatches; examples:\n  %s", name, f, s.bad[f], strings.Join(s.examples[f], "\n  "))
		}
	}
}

func fdlLines(t *testing.T, path string, each func(line string)) {
	r := openData(t, path)
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		if l := sc.Text(); l != "" {
			each(l)
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
}

// TestEdgeReference checks every 25th line of Node.js 24's results on edge
// cases and random doubles of every exponent, as bit patterns: "fn x
// result", or "atan2 y,x result".
func TestEdgeReference(t *testing.T) {
	st := newFdlStats()
	hb := func(s string) float64 {
		u, err := strconv.ParseUint(s, 16, 64)
		if err != nil {
			panic(err)
		}
		return math.Float64frombits(u)
	}
	fdlLines(t, "testdata/edge.txt.gz", func(l string) {
		parts := strings.Split(l, " ")
		fn, in, want := parts[0], parts[1], hb(parts[2])
		var got float64
		var label string
		if fn == "atan2" {
			ys, xs, _ := strings.Cut(in, ",")
			y, x := hb(ys), hb(xs)
			got = Atan2(y, x)
			label = fdlJSString(y) + "," + fdlJSString(x)
		} else {
			x := hb(in)
			got = fdlFuncs[fn](x)
			label = fdlJSString(x)
			if x == 0 && math.Signbit(x) {
				label = "-0"
			}
		}
		st.record(fn, label, got, want, fdlSame(got, want))
	})
	st.report(t, "edge.txt")
}

func TestJSString(t *testing.T) {
	for v, want := range map[float64]string{
		1e21: "1e+21", 1e20: "100000000000000000000", 1e-7: "1e-7", 1.5e-6: "0.0000015",
		-0.1: "-0.1", 123.456: "123.456", 5e-324: "5e-324", 1.7976931348623157e308: "1.7976931348623157e+308",
	} {
		if got := fdlJSString(v); got != want {
			t.Errorf("fdlJSString(%v) = %q, want %q", v, got, want)
		}
	}
}
