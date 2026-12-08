package gen

import (
	"fmt"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
)

// goType returns the Go spelling of t.
func (g *gen) goType(t *check.Type) string {
	switch t.Kind {
	case check.KNumber:
		return "float64"
	case check.KString:
		return "string"
	case check.KBool:
		return "bool"
	case check.KUnknown, check.KNull, check.KInvalid, check.KOneOf:
		return "any"
	case check.KError:
		return "error"
	case check.KDate:
		g.helper("godeDate")
		return "*godeDate"
	case check.KRegExp:
		g.helper("godeRegExp")
		return "*godeRegExp"
	case check.KArray:
		return "[]" + g.goType(t.Elem)
	case check.KTuple:
		return "*" + g.tupleType(t)
	case check.KMap, check.KSet:
		return g.collectionType(t)
	case check.KIter:
		return "func() (" + g.goType(t.Elem) + ", bool)"
	case check.KRecord:
		g.helper("godeRecord")
		return "*godeRecord[" + g.goType(t.Elem) + "]"
	case check.KStruct:
		st := t.Struct
		if st.External {
			return st.GoName
		}
		if st.Name != "" {
			return "*" + st.GoName
		}
		return "*" + g.structBody(st)
	case check.KNullable:
		if t.Elem.IsReference() {
			return g.goType(t.Elem)
		}
		return "*" + g.goType(t.Elem)
	case check.KFunc:
		params := make([]string, len(t.Func.Params))
		for i, p := range t.Func.Params {
			params[i] = g.goType(p)
			if t.Func.Rest && i == len(t.Func.Params)-1 {
				params[i] = "..." + g.goType(p.Elem)
			}
		}
		result := ""
		switch {
		case t.Func.NPMCallback && t.Func.Result.Kind == check.KVoid:
			result = " error"
		case t.Func.NPMCallback:
			result = " (" + g.goType(t.Func.Result) + ", error)"
		case t.Func.Async && t.Func.Result.Kind == check.KVoid:
			// An async arrow, which uses the context it was made in.
			result = " error"
		case t.Func.Async:
			result = " (" + g.goType(t.Func.Result) + ", error)"
		case t.Func.Result.Kind != check.KVoid:
			result = " " + g.goType(t.Func.Result)
		}
		return "func(" + strings.Join(params, ", ") + ")" + result
	case check.KLib:
		return g.libType(t)
	case check.KHandle:
		g.helper("godeJS")
		return "*godeJSObject"
	}
	return "any"
}

// structBody spells a struct type: struct { Name string `json:"name"` }.
func (g *gen) structBody(st *check.Struct) string {
	var b strings.Builder
	b.WriteString("struct {\n")
	fields := st.Fields
	if ci := st.Class; ci != nil && ci.Parent != nil {
		// The properties of the class it extends come first.
		b.WriteString(ci.Parent.GoName + "\n")
		fields = fields[len(ci.Parent.Struct.Fields):]
	}
	if st.Embeds != nil {
		// interface Person extends Named: Named's properties first.
		b.WriteString(st.Embeds.GoName + "\n")
		fields = fields[len(st.Embeds.Fields):]
	}
	for _, f := range fields {
		tag := fmt.Sprintf("json:%q", jsonTag(f))
		switch {
		case f.Private:
			tag = `json:"-"`
		case st.Class != nil && f.Optional:
			// A property declared in a class is there, undefined, until
			// it is set: console.log shows it.
			tag += ` gode:"undef"`
		}
		fmt.Fprintf(&b, "%s %s `%s`\n", f.GoName, g.fieldType(st, f), tag)
	}
	if ci := st.Class; ci != nil && ci.Parent == nil && ci.Hierarchy() {
		// The instance, as the class it was made of.
		b.WriteString("godeSelf any\n")
	}
	b.WriteString("}")
	return b.String()
}

func (g *gen) fieldType(st *check.Struct, f *check.Field) string {
	if f.Optional && !st.External {
		return g.goType(check.NullableOf(f.Type))
	}
	return g.goType(f.Type)
}

func jsonTag(f *check.Field) string {
	if t := check.NonNull(f.Type); t.Kind == check.KFunc || t.Kind == check.KOneOf && !check.IsObjectUnion(t) && !check.IsMixedUnion(t) {
		// A callback for an npm package; JSON has no functions.
		return "-"
	}
	if f.Optional {
		return f.Name + ",omitempty"
	}
	return f.Name
}

// zero returns the Go zero value of t.
func (g *gen) zero(t *check.Type) string {
	switch t.Kind {
	case check.KNumber:
		return "0"
	case check.KString:
		return `""`
	case check.KBool:
		return "false"
	case check.KStruct:
		if t.Struct.External {
			return t.Struct.GoName + "{}"
		}
	}
	return "nil"
}

