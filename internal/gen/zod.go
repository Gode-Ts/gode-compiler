package gen

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// The runtime of zod, copied into the program without its package clause
// and imports: its names start with godeZ.
//
//go:embed zodrt/zodrt.go
var zodRuntime string

func init() {
	src := zodRuntime
	var imports []string
	if i := strings.Index(src, "import ("); i >= 0 {
		j := strings.Index(src[i:], ")")
		for _, l := range strings.Split(src[i+len("import ("):i+j], "\n") {
			if l = strings.TrimSpace(l); l != "" {
				imports = append(imports, strings.Trim(l, `"`))
			}
		}
		src = src[i+j+1:]
	}
	// The program reads a value of its own through its JSON. A variable
	// initialized so, not in an init function: Go runs those after the
	// package's variables, whose initializers, as a module's schemas
	// parsing process.env, may already parse.
	const identity = "var godeZNormalize = func(v any) any { return v }"
	if strings.Count(src, identity) != 1 {
		panic("gen: the zod runtime's godeZNormalize changed")
	}
	src = strings.Replace(src, identity, `var godeZNormalize = func(v any) any {
	x, err := godeParseAny([]byte(godeJSON(v)))
	if err != nil {
		return nil
	}
	return x
}`, 1)
	src += `
func godeZMsg(s string) *string { return &s }
`
	helperDefs["godeZod"] = helperDef{imports: imports, deps: []string{"godeJSON", "godeRecord", "godeAs"}, code: src}
	helperDefs["godeZNullHook"] = helperDef{deps: []string{"godeZod", "godeNull"}, code: `
var godeZNullSet = func() bool { godeZNull = godeNull; return true }()
`}
	helperDefs["godeZDateHook"] = helperDef{imports: []string{"math", "reflect", "strings"}, deps: []string{"godeZod", "godeDate", "godeRecord"}, code: `
// godeZKeepDates is x, the JSON of v the runtime reads, with each Date of
// v put back: JSON writes one as its text, which z.date() rejects.
func godeZKeepDates(rv reflect.Value, x any) any {
	for rv.IsValid() && rv.Kind() == reflect.Interface {
		if rv.IsNil() {
			return x
		}
		rv = rv.Elem()
	}
	if !rv.IsValid() {
		return x
	}
	if d, ok := rv.Interface().(*godeDate); ok {
		if d == nil {
			return x
		}
		return d
	}
	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return x
		}
		rv = rv.Elem()
	}
	switch rv.Kind() {
	case reflect.Struct:
		r, ok := x.(*godeRecord[any])
		if !ok {
			return x
		}
		t := rv.Type()
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if !f.IsExported() || name == "" || name == "-" {
				continue
			}
			if cur, ok := r.Lookup(name); ok {
				r.Set(name, godeZKeepDates(rv.Field(i), cur))
			}
		}
	case reflect.Slice, reflect.Array:
		a, ok := x.([]any)
		if !ok || len(a) != rv.Len() {
			return x
		}
		for i := range a {
			a[i] = godeZKeepDates(rv.Index(i), a[i])
		}
	}
	return x
}

var godeZDateSet = func() bool {
	plain := godeZNormalize
	godeZNormalize = func(v any) any { return godeZKeepDates(reflect.ValueOf(v), plain(v)) }
	godeZDateMS = func(v any) (float64, bool) {
		if d, ok := v.(*godeDate); ok && d != nil {
			return d.ms, true
		}
		return 0, false
	}
	godeZToDate = func(v any) any {
		switch x := v.(type) {
		case *godeDate:
			if x != nil {
				return godeDateCopy(x)
			}
		case string:
			return godeDateStr(x)
		case float64:
			return godeDateMs(x)
		case bool:
			if x {
				return godeDateMs(1)
			}
			return godeDateMs(0)
		case nil:
			return godeDateMs(0) // new Date(null)
		}
		return godeDateMs(math.NaN())
	}
	return true
}()
`}
}

func (g *gen) zodType(t *check.Type) string {
	g.zodHelpers()
	switch t.Lib {
	case check.LibZodError:
		return "*GodeZodError"
	case check.LibZodCtx:
		return "*godeZCtx"
	}
	return "*godeZod"
}

