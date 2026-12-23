package gen

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
)

// jsonEncoder returns the name of a generated function that appends the
// JSON form of a value of type t, following JSON.stringify: no HTML
// escaping, NaN and Infinity as null, optional fields left out only when
// undefined. It returns "" when t has no static shape (unknown).
func (g *gen) jsonEncoder(t *check.Type) string {
	if !jsonStatic(t, map[*check.Struct]bool{}) {
		return ""
	}
	key := g.goType(t)
	if name, ok := g.encoders[key]; ok {
		return name
	}
	name := fmt.Sprintf("godeEncode%d", len(g.encoders)+1)
	g.encoders[key] = name
	var body strings.Builder
	saved := g.out
	g.out = &body
	g.line("func %s(b []byte, v %s) []byte {", name, key)
	g.encodeValue("v", t, true)
	g.line("return b")
	g.line("}")
	g.out = saved
	g.encoderSrc.WriteString("\n" + body.String())
	return name
}

// jsonStatic reports whether every part of t has a known shape.
func jsonStatic(t *check.Type, seen map[*check.Struct]bool) bool {
	switch t.Kind {
	case check.KNumber, check.KString, check.KBool, check.KError, check.KDate, check.KMap, check.KSet:
		return true
	case check.KArray, check.KRecord, check.KNullable:
		// A RegExp match writes null for its groups that did not take
		// part, which godeJSON reads.
		return !t.Match && jsonStatic(t.Elem, seen)
	case check.KTuple:
		for _, m := range t.Members {
			if !jsonStatic(m, seen) {
				return false
			}
		}
		return true
	case check.KStruct:
		if t.Struct.Dynamic {
			return false
		}
		if seen[t.Struct] {
			return true
		}
		seen[t.Struct] = true
		for _, f := range t.Struct.Fields {
			if !jsonStatic(f.Type, seen) {
				return false
			}
		}
		return true
	}
	return false
}

