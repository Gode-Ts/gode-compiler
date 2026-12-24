package gen

import (
	"fmt"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
)

// adaptClass is the name of a function that makes the value of the port
// to (check.AdaptsTo) of an instance of the class from: each function of
// the port calls the method of its name, its arguments read as the
// method's and what the method gives as the port's, and each other
// property is the instance's, made the port's in turn.
func (g *gen) adaptClass(from, to *check.Type) string {
	if check.ClassOf(from) == nil && check.PortAdapts(from, to) {
		return g.adaptPort(from, to)
	}
	key := "adapt " + g.convKey(from) + " as " + g.convKey(to)
	if g.loose > 0 {
		key = "loose " + g.convKey(from) + " as " + g.convKey(to)
	}
	if name, ok := g.encoders[key]; ok {
		return name
	}
	name := fmt.Sprintf("godeAdapt%d", len(g.encoders)+1)
	g.encoders[key] = name
	var body strings.Builder
	saved := g.out
	g.out = &body
	ci := check.ClassOf(from)
	g.line("func %s(v %s) %s {", name, g.goType(from), g.goType(to))
	g.line("if v == nil {\nreturn nil\n}")
	set := map[string]string{}
	for _, f := range to.Struct.Fields {
		if m := check.AdaptedMethod(ci, f.Name); m != nil {
			recv := "v"
			if ci.Dispatches(m.MemberKey()) {
				recv = "v.godeSelf.(" + virtName(m) + ")"
			}
			set[f.GoName] = g.adaptMethod(recv, m, check.NonNull(f.Type))
			continue
		}
		sf := check.ClassField(ci, f.Name)
		if sf == nil {
			continue
		}
		dt := f.Type
		if f.Optional {
			dt = check.NullableOf(dt)
		}
		if g.loose > 0 {
			set[f.GoName] = g.shapeConvert("v."+sf.GoName, sf.Type, dt)
		} else {
			set[f.GoName] = g.convert("v."+sf.GoName, sf.Type, dt)
		}
	}
	// Of a port that extends another, the other's inside the struct it
	// embeds.
	if to.Struct.Implemented {
		// A port read back from an unknown keeps the instance it was
		// made of, as console.log and instanceof read it.
		g.line("o := &%s{%s}\no.godeSrc = v\nreturn o", strings.TrimPrefix(g.goType(to), "*"), keyedFields(to.Struct, set))
	} else {
		g.line("return &%s{%s}", strings.TrimPrefix(g.goType(to), "*"), keyedFields(to.Struct, set))
	}
	g.line("}")
	g.out = saved
	g.encoderSrc.WriteString("\n" + body.String())
	return name
}

// adaptMethod is a function of the port's type ft that calls the method m
// of the instance v.
// adaptLoose is the function that makes the value of the port to of an
// instance of the class of from, check.LooseAdaptsTo's: as adaptClass's,
// each value whose types differ read through its data.
func (g *gen) adaptLoose(from, to *check.Type) string {
	g.loose++
	defer func() { g.loose-- }()
	return g.adaptClass(from, to)
}

func (g *gen) adaptMethod(recv string, m *check.FuncInfo, ft *check.Type) string {
	var b strings.Builder
	var params, args []string
	if ft.Func.Async {
		g.use("context")
		params = append(params, "ctx context.Context")
	}
	if m.Type.Async {
		args = append(args, "ctx")
	}
	for i, p := range ft.Func.Params {
		params = append(params, fmt.Sprintf("p%d %s", i, g.goType(p)))
		if i < len(m.Type.Params) {
			args = append(args, g.shapeConvert(fmt.Sprintf("p%d", i), p, m.Type.Params[i]))
		}
	}
	for i, extra := range m.Type.Params[min(len(ft.Func.Params), len(m.Type.Params)):] {
		if m.Type.Rest && min(len(ft.Func.Params), len(m.Type.Params))+i == len(m.Type.Params)-1 {
			break // values ...unknown, of which the port passes none
		}
		// An optional parameter the port does not pass: undefined.
		args = append(args, g.zero(extra))
	}
	call := recv + "." + m.GoName + "(" + strings.Join(args, ", ") + ")"
	hasErr := m.Type.Async || m.Type.Throws
	portErr := ft.Func.Async
	if hasErr && !portErr {
		// A port's function throws as a panic, which its calls recover.
		g.helper("godeCatch")
	}
	fmt.Fprintf(&b, "func(%s)%s {\n", strings.Join(params, ", "), g.funcValueResult(ft.Func))
	switch {
	case ft.Func.Result.Kind == check.KVoid:
		switch {
		case hasErr && m.Type.Result.Kind == check.KVoid:
			if portErr {
				fmt.Fprintf(&b, "return %s\n", call)
			} else {
				fmt.Fprintf(&b, "if err := %s; err != nil {\npanic(godeThrown{err})\n}\n", call)
			}
		case hasErr:
			if portErr {
				fmt.Fprintf(&b, "_, err := %s\nreturn err\n", call)
			} else {
				fmt.Fprintf(&b, "if _, err := %s; err != nil {\npanic(godeThrown{err})\n}\n", call)
			}
		case m.Type.Result.Kind == check.KVoid:
			fmt.Fprintf(&b, "%s\n", call)
			if portErr {
				b.WriteString("return nil\n")
			}
		default:
			fmt.Fprintf(&b, "_ = %s\n", call)
			if portErr {
				b.WriteString("return nil\n")
			}
		}
	default:
		res := "r"
		if hasErr {
			fmt.Fprintf(&b, "r, err := %s\nif err != nil {\n", call)
			if portErr {
				fmt.Fprintf(&b, "return %s, err\n", g.zero(ft.Func.Result))
			} else {
				b.WriteString("panic(godeThrown{err})\n")
			}
			b.WriteString("}\n")
		} else {
			fmt.Fprintf(&b, "r := %s\n", call)
		}
		out := g.shapeConvert(res, m.Type.Result, ft.Func.Result)
		if portErr {
			fmt.Fprintf(&b, "return %s, nil\n", out)
		} else {
			fmt.Fprintf(&b, "return %s\n", out)
		}
	}
	b.WriteString("}")
	return b.String()
}