// zodFn is the function argument i of a zod call, which the runtime
// calls: a function that throws, as refine(isValid) of one that may, panics
// with its error, as function values do.
func (g *gen) zodFn(e *syntax.CallExpr, i int) string {
	f := g.expr(e.Args[i])
	if ft := g.typeOf(e.Args[i]); ft.Kind == check.KFunc && ft.Func.Throws && !ft.Func.Async {
		return g.panicking(f, ft.Func)
	}
	return f
}

// zodHelpers adds the runtime.
func (g *gen) zodHelpers() {
	g.helper("godeZod")
	g.helper("godeZNullHook")
}

// zodV3 reports whether a zod call is on the z of zod/v3, whose schemas
// have zod 3's issues: a program may use both, as a package of zod 3 in a
// program of zod 4.
func (g *gen) zodV3(e *syntax.CallExpr) bool {
	x := e.Fn.(*syntax.MemberExpr).X
	for {
		m, ok := x.(*syntax.MemberExpr)
		if !ok {
			break
		}
		x = m.X
	}
	id, ok := x.(*syntax.Ident)
	return ok && g.info.Uses[id] != nil && g.info.Uses[id].GoName == "godeZ3"
}

func (g *gen) zodMember(x string, info *check.MemberInfo) string {
	if code, ok := strings.CutPrefix(info.Lib, "zod.code."); ok {
		return strconv.Quote(code)
	}
	if key, ok := strings.CutPrefix(info.Lib, "zod.field."); ok {
		return x + ".Field(" + strconv.Quote(key) + ")"
	}
	switch info.Lib {
	case "zod.NEVER":
		return "nil"
	case "zod.shape":
		return x
	case "zod.issues":
		return x + ".Issues"
	case "zod.message":
		return x + ".Error()"
	case "zod.name":
		return `"ZodError"`
	}
	return x
}

// zodMsg is the message of a check, the argument at i: a *string.
func (g *gen) zodMsg(e *syntax.CallExpr, i int) string {
	if i >= len(e.Args) {
		return "nil"
	}
	return g.zodOpt(e.Args[i], "message")
}

// zodOpt is an option of a check's argument: the message, path or abort.
func (g *gen) zodOpt(arg syntax.Expr, name string) string {
	lit, ok := arg.(*syntax.ObjectLit)
	if !ok {
		if name != "message" {
			return map[string]string{"path": "nil", "abort": "false"}[name]
		}
		return "godeZMsg(" + g.expr(arg) + ")"
	}
	for _, p := range lit.Props {
		switch {
		case name == "message" && (p.Key == "message" || p.Key == "error"):
			return "godeZMsg(" + g.expr(p.Value) + ")"
		case name == "path" && p.Key == "path":
			var parts []string
			for _, el := range p.Value.(*syntax.ArrayLit).Elems {
				parts = append(parts, g.expr(el))
			}
			return "[]any{" + strings.Join(parts, ", ") + "}"
		case name == "abort" && p.Key == "abort":
			return g.expr(p.Value)
		}
	}
	return map[string]string{"message": "nil", "path": "nil", "abort": "false"}[name]
}

// zodShape writes the properties of z.object({ ... }) as "name", schema.
// zodPartValue is the schema of the property p of the dynamic
// z.object e.
func (g *gen) zodPartValue(e *syntax.CallExpr, p check.ZodPart) string {
	for _, prop := range e.Args[0].(*syntax.ObjectLit).Props {
		if p.Key != nil && prop.KeyExpr == p.Key || p.Key == nil && !prop.Spread && prop.KeyExpr == nil && prop.Key == p.Field.Name {
			return g.expr(prop.Value)
		}
	}
	return "nil"
}

func (g *gen) zodShape(arg syntax.Expr) string {
	var parts []string
	for _, p := range arg.(*syntax.ObjectLit).Props {
		parts = append(parts, strconv.Quote(p.Key), g.expr(p.Value))
	}
	return strings.Join(parts, ", ")
}

func (g *gen) zodKeys(e *syntax.CallExpr) string {
	if len(e.Args) == 0 {
		return ""
	}
	var parts []string
	for _, p := range e.Args[0].(*syntax.ObjectLit).Props {
		parts = append(parts, strconv.Quote(p.Key))
	}
	return strings.Join(parts, ", ")
}