// encodeValue writes statements appending x, of type t, to b. top is set
// for the value a function encodes, where nested encoders are not needed.
func (g *gen) encodeValue(x string, t *check.Type, top bool) {
	switch t.Kind {
	case check.KNumber:
		g.helper("godeAppendNum")
		g.line("b = godeAppendNum(b, %s)", x)
	case check.KString:
		g.helper("godeAppendStr")
		g.line("b = godeAppendStr(b, %s)", x)
	case check.KBool:
		g.use("strconv")
		g.line("b = strconv.AppendBool(b, %s)", x)
	case check.KError:
		if g.errorClasses() {
			// An instance of a class that extends Error writes the
			// properties of the class.
			g.helper("godeJSON")
			g.line("b = append(b, godeJSON(%s)...)", x)
		} else {
			g.line(`b = append(b, "{}"...)`)
		}
	case check.KMap, check.KSet:
		g.line(`b = append(b, "{}"...)`)
	case check.KDate:
		g.line("b = %s.AppendJSON(b)", paren(x))
	case check.KNullable:
		if t.Elem.IsReference() {
			g.line("if %s == nil {", x)
			g.line(`b = append(b, "null"...)`)
			g.line("} else {")
			g.encodeValue(x, t.Elem, top)
			g.line("}")
			return
		}
		g.line("if %s == nil {", x)
		g.line(`b = append(b, "null"...)`)
		g.line("} else {")
		g.encodeValue("*"+x, t.Elem, false)
		g.line("}")
	case check.KTuple:
		if !top {
			g.line("b = %s(b, %s)", g.jsonEncoder(t), x)
			return
		}
		g.line("if %s == nil {\nreturn append(b, \"null\"...)\n}", x)
		n := g.tupleLen(x, t)
		g.line("b = append(b, '[')")
		for i, m := range t.Members {
			if i >= requiredElems(t) {
				g.line("if %s > %d {", n, i)
			}
			if i > 0 {
				g.line("b = append(b, ',')")
			}
			g.encodeElem(fmt.Sprintf("%s.V%d", x, i), m)
			if i >= requiredElems(t) {
				g.line("}")
			}
		}
		g.line("b = append(b, ']')")
	case check.KArray:
		if !top {
			g.line("b = %s(b, %s)", g.jsonEncoder(t), x)
			return
		}
		g.line("b = append(b, '[')")
		g.line("for i, e := range %s {", x)
		g.line("if i > 0 {\nb = append(b, ',')\n}")
		g.encodeElem("e", t.Elem)
		g.line("}")
		g.line("b = append(b, ']')")
	case check.KRecord:
		if !top {
			g.line("b = %s(b, %s)", g.jsonEncoder(t), x)
			return
		}
		g.line("b = append(b, '{')")
		g.line("for i, k := range %s.Keys() {", x)
		g.line("if i > 0 {\nb = append(b, ',')\n}")
		g.helper("godeAppendStr")
		g.line("b = godeAppendStr(b, k)")
		g.line("b = append(b, ':')")
		g.encodeElem(x+".Get(k)", t.Elem)
		g.line("}")
		g.line("b = append(b, '}')")
	case check.KStruct:
		if !top {
			g.line("b = %s(b, %s)", g.jsonEncoder(t), x)
			return
		}
		st := t.Struct
		if !st.External {
			g.line("if %s == nil {\nreturn append(b, \"null\"...)\n}", x)
		}
		// The values its getters give now.
		g.fresh(x, t)
		if ci := st.Class; ci != nil && len(ci.Children) > 0 {
			// An instance of a class under this one: its own properties.
			var under []*check.ClassInfo
			var walk func(k *check.ClassInfo)
			walk = func(k *check.ClassInfo) {
				for _, d := range k.Children {
					under = append(under, d)
					walk(d)
				}
			}
			walk(ci)
			g.line("switch v := %s.godeSelf.(type) {", x)
			for _, d := range under {
				g.line("case *%s:", d.GoName)
				g.line("return %s(b, v)", g.jsonEncoder(d.Type))
			}
			g.line("}")
		}
		if st.Implemented {
			// An instance passed as this interface: the instance.
			g.helper("godeJSON")
			g.use("reflect")
			g.line("if %s.godeSrc != nil {\nreturn godeJSONValue(b, reflect.ValueOf(%s.godeSrc))\n}", x, x)
		}
		if check.JSONer(t) != nil {
			g.helper("godeJSON")
			g.use("reflect")
			g.line("return godeJSONValue(b, reflect.ValueOf(%s.GodeToJSON()))", x)
			return
		}
		g.line("b = append(b, '{')")
		// first tracks whether a comma is needed once optional fields can
		// be left out. A class's #private fields are left out.
		var fields []*check.Field
		for _, f := range st.Fields {
			if !f.Private {
				fields = append(fields, f)
			}
		}
		hasOptional := false
		for _, f := range fields {
			if f.Optional && !st.External {
				hasOptional = true
			}
		}
		if hasOptional {
			g.line("first := true")
		}
		for i, f := range fields {
			field := x + "." + f.GoName
			name := strconv.Quote(jsonKey(f.Name) + ":")
			optional := f.Optional && !st.External
			if optional {
				g.line("if %s != nil {", field)
			}
			switch {
			case hasOptional:
				g.line("if !first {\nb = append(b, ',')\n}")
				g.line("first = false")
			case i > 0:
				g.line("b = append(b, ',')")
			}
			g.line("b = append(b, %s...)", name)
			ft := f.Type
			if optional {
				// x?: T and x?: T | undefined are both a nil pointer when
				// left out, which the check above skips.
				if ft.Kind == check.KNullable {
					ft = ft.Elem
				}
				if ft.IsReference() {
					g.encodeValue(field, ft, false)
				} else {
					g.encodeValue("*"+field, ft, false)
				}
			} else {
				g.encodeValue(field, ft, false)
			}
			if optional {
				g.line("}")
			}
		}
		g.line("b = append(b, '}')")
	default:
		panic("gen: no JSON encoding for " + t.String())
	}
}

// encodeElem appends an array element or record value; JSON.stringify
// writes null for missing values there.
func (g *gen) encodeElem(x string, t *check.Type) {
	g.encodeValue(x, t, false)
}

// jsonKey returns the JSON text of a property name, quotes included.
func jsonKey(name string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range name {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r < 0x20:
			fmt.Fprintf(&b, "\\u%04x", r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// jsonCall returns Go code for JSON.stringify(x) of type t as a []byte, or
// "" when only the reflective encoder can handle it.
func (g *gen) jsonBytes(x string, t *check.Type, capacity int) string {
	enc := g.jsonEncoder(t)
	if enc == "" {
		return ""
	}
	return fmt.Sprintf("%s(make([]byte, 0, %d), %s)", enc, capacity, x)
}

// errorClasses reports whether the program has a class that extends Error.
func (g *gen) errorClasses() bool {
	for _, ci := range g.info.Classes {
		if ci.Root().ErrorBase {
			return true
		}
	}
	return false
}
