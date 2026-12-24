package gen

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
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
	case check.KSymbol:
		g.helper("godeSymbol")
		return "*godeSymbol"
	case check.KBigInt:
		g.helper("godeBig")
		return "*godeBig"
	case check.KClassRef:
		g.helper("godeClass")
		return "*godeClass"
	case check.KCtor:
		g.helper("godeClass")
		return "*godeCtor"
	case check.KArray:
		return "[]" + g.goType(t.Elem)
	case check.KTuple:
		return "*" + g.tupleType(t)
	case check.KMap, check.KSet:
		return g.collectionType(t)
	case check.KIter:
		return "func() (" + g.goType(t.Elem) + ", bool)"
	case check.KRecord:
		if check.IsSymbolRecord(t) {
			return "any"
		}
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
				if p.Kind != check.KArray {
					// ...args: TArgs, of a T extends unknown[] not
					// inferred: unknown values.
					params[i] = "...any"
				} else {
					params[i] = "..." + g.goType(p.Elem)
				}
			}
		}
		if t.Func.Async {
			// An async function value runs in the context of its caller.
			g.use("context")
			params = append([]string{"context.Context"}, params...)
		}
		return "func(" + strings.Join(params, ", ") + ")" + g.funcValueResult(t.Func)
	case check.KLib:
		return g.libType(t)
	case check.KGo:
		return g.goTypeString(t.GoT)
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
	// this.name = ... makes name a property of the instance: after the
	// class's own, set before the constructor runs, or where a name = ...
	// is declared among them. JSON writes it there.
	nameAt := -1
	if ci := st.Class; ci != nil && ownsErrName(ci) {
		nameAt = len(fields)
		if after := namedAfter(ci.Decl); after != nil {
			for i, f := range fields {
				if after[f.Name] {
					nameAt = i
					break
				}
			}
		}
	}
	for i, f := range fields {
		if i == nameAt {
			b.WriteString(errNameField)
		}
		tag := fmt.Sprintf("json:%q", jsonTag(f))
		switch {
		case f.Private:
			tag = `json:"-"`
		case st.Class != nil && f.Optional && !f.Unset:
			// A property declared in a class is there, undefined, until
			// it is set: console.log shows it.
			tag += ` gode:"undef"`
		}
		if ft := check.NonNull(f.Type); ft.Kind == check.KFunc && !check.SetOnly(f.Type) && !f.Private {
			// console.log writes it as [Function: name].
			g := "fn"
			if f.Optional || f.Type.Kind == check.KNullable {
				g += ",opt"
			}
			if st.Class != nil && f.Optional {
				g += ",undef"
			}
			tag = fmt.Sprintf(`json:"-" gode:%q godekey:%q`, g, f.Name)
		}
		if u := unionIn(f.Type); u != nil && !f.Private {
			// JSON read as the object type reads it as the union's member.
			g.unionDecoder(u)
			tag += fmt.Sprintf(` godeunion:%q`, unionKey(u))
		}
		fmt.Fprintf(&b, "%s %s `%s`\n", f.GoName, g.fieldType(st, f), tag)
	}
	if nameAt == len(fields) {
		b.WriteString(errNameField)
	}
	if ci := st.Class; ci != nil && ci.Parent == nil && ci.Hierarchy() {
		// The instance, as the class it was made of.
		b.WriteString("godeSelf any\n")
	}
	if st.Implemented {
		// The instance of a class this value stands for, if any.
		b.WriteString("godeSrc any\n")
	}
	for _, f := range getterFields(st) {
		// The getter an object literal gave the property with, if any.
		fmt.Fprintf(&b, "godeGet%s func() %s\n", f.GoName, g.fieldType(st, f))
	}
	b.WriteString("}")
	return b.String()
}

// getterFields are the fields of st some object literal gives with a
// getter, in order.
func getterFields(st *check.Struct) []*check.Field {
	var out []*check.Field
	for _, f := range st.Fields {
		if st.Getters[f.Name] {
			out = append(out, f)
		}
	}
	return out
}

// getterMethods writes, for a struct of properties given with getters,
// GodeGetX, which reads X through its getter, and GodeFresh, which sets
// each such property to what its getter gives, as a copy, a spread or
// JSON reads them.
func (g *gen) getterMethods(st *check.Struct) {
	fs := getterFields(st)
	if len(fs) == 0 {
		return
	}
	for _, f := range fs {
		g.line("func (this *%s) GodeGet%s() %s {\nif this.godeGet%s != nil {\nreturn this.godeGet%s()\n}\nreturn this.%s\n}", st.GoName, f.GoName, g.fieldType(st, f), f.GoName, f.GoName, f.GoName)
		g.line("")
	}
	g.line("func (this *%s) GodeFresh() {", st.GoName)
	g.line("if this == nil {\nreturn\n}")
	for _, f := range fs {
		g.line("if this.godeGet%s != nil {\nthis.%s = this.godeGet%s()\n}", f.GoName, f.GoName, f.GoName)
	}
	g.line("}")
	g.line("")
}

