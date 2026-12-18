package gen

import (
	"fmt"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
)

// Tuples are *godeTupleN[T0, ...]: a struct with a field per element,
// read and written as a JSON array.
func init() {
	for n := 1; n <= check.MaxTuple; n++ {
		helperDefs[tupleHelper(n)] = helperDef{deps: []string{"godeRecord"}, imports: []string{"bytes", "encoding/json", "fmt"}, code: tupleCode(n)}
	}
	helperDefs[tupleHelper(0)] = helperDef{code: `
// godeTuple0 is the empty tuple, [], as the arguments of a function of
// none, (...args: []).
type godeTuple0 struct{}

func (*godeTuple0) MarshalJSON() ([]byte, error) { return []byte("[]"), nil }`}
}

func tupleHelper(n int) string { return fmt.Sprintf("godeTuple%d", n) }

func tupleCode(n int) string {
	var params, fields, enc, dec []string
	for i := 0; i < n; i++ {
		params = append(params, fmt.Sprintf("T%d", i))
		fields = append(fields, fmt.Sprintf("\tV%d T%d", i, i))
		enc = append(enc, fmt.Sprintf("t.V%d", i))
		dec = append(dec, fmt.Sprintf("&t.V%d", i))
	}
	name := tupleHelper(n)
	return fmt.Sprintf(`
// %[1]s is a tuple of %[2]d elements.
type %[1]s[%[3]s any] struct {
%[4]s
}

func (t *%[1]s[%[5]s]) MarshalJSON() ([]byte, error) {
	b := []byte{'['}
	for i, v := range []any{%[6]s} {
		if i > 0 {
			b = append(b, ',')
		}
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(v); err != nil {
			return nil, err
		}
		b = append(b, bytes.TrimSuffix(buf.Bytes(), []byte("\n"))...)
	}
	return append(b, ']'), nil
}

func (t *%[1]s[%[5]s]) UnmarshalJSON(data []byte) error {
	var raw []json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if len(raw) > %[2]d {
		return fmt.Errorf("a tuple of %[2]d elements got %%d", len(raw))
	}
	for i, out := range []any{%[7]s} {
		if i >= len(raw) {
			break
		}
		var err error
		if p, ok := out.(*any); ok {
			*p, err = godeParseAny(raw[i])
		} else if err = json.Unmarshal(raw[i], out); err == nil {
			err = godeOrderAny(out, raw[i])
		}
		if err != nil {
			return err
		}
	}
	return nil
}`, name, n, strings.Join(params, ", ")+" ", strings.Join(fields, "\n"), strings.Join(params, ", "), strings.Join(enc, ", "), strings.Join(dec, ", "))
}

// tupleType spells the Go type of a tuple.
func (g *gen) tupleType(t *check.Type) string {
	name := tupleHelper(len(t.Members))
	g.helper(name)
	if len(t.Members) == 0 {
		return name
	}
	args := make([]string, len(t.Members))
	for i, m := range t.Members {
		args[i] = g.goType(m)
	}
	return name + "[" + strings.Join(args, ", ") + "]"
}

// tupleLit writes a tuple literal ["a", 1].
func (g *gen) tupleLit(elems []string, t *check.Type) string {
	parts := make([]string, len(elems))
	for i, e := range elems {
		parts[i] = fmt.Sprintf("V%d: %s", i, e)
	}
	return "&" + g.tupleType(t) + "{" + strings.Join(parts, ", ") + "}"
}

// requiredElems is the number of elements before the trailing optional
// ones, which a tuple may leave out.
func requiredElems(t *check.Type) int {
	n := len(t.Members)
	for n > 0 && t.Members[n-1].Kind == check.KNullable {
		n--
	}
	return n
}

// tupleLen returns the length of the tuple x, a simple expression: its
// trailing optional elements count when they are set.
func (g *gen) tupleLen(x string, t *check.Type) string {
	req, n := requiredElems(t), len(t.Members)
	if req == n {
		return fmt.Sprint(n)
	}
	tmp := g.temp()
	g.line("%s := %d", tmp, n)
	for i := n - 1; i >= req; i-- {
		g.line("if %s == %d && %s.V%d == nil {\n%s = %d\n}", tmp, i+1, x, i, tmp, i)
	}
	return tmp
}

// destructure declares the variables [a, , b] names in the tuple x.
func (g *gen) destructure(syms []*check.Symbol, x string, from *check.Type) {
	for i, sym := range syms {
		if sym == nil || g.reads[sym] == 0 {
			continue
		}
		if from != nil && check.NonNull(from).Kind == check.KArray {
			// An element of an array: undefined past the end.
			if check.NonNull(from).Match && check.NonNull(from).Elem.Kind == check.KString {
				// const [, year] = match: undefined where the group did
				// not take part.
				g.helper("godeRegExp")
				g.line("%s := godeRxElem(%s, %d)", sym.GoName, x, i)
				continue
			}
			if check.NonNull(from).Elem.IsReference() {
				g.helper("godeElem")
				g.line("%s := godeElem(%s, %d)", sym.GoName, x, i)
			} else {
				g.helper("godeIndexOpt")
				g.line("%s := godeIndexOpt(%s, %d)", sym.GoName, x, i)
			}
			continue
		}
		g.line("%s := %s.V%d", sym.GoName, x, i)
	}
}