// zodAs converts a value the runtime gives to the type t.
func (g *gen) zodAs(v string, t *check.Type) string {
	if u := check.NonNull(t); check.IsObjectUnion(u) {
		return g.unionDecoder(u) + "(" + v + ")"
	}
	if u := check.NonNull(t); check.IsMixedUnion(u) {
		// string | string[]: zod's array, as the array type reads it.
		for _, m := range u.Members {
			if m.Kind == check.KArray {
				g.helper("godeAs")
				return fmt.Sprintf("func(v any) any {\nif a, ok := v.([]any); ok {\nreturn godeAs[%s](a)\n}\nreturn v\n}(%s)", g.goType(m), v)
			}
		}
	}
	g.helper("godeAs")
	return "godeAs[" + g.goType(t) + "](" + v + ")"
}

func (g *gen) zodCall(e *syntax.CallExpr, ci *check.CallInfo) string {
	g.zodHelpers()
	out := g.zodCallOf(e, ci)
	if g.zodV3(e) && check.IsZodSchema(g.typeOf(e)) {
		switch ci.Builtin {
		case "zod.z.optional", "zod.z.nullable", "zod.z.nullish":
		default:
			if strings.HasPrefix(ci.Builtin, "zod.z.") || strings.HasPrefix(ci.Builtin, "zod.coerce.") {
				return "godeZ3(" + out + ")"
			}
		}
	}
	return out
}