// fresh sets, before x of type t is copied or written, the properties it
// gives with getters to their values.
func (g *gen) fresh(x string, t *check.Type) {
	if check.HasGetters(t) {
		g.line("%s.GodeFresh()", paren(x))
	}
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
	if f.Optional || f.Type.Kind == check.KNullable && f.Type.Undef {
		// Not there, or undefined: JSON leaves it out.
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
	if from.Kind == check.KLib && from.Lib == check.LibNever && !(to.Kind == check.KLib && to.Lib == check.LibNever) {
		// z.NEVER, a value that is never read: the zero value, after
		// what makes it runs (Promise.reject(e) in a callback).
		if expr != "nil" && expr != "" {
			g.line("_ = %s", expr)
		}
		return "*new(" + g.goType(to) + ")"
	}
	if from.Kind == check.KFunc && to.Kind == check.KFunc && throwsAsPanic(from.Func) && !to.Func.NPMCallback && !to.Func.Async && g.namedThrowing(expr) {
		// A function that throws, kept as a value ({ parse }): it throws
		// as a panic, which the calls of values recover.
		return g.panicking(expr, from.Func)
	}
	if out, ok := g.toUnknown(expr, from, to); ok {
		return out
	}
	if f, t := check.NonNull(from), check.NonNull(to); t.Kind == check.KCtor && (f.Kind == check.KClassRef || f.Kind == check.KCtor) && !(from.Kind == check.KNullable && to.Kind != check.KNullable) {
		if from.Kind == check.KNullable && f.Kind == check.KClassRef {
			// A class or undefined: Go holds undefined as nil.
			return fmt.Sprintf("func(c *godeClass) *godeCtor {\nif c == nil {\nreturn nil\n}\nreturn %s\n}(%s)", g.toCtor("c", f, t), expr)
		}
		return g.toCtor(expr, f, t)
	}
	if t, ok := check.ResultValueCopy(from, to); ok {
		// Result<ClaimsV1> as Result<ClaimsV2 | (ClaimsV1 & { v?: 1 })>:
		// the value copied as the member it is.
		g.helper("godeResult")
		s := from.Members[0]
		return fmt.Sprintf("func(r *godeResult) *godeResult {\nif r == nil || !r.ok {\nreturn r\n}\nv, _ := r.v.(%s)\nreturn &godeResult{ok: true, v: %s}\n}(%s)", g.goType(s), g.toAny(g.convert("v", s, t), t), expr)
	}
	if check.ResultAsObject(check.NonNull(from), check.NonNull(to)) && (from.Kind != check.KNullable || to.Kind == check.KNullable) {
		// A Result, or none (nil, as Go holds a Result | undefined).
		return g.resultObject(expr, check.NonNull(from), check.NonNull(to))
	}
	if check.IsZodSchema(from) && check.StandardOf(check.NonNull(to)) != nil {
		return g.zodStandard(expr, from, check.NonNull(to))
	}
	if from.Kind == check.KNull && check.IsHTML(to) {
		// null as a React node: nothing.
		return `""`
	}
	if f, t := check.NonNull(from), check.NonNull(to); f.Kind == check.KFunc && t.Kind == check.KFunc && !check.Identical(f, t) && check.RestFits(f.Func, t.Func) {
		return g.restParams(expr, f.Func, t)
	}
	if f, t := check.NonNull(from), check.NonNull(to); f.Kind == check.KFunc && t.Kind == check.KFunc && !check.Identical(f, t) && check.FewerParams(f.Func, t.Func) {
		return g.fewerParams(expr, f.Func, t)
	}
	if f, t := check.NonNull(from), check.NonNull(to); f.Kind == check.KFunc && t.Kind == check.KFunc && !check.Identical(f, t) && check.ResultWidens(f.Func, t.Func) {
		return g.resultWidens(expr, f.Func, t)
	}
	if f, t := check.NonNull(from), check.NonNull(to); f.Kind == check.KFunc && t.Kind == check.KFunc && check.SyncAsAsync(f.Func, t.Func) {
		return g.syncAsAsync(expr, f.Func, t)
	}
	if f, t := check.NonNull(from), check.NonNull(to); f.Kind == check.KFunc && t.Kind == check.KFunc && check.AsyncWidens(f.Func, t.Func) {
		return g.asyncWiden(expr, f.Func, t)
	}
	if from.Kind == check.KStruct && to.Kind == check.KNullable && to.Elem.Kind == check.KRecord && check.RecordFields(from.Struct, to.Elem.Elem) && g.goType(to) == g.goType(to.Elem) {
		// An object read as a Record | null: the Record of it.
		return g.convert(expr, from, to.Elem)
	}
	if from.Kind == check.KStruct && to.Kind == check.KRecord && check.RecordFields(from.Struct, to.Elem) {
		// A plain object read as a Record: a copy of its properties.
		keys := make([]string, len(from.Struct.Fields))
		vals := make([]string, len(from.Struct.Fields))
		for i, f := range from.Struct.Fields {
			keys[i] = strconv.Quote(f.Name)
			vals[i] = g.convert("v."+f.GoName, f.Type, to.Elem)
		}
		g.helper("godeRecord")
		et := g.goType(to.Elem)
		return fmt.Sprintf("func(v %s) %s {\nreturn godeRecordFrom([]string{%s}, []%s{%s})\n}(%s)", g.goType(from), g.goType(to), strings.Join(keys, ", "), et, strings.Join(vals, ", "), expr)
	}
	if check.EmptyArray(from) && check.NonNull(to).Kind == check.KArray && !check.EmptyArray(check.NonNull(to)) {
		// [] as const as an array of a type: its elements, of none.
		return g.asFromUnknown("any("+expr+")", to)
	}
	if t := check.NonNull(to); from.Kind != check.KNullable && check.AdaptsTo(from, t) {
		// A class's instance as a port no class implements: its value of
		// the instance's methods and properties.
		return g.adaptClass(from, t) + "(" + expr + ")"
	}
	if !check.Identical(from, to) && (check.DataCovariant(from, to) || g.narrow && check.DataNarrows(from, to)) && !(from.Kind == check.KStruct && to.Kind == check.KRecord) {
		// Result<{ open: number }> as Result<JsonObject>: a copy, each
		// property read as the other's.
		return g.dataCopy(from, to) + "(" + expr + ")"
	}
	if to.Kind == check.KNullable && from.Kind == check.KArray && to.Elem.Kind == check.KArray && !check.Identical(from, to.Elem) && check.DataCovariant(from, to.Elem) {
		// classes as an optional readonly unknown[]: a copy, which Go
		// holds as the slice either way.
		return g.dataCopy(from, to.Elem) + "(" + expr + ")"
	}
	if to.Kind == check.KNullable && from.Kind == check.KStruct && to.Elem.Kind == check.KStruct && !check.Identical(from, to.Elem) && (check.DataCovariant(from, to.Elem) || g.narrow && check.DataNarrows(from, to.Elem)) {
		// a snapshot of more properties for pricing = pricingFor(kind), a
		// parameter that may be left out: a copy, which Go holds as the
		// pointer either way.
		return g.dataCopy(from, to.Elem) + "(" + expr + ")"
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
	if check.NonNull(to).Kind == check.KUnknown && from.Kind == check.KLib {
		// req.body and its kin stand for the request until a key is
		// read; as a value, as an npm package's unknown parameter, they
		// are its map.
		switch from.Lib {
		case check.LibBody:
			return paren(expr) + ".Body"
		case check.LibQuery:
			return paren(expr) + ".Query"
		case check.LibHeaders:
			return paren(expr) + ".Headers"
		case check.LibCookies:
			return paren(expr) + ".Cookies"
		}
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
	if f, t := check.NonNull(from), check.NonNull(to); t.Kind == check.KStruct && t.Struct.Class == nil && check.ClassOf(f) != nil && check.ClassOf(f).Implements(t.Struct) {
		// An instance as an interface its class implements.
		return g.adapter(check.ClassOf(f), t.Struct) + "(" + expr + ")"
	}
	if f, t := check.NonNull(from), check.NonNull(to); f.Kind == check.KArray && t.Kind == check.KArray && check.ClassOf(f.Elem) != nil && t.Elem.Kind == check.KStruct && t.Elem.Struct.Class == nil && check.ClassOf(f.Elem).Implements(t.Elem.Struct) {
		g.helper("godeMapSlice")
		return fmt.Sprintf("godeMapSlice(%s, %s)", expr, g.adapter(check.ClassOf(f.Elem), t.Elem.Struct))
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
	if o, f := check.NonNull(to), check.NonNull(from); o.Kind == check.KOneOf && f.Kind == check.KOneOf {
		// string | Result<string, Error> as string | { isErr(): boolean;
		// value?: string }: the Result it may hold, as that object.
		for _, rm := range f.Members {
			if !check.IsResultLike(rm) || slices.ContainsFunc(o.Members, check.IsResultLike) {
				continue
			}
			for _, om := range o.Members {
				if check.ResultAsObject(rm, om) {
					g.helper("godeResult")
					return fmt.Sprintf("func() any {\nv := any(%s)\nif r, ok := v.(*godeResult); ok {\nreturn %s\n}\nreturn v\n}()", expr, g.resultObject("r", rm, om))
				}
			}
		}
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

// dataCopy returns the generated function that copies data of type from as
// type to, check.DataCovariant's.
func (g *gen) dataCopy(from, to *check.Type) string {
	key := "copy " + nullMark(from) + g.convKey(from) + " as " + nullMark(to) + g.convKey(to)
	if g.narrow {
		key = "narrow " + key
	}
	if name, ok := g.encoders[key]; ok {
		return name
	}
	name := fmt.Sprintf("godeCopy%d", len(g.encoders)+1)
	g.encoders[key] = name
	var body strings.Builder
	saved := g.out
	g.out = &body
	g.line("func %s(v %s) %s {", name, g.goType(from), g.goType(to))
	switch {
	case from.Kind == check.KFunc:
		// A function whose result is copied as the other's.
		tf := check.NonNull(to).Func
		if tf.Async {
			// async (id) => row as one of a Promise of the other record:
			// what it resolves to, copied.
			g.line("return %s", g.callbackAdapt("v", from.Func, tf))
			break
		}
		g.line("if v == nil {\nreturn nil\n}")
		params := make([]string, len(tf.Params))
		args := make([]string, len(tf.Params))
		for i, p := range tf.Params {
			args[i] = fmt.Sprintf("p%d", i)
			params[i] = args[i] + " " + g.goType(p)
		}
		g.line("return func(%s) %s {", strings.Join(params, ", "), g.goType(tf.Result))
		g.line("return %s", g.convert("v("+strings.Join(args, ", ")+")", from.Func.Result, tf.Result))
		g.line("}")
	case check.IsResultLike(from):
		// A Result whose value, or error, is copied as the other's.
		side := func(v string, a, b *check.Type) string {
			if check.Identical(a, b) {
				return v
			}
			return g.toAny(g.convert(g.fromAny(v, a), a, b), b)
		}
		g.line("if v == nil {\nreturn nil\n}")
		g.line("if v.ok {\nreturn &godeResult{ok: true, v: %s}\n}", side("v.v", check.ResultValue(from), check.ResultValue(to)))
		g.line("return &godeResult{e: %s}", side("v.e", check.ResultError(from), check.ResultError(to)))
	case from.Kind == check.KNullable:
		if !from.Elem.IsReference() {
			g.line("if v == nil {\nreturn nil\n}")
			g.line("x := %s", g.convert("*v", from.Elem, to.Elem))
			g.line("return &x")
			break
		}
		g.line("return %s", g.convert("v", from.Elem, to.Elem))
	case from.Kind == check.KArray:
		g.line("if v == nil {\nreturn nil\n}")
		g.line("out := make(%s, len(v))", g.goType(to))
		g.line("for i, e := range v {\nout[i] = %s\n}", g.convert("e", from.Elem, to.Elem))
		g.line("return out")
	case from.Kind == check.KTuple:
		g.line("if v == nil {\nreturn nil\n}")
		elems := make([]string, len(from.Members))
		for i, m := range from.Members {
			elems[i] = g.convert(fmt.Sprintf("v.V%d", i), m, to.Members[i])
		}
		g.line("return %s", g.tupleLit(elems, to))
	case from.Kind == check.KRecord:
		g.helper("godeRecord")
		g.line("if v == nil {\nreturn nil\n}")
		g.line("keys := v.Keys()")
		g.line("vals := make([]%s, len(keys))", g.goType(to.Elem))
		g.line("for i, k := range keys {\nvals[i] = %s\n}", g.convert("v.Get(k)", from.Elem, to.Elem))
		g.line("return godeRecordFrom(keys, vals)")
	case from.Kind == check.KOneOf:
		disc := check.Discriminant(to)
		g.line("switch x := v.(type) {")
		for _, m := range from.Members {
			var d *check.Type
			if disc != "" {
				d = check.MemberNamed(to, disc, check.FieldLiteral(m.Struct, disc))
			} else {
				// A union of no discriminant: the member it is copied as.
				d = check.CopyMember(m, to, g.narrow)
			}
			g.line("case %s:\nreturn %s", g.goType(m), g.toAny(g.convert("x", m, d), d))
		}
		g.line("}")
		g.line("return nil")
	case from.Kind == check.KStruct:
		st := to.Struct
		g.line("if v == nil {\nreturn nil\n}")
		// The values its getters give now.
		g.fresh("v", from)
		set := map[string]string{}
		for _, f := range st.Fields {
			src := check.FieldOf(from.Struct, f.Name)
			if src == nil {
				continue // an optional property it has not: undefined
			}
			to, from := f.Type, src.Type
			if f.Optional && !src.Optional && !f.Type.IsReference() {
				to = check.NullableOf(f.Type) // a property that is there
			}
			if f.Optional && src.Optional && check.OptionalCore(from).Kind == check.KStruct && check.OptionalCore(to).Kind == check.KStruct {
				// requestContext?: { ... } | undefined copied as one of
				// fewer properties: the pointer, or nil, is the object's.
				from, to = check.OptionalCore(from), check.OptionalCore(to)
			}
			set[f.GoName] = g.convert("v."+src.GoName, from, to)
		}
		g.line("return &%s{%s}", strings.TrimPrefix(g.goType(to), "*"), keyedFields(st, set))
	}
	g.line("}")
	g.out = saved
	g.encoderSrc.WriteString("\n" + body.String())
	return name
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
	if want.Async {
		// An async callback runs in the context it is called with.
		g.use("context")
		params = append([]string{"ctx context.Context"}, params...)
		if src.Async {
			args = append([]string{"ctx"}, args...)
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
	wrapper := fmt.Sprintf("func(%s)%s {\n%s\n}", strings.Join(params, ", "), g.funcValueResult(want), body)
	if !nullable {
		return wrapper
	}
	w := g.temp()
	g.line("var %s %s", w, goType)
	g.line("if %s != nil {\n%s = %s\n}", f, w, wrapper)
	return w
}

// panicking is the method f, which returns its error, as a function that
// throws it as a panic, as function values do.
func (g *gen) panicking(f string, fn *check.Func) string {
	g.helper("godeCatch")
	params := make([]string, len(fn.Params))
	args := make([]string, len(fn.Params))
	for i, t := range paramTypes(g, fn) {
		args[i] = fmt.Sprintf("p%d", i)
		params[i] = args[i] + " " + t
	}
	call := f + "(" + strings.Join(args, ", ") + ")"
	if fn.Result.Kind == check.KVoid {
		return fmt.Sprintf("func(%s) {\nif err := %s; err != nil {\npanic(godeThrown{err})\n}\n}", strings.Join(params, ", "), call)
	}
	return fmt.Sprintf("func(%s) %s {\nr, err := %s\nif err != nil {\npanic(godeThrown{err})\n}\nreturn r\n}", strings.Join(params, ", "), g.goType(fn.Result), call)
}

// throwsAsPanic reports whether a function value of type fn that throws
// does so as a panic: its Go function returns no error.
func throwsAsPanic(fn *check.Func) bool {
	return fn.Throws && !fn.Async && !fn.NPMCallback
}

// namedThrowing reports whether expr names a function of the program
// that throws, whose Go function returns its error.
func (g *gen) namedThrowing(expr string) bool {
	if g.throwingNames == nil {
		g.throwingNames = map[string]bool{}
		for _, fi := range g.info.Funcs {
			if fi.Owner == nil && throwsAsPanic(fi.Type) {
				g.throwingNames[fi.GoName] = true
				if impl, ok := g.impl[fi]; ok {
					g.throwingNames[impl] = true
				}
			}
		}
	}
	return g.throwingNames[expr]
}

// valueFunc is the type of the function e gives, as its Go function
// returns: a function of the program named there returns its error,
// any other value that throws does so as a panic.
func (g *gen) valueFunc(e syntax.Expr, ft *check.Func) *check.Func {
	if !throwsAsPanic(ft) {
		return ft
	}
	if id, ok := e.(*syntax.Ident); ok {
		if sym := g.info.Uses[id]; sym != nil && sym.Kind == check.SymFunc {
			return ft
		}
	}
	if _, ok := e.(*syntax.ArrowFunc); ok {
		return ft
	}
	v := *ft
	v.Throws = false
	return &v
}

func paramTypes(g *gen, fn *check.Func) []string {
	out := make([]string, len(fn.Params))
	for i, p := range fn.Params {
		out[i] = g.goType(p)
	}
	return out
}

// adapter names the function that makes, of an instance of ci, the
// interface st it implements: its methods bound to the instance, the
// instance's own when a class under ci declares them again, and its
// properties copied.
func (g *gen) adapter(ci *check.ClassInfo, st *check.Struct) string {
	name := "godeAs" + st.GoName + "_" + ci.GoName
	if g.adapters == nil {
		g.adapters = map[string]bool{}
	}
	if g.adapters[name] {
		return name
	}
	g.adapters[name] = true
	var body strings.Builder
	saved := g.out
	g.out = &body
	g.line("func %s(c *%s) *%s {", name, ci.GoName, st.GoName)
	g.line("if c == nil {\nreturn nil\n}")
	set := map[string]string{}
	erased := ci.ErasedOf(st) != nil
	for i, m := range ci.ImplMembers(st) {
		f := st.Fields[i]
		slot := f.Type
		if f.Optional {
			slot = check.NullableOf(f.Type)
		}
		if m.Method != nil && m.Method.Erased != nil {
			// A generic method, run<T>, of a port's generic function:
			// its instance of unknown types, one for every T.
			m.Method = m.Method.Erased
		}
		switch {
		case m.Method != nil:
			recv := "c"
			if ci.Dispatches(m.Method.MemberKey()) {
				recv = "c.godeSelf.(" + virtName(m.Method) + ")"
			}
			if want := check.NonNull(f.Type); erased && want.Kind == check.KFunc && !check.Identical(&check.Type{Kind: check.KFunc, Func: m.Method.Type}, want) {
				if fn := g.erasedMethod(recv+"."+m.Method.GoName, m.Method.Type, want.Func); fn != "" {
					set[f.GoName] = fn
					continue
				}
			}
			if want := check.NonNull(f.Type); want.Kind == check.KFunc && !check.MethodImplements(m.Method.Type, want.Func) && check.MethodAdapts(m.Method.Type, want.Func) && (!m.Method.Type.Throws || want.Func.Async || !m.Method.Type.Async) {
				// save(input: { id: string }) for save(input: SaveInput): the
				// arguments read as the method's, its result as the
				// interface's.
				set[f.GoName] = g.adaptMethod(recv, m.Method, want)
				continue
			}
			set[f.GoName] = recv + "." + m.Method.GoName
			if ft := m.Method.Type; ft.Throws && !ft.Async {
				// The interface's functions throw as a panic, which their
				// calls recover.
				set[f.GoName] = g.panicking(recv+"."+m.Method.GoName, ft)
			}
		case m.Field != nil:
			ft := m.Field.Type
			if m.Field.Optional {
				ft = check.NullableOf(ft)
			}
			set[f.GoName] = g.convert("c."+m.Field.GoName, ft, slot)
		}
	}
	src := "c"
	if ci.Hierarchy() {
		src = "c.godeSelf"
	}
	lit := keyedFields(st, set)
	if lit != "" {
		lit += ", "
	}
	g.line("return &%s{%sgodeSrc: %s}", st.GoName, lit, src)
	g.line("}")
	g.out = saved
	g.encoderSrc.WriteString("\n" + body.String())
	return name
}

// erasedMethod is the method f, of type ft, as the method of type want
// of an interface it implements of type arguments unknown, as
// execute(input: unknown) of a class's execute(command: Command): it reads
// the arguments as its parameters, and gives its result as want's.
// Empty when it cannot.
func (g *gen) erasedMethod(f string, ft, want *check.Func) string {
	if ft.Async || want.Async || ft.Rest || want.Rest || len(ft.Params) < len(want.Params) {
		return ""
	}
	params := make([]string, len(want.Params))
	for i, t := range paramTypes(g, want) {
		params[i] = fmt.Sprintf("p%d %s", i, t)
	}
	var body string
	g.withFn(&fnState{result: want.Result}, func() {
		body = g.capture(func() {
			args := make([]string, len(ft.Params))
			for i, p := range ft.Params {
				switch {
				case i >= len(want.Params):
					args[i] = g.zero(p)
				case want.Params[i].Kind == check.KUnknown:
					args[i] = g.fromAny(fmt.Sprintf("p%d", i), p)
				default:
					args[i] = g.convert(fmt.Sprintf("p%d", i), want.Params[i], p)
				}
			}
			call := f + "(" + strings.Join(args, ", ") + ")"
			switch {
			case ft.Throws && ft.Result.Kind == check.KVoid:
				g.helper("godeCatch")
				g.line("if err := %s; err != nil {\npanic(godeThrown{err})\n}", call)
			case ft.Throws:
				g.helper("godeCatch")
				g.line("r, err := %s", call)
				g.line("if err != nil {\npanic(godeThrown{err})\n}")
				call = "r"
			case ft.Result.Kind == check.KVoid:
				g.line("%s", call)
			}
			if want.Result.Kind != check.KVoid {
				if ft.Result.Kind == check.KVoid {
					g.line("return nil")
				} else {
					g.line("return %s", g.convert(call, ft.Result, want.Result))
				}
			}
		})
	})
	result := ""
	if want.Result.Kind != check.KVoid {
		result = " " + g.goType(want.Result)
	}
	return fmt.Sprintf("func(%s)%s {\n%s}", strings.Join(params, ", "), result, body)
}

// interfaceFromAny is the function that reads an any as the interface
// st, an object type classes implement: the object, or an instance of
// one of the classes, as the object of its members it passes as, or
// another object, of its members st names.
func (g *gen) interfaceFromAny(st *check.Struct) string {
	var impls []*check.ClassInfo
	for _, ci := range g.info.Classes {
		if ci.Implements(st) && ci.Struct != nil {
			impls = append(impls, ci)
		}
	}
	g.helper("godeObjectAs")
	if st.GoName == "" {
		// An object type of no name, as { toPrimitives?: () => unknown }:
		// what v has of it.
		return "godeObjectAs[" + strings.TrimPrefix(g.goType(&check.Type{Kind: check.KStruct, Struct: st}), "*") + "]"
	}
	name := "godeFromAny" + st.GoName
	if g.adapters == nil {
		g.adapters = map[string]bool{}
	}
	if g.adapters[name] {
		return name
	}
	g.adapters[name] = true
	cases := make([]string, len(impls))
	for i, ci := range impls {
		cases[i] = fmt.Sprintf("case *%s:\nreturn %s(x)", ci.GoName, g.adapter(ci, st))
	}
	port := &check.Type{Kind: check.KStruct, Struct: st}
	if check.PortLike(port) {
		for _, ci := range g.info.Classes {
			if ci.Struct == nil || ci.Implements(st) || slices.Contains(impls, ci) {
				continue
			}
			// client as unknown as OutboxClient, of a class no
			// implements names that has the port's methods: the port's
			// value Go makes of the instance.
			from := &check.Type{Kind: check.KStruct, Struct: ci.Struct}
			switch {
			case check.AdaptsTo(from, port):
				cases = append(cases, fmt.Sprintf("case *%s:\nreturn %s(x)", ci.GoName, g.adaptClass(from, port)))
			case check.LooseAdaptsTo(from, port):
				// input.transaction as ProjectionTransaction, of a
				// Prisma client: its looser types read through their data.
				cases = append(cases, fmt.Sprintf("case *%s:\nreturn %s(x)", ci.GoName, g.adaptLoose(from, port)))
			}
		}
	}
	fallback := fmt.Sprintf("return godeObjectAs[%s](v)", st.GoName)
	if st.Implemented {
		// Another object, of the members st names: it keeps v, as
		// instanceof and console.log read the instance.
		fallback = fmt.Sprintf("o := godeObjectAs[%s](v)\nif o != nil {\no.godeSrc = v\n}\nreturn o", st.GoName)
	}
	g.encoderSrc.WriteString(fmt.Sprintf("\n// %s reads v as a %s: one, or an instance of a class that implements\n// it.\nfunc %s(v any) *%s {\nswitch x := v.(type) {\ncase *%s:\nreturn x\n%s\n}\n%s\n}\n", name, st.Name, name, st.GoName, st.GoName, strings.Join(cases, "\n"), fallback))
	return name
}

// syncAsAsync writes a function returning nothing as one of a result
// Promise<void> | void: it runs, and the promise is settled.
func (g *gen) syncAsAsync(expr string, from *check.Func, to *check.Type) string {
	params := []string{"ctx context.Context"}
	var args []string
	for i, p := range to.Func.Params {
		params = append(params, fmt.Sprintf("p%d %s", i, g.goType(p)))
		if i < len(from.Params) {
			args = append(args, fmt.Sprintf("p%d", i))
		}
	}
	body := "f(" + strings.Join(args, ", ") + ")\nreturn nil"
	if from.Throws {
		body = "return f(" + strings.Join(args, ", ") + ")"
	}
	result := "error"
	if r := to.Func.Result; r.Kind != check.KVoid {
		// Of T | Promise<T>: what it returns, without an error.
		result = "(" + g.goType(r) + ", error)"
		body = "return f(" + strings.Join(args, ", ") + "), nil"
		if from.Throws {
			body = "return f(" + strings.Join(args, ", ") + ")"
		}
	}
	return fmt.Sprintf("func(f %s) %s {\nif f == nil {\nreturn nil\n}\nreturn func(%s) %s {\n%s\n}\n}(%s)", g.goType(&check.Type{Kind: check.KFunc, Func: from}), g.goType(to), strings.Join(params, ", "), result, body, expr)
}

// asyncWiden writes an async function of Promise<T> as one of type to,
// of Promise<T | null>: what it resolves to, as the nullable type.
func (g *gen) asyncWiden(expr string, from *check.Func, to *check.Type) string {
	ft := g.goType(&check.Type{Kind: check.KFunc, Func: from})
	if ft == g.goType(to) {
		return expr // a pointer either way
	}
	params := []string{"ctx context.Context"}
	args := []string{"ctx"}
	for i, p := range to.Func.Params {
		params = append(params, fmt.Sprintf("p%d %s", i, g.goType(p)))
		args = append(args, fmt.Sprintf("p%d", i))
	}
	r := to.Func.Result
	body := fmt.Sprintf("v, err := f(%s)\nif err != nil {\nvar zero %s\nreturn zero, err\n}\nreturn %s, nil", strings.Join(args, ", "), g.goType(r), g.convert("v", from.Result, r))
	return fmt.Sprintf("func(f %s) %s {\nif f == nil {\nreturn nil\n}\nreturn func(%s) (%s, error) {\n%s\n}\n}(%s)", ft, g.goType(to), strings.Join(params, ", "), g.goType(r), body, expr)
}

// fewerParams writes a function taking fewer parameters as one of type
// to: a closure calling it with the first ones. One function gives one
// closure, so that it is still the same function to === and indexOf.
func (g *gen) fewerParams(expr string, from *check.Func, to *check.Type) string {
	var params, args []string
	if to.Func.Async {
		params, args = append(params, "ctx context.Context"), append(args, "ctx")
	}
	for i, p := range to.Func.Params {
		params = append(params, fmt.Sprintf("p%d %s", i, g.goType(p)))
		if i < len(from.Params) {
			args = append(args, fmt.Sprintf("p%d", i))
		}
	}
	call := "f(" + strings.Join(args, ", ") + ")"
	body := "return " + call
	if to.Func.Result.Kind == check.KVoid && from.Result.Kind != check.KVoid {
		body = call
	}
	g.helper("godeAdapt")
	gt := g.goType(to)
	return fmt.Sprintf("godeAdapt(%s, %q, func(f %s) %s {\nreturn func(%s)%s {\n%s\n}\n})", expr, gt, g.goType(&check.Type{Kind: check.KFunc, Func: from}), gt, strings.Join(params, ", "), strings.TrimPrefix(gt, "func("+g.paramTypes(to.Func)+")"), body)
}

// restParams writes a function of parameters of unknown as one of type
// to, of one rest of unknown[]: a closure that calls it with the
// arguments at their places, nil (undefined) where there are fewer, and
// gives its result as unknown.
func (g *gen) restParams(expr string, from *check.Func, to *check.Type) string {
	var params, args []string
	if to.Func.Async {
		params, args = append(params, "ctx context.Context"), append(args, "ctx")
	}
	params = append(params, "deps ...any")
	if from.Rest {
		args = append(args, "deps...")
	} else {
		g.helper("godeArgAt")
		for i := range from.Params {
			args = append(args, fmt.Sprintf("godeArgAt(deps, %d)", i))
		}
	}
	call := "f(" + strings.Join(args, ", ") + ")"
	body := "return " + call
	if r := to.Func.Result; r.Kind == check.KUnknown && from.Result.Kind == check.KVoid {
		// Of no result: undefined.
		if from.Throws || from.Async {
			body = fmt.Sprintf("err := %s\nreturn nil, err", call)
		} else {
			body = call + "\nreturn nil"
		}
	} else if r.Kind == check.KUnknown && from.Result.Kind != check.KUnknown {
		if from.Throws || from.Async {
			v := "v"
			body = fmt.Sprintf("%s, err := %s\nreturn %s, err", v, call, g.convert(v, from.Result, r))
		} else {
			body = "return " + g.convert(call, from.Result, r)
		}
	}
	// Made once for each function: removeListener(event, f) finds the
	// one on(event, f) added.
	g.helper("godeAdapt")
	gt := g.goType(to)
	return fmt.Sprintf("godeAdapt(%s, %q, func(f %s) %s {\nreturn func(%s)%s {\n%s\n}\n})", expr, gt, g.goType(&check.Type{Kind: check.KFunc, Func: from}), gt, strings.Join(params, ", "), g.funcValueResult(to.Func), body)
}

// resultWidens writes a function as one of type to, of the same
// parameters and a result of unknown: a closure that gives its result as
// unknown, undefined of one of no result.
func (g *gen) resultWidens(expr string, from *check.Func, to *check.Type) string {
	var params, args []string
	if to.Func.Async {
		params, args = append(params, "ctx context.Context"), append(args, "ctx")
	}
	for i, p := range to.Func.Params {
		params = append(params, fmt.Sprintf("p%d %s", i, g.goType(p)))
		args = append(args, fmt.Sprintf("p%d", i))
	}
	call := "f(" + strings.Join(args, ", ") + ")"
	fails := from.Throws || from.Async
	var body string
	switch {
	case from.Result.Kind == check.KVoid && fails:
		body = fmt.Sprintf("err := %s\nreturn nil, err", call)
	case from.Result.Kind == check.KVoid:
		body = call + "\nreturn nil"
	case fails:
		body = fmt.Sprintf("v, err := %s\nreturn %s, err", call, g.convert("v", from.Result, to.Func.Result))
	default:
		body = "return " + g.convert(call, from.Result, to.Func.Result)
	}
	// Made once for each function: removeListener(event, f) finds the
	// one on(event, f) added.
	g.helper("godeAdapt")
	gt := g.goType(to)
	return fmt.Sprintf("godeAdapt(%s, %q, func(f %s) %s {\nreturn func(%s)%s {\n%s\n}\n})", expr, gt, g.goType(&check.Type{Kind: check.KFunc, Func: from}), gt, strings.Join(params, ", "), g.funcValueResult(to.Func), body)
}

// paramTypes writes the Go parameter types of a function type.
func (g *gen) paramTypes(fn *check.Func) string {
	out := make([]string, len(fn.Params))
	for i, p := range fn.Params {
		out[i] = g.goType(p)
	}
	if fn.Async {
		out = append([]string{"context.Context"}, out...)
	}
	return strings.Join(out, ", ")
}

// funcValueResult spells the results of a function value of type f.
func (g *gen) funcValueResult(f *check.Func) string {
	switch {
	case f.NPMCallback && f.Result.Kind == check.KVoid:
		return " error"
	case f.NPMCallback:
		return " (" + g.goType(f.Result) + ", error)"
	case f.Async && f.Result.Kind == check.KVoid:
		// An async function value, which takes its caller's context.
		return " error"
	case f.Async:
		return " (" + g.goType(f.Result) + ", error)"
	case f.Result.Kind != check.KVoid:
		return " " + g.goType(f.Result)
	}
	return ""
}

// toUnknown converts x of a type Go does not hold as an any to one that it
// does, as an unknown: null is godeNull there and undefined nil, and a
// value that may be missing is its value, or the one or the other.
func (g *gen) toUnknown(x string, from, to *check.Type) (string, bool) {
	if from.Kind != check.KNull && from.Kind != check.KNullable || g.goType(to) != "any" || from.Kind == check.KNullable && g.goType(from) == "any" {
		return "", false
	}
	missing := "nil"
	if !from.Undef {
		g.helper("godeNull")
		missing = "godeNull"
	}
	if from.Kind == check.KNull {
		if x != "nil" {
			g.line("_ = %s", x)
		}
		return missing, true
	}
	tmp := x
	if !isSimple(x) {
		tmp = g.temp()
		g.line("%s := %s", tmp, x)
	}
	v := tmp
	if !from.Elem.IsReference() {
		v = "*" + tmp
	}
	return fmt.Sprintf("func() any {\nif %s == nil {\nreturn %s\n}\nreturn %s\n}()", tmp, missing, g.convert(v, from.Elem, to)), true
}

// ownsErrName reports a class extending Error whose constructor sets
// this.name, and none of whose ancestors' does: name is a property of its
// instances from then on, as JavaScript adds it.
func ownsErrName(ci *check.ClassInfo) bool {
	root := ci
	for root.Parent != nil {
		root = root.Parent
	}
	if !root.ErrorBase || !setsThisName(ci) {
		return false
	}
	for a := ci.Parent; a != nil; a = a.Parent {
		if setsThisName(a) {
			return false
		}
	}
	return true
}

// errNameField is where JSON writes an error's name.
const errNameField = "GodeErrNameAt struct{} `json:\"-\" gode:\"errname\"`\n"

// namedAfter is the properties a class declares after name = ..., nil
// when it declares no name.
func namedAfter(cd *syntax.ClassDecl) map[string]bool {
	var after map[string]bool
	for _, fd := range cd.Fields {
		switch {
		case fd.Static:
		case after != nil:
			after[fd.Name] = true
		case fd.Name == "name" && fd.Value != nil:
			after = map[string]bool{}
		}
	}
	return after
}

func setsThisName(ci *check.ClassInfo) bool {
	if ci.Decl == nil {
		return false
	}
	if namedAfter(ci.Decl) != nil {
		return true
	}
	if ci.Decl.Ctor == nil || ci.Decl.Ctor.Body == nil {
		return false
	}
	found := false
	syntax.Walk(ci.Decl.Ctor.Body, func(n any) bool {
		if a, ok := n.(*syntax.AssignStmt); ok {
			if m, ok := a.Target.(*syntax.MemberExpr); ok && m.Name == "name" {
				if id, ok := m.X.(*syntax.Ident); ok && id.Name == "this" {
					found = true
				}
			}
		}
		if _, ok := n.(*syntax.ArrowFunc); ok {
			return false // another function's this
		}
		return !found
	})
	return found
}

// unionIn is the union of object types told apart by a property that t
// is, or holds the values of as an array or as nullable: nil for another.
func unionIn(t *check.Type) *check.Type {
	for t != nil && (t.Kind == check.KNullable || t.Kind == check.KArray) {
		t = t.Elem
	}
	if t != nil && check.IsObjectUnion(t) {
		return t
	}
	return nil
}

// unionKey is the key the decoder of the union u is registered by in
// godeUnionDecoders: its members' Go names.
func unionKey(u *check.Type) string {
	names := make([]string, len(u.Members))
	for i, m := range u.Members {
		names[i] = m.Struct.GoName
	}
	return strings.Join(names, "|")
}

// unionDecoder writes the function that reads an unknown value as the
// union u, of object types its tag property tells apart, registered in
// godeUnionDecoders, and names it.
func (g *gen) unionDecoder(u *check.Type) string {
	names := make([]string, len(u.Members))
	for i, m := range u.Members {
		names[i] = m.Struct.GoName
	}
	key := unionKey(u)
	fn := "godeUnionFrom" + strings.Join(names, "")
	if g.adapters == nil {
		g.adapters = map[string]bool{}
	}
	if g.adapters[fn] {
		return fn
	}
	g.adapters[fn] = true
	g.helper("godeAs")
	g.helper("godeGetProp")
	disc := check.Discriminant(u)
	if disc == "" {
		g.encoderSrc.WriteString(g.unionFitDecoder(u, fn, names, key))
		return fn
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\n// %s reads v as one of %s, by its %s.\nfunc %s(v any) any {\nswitch v.(type) {\ncase %s:\nreturn v\n}\nswitch d := godeGetProp(v, %q); d {\n", fn, strings.Join(names, ", "), disc, fn, "*"+strings.Join(names, ", *"), disc)
	for _, m := range u.Members {
		lit := check.FieldLiteral(m.Struct, disc)
		val := strconv.Quote(lit)
		if lit == "true" || lit == "false" {
			if f := check.FieldOf(m.Struct, disc); f != nil && check.NonNull(f.Type).Kind == check.KBool {
				val = lit
			}
		}
		fmt.Fprintf(&b, "case %s:\nreturn godeAs[*%s](v)\n", val, m.Struct.GoName)
	}
	fmt.Fprintf(&b, "}\nreturn nil\n}\n")
	g.unionDecoders = append(g.unionDecoders, [2]string{key, fn})
	g.encoderSrc.WriteString(b.String())
	return fn
}

// unionFitDecoder writes fn, which reads an unknown value as the union u
// of object types no property tells apart, as
// { mode: "exact"; url } | { mode: "exact"; url; tenantId }: the member
// that fits it, trying those of more required properties first, as the
// most specific, each fitting when the value has its required
// properties, of its literals, and first none other than its own (as a
// strict zod object's output, or the object it was written as), then
// also more.
func (g *gen) unionFitDecoder(u *check.Type, fn string, names []string, key string) string {
	g.helper("godeUnionFits")
	members := slices.Clone(u.Members)
	required := func(m *check.Type) int {
		n := 0
		for _, f := range m.Struct.Fields {
			if !f.Optional && f.Type.Kind != check.KNullable {
				n++
			}
		}
		return n
	}
	slices.SortStableFunc(members, func(a, b *check.Type) int { return required(b) - required(a) })
	var b strings.Builder
	fmt.Fprintf(&b, "\n// %s reads v as the one of %s that fits it.\nfunc %s(v any) any {\nswitch v.(type) {\ncase %s:\nreturn v\n}\nkeys := godeUnionKeys(v)\nfor _, exact := range []bool{true, false} {\n", fn, strings.Join(names, ", "), fn, "*"+strings.Join(names, ", *"))
	for _, m := range members {
		var fields, req, lits []string
		for _, f := range m.Struct.Fields {
			if f.Private {
				continue
			}
			fields = append(fields, strconv.Quote(f.Name))
			if !f.Optional {
				req = append(req, strconv.Quote(f.Name))
			}
			if lit := check.FieldLiteral(m.Struct, f.Name); lit != "" && !f.Optional {
				val := strconv.Quote(lit)
				switch check.NonNull(f.Type).Kind {
				case check.KBool:
					val = lit
				case check.KNumber:
					val = "float64(" + lit + ")"
				}
				lits = append(lits, strconv.Quote(f.Name), val)
			}
		}
		fmt.Fprintf(&b, "if godeUnionFits(v, keys, exact, []string{%s}, []string{%s}, []any{%s}) {\nreturn godeAs[*%s](v)\n}\n", strings.Join(fields, ", "), strings.Join(req, ", "), strings.Join(lits, ", "), m.Struct.GoName)
	}
	fmt.Fprintf(&b, "}\nreturn nil\n}\n")
	g.unionDecoders = append(g.unionDecoders, [2]string{key, fn})
	return b.String()
}