// shapeConvert is x of the type from read as to (check.ShapeConverts): as
// convert makes it when to takes it, else a copy, property by property.
func (g *gen) shapeConvert(x string, from, to *check.Type) string {
	if check.Assignable(from, to) {
		return g.convert(x, from, to)
	}
	if check.IsResultLike(from) && check.IsResultLike(to) {
		// ResultAsync<Summary, Error> as ResultAsync<RuntimeResult, Error>,
		// of objects of the same properties: its value, or its error,
		// copied as the other's.
		g.helper("godeResult")
		side := func(v string, a, b *check.Type) string {
			if check.Identical(a, b) {
				return v
			}
			return g.shapeConvert(g.fromAny(v, a), a, b)
		}
		return fmt.Sprintf("func(r *godeResult) *godeResult {\nif r == nil {\nreturn nil\n}\nif r.ok {\nreturn &godeResult{ok: true, v: %s}\n}\nreturn &godeResult{e: %s}\n}(%s)",
			side("r.v", check.ResultValue(from), check.ResultValue(to)), side("r.e", check.ResultError(from), check.ResultError(to)), x)
	}
	if check.CallbackAdapts(from, to) {
		return g.callbackAdapt(x, from.Func, to.Func)
	}
	if t := check.NonNull(to); from.Kind != check.KNullable && check.AdaptsTo(from, t) {
		// An instance of a class, made the port's value.
		return g.adaptClass(from, t) + "(" + x + ")"
	}
	if to.Kind == check.KNullable && from.Kind != check.KNullable {
		// A value where one or none is read: the value.
		inner := g.shapeConvert(x, from, to.Elem)
		if to.Elem.IsReference() {
			return inner
		}
		return g.convert(inner, to.Elem, to)
	}
	if g.loose > 0 && !check.ShapeConverts(from, to) {
		return g.looseConvert(x, from, to)
	}
	return g.shapeCopy(from, to) + "(" + x + ")"
}

// looseConvert is x of the type from read as to, as check.LooseAdaptsTo
// lets it: a function as one of the other's parameters and result, an
// instance as the port's value of it, other data through its JSON.
func (g *gen) looseConvert(x string, from, to *check.Type) string {
	nf, nt := check.NonNull(from), check.NonNull(to)
	switch {
	case nf.Kind == check.KFunc && nt.Kind == check.KFunc:
		return g.callbackAdapt(x, nf.Func, nt.Func)
	case check.ClassOf(nf) != nil:
		return g.adaptClass(nf, nt) + "(" + x + ")"
	}
	g.helper("godeAs")
	return "godeAs[" + g.goType(to) + "](" + x + ")"
}

