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
	case check.KUnknown, check.KNull, check.KInvalid:
		return "any"
	case check.KError:
		return "error"
	case check.KArray:
		return "[]" + g.goType(t.Elem)
	case check.KRecord:
		return "map[string]" + g.goType(t.Elem)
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
		}
		result := ""
		if t.Func.Result.Kind != check.KVoid {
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
	for _, f := range st.Fields {
		fmt.Fprintf(&b, "%s %s `json:%q`\n", f.GoName, g.fieldType(st, f), jsonTag(f))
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