func (g *gen) zodCallOf(e *syntax.CallExpr, ci *check.CallInfo) string {
	arg := func(i int) string { return g.expr(e.Args[i]) }
	recv := func() string { return g.expr(e.Fn.(*syntax.MemberExpr).X) }
	kind, method, _ := strings.Cut(strings.TrimPrefix(ci.Builtin, "zod."), ".")
	switch kind {
	case "z":
		switch method {
		case "string", "number", "boolean", "unknown", "any", "null", "undefined":
			return fmt.Sprintf("godeZNew(%q, %s)", method, g.zodMsg(e, 0))
		case "date":
			g.helper("godeZDateHook")
			return fmt.Sprintf("godeZDate(%s)", g.zodMsg(e, 0))
		case "preprocess":
			ft := g.typeOf(e.Args[0]).Func
			f := g.zodFn(e, 0)
			return fmt.Sprintf("godeZPreprocess(func(v any) any { return %s }, %s)", g.convert(paren(f)+"(v)", ft.Result, check.Unknown), arg(1))
		case "int":
			m := g.zodMsg(e, 0)
			return fmt.Sprintf("godeZNew(\"number\", %s).Int(%s)", m, m)
		case "email", "url", "uuid", "guid", "ipv4":
			return fmt.Sprintf("godeZFormatSchema(%q, %s)", method, g.zodMsg(e, 0))
		case "literal":
			lit := e.Args[0]
			if l, ok := g.info.ZodLiterals[e]; ok {
				lit = l // z.literal(TOKEN_TYPE): the const's literal
			}
			return fmt.Sprintf("godeZLiteral(%s, %s)", g.zodMsg(e, 1), check.ZodLiteral(lit))
		case "enum":
			if _, ok := e.Args[0].(*syntax.ArrayLit); !ok {
				return fmt.Sprintf("godeZEnum(%s, %s...)", g.zodMsg(e, 1), arg(0))
			}
			var vals []string
			for _, el := range e.Args[0].(*syntax.ArrayLit).Elems {
				vals = append(vals, strconv.Quote(el.(*syntax.StringLit).Value))
			}
			return fmt.Sprintf("godeZEnum(%s, %s)", g.zodMsg(e, 1), strings.Join(vals, ", "))
		case "array":
			return fmt.Sprintf("godeZArray(%s, %s)", arg(0), g.zodMsg(e, 1))
		case "record":
			if len(e.Args) == 1 || len(e.Args) == 2 && !check.IsZodSchema(g.typeOf(e.Args[1])) {
				// z.record(value) of zod 3: string keys.
				return fmt.Sprintf("godeZRecord(godeZNew(\"string\", nil), %s, %s)", arg(0), g.zodMsg(e, 1))
			}
			return fmt.Sprintf("godeZRecord(%s, %s, %s)", arg(0), arg(1), g.zodMsg(e, 2))
		case "object", "strictObject", "looseObject":
			if t := g.typeOf(e); check.IsZodSchema(t) && t.Zod.Dynamic {
				// z.object({ [key]: s, ...other.shape }): its properties
				// as the program runs.
				var parts []string
				for _, p := range t.Zod.Parts {
					switch {
					case p.Spread != nil:
						parts = append(parts, "godeZShapeOf("+g.expr(p.Spread)+")")
					case p.Key != nil:
						parts = append(parts, "[]any{"+g.expr(p.Key)+", "+g.zodPartValue(e, p)+"}")
					default:
						parts = append(parts, "[]any{"+strconv.Quote(p.Field.Name)+", "+g.zodPartValue(e, p)+"}")
					}
				}
				g.use("slices")
				return fmt.Sprintf("godeZObject(%s, slices.Concat(%s)...)", g.zodMsg(e, 1), strings.Join(parts, ", "))
			}
			out := fmt.Sprintf("godeZObject(%s", g.zodMsg(e, 1))
			if shape := g.zodShape(e.Args[0]); shape != "" {
				out += ", " + shape
			}
			out += ")"
			switch method {
			case "strictObject":
				out += ".Strict()"
			case "looseObject":
				out += ".Passthrough()"
			}
			return out
		case "lazy":
			// The function is set where Go sets values once all are made,
			// so it may name the schema it gives.
			slot := fmt.Sprintf("godeZLazyFn%d", len(g.encoders)+1)
			g.encoders["lazy "+slot] = slot
			var fn string
			pre := g.capture(func() { fn = g.expr(e.Args[0]) })
			if g.fn != nil {
				g.line("var %s func() *godeZod", slot)
				g.line("%s", pre)
				g.line("%s = %s", slot, fn)
				return fmt.Sprintf("godeZLazy(&%s)", slot)
			}
			g.encoderSrc.WriteString(fmt.Sprintf("\nvar %s func() *godeZod\n\nfunc init() {\n%s%s = %s\n}\n", slot, pre, slot, fn))
			return fmt.Sprintf("godeZLazy(&%s)", slot)
		case "union":
			var opts []string
			for _, el := range e.Args[0].(*syntax.ArrayLit).Elems {
				opts = append(opts, g.expr(el))
			}
			return fmt.Sprintf("godeZUnion(%s, %s)", g.zodMsg(e, 1), strings.Join(opts, ", "))
		case "discriminatedUnion":
			var opts []string
			for _, el := range e.Args[1].(*syntax.ArrayLit).Elems {
				opts = append(opts, g.expr(el))
			}
			return fmt.Sprintf("godeZDiscriminated(%s, %s, %s)", g.zodMsg(e, 2), g.expr(e.Args[0]), strings.Join(opts, ", "))
		case "optional", "nullable", "nullish":
			return paren(arg(0)) + "." + strings.ToUpper(method[:1]) + method[1:] + "()"
		case "flattenError":
			return g.zodAs("godeZFlatten("+arg(0)+")", g.typeOf(e))
		case "prettifyError":
			return "godeZPrettify(" + arg(0) + ")"
		}
	case "coerce":
		if method == "date" {
			g.helper("godeZDateHook")
		}
		return fmt.Sprintf("godeZCoerce(%q, %s)", method, g.zodMsg(e, 0))
	case "ctx":
		lit := e.Args[0].(*syntax.ObjectLit)
		code, msg, path, fatal := `"custom"`, `""`, "nil", "false"
		for _, p := range lit.Props {
			switch p.Key {
			case "fatal":
				fatal = g.expr(p.Value)
			case "code":
				code = g.expr(p.Value)
			case "message":
				msg = g.expr(p.Value)
			case "path":
				path = g.convert(g.expr(p.Value), g.typeOf(p.Value), check.ArrayOf(check.Unknown))
			}
		}
		return fmt.Sprintf("%s.AddIssue(%s, %s, %s, %s)", recv(), code, msg, path, fatal)
	case "e":
		return g.zodAs("godeZFlatten("+recv()+")", g.typeOf(e))
	case "s":
		return g.zodMethod(e, method, recv, arg)
	}
	panic("gen: zod call " + ci.Builtin)
}