func (g *gen) shapeCopy(from, to *check.Type) string {
	key := "shape " + nullMark(from) + g.convKey(from) + " as " + nullMark(to) + g.convKey(to)
	if name, ok := g.encoders[key]; ok {
		return name
	}
	name := fmt.Sprintf("godeShape%d", len(g.encoders)+1)
	g.encoders[key] = name
	var body strings.Builder
	saved := g.out
	g.out = &body
	g.line("func %s(v %s) %s {", name, g.goType(from), g.goType(to))
	switch {
	case from.Kind == check.KNullable:
		if !from.Elem.IsReference() {
			g.line("if v == nil {\nreturn nil\n}")
			g.line("x := %s", g.shapeConvert("*v", from.Elem, check.NonNull(to)))
			if to.Elem.IsReference() {
				g.line("return x")
			} else {
				g.line("return &x")
			}
			break
		}
		g.line("if v == nil {\nreturn nil\n}")
		g.line("return %s", g.shapeConvert("v", from.Elem, check.NonNull(to)))
	case from.Kind == check.KArray:
		g.line("if v == nil {\nreturn nil\n}")
		g.line("out := make(%s, len(v))", g.goType(to))
		g.line("for i, e := range v {\nout[i] = %s\n}", g.shapeConvert("e", from.Elem, to.Elem))
		g.line("return out")
	case from.Kind == check.KRecord:
		lit := strings.TrimPrefix(g.goType(to), "*")
		g.line("o := &%s{}", lit)
		g.line("if v == nil {\nreturn o\n}")
		if from.Elem.Kind != check.KVoid {
			for _, f := range to.Struct.Fields {
				ft := check.NullableOf(check.NonNull(f.Type))
				g.line("if e, ok := v.Lookup(%q); ok {\no.%s = %s\n}", f.Name, f.GoName, g.shapeConvert("e", check.NonNull(from.Elem), ft))
			}
		}
		g.line("return o")
	default:
		lit := strings.TrimPrefix(g.goType(to), "*")
		g.line("if v == nil {\nreturn nil\n}")
		set := map[string]string{}
		for _, f := range to.Struct.Fields {
			src := check.ClassFieldOf(from.Struct, f.Name)
			if src == nil {
				continue
			}
			st, dt := src.Type, f.Type
			if src.Optional {
				st = check.NullableOf(st)
			}
			if f.Optional {
				dt = check.NullableOf(dt)
			}
			set[f.GoName] = g.shapeConvert("v."+src.GoName, st, dt)
		}
		g.line("return &%s{%s}", lit, keyedFields(to.Struct, set))
	}
	g.line("}")
	g.out = saved
	g.encoderSrc.WriteString("\n" + body.String())
	return name
}

// callbackAdapt is the function f, given to a port's function, as the one
// the method takes (check.CallbackAdapts): each argument the method
// passes read as f's, an instance as the port's value of it, and what f
// gives as the method's.
func (g *gen) callbackAdapt(f string, given, taken *check.Func) string {
	var params, args []string
	if taken.Async {
		g.use("context")
		params, args = append(params, "ctx context.Context"), append(args, "ctx")
	}
	for i, p := range taken.Params {
		name := fmt.Sprintf("p%d", i)
		params = append(params, name+" "+g.goType(p))
		if i < len(given.Params) {
			args = append(args, g.shapeConvert(name, p, given.Params[i]))
		}
	}
	call := "f(" + strings.Join(args, ", ") + ")"
	var body string
	switch {
	case taken.Result.Kind == check.KVoid && given.Result.Kind == check.KVoid:
		body = call
		if taken.Async {
			body = "return " + call
		}
	case taken.Result.Kind == check.KVoid:
		body = "_ = " + call
		if taken.Async {
			body = "_, err := " + call + "\nreturn err"
		}
	case taken.Async:
		body = fmt.Sprintf("r, err := %s\nif err != nil {\nreturn %s, err\n}\nreturn %s, nil", call, g.zero(taken.Result), g.shapeConvert("r", given.Result, taken.Result))
	default:
		body = "return " + g.shapeConvert(call, given.Result, taken.Result)
	}
	return fmt.Sprintf("func(f %s) %s {\nif f == nil {\nreturn nil\n}\nreturn func(%s)%s {\n%s\n}\n}(%s)", g.goType(&check.Type{Kind: check.KFunc, Func: given}), g.goType(&check.Type{Kind: check.KFunc, Func: taken}), strings.Join(params, ", "), g.funcValueResult(taken), body, f)
}

// adaptPort is the function that makes the value of the port to of one of
// the port from, check.PortAdapts's: its functions, each called with
// what to's passes and giving what it gives read as to's.
func (g *gen) adaptPort(from, to *check.Type) string {
	key := "adapt " + g.convKey(from) + " as " + g.convKey(to)
	if name, ok := g.encoders[key]; ok {
		return name
	}
	name := fmt.Sprintf("godeAdapt%d", len(g.encoders)+1)
	g.encoders[key] = name
	var body strings.Builder
	saved := g.out
	g.out = &body
	g.line("func %s(v %s) %s {", name, g.goType(from), g.goType(to))
	g.line("if v == nil {\nreturn nil\n}")
	set := map[string]string{}
	for _, f := range to.Struct.Fields {
		sf := check.ClassFieldOf(from.Struct, f.Name)
		if sf == nil {
			continue // an optional one it has not: undefined
		}
		st, ft := check.NonNull(sf.Type), check.NonNull(f.Type)
		switch {
		case check.Identical(sf.Type, f.Type):
			set[f.GoName] = "v." + sf.GoName
		case st.Kind == check.KFunc:
			set[f.GoName] = g.adaptMethod("v", &check.FuncInfo{GoName: sf.GoName, Type: st.Func}, ft)
		default:
			set[f.GoName] = g.adaptPort(st, ft) + "(v." + sf.GoName + ")"
		}
	}
	g.line("return &%s{%s}", strings.TrimPrefix(g.goType(to), "*"), keyedFields(to.Struct, set))
	g.line("}")
	g.out = saved
	g.encoderSrc.WriteString("\n" + body.String())
	return name
}