// convert adapts a Go expression of type from to a slot of type to:
// null becomes nil, and plain values become pointers when the slot is a
// nullable primitive.
func (g *gen) convert(expr string, from, to *check.Type) string {
	if to == nil || from == nil {
		return expr
	}
	if from.Kind == check.KNull {
		if to.Kind == check.KStruct && to.Struct.External {
			return g.zero(to)
		}
		return "nil"
	}
	if to.Kind == check.KIter && (from.Kind == check.KArray || from.Kind == check.KSet) {
		g.helper("godeIterOf")
		if from.Kind == check.KSet {
			expr = paren(expr) + ".Values()"
		}
		return "godeIterOf(" + expr + ")"
	}
	if check.NonNull(to).Kind == check.KUnknown && from.Kind == check.KNumber {
		// Numbers are float64 in an any too, not Go's int constants.
		return g.typedConst(expr, from)
	}
	if fc := check.ClassOf(from); fc != nil && check.NonNull(to).Kind == check.KError {
		// An instance of a class extending Error, as the error it was
		// made as.
		return paren(expr) + ".godeSelf.(error)"
	}
	if f, t := check.NonNull(from), check.NonNull(to); f.Kind == check.KArray && t.Kind == check.KArray && f.Elem.Kind == check.KStruct && t.Elem.Kind == check.KStruct && check.EmbedsStruct(f.Elem.Struct, t.Elem.Struct) {
		// Person[] as Named[]: a new array of the same objects.
		g.helper("godeMapSlice")
		return fmt.Sprintf("godeMapSlice(%s, (*%s).godeTo%s)", expr, f.Elem.Struct.GoName, t.Elem.Struct.GoName)
	}
	if f, t := check.NonNull(from), check.NonNull(to); f.Kind == check.KStruct && t.Kind == check.KStruct && check.EmbedsStruct(f.Struct, t.Struct) {
		// A Person as the Named it extends: the one embedded.
		return paren(expr) + ".godeTo" + t.Struct.GoName + "()"
	}
	if fc, tc := check.ClassOf(from), check.ClassOf(to); fc != nil && tc != nil && fc != tc {
		// An instance used as one of a class it extends.
		return paren(expr) + ".godeTo" + tc.GoName + "()"
	}
	if o := check.NonNull(to); o.Kind == check.KOneOf {
		// Go holds the member the value is set as.
		if m := check.OneOfMember(from, o); m != nil {
			return g.typedConst(g.convert(expr, from, m), m)
		}
		return expr
	}
	if f := check.NonNull(to); f.Kind == check.KFunc && f.Func.NPMCallback {
		if src := check.NonNull(from); src.Kind == check.KFunc && !src.Func.NPMCallback {
			return g.adaptCallback(expr, from.Kind == check.KNullable, src.Func, f.Func, g.goType(f))
		}
		return expr
	}
	if to.Kind == check.KNullable && from.Kind != check.KNullable && !to.Elem.IsReference() {
		g.helper("godePtr")
		return "godePtr(" + g.typedConst(expr, to.Elem) + ")"
	}
	return expr
}

// typedConst makes untyped numeric constants explicit where Go would
// otherwise infer int, such as the argument of a generic helper.
func (g *gen) typedConst(expr string, t *check.Type) string {
	if t.Kind == check.KNumber && isNumericConst(expr) {
		return "float64(" + expr + ")"
	}
	return expr
}

func isNumericConst(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if !(ch >= '0' && ch <= '9' || ch == '.' || ch == '-' || ch == 'e' || ch == 'E' || ch == '+' || ch == 'x' || ch == 'X' || ch >= 'a' && ch <= 'f' || ch >= 'A' && ch <= 'F' || ch == '(' || ch == ')' || ch == ' ' || ch == '*' || ch == '/') {
			return false
		}
	}
	return true
}

// adaptCallback wraps a function of type src as an npm callback of type
// want: it takes all of want's parameters, passes on those src takes, and
// returns an error, nil when src cannot fail.
func (g *gen) adaptCallback(expr string, nullable bool, src, want *check.Func, goType string) string {
	f := g.temp()
	g.line("%s := %s", f, expr)
	params := make([]string, len(want.Params))
	args := make([]string, len(src.Params))
	for i, p := range want.Params {
		params[i] = fmt.Sprintf("p%d %s", i, g.goType(p))
		if i < len(args) {
			args[i] = fmt.Sprintf("p%d", i)
		}
	}
	call := f + "(" + strings.Join(args, ", ") + ")"
	var body string
	throws := src.Throws || src.Async
	switch {
	case want.Result.Kind == check.KVoid && !throws:
		body = call + "\nreturn nil"
	case want.Result.Kind == check.KVoid && src.Result.Kind == check.KVoid:
		body = "return " + call
	case want.Result.Kind == check.KVoid:
		body = "_, err := " + call + "\nreturn err"
	case !throws:
		body = "return " + g.convert(call, src.Result, want.Result) + ", nil"
	default:
		body = "r, err := " + call + "\nreturn " + g.convert("r", src.Result, want.Result) + ", err"
	}
	wrapper := fmt.Sprintf("func(%s)%s {\n%s\n}", strings.Join(params, ", "), strings.TrimPrefix(goType, "func("+strings.Join(paramTypes(g, want), ", ")+")"), body)
	if !nullable {
		return wrapper
	}
	w := g.temp()
	g.line("var %s %s", w, goType)
	g.line("if %s != nil {\n%s = %s\n}", f, w, wrapper)
	return w
}

func paramTypes(g *gen, fn *check.Func) []string {
	out := make([]string, len(fn.Params))
	for i, p := range fn.Params {
		out[i] = g.goType(p)
	}
	return out
}