func (g *gen) zodMethod(e *syntax.CallExpr, method string, recv func() string, arg func(int) string) string {
	st := g.typeOf(e.Fn.(*syntax.MemberExpr).X)
	kind := st.Zod.Kind
	call := func(f string, args ...string) string {
		return paren(recv()) + "." + f + "(" + strings.Join(args, ", ") + ")"
	}
	if kind == "string" || kind == "array" {
		switch method {
		case "min":
			return call("MinLength", arg(0), g.zodMsg(e, 1))
		case "max":
			return call("MaxLength", arg(0), g.zodMsg(e, 1))
		case "length":
			return call("Length", arg(0), g.zodMsg(e, 1))
		case "nonempty":
			return call("MinLength", "1", g.zodMsg(e, 0))
		}
	}
	switch kind {
	case "string":
		switch method {
		case "email", "url", "uuid", "guid", "ipv4", "lowercase", "uppercase", "date":
			return call("Format", strconv.Quote(method), g.zodMsg(e, 0))
		case "regex":
			rx := g.temp()
			g.line("%s := %s", rx, arg(0))
			return call("Regex", fmt.Sprintf("func(s string) bool { %s.LastIndex = 0; return %s.Test(s) }", rx, rx),
				fmt.Sprintf(`"/" + %s.source + "/" + %s.flags`, rx, rx), g.zodMsg(e, 1))
		case "includes":
			return call("StrCheck", `"includes"`, arg(0), g.zodMsg(e, 1))
		case "startsWith":
			return call("StrCheck", `"starts_with"`, arg(0), g.zodMsg(e, 1))
		case "endsWith":
			return call("StrCheck", `"ends_with"`, arg(0), g.zodMsg(e, 1))
		case "trim", "toLowerCase", "toUpperCase":
			return call("Overwrite", strconv.Quote(method))
		}
	case "number":
		switch method {
		case "min", "gte":
			return call("Gt", arg(0), "true", g.zodMsg(e, 1))
		case "max", "lte":
			return call("Lt", arg(0), "true", g.zodMsg(e, 1))
		case "gt":
			return call("Gt", arg(0), "false", g.zodMsg(e, 1))
		case "lt":
			return call("Lt", arg(0), "false", g.zodMsg(e, 1))
		case "int", "safe":
			return call("Int", g.zodMsg(e, 0))
		case "positive":
			return call("Gt", "0", "false", g.zodMsg(e, 0))
		case "nonnegative":
			return call("Gt", "0", "true", g.zodMsg(e, 0))
		case "negative":
			return call("Lt", "0", "false", g.zodMsg(e, 0))
		case "nonpositive":
			return call("Lt", "0", "true", g.zodMsg(e, 0))
		case "finite":
			return recv()
		case "multipleOf", "step":
			return call("MultipleOf", arg(0), g.zodMsg(e, 1))
		}
	case "object":
		switch method {
		case "strict":
			return call("Strict")
		case "passthrough", "loose":
			return call("Passthrough")
		case "strip":
			return call("Strip")
		case "extend":
			return call("Extend", g.zodShape(e.Args[0]))
		case "pick", "omit", "partial":
			return call(strings.ToUpper(method[:1])+method[1:], g.zodKeys(e))
		}
	}
	out := st.Zod.Out
	switch method {
	case "parse":
		tmp := g.temp()
		g.line("%s, %sErr := godeZParse(%s, %s)", tmp, tmp, recv(), g.valueAs(e.Args[0], check.Unknown))
		g.line("if %sErr != nil {", tmp)
		g.fail(tmp + "Err")
		g.line("}")
		return g.zodAs(tmp, out)
	case "safeParse":
		u := g.typeOf(e)
		var good, bad *check.Struct
		for _, m := range u.Members {
			if m.Struct.Fields[0].Literal == "true" {
				good = m.Struct
			} else {
				bad = m.Struct
			}
		}
		tmp := g.temp()
		g.line("var %s any", tmp)
		g.line("if v, err := godeZParse(%s, %s); err != nil {", recv(), g.valueAs(e.Args[0], check.Unknown))
		g.line("%s = &%s{Success: false, Error: err}", tmp, bad.GoName)
		g.line("} else {")
		g.line("%s = &%s{Success: true, Data: %s}", tmp, good.GoName, g.zodAs("v", out))
		g.line("}")
		return tmp
	case "optional", "nullable", "nullish":
		return call(strings.ToUpper(method[:1]) + method[1:])
	case "array":
		return call("Array")
	case "or":
		return call("Or", arg(0))
	case "pipe":
		return call("Pipe", arg(0))
	case "default":
		return call("Default", "func() any { return "+arg(0)+" }")
	case "refine":
		fn := g.zodFn(e, 0)
		opts := func(name string) string {
			if len(e.Args) < 2 {
				return map[string]string{"message": "nil", "path": "nil", "abort": "false"}[name]
			}
			return g.zodOpt(e.Args[1], name)
		}
		return call("Refine", fmt.Sprintf("func(v any) bool { return %s(%s) }", paren(fn), g.zodAs("v", out)), opts("message"), opts("path"), opts("abort"))
	case "superRefine":
		return call("SuperRefine", fmt.Sprintf("func(v any, ctx *godeZCtx) { %s(%s, ctx) }", paren(g.zodFn(e, 0)), g.zodAs("v", out)))
	case "transform":
		if ft := g.typeOf(e.Args[0]).Func; len(ft.Params) == 2 {
			return call("TransformCtx", fmt.Sprintf("func(v any, ctx *godeZCtx) any { return %s(%s, ctx) }", paren(g.zodFn(e, 0)), g.zodAs("v", out)))
		}
		return call("Transform", fmt.Sprintf("func(v any) any { return %s(%s) }", paren(g.zodFn(e, 0)), g.zodAs("v", out)))
	case "datetime":
		format, msg := `"datetime"`, "nil"
		if len(e.Args) == 1 {
			if lit, ok := e.Args[0].(*syntax.ObjectLit); ok {
				for _, p := range lit.Props {
					if p.Key == "offset" && p.Value.(*syntax.BoolLit).Value {
						format = `"datetime_offset"`
					}
				}
			}
			msg = g.zodMsg(e, 0)
		}
		return call("Format", format, msg)
	}
	panic("gen: zod method " + method)
}

// zodStandard is the zod schema expr as the Standard Schema to: its
// validate parses with the schema, giving { value } or { issues }.
func (g *gen) zodStandard(expr string, from, to *check.Type) string {
	g.zodHelpers()
	sh := check.StandardOf(to)
	lit := func(t *check.Type) string { return strings.TrimPrefix(g.goType(t), "*") }
	field := func(st *check.Type, name string) *check.Field { return check.FieldOf(st.Struct, name) }
	slot := func(f *check.Field) *check.Type {
		if f.Optional {
			return check.NullableOf(f.Type)
		}
		return f.Type
	}
	value := field(sh.Success, "value").Type
	out := "out"
	if value.Kind != check.KUnknown || len(value.Members) > 0 {
		out = g.zodAs("out", value)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "func() %s {\n", g.goType(to))
	fmt.Fprintf(&b, "zs := %s\n", expr)
	fmt.Fprintf(&b, "p := &%s{}\n", lit(sh.Props))
	if f := field(sh.Props, "version"); f != nil {
		fmt.Fprintf(&b, "p.%s = %s\n", f.GoName, g.convert("1.0", check.Number, slot(f)))
	}
	if f := field(sh.Props, "vendor"); f != nil {
		fmt.Fprintf(&b, "p.%s = %s\n", f.GoName, g.convert(`"zod"`, check.String, slot(f)))
	}
	vf := field(sh.Props, "validate")
	fmt.Fprintf(&b, "p.%s = func(v any) %s {\n", vf.GoName, g.goType(sh.Result))
	b.WriteString("out, zerr := godeZParse(zs, v)\nif zerr != nil {\n")
	issues := field(sh.Failure, "issues")
	fmt.Fprintf(&b, "issues := %s{}\n", g.goType(issues.Type))
	b.WriteString("for _, zi := range zerr.Issues {\n")
	fmt.Fprintf(&b, "i := &%s{}\n", lit(sh.Issue))
	if f := field(sh.Issue, "message"); f != nil {
		fmt.Fprintf(&b, "i.%s = %s\n", f.GoName, g.convert("zi.Message", check.String, slot(f)))
	}
	if f := field(sh.Issue, "path"); f != nil {
		fmt.Fprintf(&b, "i.%s = %s\n", f.GoName, g.convert("zi.Path", check.ArrayOf(check.Unknown), slot(f)))
	}
	b.WriteString("issues = append(issues, i)\n}\n")
	fmt.Fprintf(&b, "f := &%s{}\nf.%s = %s\nreturn f\n}\n", lit(sh.Failure), issues.GoName, g.convert("issues", issues.Type, slot(issues)))
	vfield := field(sh.Success, "value")
	fmt.Fprintf(&b, "s := &%s{}\ns.%s = %s\nreturn s\n}\n", lit(sh.Success), vfield.GoName, g.convert(out, value, slot(vfield)))
	sf := field(to, "~standard")
	fmt.Fprintf(&b, "return &%s{%s: p}\n}()", lit(to), sf.GoName)
	return b.String()
}
