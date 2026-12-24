package gen

import (
	"fmt"
	"go/types"
	"math"
	"strconv"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
	"github.com/Gode-Ts/gode-compiler/internal/v8math"
)

// seq evaluates n operands left to right. When a later operand needs
// statements of its own, earlier operands are saved in temporaries first,
// so those statements cannot change values already evaluated.
func (g *gen) seq(n int, f func(i int) string) []string {
	vals := make([]string, n)
	pres := make([]string, n)
	last := -1
	for i := 0; i < n; i++ {
		pres[i] = g.capture(func() { vals[i] = f(i) })
		if pres[i] != "" {
			last = i
		}
	}
	for i := 0; i < n; i++ {
		g.out.WriteString(pres[i])
		if i < last && !isStable(vals[i]) {
			tmp := g.temp()
			g.line("%s := %s", tmp, vals[i])
			vals[i] = tmp
		}
	}
	return vals
}

// isStable reports whether x is a literal or a temporary, which later
// statements cannot change.
func isStable(x string) bool {
	switch x {
	case "nil", "true", "false", `""`:
		return true
	}
	if strings.HasPrefix(x, "godeT") && isSimple(x) {
		return true
	}
	if _, err := strconv.ParseFloat(x, 64); err == nil {
		return true
	}
	if _, err := strconv.Unquote(x); err == nil {
		return true
	}
	return false
}

func (g *gen) typeOf(e syntax.Expr) *check.Type {
	if s, ok := g.subst[e]; ok {
		return s.t
	}
	if t := g.info.Types[e]; t != nil {
		return t
	}
	return check.Invalid
}

// substitute stands for an expression already evaluated: the receiver of
// x?.method(), once it is known to be there. With no code, it changes only
// the type: the call's own, before it may be undefined.
type substitute struct {
	code string
	t    *check.Type
}

// optionalCall writes x?.method(...): the call when x is there.
func (g *gen) optionalCall(e *syntax.CallExpr, ci *check.CallInfo) string {
	m := e.Fn.(*syntax.MemberExpr)
	nt := ci.OptRecv
	tmp := g.temp()
	g.line("%s := %s", tmp, g.expr(m.X))
	inner := tmp
	if !nt.Elem.IsReference() && nt.Elem.Kind != check.KStruct {
		inner = "*" + tmp
	}
	t := g.typeOf(e)
	res := ""
	if t.Kind != check.KVoid {
		res = g.temp()
		g.line("var %s %s", res, g.goType(t))
	}
	g.line("if %s != nil {", tmp)
	if g.subst == nil {
		g.subst = map[syntax.Expr]substitute{}
	}
	g.subst[m.X] = substitute{inner, nt.Elem}
	g.subst[e] = substitute{"", ci.Inner}
	saved := ci.OptRecv
	ci.OptRecv = nil
	v := g.call(e)
	ci.OptRecv = saved
	delete(g.subst, m.X)
	delete(g.subst, e)
	switch {
	case res != "":
		g.line("%s = %s", res, g.convert(v, ci.Inner, t))
	case v != "":
		g.line("%s", v)
	}
	g.line("}")
	return res
}

// valueAs evaluates e for a slot of type t.
func (g *gen) valueAs(e syntax.Expr, t *check.Type) string {
	// xs[i] read as T | undefined is undefined past the end, as in
	// JavaScript, where Go would panic.
	if ix, ok := e.(*syntax.IndexExpr); ok && !ix.Optional && t.Kind == check.KNullable {
		if xt := g.typeOf(ix.X); xt.Kind == check.KArray && check.Identical(xt.Elem, t.Elem) {
			v := g.seq(2, func(i int) string { return g.expr([]syntax.Expr{ix.X, ix.Index}[i]) })
			g.helper("godeIndexOpt")
			if t.Elem.IsReference() {
				return "godeIndexRef(" + v[0] + ", " + v[1] + ")"
			}
			return "godeIndexOpt(" + v[0] + ", " + v[1] + ")"
		}
	}
	if g.info.NarrowValues[e] {
		// A prop of an object with more properties: a copy of the
		// component's.
		saved := g.narrow
		g.narrow = true
		defer func() { g.narrow = saved }()
	}
	return g.convert(g.expr(e), g.typeOf(e), t)
}

// expr returns the Go expression for e. Work that Go cannot express inline,
// such as checking the error of a call, is written as statements before the
// statement being built.
func (g *gen) expr(e syntax.Expr) string {
	if s, ok := g.subst[e]; ok && s.code != "" {
		return s.code
	}
	if lit, ok := e.(*syntax.NumberLit); ok && lit.BigInt {
		g.helper("godeBig")
		return "godeBigLit(" + strconv.Quote(lit.Text) + ")"
	}
	if v, ok := constNumber(e); ok {
		return g.number(v)
	}
	switch e := e.(type) {
	case *syntax.JSXElement:
		return g.jsx(e)
	case *syntax.JSXText:
		return strconv.Quote(e.Value)
	case *syntax.Ident:
		return g.ident(e)
	case *syntax.StringLit:
		return strconv.Quote(e.Value)
	case *syntax.AssignExpr:
		// The assignment runs first; the value is the target read after
		// it, or before it for x++ and x--.
		if e.Postfix {
			old := g.temp()
			g.line("%s := %s", old, g.expr(e.Assign.Target))
			g.assign(e.Assign)
			return old
		}
		g.assign(e.Assign)
		v := g.expr(e.Assign.Target)
		if t := g.info.Types[e.Assign.Target]; t != nil && t.Kind == check.KNullable && g.typeOf(e).Kind != check.KNullable && !t.Elem.IsReference() {
			// the value just assigned, which is not null
			return "*" + paren(v)
		}
		return v
	case *syntax.AssertExpr:
		t := g.typeOf(e)
		switch g.info.Asserts[e] {
		case "same":
			return g.valueAs(e.X, t)
		case "nonnull":
			xt := g.typeOf(e.X)
			x := g.expr(e.X)
			if xt.Kind != check.KNullable {
				return g.convert(x, xt, t)
			}
			if !xt.Elem.IsReference() {
				x = "*" + paren(x)
			}
			return g.convert(x, xt.Elem, t)
		case "narrow":
			// row as RideRow: a copy of RideRow's properties.
			x := g.expr(e.X)
			saved := g.narrow
			g.narrow = true
			defer func() { g.narrow = saved }()
			return g.convert(x, g.typeOf(e.X), t)
		case "complete":
			// value as Payload, of a Partial<Payload>: each property, a
			// missing one's zero value.
			src := g.typeOf(e.X)
			v := g.temp()
			g.line("%s := %s", v, g.expr(e.X))
			set := map[string]string{}
			for _, f := range t.Struct.Fields {
				var sf *check.Field
				for _, h := range src.Struct.Fields {
					if h.Name == f.Name {
						sf = h
					}
				}
				x := v + "." + sf.GoName
				if g.fieldType(src.Struct, sf) != g.fieldType(t.Struct, f) {
					// An optional property Go holds as a pointer: its
					// value, as the code checked it is there.
					g.helper("godeDerefAny")
					x = "godeDerefAny(" + x + ")"
				}
				set[f.GoName] = x
			}
			return "&" + strings.TrimPrefix(g.goType(t), "*") + "{" + keyedFields(t.Struct, set) + "}"
		case "dynamic":
			return g.asFromUnknown(g.expr(e.X), t)
		case "adapt":
			// client as unknown as Port: the port's value of the instance.
			inner := e.X.(*syntax.AssertExpr).X
			return g.adaptClass(g.typeOf(inner), t) + "(" + g.expr(inner) + ")"
		case "adaptLoose":
			inner := e.X.(*syntax.AssertExpr).X
			return g.adaptLoose(g.typeOf(inner), t) + "(" + g.expr(inner) + ")"
		case "members":
			return g.resultUnionAs(g.expr(e.X), g.typeOf(e.X), t)
		case "globalThis":
			// The process's one object of the type.
			g.helper("godeGlobalOf")
			return "godeGlobalOf[" + strings.TrimPrefix(g.goType(t), "*") + "]()"
		case "downcast":
			// user as AppUser: the object's properties, read as t's.
			xt := g.typeOf(e.X)
			return g.asFromUnknown(g.toAny(g.expr(e.X), xt), t)
		case "raw":
			// value as unknown of a value narrowed from unknown: its Go
			// variable, an any.
			if sym := g.info.Uses[e.X.(*syntax.Ident)]; sym != nil {
				return sym.GoName
			}
			return g.expr(e.X)
		case "view":
			// err as Partial<AppError>: the properties it has.
			g.helper("godeView")
			return "godeView[" + g.goType(t) + "](" + g.expr(e.X) + ")"
		}
		return g.expr(e.X)
	case *syntax.RegexLit:
		g.helper("godeRegExp")
		return "godeRxLit(" + strconv.Quote(e.Pattern) + ", " + strconv.Quote(e.Flags) + ")"
	case *syntax.BoolLit:
		return strconv.FormatBool(e.Value)
	case *syntax.NullLit:
		return "nil"
	case *syntax.TemplateLit:
		vals := g.seq(len(e.Exprs), func(i int) string { return g.str(e.Exprs[i]) })
		var parts []string
		for i, text := range e.Parts {
			if text != "" {
				parts = append(parts, strconv.Quote(text))
			}
			if i < len(e.Exprs) {
				parts = append(parts, vals[i])
			}
		}
		if len(parts) == 0 {
			return `""`
		}
		return strings.Join(parts, " + ")
	case *syntax.BinaryExpr:
		return g.binary(e)
	case *syntax.UnaryExpr:
		return g.unary(e)
	case *syntax.CondExpr:
		t := g.typeOf(e)
		tmp := g.temp()
		cond := g.cond(e.Cond)
		g.line("var %s %s", tmp, g.goType(t))
		g.line("if %s {", cond)
		g.line("%s = %s", tmp, g.valueAs(e.Then, t))
		g.line("} else {")
		g.line("%s = %s", tmp, g.valueAs(e.Else, t))
		g.line("}")
		return tmp
	case *syntax.MemberExpr:
		return g.member(e)
	case *syntax.IndexExpr:
		return g.index(e)
	case *syntax.CallExpr:
		return g.call(e)
	case *syntax.AwaitExpr:
		if g.info.AwaitPromises[e] {
			return g.awaitPromise(e)
		}
		return g.expr(e.X)
	case *syntax.NewExpr:
		if elem := g.info.NewPromises[e]; elem != nil {
			return g.newPromise(e, elem)
		}
		if cn := g.info.CtorNews[e]; cn != nil {
			return g.ctorNew(cn)
		}
		if t := g.info.GoNews[e]; t != nil {
			if p, ok := t.GoT.(*types.Pointer); ok {
				return "new(" + g.goTypeString(p.Elem()) + ")"
			}
			return g.goTypeString(t.GoT) + "{}"
		}
		if e.Name == "Date" && g.info.News[e] == nil {
			return g.newDate(e)
		}
		if e.Name == "Array" && g.info.News[e] == nil {
			t := g.typeOf(e)
			return fmt.Sprintf("make(%s, int(%s))", g.goType(t), g.expr(e.Args[0]))
		}
		if e.Name == "RegExp" && g.info.News[e] == nil {
			return g.regexNew(e)
		}
		if e.Name == "Intl.NumberFormat" {
			// The locales and options as they are now.
			locales, opts := g.numberFormatArgs(e.Args)
			if !isSimple(locales) {
				tmp := g.temp()
				g.line("%s := %s", tmp, locales)
				locales = tmp
			}
			o := g.temp()
			g.line("%s := %s", o, opts)
			return fmt.Sprintf("(&GodeIntlNumberFormat{Format: func(n float64) string { return godeNumFormat(n, %s, %s) }})", locales, o)
		}
		if e.Name == "Intl.DateTimeFormat" {
			locales, table, zone := g.dateFormat(e, e.Args)
			if !isSimple(locales) {
				tmp := g.temp()
				g.line("%s := %s", tmp, locales)
				locales = tmp
			}
			g.helper("godeDateParts")
			part := strings.TrimPrefix(g.goType(check.ArrayOf(g.typeOf(e).Struct.Fields[1].Type.Func.Result.Elem)), "[]")
			return fmt.Sprintf("(&GodeIntlDateTimeFormat{Format: func(d *godeDate) string { return godeDateFormat(d, %s, %s, %s) }, "+
				"FormatToParts: func(d *godeDate) []%s { var out []%s; for _, p := range godeDateParts(d, %s, %s, %s) { out = append(out, &%s{Type: p[0], Value: p[1]}) }; return out }})",
				locales, table, zone, part, part, locales, table, zone, strings.TrimPrefix(part, "*"))
		}
		if (e.Name == "Map" || e.Name == "Set") && g.info.News[e] == nil {
			return g.newCollection(e)
		}
		if t := g.typeOf(e); e.Name == "WeakSet" && t.Kind == check.KSet && t.Weak {
			g.helper("godeWeakSet")
			return "godeNewWeakSet()"
		}
		if fi := g.info.News[e]; fi != nil && fi.Ctor {
			args := g.argsOf(e.Args, fi.Type)
			return g.checkErr(fi.GoName+"("+strings.Join(args, ", ")+")", &check.Func{Result: g.typeOf(e), Throws: fi.Type.Throws})
		}
		if fi := g.info.News[e]; fi != nil {
			g.markNPMCallbacks(e.Args, fi)
			return g.checkErr(g.npmName(fi)+"("+strings.Join(g.args(e.Args, fi.Type.Params), ", ")+")", fi.Type)
		}
		return g.errorValue(e)
	case *syntax.ObjectRest:
		// { a, ...rest } = x: x's other properties, copied.
		x := g.expr(e.X)
		st := g.typeOf(e).Struct
		set := map[string]string{}
		for _, f := range st.Fields {
			set[f.GoName] = paren(x) + "." + f.GoName
		}
		return "&" + g.structBody(st) + "{" + keyedFields(st, set) + "}"
	case *syntax.ObjectLit:
		if t := g.typeOf(e); check.IsObjectUnion(t) {
			return g.unionSpread(e, t)
		}
		return g.object(e)
	case *syntax.ArrayLit:
		t := g.typeOf(e)
		if t.Kind == check.KSet || t.Kind == check.KMap {
			// [] where an empty Set or Map stands for it (x ?? []).
			g.collectionType(t)
			if t.Kind == check.KMap {
				return "godeNewMap[" + g.goType(t.Key) + ", " + g.goType(t.Elem) + "]()"
			}
			return "godeNewSet[" + g.goType(t.Elem) + "]()"
		}
		if t.Kind == check.KTuple {
			elems := g.seq(len(e.Elems), func(i int) string { return g.valueAs(e.Elems[i], t.Members[i]) })
			return g.tupleLit(elems, t)
		}
		return g.elemList(e.Elems, t.Elem)
	case *syntax.ArrowFunc:
		if e.Ref != nil && e.Expr == nil {
			return g.expr(e.Ref) // a function value that is not npm's
		}
		return g.arrow(e, nil)
	}
	panic(fmt.Sprintf("gen: unexpected expression %T", e))
}

func (g *gen) ident(e *syntax.Ident) string {
	if i, ok := g.info.ClientRefs[e]; ok {
		// A client component as a value: the browser's, by its index.
		g.helper("godeClientRef")
		return fmt.Sprintf("godeClientRef{C: %d}", i)
	}
	sym := g.info.Uses[e]
	if sym == nil {
		panic("gen: unresolved identifier " + e.Name)
	}
	if sym.Kind == check.SymClass {
		// The class as a value.
		return g.typeOf(e).Ref.GoName
	}
	if sym.Kind == check.SymGlobalConst {
		g.use("math")
		return sym.GoName
	}
	if sym.Kind == check.SymLib && sym.GoName == "godeRandomUUID" && g.typeOf(e).Kind == check.KFunc {
		// randomUUID as a value.
		g.helper("godeRandomUUID")
		return "godeRandomUUID"
	}
	if sym.Kind == check.SymGo {
		return g.fromGo(g.goObj(sym.GoObj), sym.GoObj.Type())
	}
	if sym.Kind == check.SymFunc {
		if impl, ok := g.impl[sym.Func]; ok {
			return impl
		}
		// An async function as a value takes its caller's context, as
		// the function does.
		return sym.GoName
	}
	if g.builders[sym] {
		return fmt.Sprintf("godeBuilderString(&%s, &%s)", sym.GoName, g.builderHint[sym])
	}
	if from := sym.NarrowedFrom; from != nil {
		if sym.Type.Kind == check.KLib && (check.NonNull(from.Type).Kind == check.KError || from.Type.Kind == check.KUnknown) {
			// catch (e) { if (e instanceof z.ZodError) ... }
			return sym.GoName + ".(" + g.goType(sym.Type) + ")"
		}
		if to := check.ClassOf(sym.Type); to != nil && check.NonNull(from.Type).Kind == check.KError {
			// catch (e) { if (e instanceof HttpError) ... }
			return sym.GoName + ".(godeIs" + to.GoName + ").godeAs" + to.GoName + "()"
		}
		if f := check.NonNull(from.Type); (check.IsObjectUnion(f) || check.IsMixedUnion(f)) && sym.Type.Kind != check.KOneOf && sym.Type.Kind != check.KUnknown {
			if sym.Type.Kind == check.KNullable && !sym.Type.Elem.IsReference() && g.goType(sym.Type) == "*"+g.goType(sym.Type.Elem) {
				// Not an array, of string | string[] | undefined: the
				// string the union holds, or nothing.
				g.helper("godeAsPtr")
				return "godeAsPtr[" + g.goType(sym.Type.Elem) + "](" + sym.GoName + ")"
			}
			if sym.Type.Kind == check.KNullable {
				// Not a string, of string | Record | undefined: the
				// Record, or nothing.
				g.helper("godeAsOr")
				return "godeAsOr[" + g.goType(sym.Type) + "](" + sym.GoName + ")"
			}
			if ci := check.ClassOf(sym.Type); ci != nil && ci.Hierarchy() {
				// client instanceof Failure, of Client | Error, or value
				// instanceof File, of string | Blob: the instance as the
				// class it was made of, which the union may hold as its
				// base.
				g.helper("godeSelfOf")
				return "godeSelfOf(" + sym.GoName + ").(godeIs" + ci.GoName + ").godeAs" + ci.GoName + "()"
			}
			// s.kind === "circle": the member's struct.
			return sym.GoName + ".(" + g.goType(sym.Type) + ")"
		}
		if fc, to := check.ClassOf(from.Type), check.ClassOf(sym.Type); fc != nil && to != nil && fc != to && to.IsA(fc) {
			// x instanceof C: the instance's C.
			return sym.GoName + ".godeSelf.(godeIs" + to.GoName + ").godeAs" + to.GoName + "()"
		}
	}
	if sym.NarrowedFrom != nil && sym.NarrowedFrom.Type.Kind == check.KUnknown {
		if check.AsFromUnknown(sym.Type) {
			// isRecord(value), Array.isArray(value): the any as one.
			return g.asFromUnknown(sym.GoName, sym.Type)
		}
		if ci := check.ClassOf(sym.Type); ci != nil && ci.Hierarchy() {
			// error instanceof DomainError: the DomainError a class under
			// it embeds.
			return sym.GoName + ".(godeIs" + ci.GoName + ").godeAs" + ci.GoName + "()"
		}
		// typeof x === "string": the Go variable is an any.
		return sym.GoName + ".(" + g.goType(sym.Type) + ")"
	}
	if sym.NarrowedFrom != nil && !sym.Type.IsReference() {
		// Narrowed nullable primitive: the Go variable is a pointer.
		return "*" + sym.GoName
	}
	return sym.GoName
}

// asFromUnknown reads the unknown x as t, which a check narrowed it to:
// the value itself when Go holds it as t, a copy otherwise (a struct of the
// program as a Record, a parsed object as a struct).
func (g *gen) asFromUnknown(x string, t *check.Type) string {
	if check.NonNull(t).Kind == check.KCtor {
		// A class, read through a class type: nil if it is not one.
		g.helper("godeClass")
		return "godeCtorOf(" + x + ")"
	}
	if ci := check.ClassOf(check.NonNull(t)); ci != nil && ci.Hierarchy() {
		// An instance of the class or of one under it, or the object
		// of an interface one was made into.
		g.helper("godeSelfOf")
		return fmt.Sprintf("func() *%s {\nif c, ok := godeSelfOf(%s).(godeIs%s); ok {\nreturn c.godeAs%s()\n}\nreturn nil\n}()", ci.GoName, x, ci.GoName, ci.GoName)
	}
	if ci := check.ClassOf(check.NonNull(t)); ci != nil && ci.Struct != nil {
		// An instance of the class, or the object of an interface one
		// was made into.
		g.helper("godeSelfOf")
		g.helper("godeAs")
		return fmt.Sprintf("godeAs[%s](godeSelfOf(%s))", g.goType(t), x)
	}
	if u := check.NonNull(t); check.HasMethods(u) || u.Kind == check.KStruct && u.Struct.Class == nil && !u.Struct.External && !check.JSONReadable(u) {
		return g.interfaceFromAny(u.Struct) + "(" + x + ")"
	}
	if u := check.NonNull(t); check.IsObjectUnion(u) {
		// The member its tag property names, or that fits it.
		return g.unionDecoder(u) + "(" + x + ")"
	}
	g.helper("godeAs")
	return fmt.Sprintf("godeAs[%s](%s)", g.goType(t), x)
}

// ---- numbers ----

// constNumber folds numeric constant expressions with float64 arithmetic,
// as JavaScript evaluates them. Go would fold them exactly instead
// (0.1 + 0.2 == 0.3), and treat 7 / 2 as integer division.
func constNumber(e syntax.Expr) (float64, bool) {
	switch e := e.(type) {
	case *syntax.NumberLit:
		if e.BigInt {
			return 0, false
		}
		return e.Value, true
	case *syntax.UnaryExpr:
		x, ok := constNumber(e.X)
		if !ok {
			return 0, false
		}
		switch e.Op {
		case "-":
			return -x, true
		case "+":
			return x, true
		}
	case *syntax.BinaryExpr:
		x, ok1 := constNumber(e.X)
		y, ok2 := constNumber(e.Y)
		if !ok1 || !ok2 {
			return 0, false
		}
		switch e.Op {
		case "+":
			return x + y, true
		case "-":
			return x - y, true
		case "*":
			return x * y, true
		case "/":
			return x / y, true
		case "%":
			return math.Mod(x, y), true
		case "**":
			return v8math.Pow(x, y), true
		case "<<", ">>", ">>>", "&", "|", "^":
			return bitwise(e.Op, x, y), true
		}
	}
	return 0, false
}

func (g *gen) number(v float64) string {
	switch {
	case math.IsNaN(v):
		g.use("math")
		return "math.NaN()"
	case math.IsInf(v, 1):
		g.use("math")
		return "math.Inf(1)"
	case math.IsInf(v, -1):
		g.use("math")
		return "math.Inf(-1)"
	case v == 0 && math.Signbit(v):
		g.use("math")
		return "math.Copysign(0, -1)"
	}
	return strconv.FormatFloat(v, 'g', -1, 64)
}

// formatNumber converts a number to a string the way JavaScript does.
func formatNumber(v float64) string {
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
	if abs := math.Abs(v); abs >= 1e21 || abs < 1e-6 {
		s := strconv.FormatFloat(v, 'e', -1, 64)
		mant, exp, _ := strings.Cut(s, "e")
		return mant + "e" + exp[:1] + strings.TrimLeft(exp[1:], "0")
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// ---- conversions to string and boolean ----

// str converts e to a string as JavaScript string conversion does.
func (g *gen) str(e syntax.Expr) string {
	if v, ok := constNumber(e); ok {
		return strconv.Quote(formatNumber(v))
	}
	return g.strOf(g.expr(e), g.typeOf(e))
}

func (g *gen) strOf(x string, t *check.Type) string {
	if ci := check.ClassOf(t); ci != nil && t.Kind == check.KStruct && ci.IsError() {
		return g.strOf(g.convert(x, t, check.ErrorT), check.ErrorT)
	}
	if m := check.Stringer(t); m != nil {
		// Its toString(), the instance's own.
		recv := x
		if check.ClassOf(t).Dispatches(m.MemberKey()) {
			recv = paren(x) + ".godeSelf.(" + virtName(m) + ")"
		}
		return g.checkErr(recv+"."+m.GoName+"()", m.Type)
	}
	if check.IsMixedUnion(t) {
		g.helper("godeStrPrim")
		return "godeStrPrim(" + x + ")"
	}
	switch t.Kind {
	case check.KUnknown:
		g.helper("godeStrPrim")
		return "godeStrPrim(" + x + ")"
	case check.KString:
		return x
	case check.KNumber:
		g.helper("godeNumStr")
		return "godeNumStr(" + x + ")"
	case check.KBool:
		g.use("strconv")
		return "strconv.FormatBool(" + x + ")"
	case check.KError:
		g.helper("godeErrString")
		return "godeErrString(" + x + ")"
	case check.KDate, check.KRegExp, check.KSymbol, check.KBigInt:
		return paren(x) + ".String()"
	case check.KMap, check.KSet:
		// "" + m is [object Map].
		if !isSimple(x) {
			g.line("_ = %s", x)
		}
		return strconv.Quote("[object " + map[bool]string{true: "Map", false: "Set"}[t.Kind == check.KMap] + "]")
	case check.KNullable:
		g.helper("godeNullStr")
		tmp := g.temp()
		g.line("%s := %s", tmp, x)
		elem := "*" + tmp
		if t.Elem.IsReference() {
			elem = tmp
		}
		missing := `"null"`
		if t.Undef {
			missing = `"undefined"`
		}
		return fmt.Sprintf("godeNullStr(%s != nil, %s, func() string { return %s })", tmp, missing, g.strOf(elem, t.Elem))
	}
	g.helper("godeJSON")
	return "godeJSON(" + x + ")"
}

// cond returns e as a Go bool, following JavaScript truthiness.
func (g *gen) cond(e syntax.Expr) string {
	if ix, ok := e.(*syntax.IndexExpr); ok && check.IsArrayLookup(g.info, e) {
		// rows[0] ? ... : ...: false where 0 is not an index of rows,
		// as JavaScript reads undefined there. In a function, so that
		// it is read only where the condition is.
		g.helper("godeIndexIn")
		var body strings.Builder
		saved := g.out
		g.out = &body
		xs := g.expr(ix.X)
		if !isSimple(xs) {
			tx := g.temp()
			g.line("%s := %s", tx, xs)
			xs = tx
		}
		g.line("i, ok := godeIndexIn(%s, len(%s))", g.expr(ix.Index), xs)
		g.line("if !ok {\nreturn false\n}")
		g.line("return %s", g.truthy(xs+"[i]", g.typeOf(e)))
		g.out = saved
		return "func() bool {\n" + body.String() + "}()"
	}
	return g.truthy(g.expr(e), g.typeOf(e))
}

func (g *gen) truthy(x string, t *check.Type) string {
	switch t.Kind {
	case check.KBool, check.KInvalid:
		return x
	case check.KNumber:
		g.helper("godeTruthy")
		return "godeTruthy(" + x + ")"
	case check.KString:
		return paren(x) + ` != ""`
	case check.KNullable:
		if g.goType(t) == "any" {
			g.helper("godeTruthyAny")
			return "godeTruthyAny(" + x + ")"
		}
		if t.Elem.IsReference() || t.Elem.Kind == check.KStruct {
			return paren(x) + " != nil"
		}
		tmp := x
		if !isSimple(x) {
			tmp = g.temp()
			g.line("%s := %s", tmp, x)
		}
		return fmt.Sprintf("%s != nil && %s", tmp, g.truthy("*"+tmp, t.Elem))
	case check.KUnknown:
		g.helper("godeTruthyAny")
		return "godeTruthyAny(" + x + ")"
	}
	// Objects, arrays and functions are always truthy.
	if !isSimple(x) {
		g.line("_ = %s", x)
	}
	return "true"
}

// isSimple reports whether x is a name or a selector, safe to repeat.
func isSimple(x string) bool {
	for i := 0; i < len(x); i++ {
		ch := x[i]
		if !(ch == '_' || ch == '.' || ch == '*' || ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9') {
			return false
		}
	}
	return x != ""
}

// paren wraps x in parentheses unless it is a single operand.
func paren(x string) string {
	if isSimple(x) || isCallLike(x) {
		return x
	}
	return "(" + x + ")"
}

// isCallLike reports whether x is a call or a literal with balanced
// brackets and no top-level spaces.
func isCallLike(x string) bool {
	depth := 0
	inStr := false
	for i := 0; i < len(x); i++ {
		ch := x[i]
		switch {
		case inStr:
			if ch == '\\' {
				i++
			} else if ch == '"' {
				inStr = false
			}
		case ch == '"':
			inStr = true
		case ch == '(' || ch == '[' || ch == '{':
			depth++
		case ch == ')' || ch == ']' || ch == '}':
			depth--
		case ch == ' ' || ch == '\n':
			if depth == 0 {
				return false
			}
		}
	}
	return depth == 0
}

// ---- operators ----

var goPrec = map[string]int{
	"*": 5, "/": 5,
	"+": 4, "-": 4,
	"==": 3, "!=": 3, "===": 3, "!==": 3, "<": 3, "<=": 3, ">": 3, ">=": 3,
	"&&": 2, "||": 1,
}

// operand writes a binary operand, parenthesized when Go precedence needs.
func (g *gen) operand(parent string, e syntax.Expr, right bool) string {
	x := g.expr(e)
	if b, ok := e.(*syntax.BinaryExpr); ok {
		if _, folded := constNumber(b); !folded {
			pc, ok1 := goPrec[b.Op]
			pp, ok2 := goPrec[parent]
			if ok1 && ok2 && (pc < pp || pc == pp && right) && !isCallLike(x) {
				return "(" + x + ")"
			}
		}
	}
	return x
}

func (g *gen) binary(e *syntax.BinaryExpr) string {
	if g.info.NeverNull[e] {
		// Of a value already known not to be missing.
		if e.Op == "!=" || e.Op == "!==" {
			return "true"
		}
		return "false"
	}
	t := g.typeOf(e)
	if s, ok := g.bigBinary(e); ok {
		return s
	}
	switch e.Op {
	case "in":
		return g.inOp(e)
	case "instanceof":
		ci := g.info.InstanceOf[e]
		x := g.expr(e.X)
		xt := g.typeOf(e.X)
		nullable := xt.Kind == check.KNullable
		if nt := g.info.NarrowTypes[e]; nt != nil && nt.Kind == check.KDate && ci == nil {
			// value instanceof Date: Go holds a *godeDate.
			if xt.Kind == check.KDate {
				return paren(x) + " != nil"
			}
			return fmt.Sprintf("func() bool { _, ok := any(%s).(*godeDate); return ok }()", x)
		}
		if g.info.ErrorNames[e] == "Promise" {
			// A promise Go holds is its settled value.
			if _, ok := e.X.(*syntax.Ident); ok {
				return "false"
			}
			return fmt.Sprintf("func() bool { _ = %s; return false }()", x)
		}
		if name := g.info.ErrorNames[e]; name != "" {
			g.helper("godeErrName")
			if xt.Kind == check.KUnknown {
				return fmt.Sprintf("func() bool { err, ok := %s.(error); return ok && godeErrName(err) == %q }()", x, name)
			}
			if nullable || xt.Kind == check.KError {
				if !isSimple(x) {
					tmp := g.temp()
					g.line("%s := %s", tmp, x)
					x = tmp
				}
				return fmt.Sprintf("%s != nil && godeErrName(%s) == %q", x, g.convert(x, xt, check.ErrorT), name)
			}
			return fmt.Sprintf("godeErrName(%s) == %q", g.convert(x, xt, check.ErrorT), name)
		}
		if gc := g.info.InstanceOfGeneric[e]; gc != nil {
			// x instanceof G of a generic class: of one of its instances.
			return g.instanceOfAny(g.instanceSrc(x, xt), func(ci *check.ClassInfo) bool { return ci.InstanceOf(gc) })
		}
		if xt.Kind == check.KStruct && check.ClassOf(xt) == nil && xt.Struct.Implemented && ci != nil {
			// handler instanceof C of a port: the instance it was made of.
			return g.instanceOfAny(g.instanceSrc(x, xt), func(k *check.ClassInfo) bool { return k == ci })
		}
		if xt.Kind == check.KUnknown || check.IsMixedUnion(check.NonNull(xt)) {
			// An unknown, or a mixed union, client | Error or string |
			// File, is one where Go holds one.
			if ci == nil {
				return fmt.Sprintf("func() bool { _, ok := %s.(error); return ok }()", x)
			}
			g.helper("godeInstOf")
			if !ci.Hierarchy() {
				return "godeInstOf[*" + ci.GoName + "](" + x + ")"
			}
			return "godeInstOf[godeIs" + ci.GoName + "](" + x + ")"
		}
		if ci == nil || check.ClassOf(xt) != nil && check.ClassOf(xt).IsA(ci) {
			// Always one, unless null.
			if nullable {
				return paren(x) + " != nil"
			}
			g.line("_ = %s", x)
			return "true"
		}
		if !isSimple(x) {
			tmp := g.temp()
			g.line("%s := %s", tmp, x)
			x = tmp
		}
		g.helper("godeInstOf")
		self := x + ".godeSelf"
		if check.NonNull(xt).Kind == check.KError {
			self = x
		}
		test := "godeInstOf[godeIs" + ci.GoName + "](" + self + ")"
		if nullable {
			return "(" + x + " != nil && " + test + ")"
		}
		return test
	case "&&", "||":
		return g.logical(e, t)
	case "??":
		return g.coalesce(e, t)
	case "%":
		g.use("math")
		v := g.seq(2, func(i int) string { return g.expr([]syntax.Expr{e.X, e.Y}[i]) })
		return fmt.Sprintf("math.Mod(%s, %s)", v[0], v[1])
	case "<<", ">>", ">>>", "&", "|", "^":
		v := g.seq(2, func(i int) string { return g.expr([]syntax.Expr{e.X, e.Y}[i]) })
		return g.bitwiseOp(e.Op, v[0], v[1])
	case "**":
		g.helper(mathHelper("Pow"))
		v := g.seq(2, func(i int) string { return g.expr([]syntax.Expr{e.X, e.Y}[i]) })
		return fmt.Sprintf("%s(%s, %s)", mathHelper("Pow"), v[0], v[1])
	case "+":
		if t.Kind == check.KString {
			v := g.seq(2, func(i int) string { return g.strOperand([]syntax.Expr{e.X, e.Y}[i]) })
			return v[0] + " + " + v[1]
		}
	case "===", "==", "!==", "!=":
		return g.equality(e)
	case "<", "<=", ">", ">=":
		if g.typeOf(e.X).Kind == check.KUnknown || g.typeOf(e.Y).Kind == check.KUnknown {
			// A union of primitives: JavaScript's comparison of values.
			v := g.seq(2, func(i int) string { return g.expr([]syntax.Expr{e.X, e.Y}[i]) })
			g.helper("godeRel")
			return fmt.Sprintf("godeRel(%q, %s, %s)", e.Op, v[0], v[1])
		}
		if g.typeOf(e.X).Kind == check.KDate {
			// Dates compare by their time.
			v := g.seq(2, func(i int) string { return paren(g.expr([]syntax.Expr{e.X, e.Y}[i])) + ".ms" })
			return v[0] + " " + e.Op + " " + v[1]
		}
	}
	v := g.operands(e)
	return v[0] + " " + e.Op + " " + v[1]
}

func (g *gen) operands(e *syntax.BinaryExpr) []string {
	return g.seq(2, func(i int) string {
		if i == 0 {
			return g.operand(e.Op, e.X, false)
		}
		return g.operand(e.Op, e.Y, true)
	})
}

func (g *gen) strOperand(e syntax.Expr) string {
	if b, ok := e.(*syntax.BinaryExpr); ok && b.Op == "+" && g.typeOf(b).Kind == check.KString {
		return g.expr(b)
	}
	s := g.str(e)
	if !isCallLike(s) && !isSimple(s) {
		return "(" + s + ")"
	}
	return s
}

func (g *gen) equality(e *syntax.BinaryExpr) string {
	negate := e.Op == "!==" || e.Op == "!="
	op := "=="
	if negate {
		op = "!="
	}
	x, y := g.typeOf(e.X), g.typeOf(e.Y)
	strict := e.Op == "===" || e.Op == "!=="
	if y.Kind == check.KNull {
		return g.nullCompare(g.expr(e.X), x, y, strict, negate)
	}
	if check.NonNull(x).Kind == check.KFunc && check.NonNull(y).Kind == check.KFunc {
		v := g.seq(2, func(i int) string { return g.expr([]syntax.Expr{e.X, e.Y}[i]) })
		g.helper("godeSameFunc")
		if negate {
			return "!godeSameFunc(" + v[0] + ", " + v[1] + ")"
		}
		return "godeSameFunc(" + v[0] + ", " + v[1] + ")"
	}
	if x.Kind == check.KNull {
		return g.nullCompare(g.expr(e.Y), y, x, strict, negate)
	}
	if fx, fy := check.NonNull(x), check.NonNull(y); check.IsClassValue(fx) && check.IsClassValue(fy) && (fx.Kind == check.KCtor || fy.Kind == check.KCtor) {
		// Classes, one of a class type: the classes they hold.
		v := g.seq(2, func(i int) string { return g.expr([]syntax.Expr{e.X, e.Y}[i]) })
		g.helper("godeClass")
		return fmt.Sprintf("godeClassOf(%s) %s godeClassOf(%s)", v[0], op, v[1])
	}
	xNullPrim := x.Kind == check.KNullable && !x.Elem.IsReference()
	yNullPrim := y.Kind == check.KNullable && !y.Elem.IsReference()
	not := ""
	if negate {
		not = "!"
	}
	if xNullPrim || yNullPrim {
		v := g.seq(2, func(i int) string { return g.expr([]syntax.Expr{e.X, e.Y}[i]) })
		switch {
		case xNullPrim && yNullPrim:
			g.helper("godeEqPtrs")
			return fmt.Sprintf("%sgodeEqPtrs(%s, %s)", not, v[0], v[1])
		case xNullPrim:
			g.helper("godeEqPtr")
			return fmt.Sprintf("%sgodeEqPtr(%s, %s)", not, v[0], g.typedConst(v[1], y))
		default:
			g.helper("godeEqPtr")
			return fmt.Sprintf("%sgodeEqPtr(%s, %s)", not, v[1], g.typedConst(v[0], x))
		}
	}
	v := g.operands(e)
	if g.goType(x) == "any" && g.goType(y) != "any" && (x.Kind != check.KUnknown || y.Kind != check.KUnknown) {
		// An unknown, or a mixed union, string | File, held as any:
		// compared with a value of the primitive's own type.
		return v[0] + " " + op + " any(" + g.typedConst(v[1], y) + ")"
	}
	if g.goType(y) == "any" && g.goType(x) != "any" && (x.Kind != check.KUnknown || y.Kind != check.KUnknown) {
		return "any(" + g.typedConst(v[0], x) + ") " + op + " " + v[1]
	}
	if x.Kind == check.KUnknown && y.Kind != check.KUnknown {
		// Go compares the any with a value of the primitive's own type:
		// numbers are float64, as unknown values hold them.
		return v[0] + " " + op + " any(" + g.typedConst(v[1], y) + ")"
	}
	if y.Kind == check.KUnknown && x.Kind != check.KUnknown {
		return "any(" + g.typedConst(v[0], x) + ") " + op + " " + v[1]
	}
	return v[0] + " " + op + " " + v[1]
}

// nullCompare is x == null, x === undefined and their negations. An
// unknown holds null and undefined apart: godeNull and nil.
func (g *gen) nullCompare(x string, xt, lit *check.Type, strict, negate bool) string {
	op := "=="
	if negate {
		op = "!="
	}
	if g.goType(xt) != "any" {
		return paren(x) + " " + op + " nil"
	}
	g.helper("godeNull")
	if xt.Kind == check.KNull && !(strict && lit.Undef) {
		// null, as written or held in a property of null: nil or
		// godeNull.
		if negate {
			return "!godeNullish(" + x + ")"
		}
		return "godeNullish(" + x + ")"
	}
	switch {
	case !strict && negate:
		return "!godeNullish(" + x + ")"
	case !strict:
		return "godeNullish(" + x + ")"
	case lit.Undef:
		return paren(x) + " " + op + " nil"
	}
	return paren(x) + " " + op + " godeNull"
}

// logical writes && and ||, which evaluate their right side only when
// needed and, in JavaScript, produce one of their operands.
func (g *gen) logical(e *syntax.BinaryExpr, t *check.Type) string {
	xt := g.typeOf(e.X)
	if t.Kind == check.KBool && (xt.Kind == check.KBool || g.info.CondLogic[e]) {
		side := func(x syntax.Expr, right bool) string {
			if g.typeOf(x).Kind == check.KBool {
				return g.operand(e.Op, x, right)
			}
			return "(" + g.cond(x) + ")"
		}
		left := side(e.X, false)
		var right string
		pre := g.capture(func() { right = side(e.Y, true) })
		if pre == "" {
			return left + " " + e.Op + " " + right
		}
		tmp := g.temp()
		g.line("%s := %s", tmp, left)
		if e.Op == "&&" {
			g.line("if %s {", tmp)
		} else {
			g.line("if !%s {", tmp)
		}
		g.out.WriteString(pre)
		g.line("%s = %s", tmp, right)
		g.line("}")
		return tmp
	}
	// x || fallback with a non-boolean x
	x := g.expr(e.X)
	if !isSimple(x) {
		tx := g.temp()
		g.line("%s := %s", tx, x)
		x = tx
	}
	tmp := g.temp()
	g.line("var %s %s", tmp, g.goType(t))
	g.line("if %s {", g.truthy(x, xt))
	g.line("%s = %s", tmp, g.narrowTo(x, xt, t))
	g.line("} else {")
	g.line("%s = %s", tmp, g.valueAs(e.Y, t))
	g.line("}")
	return tmp
}

// narrowTo converts x, known not to be null, from type from to type to.
func (g *gen) narrowTo(x string, from, to *check.Type) string {
	if from.Kind == check.KNullable && to.Kind != check.KNullable && !from.Elem.IsReference() {
		return "*" + x
	}
	return g.convert(x, from, to)
}

func (g *gen) coalesce(e *syntax.BinaryExpr, t *check.Type) string {
	tmp := g.temp()
	if _, ok := g.info.Coalesced[e]; ok {
		// passenger ?? driver, of two object types: the union's any of
		// either pointer, nil when both are (not a nil pointer in it).
		x := g.expr(e.X)
		g.line("var %s %s", tmp, g.goType(t))
		g.line("if x := %s; x != nil {\n%s = x\n} else if y := %s; y != nil {\n%s = y\n}", x, tmp, g.expr(e.Y), tmp)
		return tmp
	}
	if check.IsRecordLookup(g.info, e.X) {
		var m, key string
		var rec syntax.Expr
		switch x := e.X.(type) {
		case *syntax.IndexExpr:
			m, key, rec = g.expr(x.X), g.expr(x.Index), x.X
		case *syntax.MemberExpr:
			m, key, rec = g.expr(x.X), strconv.Quote(x.Name), x.X
		}
		elem := g.typeOf(e.X)
		if rt := check.NonNull(g.typeOf(rec)); rt.Kind == check.KRecord {
			// params?.driverId of a Record<string, string> that may be
			// undefined: Lookup reads none of a nil Record, and gives a
			// value of the Record's type.
			elem = rt.Elem
		}
		g.line("var %s %s", tmp, g.goType(t))
		present := "ok"
		if elem.Kind == check.KNullable || elem.Kind == check.KUnknown && len(elem.Members) == 0 {
			present = "ok && v != nil" // a key set to null takes the default too
			if g.goType(elem) == "any" {
				g.helper("godeNull")
				present = "ok && !godeNullish(v)"
			}
		}
		g.line("if v, ok := %s.Lookup(%s); %s {", m, key, present)
		g.line("%s = %s", tmp, g.narrowTo("v", elem, t))
		g.line("} else {")
		g.line("%s = %s", tmp, g.valueAs(e.Y, t))
		g.line("}")
		return tmp
	}
	if check.IsArrayLookup(g.info, e.X) {
		// xs[i] ?? d: d when i is not an index of xs, or xs[i] is null.
		ix := e.X.(*syntax.IndexExpr)
		elem := g.typeOf(e.X)
		xs := g.expr(ix.X)
		if !isSimple(xs) {
			tx := g.temp()
			g.line("%s := %s", tx, xs)
			xs = tx
		}
		g.helper("godeIndexIn")
		g.line("var %s %s", tmp, g.goType(t))
		cond := fmt.Sprintf("i, ok := godeIndexIn(%s, len(%s)); ok", g.expr(ix.Index), xs)
		if elem.Kind == check.KNullable {
			cond += fmt.Sprintf(" && %s[i] != nil", xs)
		}
		g.line("if %s {", cond)
		g.line("%s = %s", tmp, g.narrowTo(xs+"[i]", elem, t))
		g.line("} else {")
		g.line("%s = %s", tmp, g.valueAs(e.Y, t))
		g.line("}")
		return tmp
	}
	xt := g.typeOf(e.X)
	if xt.Kind == check.KUnknown && len(xt.Members) == 0 {
		// An unknown value, Go's any: nil is undefined, godeNull null.
		x := g.expr(e.X)
		if !isSimple(x) {
			tx := g.temp()
			g.line("%s := %s", tx, x)
			x = tx
		}
		g.helper("godeNull")
		g.line("var %s %s", tmp, g.goType(t))
		g.line("if !godeNullish(%s) {", x)
		g.line("%s = %s", tmp, g.convert(x, xt, t))
		g.line("} else {")
		g.line("%s = %s", tmp, g.valueAs(e.Y, t))
		g.line("}")
		return tmp
	}
	if xt.Kind == check.KNull {
		// A property of null, { content: null }: always the default.
		g.line("_ = %s", g.expr(e.X))
		return g.valueAs(e.Y, t)
	}
	if xt.Kind != check.KNullable {
		return g.expr(e.X) // never null: the default is never used
	}
	x := g.expr(e.X)
	if !isSimple(x) {
		tx := g.temp()
		g.line("%s := %s", tx, x)
		x = tx
	}
	g.line("var %s %s", tmp, g.goType(t))
	if g.goType(xt) == "any" {
		g.helper("godeNull")
		g.line("if !godeNullish(%s) {", x)
	} else {
		g.line("if %s != nil {", x)
	}
	g.line("%s = %s", tmp, g.narrowTo(x, xt, t))
	g.line("} else {")
	g.line("%s = %s", tmp, g.valueAs(e.Y, t))
	g.line("}")
	return tmp
}

func (g *gen) unary(e *syntax.UnaryExpr) string {
	if e.Op == "delete" {
		if recv, key, ok := g.recordTarget(e.X); ok {
			return recv + ".Delete(" + key + ")"
		}
		m := e.X.(*syntax.MemberExpr)
		g.line("%s.%s = nil", g.expr(m.X), g.info.Members[m].Field.GoName)
		return "true"
	}
	switch e.Op {
	case "!":
		c := g.cond(e.X)
		if x, ok := strings.CutSuffix(c, " != nil"); ok && isSimple(x) {
			return x + " == nil"
		}
		return "!" + paren(c)
	case "-":
		if check.IsBigInt(g.typeOf(e.X)) {
			g.helper("godeBig")
			return "godeBigNeg(" + g.expr(e.X) + ")"
		}
		return "-" + paren(g.expr(e.X))
	case "~":
		g.helper("godeI32")
		return "float64(^godeI32(" + g.expr(e.X) + "))"
	case "+":
		x := g.expr(e.X)
		switch g.typeOf(e.X).Kind {
		case check.KString:
			g.helper("godeToNumber")
			return "godeToNumber(" + x + ")"
		case check.KBool:
			g.helper("godeBoolNum")
			return "godeBoolNum(" + x + ")"
		case check.KDate:
			return paren(x) + ".ms"
		}
		return x
	case "typeof":
		if g.info.TypeofFuncs[e] {
			return `"function"`
		}
		x := g.expr(e.X)
		t := g.typeOf(e.X)
		if t.Kind == check.KNullable {
			missing := "object" // typeof null
			if t.Undef {
				missing = "undefined"
			}
			v := g.temp()
			g.line("%s := %s", v, x)
			elem := strconv.Quote(typeofName(t.Elem))
			if t.Elem.Kind == check.KUnknown || check.IsMixedUnion(t.Elem) {
				g.helper("godeTypeof")
				elem = "godeTypeof(" + v + ")"
			}
			return fmt.Sprintf("func() string {\nif %s == nil {\nreturn %q\n}\nreturn %s\n}()", v, missing, elem)
		}
		if t.Kind == check.KUnknown || check.IsMixedUnion(t) {
			g.helper("godeTypeof")
			return "godeTypeof(" + x + ")"
		}
		// x is read, as JavaScript does: a variable only typeof reads is
		// used.
		g.line("_ = %s", x)
		return strconv.Quote(typeofName(t))
	}
	panic("gen: unexpected unary operator " + e.Op)
}

var numberConsts = map[string]string{
	"Math.LN2": "math.Ln2", "Math.LN10": "math.Ln10", "Math.LOG2E": "math.Log2E", "Math.LOG10E": "math.Log10E",
	"Math.SQRT2": "math.Sqrt2", "Math.SQRT1_2": "(math.Sqrt2 / 2)",
	"Number.MAX_SAFE_INTEGER": "float64(9007199254740991)", "Number.MIN_SAFE_INTEGER": "float64(-9007199254740991)",
	"Number.EPSILON": "math.Nextafter(1, 2) - 1", "Number.MAX_VALUE": "math.MaxFloat64",
	"Number.MIN_VALUE": "math.SmallestNonzeroFloat64", "Number.POSITIVE_INFINITY": "math.Inf(1)",
	"Number.NEGATIVE_INFINITY": "math.Inf(-1)", "Number.NaN": "math.NaN()",
}

func typeofName(t *check.Type) string {
	switch t.Kind {
	case check.KNumber:
		return "number"
	case check.KString:
		return "string"
	case check.KBool:
		return "boolean"
	case check.KSymbol:
		return "symbol"
	case check.KBigInt:
		return "bigint"
	case check.KFunc, check.KClassRef, check.KCtor:
		return "function"
	}
	return "object"
}

// ---- members ----

func (g *gen) member(e *syntax.MemberExpr) string {
	if info := g.info.Members[e]; info != nil && info.NarrowedTo != nil {
		if check.AsFromUnknown(info.NarrowedTo) {
			return g.asFromUnknown(g.memberRaw(e), info.NarrowedTo)
		}
		if info.NarrowedTo.Kind == check.KNullable {
			// a.b of string | Record<...> | undefined, not a string: the
			// Record, or nothing.
			g.helper("godeAsOr")
			return "godeAsOr[" + g.goType(info.NarrowedTo) + "](" + g.memberRaw(e) + ")"
		}
		// a.b of a union of primitives, which typeof narrowed.
		return paren(g.memberRaw(e)) + ".(" + g.goType(info.NarrowedTo) + ")"
	}
	return g.memberRaw(e)
}

// subclassFields is the classes under ci, ci not among them, that have a
// field named name, with the field.
func subclassFields(ci *check.ClassInfo, name string) (classes []*check.ClassInfo, fields []*check.Field) {
	var walk func(c *check.ClassInfo)
	walk = func(c *check.ClassInfo) {
		for _, sub := range c.Children {
			for _, f := range sub.Struct.Fields {
				if f.Name == name {
					classes = append(classes, sub)
					fields = append(fields, f)
					break
				}
			}
			walk(sub)
		}
	}
	walk(ci)
	return
}

// subfield reads x.name of an instance x of ci where "name" in x held:
// the field of the subclass x is, as an any.
func (g *gen) subfield(x string, ci *check.ClassInfo, name string) string {
	classes, fields := subclassFields(ci, name)
	if len(classes) == 0 || !ci.Hierarchy() {
		if !isSimple(x) {
			g.line("_ = %s", x)
		}
		return "any(nil)"
	}
	var b strings.Builder
	b.WriteString("func() any {\nswitch s := " + paren(x) + ".GodeSelf().(type) {\n")
	for i, sub := range classes {
		ft := fields[i].Type
		if fields[i].Optional {
			ft = check.UndefOf(ft)
		}
		fmt.Fprintf(&b, "case *%s:\nreturn %s\n", sub.GoName, g.convert("s."+fields[i].GoName, ft, check.Unknown))
	}
	b.WriteString("}\nreturn nil\n}()")
	return b.String()
}

func (g *gen) memberRaw(e *syntax.MemberExpr) string {
	if info := g.info.Members[e]; info != nil && info.Builtin == "class.subfield" {
		return g.subfield(g.expr(e.X), info.Class, e.Name)
	}
	if info := g.info.Members[e]; info != nil && info.Builtin == "node:buffer.length" {
		// buf.length: its bytes.
		return "float64(len(" + paren(g.expr(e.X)) + ".b))"
	}
	if info := g.info.Members[e]; info != nil && info.Builtin == "class.name" {
		x := e.X.(*syntax.MemberExpr).X
		ci := check.ClassOf(g.typeOf(x))
		v := g.expr(x)
		if !ci.Hierarchy() {
			if !isSimple(v) {
				g.line("_ = %s", v)
			}
			return strconv.Quote(ci.JSName())
		}
		return paren(v) + ".GodeSelf().(interface{ GodeClass() string }).GodeClass()"
	}
	if !e.Optional && !(g.typeOf(e.X).Kind == check.KNullable && check.InOptChain(e.X)) {
		return g.memberOn(g.expr(e.X), e)
	}
	t := g.typeOf(e)
	xt := g.typeOf(e.X)
	if rec := check.NonNull(xt); rec.Kind == check.KRecord && !check.IsSymbolRecord(rec) && g.info.Members[e] != nil && g.info.Members[e].Builtin == "record.key" {
		// params?.driverId: undefined when the Record is, or has not
		// the key (Lookup reads none of a nil Record).
		return g.optRecordKey(g.expr(e.X), strconv.Quote(e.Name), rec, t)
	}
	x := g.expr(e.X)
	if !isSimple(x) {
		tx := g.temp()
		g.line("%s := %s", tx, x)
		x = tx
	}
	recv := x
	if xt.Kind == check.KNullable && !xt.Elem.IsReference() && xt.Elem.Kind != check.KStruct {
		recv = "*" + x
	}
	tmp := g.temp()
	g.line("var %s %s", tmp, g.goType(t))
	g.line("if %s != nil {", x)
	g.line("%s = %s", tmp, g.convert(g.memberOn(recv, e), g.memberType(e), t))
	g.line("}")
	return tmp
}

// optRecordKey reads the key of the Record rec (nil or not) as t, the
// value or undefined: rec?.k and rec?.[k].
func (g *gen) optRecordKey(rec, key string, rt, t *check.Type) string {
	tmp := g.temp()
	g.line("var %s %s", tmp, g.goType(t))
	g.line("if v, ok := %s.Lookup(%s); ok {", rec, key)
	g.line("%s = %s", tmp, g.convert("v", rt.Elem, t))
	g.line("}")
	return tmp
}

// memberType is the type of the member itself, before ?. makes it
// nullable.
func (g *gen) memberType(e *syntax.MemberExpr) *check.Type {
	info := g.info.Members[e]
	switch {
	case info == nil:
		return check.Invalid
	case info.Field != nil:
		if info.Field.Optional && !g.externalRecv(e) {
			return check.NullableOf(info.Field.Type)
		}
		return info.Field.Type
	case info.Builtin == "string.length", info.Builtin == "array.length":
		return check.Number
	case info.Builtin == "error.message", info.Builtin == "error.name", info.Builtin == "error.stack":
		return check.String
	case info.Builtin == "error.cause":
		return check.Unknown
	case info.Builtin == "match.groups":
		return check.UndefOf(check.MatchGroups)
	case info.Builtin == "symbol.description":
		return check.UndefOf(check.String)
	case info.Builtin == "classref.name", info.Builtin == "ctor.name":
		return check.String
	}
	return check.NonNull(g.typeOf(e))
}

func (g *gen) memberOn(x string, e *syntax.MemberExpr) string {
	info := g.info.Members[e]
	if info == nil {
		panic("gen: unresolved member " + e.Name)
	}
	if strings.HasPrefix(info.Builtin, "regexp.") || strings.HasPrefix(info.Builtin, "match.") {
		g.helper("godeRegExp")
		return g.regexMember(x, info.Builtin)
	}
	if info.ClassGetter != nil {
		return g.checkErr(g.classRecv(paren(x), e.X, info.ClassGetter)+"."+info.ClassGetter.GoName+"()", info.ClassGetter.Type)
	}
	if info.GoField != nil {
		return g.fromGo(paren(x)+"."+info.GoField.Name(), info.GoField.Type())
	}
	switch info.Builtin {
	case "unknown.prop":
		// value.execute where "execute" in value held.
		g.helper("godeGetProp")
		return "godeGetProp(" + x + ", " + strconv.Quote(e.Name) + ")"
	case "ctor.static":
		// page.render of a class type: the class's static method.
		g.helper("godeGetProp")
		v := "godeGetProp(" + x + ", " + strconv.Quote(e.Name) + ")"
		if ft := info.Field.Type; ft.Kind == check.KFunc {
			g.helper("godeFuncAs")
			return "godeFuncAs[" + g.goType(ft) + "](" + v + ")"
		}
		return g.fromAny(v, info.Field.Type)
	case "classref.name":
		return paren(x) + ".name"
	case "ctor.name":
		return paren(x) + ".class.name"
	case "symbol.description":
		return paren(x) + ".Description()"
	case "string.length":
		g.helper("godeStrLen")
		return "godeStrLen(" + x + ")"
	case "array.length":
		return "float64(len(" + x + "))"
	case "tuple.length":
		if !isSimple(x) {
			tmp := g.temp()
			g.line("%s := %s", tmp, x)
			x = tmp
		}
		return "float64(" + g.tupleLen(x, g.typeOf(e.X)) + ")"
	case "error.message":
		return x + ".Error()"
	case "error.name":
		g.helper("godeErrName")
		return "godeErrName(" + x + ")"
	case "error.cause":
		g.helper("godeErrCause")
		return "godeErrCause(" + x + ")"
	case "error.stack":
		g.helper("godeErrStack")
		return "godeErrStack(" + x + ")"
	case "record.key":
		return fmt.Sprintf("%s.Get(%q)", x, e.Name)
	case "collection.size":
		return "float64(" + paren(x) + ".Len())"
	case "Date.now":
		// Date.now as a value: a function of the time now.
		g.helper("godeNow")
		return "func() float64 { return godeNow() }"
	case "Object.prototype":
		g.helper("godeProto")
		return "any(godeObjectProto)"
	case "Math.PI":
		g.use("math")
		return "math.Pi"
	case "Math.E":
		g.use("math")
		return "math.E"
	}
	if c, ok := numberConsts[info.Builtin]; ok {
		g.use("math")
		return c
	}
	if info.Lib != "" {
		return g.libMember(x, e, info)
	}
	if info.Getter != nil {
		return g.checkErr(g.npmName(info.Getter)+"("+x+")", info.Getter.Type)
	}
	if info.Absent {
		// A property the constraint of a type parameter has optional and
		// its type argument has not: undefined.
		return fmt.Sprintf("func(_ %s) %s {\nreturn %s\n}(%s)", g.goType(g.typeOf(e.X)), g.goType(g.typeOf(e)), g.zero(g.typeOf(e)), x)
	}
	if info.Union != nil {
		return g.unionGetter(info.Union, info.Field) + "(" + x + ")"
	}
	if info.Field != nil {
		if strings.HasPrefix(x, "*") {
			x = "(" + x + ")"
		}
		if check.HasGetter(g.typeOf(e.X), info.Field.Name) {
			// A property an object may give with a getter: read through it.
			return x + ".GodeGet" + info.Field.GoName + "()"
		}
		v := x + "." + info.Field.GoName
		// a.b checked not null, whose Go field is a pointer
		if info.Narrowed {
			if t := g.memberType(e); t.Kind == check.KNullable && !t.Elem.IsReference() {
				return "*" + v
			}
		}
		return v
	}
	panic("gen: unsupported member " + e.Name)
}

// ---- object literals and arrows ----

// computedObject builds { tab, [pageParam]: page } of an object type: the
// object of its other properties, then the property its key names.
func (g *gen) computedObject(co *check.ComputedObject) string {
	tmp := g.temp()
	g.line("%s := %s", tmp, g.object(co.Base))
	for _, p := range co.Props {
		key := g.temp()
		g.line("%s := %s", key, g.expr(p.Key))
		ft := check.NonNull(p.Fields[0].Type)
		v := g.temp()
		g.line("%s := %s", v, g.valueAs(p.Value, ft))
		g.line("switch %s {", key)
		for _, f := range p.Fields {
			to := ft
			if !ft.IsReference() {
				to = check.NullableOf(ft) // an optional property: a pointer
			}
			g.line("case %s:\n%s.%s = %s", strconv.Quote(f.Name), tmp, f.GoName, g.convert(v, ft, to))
		}
		g.line("}")
	}
	return tmp
}

func (g *gen) object(e *syntax.ObjectLit) string {
	if co := g.info.Computed[e]; co != nil {
		return g.computedObject(co)
	}
	t := g.typeOf(e)
	spread := false
	for _, p := range e.Props {
		spread = spread || p.Spread
	}
	if t.Kind == check.KRecord {
		g.goType(t) // the helper
		elem := g.goType(t.Elem)
		for _, p := range e.Props {
			spread = spread || p.KeyExpr != nil
		}
		if !spread {
			if len(e.Props) == 0 {
				return "godeNewRecord[" + elem + "]()"
			}
			vals := g.seq(len(e.Props), func(i int) string { return g.valueAs(e.Props[i].Value, t.Elem) })
			keys := make([]string, len(e.Props))
			for i, p := range e.Props {
				keys[i] = strconv.Quote(p.Key)
			}
			return fmt.Sprintf("godeRecordFrom([]string{%s}, []%s{%s})", strings.Join(keys, ", "), elem, strings.Join(vals, ", "))
		}
		tmp := g.temp()
		g.line("%s := godeNewRecord[%s]()", tmp, elem)
		for _, p := range e.Props {
			if p.Spread {
				src := g.temp()
				g.line("%s := %s", src, g.expr(p.Value))
				if g.info.UnknownSpreads[p.Value] {
					// An unknown value's properties, those it has.
					g.helper("godeEntriesOf")
					g.line("godeEntriesOf(%s, func(k string, v any) {\n%s.Set(k, %s)\n})", src, tmp, g.convert("v", check.Unknown, t.Elem))
					continue
				}
				if st := check.NonNull(g.typeOf(p.Value)); st.Kind == check.KStruct {
					// An object's properties, those it has; of undefined,
					// none.
					g.fresh(src, st)
					maybe := g.typeOf(p.Value).Kind == check.KNullable
					if maybe {
						g.line("if %s != nil {", src)
					}
					for _, f := range st.Struct.Fields {
						if f.GoName == "" || f.Private {
							continue
						}
						ft := f.Type
						if f.Optional {
							ft = check.NullableOf(ft)
						}
						set := fmt.Sprintf("%s.Set(%q, %s)", tmp, f.Name, g.convert(src+"."+f.GoName, ft, t.Elem))
						if f.Optional {
							set = fmt.Sprintf("if %s.%s != nil {\n%s\n}", src, f.GoName, set)
						}
						g.line("%s", set)
					}
					if maybe {
						g.line("}")
					}
					continue
				}
				loop := fmt.Sprintf("for _, k := range %s.Keys() {\n%s.Set(k, %s.Get(k))\n}", src, tmp, src)
				if g.typeOf(p.Value).Kind == check.KNullable {
					// Of undefined, nothing.
					loop = "if " + src + " != nil {\n" + loop + "\n}"
				}
				g.line("%s", loop)
				continue
			}
			if p.KeyExpr != nil {
				// { [k]: v }: the key, then the value.
				key := g.expr(p.KeyExpr)
				if g.typeOf(p.KeyExpr).Kind == check.KNumber {
					g.helper("godeNumStr")
					key = "godeNumStr(" + key + ")"
				}
				k := g.temp()
				g.line("%s := %s", k, key)
				g.line("%s.Set(%s, %s)", tmp, k, g.valueAs(p.Value, t.Elem))
				continue
			}
			g.line("%s.Set(%q, %s)", tmp, p.Key, g.valueAs(p.Value, t.Elem))
		}
		return tmp
	}
	st := t.Struct
	typeName := st.GoName
	if st.Name == "" {
		typeName = g.structBody(st)
	}
	addr := "&"
	if st.External {
		addr = ""
	}
	field := func(key string) *check.Field {
		for _, f := range st.Fields {
			if f.Name == key {
				return f
			}
		}
		panic("gen: unknown field " + key)
	}
	slot := func(f *check.Field) *check.Type {
		if f.Optional && !st.External {
			return check.NullableOf(f.Type)
		}
		return f.Type
	}
	getter := func(p *syntax.Prop) string {
		f := field(p.Key)
		return g.valueAs(p.Value, &check.Type{Kind: check.KFunc, Func: &check.Func{Result: slot(f)}})
	}
	if !spread {
		vals := g.seq(len(e.Props), func(i int) string {
			if e.Props[i].Getter {
				return getter(e.Props[i])
			}
			return g.valueAs(e.Props[i].Value, slot(field(e.Props[i].Key)))
		})
		set := map[string]string{}
		var getters []string
		for i, p := range e.Props {
			if p.Getter {
				getters = append(getters, "godeGet"+field(p.Key).GoName+": "+vals[i])
				continue
			}
			set[field(p.Key).GoName] = vals[i]
		}
		fields := keyedFields(st, set)
		if len(getters) > 0 {
			fields = strings.Join(append([]string{fields}[:min(1, len(fields))], getters...), ", ")
		}
		return addr + typeName + "{" + fields + "}"
	}
	tmp := g.temp()
	g.line("%s := %s{}", tmp, typeName)
	for i, p := range e.Props {
		if p.Spread && g.info.LitSpreads[p.Value] {
			// ...(ok ? { a: 1 } : {}): the fields set where it says.
			set := func(lit syntax.Expr) {
				for _, q := range lit.(*syntax.ObjectLit).Props {
					f := field(q.Key)
					g.line("%s.%s = %s", tmp, f.GoName, g.valueAs(q.Value, slot(f)))
				}
			}
			if c, ok := p.Value.(*syntax.CondExpr); ok {
				g.line("if %s {", g.cond(c.Cond))
				set(c.Then)
				if len(c.Else.(*syntax.ObjectLit).Props) > 0 {
					g.line("} else {")
					set(c.Else)
				}
				g.line("}")
			} else {
				set(p.Value)
			}
			continue
		}
		if p.Spread {
			src := g.expr(p.Value)
			nullable := g.typeOf(p.Value).Kind == check.KNullable
			srcType := check.NonNull(g.typeOf(p.Value))
			if srcType.Struct == st && i == 0 && !nullable {
				// {...base, ...}: a copy of base, of the values its
				// getters give.
				if check.HasGetters(srcType) {
					s := g.temp()
					g.line("%s := %s", s, src)
					g.fresh(s, srcType)
					src = s
				}
				if !st.External {
					src = "*" + paren(src)
				}
				g.line("%s = %s", tmp, src)
				for _, f := range getterFields(st) {
					g.line("%s.godeGet%s = nil", tmp, f.GoName)
				}
				continue
			}
			if nullable {
				// ...options, which may be undefined: nothing then.
				if !isSimple(src) {
					s := g.temp()
					g.line("%s := %s", s, src)
					src = s
				}
				g.line("if %s != nil {", src)
			}
			// A different type: copy the fields no later property replaces.
			later := map[string]bool{}
			for _, q := range e.Props[i+1:] {
				if !q.Spread {
					later[q.Key] = true
				}
			}
			if !isSimple(src) {
				s := g.temp()
				g.line("%s := %s", s, src)
				src = s
			}
			g.fresh(src, srcType)
			for _, f := range srcType.Struct.Fields {
				if later[f.Name] || !hasField(st, f.Name) {
					// Replaced later, or a property of a wider object the
					// type does not keep.
					continue
				}
				to := fieldNamed(st, f.Name)
				if f.Optional && !srcType.Struct.External && !(to.Optional && !st.External) {
					// ...partial: only the properties it has.
					from := check.NullableOf(f.Type)
					g.line("if %s.%s != nil {\n%s.%s = %s\n}", src, f.GoName, tmp, to.GoName, g.narrowTo(src+"."+f.GoName, from, to.Type))
					continue
				}
				if f.Optional && !srcType.Struct.External {
					// Optional in both: copied when it is there.
					g.line("if %s.%s != nil {\n%s.%s = %s.%s\n}", src, f.GoName, tmp, to.GoName, src, f.GoName)
					continue
				}
				// lockToken: string into lockToken: string | null.
				g.line("%s.%s = %s", tmp, to.GoName, g.convert(src+"."+f.GoName, f.Type, slot(to)))
			}
			if nullable {
				g.line("}")
			}
			continue
		}
		f := field(p.Key)
		if p.Getter {
			g.line("%s.godeGet%s = %s", tmp, f.GoName, getter(p))
			continue
		}
		if st.Getters[f.Name] {
			// A value set after a spread that gave the property's getter.
			g.line("%s.godeGet%s = nil", tmp, f.GoName)
		}
		g.line("%s.%s = %s", tmp, f.GoName, g.valueAs(p.Value, slot(f)))
	}
	return addr + tmp
}

// arrow writes a function literal. want, when given, is the callback type
// the caller passes it as, which may have more parameters than the arrow
// declares.
func (g *gen) arrow(e *syntax.ArrowFunc, want *check.Func) string {
	if g.info.Settled[e] && g.settling != e {
		// The argument of a parameter declared Promise<T>: run where the
		// call is made, as JavaScript starts it, and passed as a function
		// of what it gave, its value or its error, for the function to
		// raise where it reads it.
		outer := g.settling
		g.settling = e
		fn := g.arrow(e, want)
		g.settling = outer
		f := g.temp()
		g.line("%s := %s", f, fn)
		g.use("context")
		res := g.info.Arrows[e].Type.Result
		if res.Kind == check.KVoid {
			err := g.temp()
			g.line("%s := %s(ctx)", err, f)
			return fmt.Sprintf("func(context.Context) error { return %s }", err)
		}
		v, err := g.temp(), g.temp()
		g.line("%s, %s := %s(ctx)", v, err, f)
		return fmt.Sprintf("func(context.Context) (%s, error) { return %s, %s }", g.goType(res), v, err)
	}
	if h := g.info.Hoists[e]; h != nil {
		g.line("%s := %s", h.Sym.GoName, g.expr(h.Value))
	}
	info := g.info.Arrows[e]
	fn := info.Type
	if want == nil {
		want = fn
	}
	params := make([]string, len(want.Params))
	var picks []string
	for i, p := range want.Params {
		name := "_"
		if i < len(info.Params) {
			name = info.Params[i].GoName
		}
		params[i] = name + " " + g.goType(p)
		if want.Rest && i == len(want.Params)-1 {
			if info.RestPicks {
				// (x, y) => ... called with a rest: each its element.
				name = "gode_rest"
				for k, sym := range info.Params[min(i, len(info.Params)):] {
					picks = append(picks, fmt.Sprintf("var %s %s", sym.GoName, g.goType(sym.Type)),
						fmt.Sprintf("if len(gode_rest) > %d { %s = gode_rest[%d] }", k, sym.GoName, k))
				}
			}
			params[i] = name + " ..." + g.goType(p.Elem)
		}
	}
	ownCtx := fn.Async && !g.capturesCtx[e]
	if ownCtx {
		// It runs in the context of its caller.
		g.use("context")
		params = append([]string{"ctx context.Context"}, params...)
	}
	sig := fmt.Sprintf("func(%s)%s", strings.Join(params, ", "), g.results(fn))
	saved := g.fn
	g.fn = &fnState{result: fn.Result, hasErr: fn.Throws || fn.Async, npmHeld: g.npmCallbacks[e], panics: info.Panics}
	if info.Inline && saved != nil && saved.npmHeld {
		g.fn.npmHeld = true // runs within the call, as the code around it
	}
	if ownCtx {
		g.fn.ctx = "ctx"
	} else if fn.Async && saved != nil {
		g.fn.ctx = saved.ctx
	}
	body := g.capture(func() {
		for _, l := range picks {
			g.line("%s", l)
		}
		if rt := info.RestTuple; rt != nil {
			// (...args: [A, B]): the tuple of its parameters.
			n := len(rt.Type.Members)
			var elems []string
			for _, sym := range info.Params[len(info.Params)-n:] {
				elems = append(elems, sym.GoName)
			}
			g.line("%s := %s", rt.GoName, g.tupleLit(elems, rt.Type))
			g.line("_ = %s", rt.GoName)
		}
		g.paramDefaults(info.Defaults)
		if e.Expr != nil {
			g.returnStmt(&syntax.ReturnStmt{Pos: e.Pos, Value: e.Expr})
			return
		}
		g.stmts(e.Body.Stmts)
		if g.fn.hasErr && fn.Result.Kind == check.KVoid && !endsInExit(e.Body.Stmts) {
			g.line("return nil")
		} else if fn.Result.Kind == check.KUnknown && len(fn.Result.Members) == 0 && !endsInExit(e.Body.Stmts) {
			// A block read as a function of a result of unknown (a
			// listener's): falling off its end gives undefined.
			if g.fn.hasErr {
				g.line("return nil, nil")
			} else {
				g.line("return nil")
			}
		}
	})
	g.fn = saved
	return sig + " {\n" + body + "}"
}

func hasField(st *check.Struct, name string) bool {
	for _, f := range st.Fields {
		if f.Name == name {
			return true
		}
	}
	return false
}

func fieldNamed(st *check.Struct, name string) *check.Field {
	for _, f := range st.Fields {
		if f.Name == name {
			return f
		}
	}
	panic("gen: unknown field " + name)
}

// lookup writes rec[k] or xs[i] read as T | undefined: nil when the key
// or index is not there.
func (g *gen) lookup(e *syntax.IndexExpr) string {
	t := g.typeOf(e)
	xs := g.expr(e.X)
	if !isSimple(xs) {
		tx := g.temp()
		g.line("%s := %s", tx, xs)
		xs = tx
	}
	elem := check.NonNull(g.typeOf(e.X)).Elem
	tmp := g.temp()
	g.line("var %s %s", tmp, g.goType(t))
	if check.NonNull(g.typeOf(e.X)).Kind == check.KRecord {
		g.line("if v, ok := %s.Lookup(%s); ok {", xs, g.expr(e.Index))
	} else {
		g.helper("godeIndexIn")
		g.line("if i, ok := godeIndexIn(%s, len(%s)); ok {", g.expr(e.Index), xs)
		g.line("v := %s[i]", xs)
	}
	g.line("%s = %s", tmp, g.convert("v", elem, t))
	g.line("}")
	return tmp
}

// keyedIndex writes obj[key] with key one of the names of obj's
// properties: the field the key names.
func (g *gen) keyedIndex(e *syntax.IndexExpr, keys []string) string {
	st := check.NonNull(g.typeOf(e.X)).Struct
	x, k := g.temp(), g.temp()
	g.line("%s := %s", x, g.expr(e.X))
	g.line("%s := %s", k, g.expr(e.Index))
	t := g.typeOf(e)
	out := g.temp()
	g.line("var %s %s", out, g.goType(t))
	g.line("switch %s {", k)
	for _, key := range keys {
		g.line("case %s:", strconv.Quote(key))
		g.line("%s = %s.%s", out, x, check.FieldOf(st, key).GoName)
	}
	g.line("}")
	return out
}

// index writes x[i], and a?.[i], which is undefined when a is not there.
func (g *gen) index(e *syntax.IndexExpr) string {
	if check.NonNull(g.typeOf(e.X)).Kind == check.KCtor {
		return g.ctorIndex(e)
	}
	if m := g.info.IndexMembers[e]; m != nil {
		return g.expr(m)
	}
	if call := g.info.IndexCalls[e]; call != nil {
		return g.expr(call)
	}
	if keys := g.info.IndexKeys[e]; keys != nil {
		return g.keyedIndex(e, keys)
	}
	if g.info.Lookups[e] {
		return g.lookup(e)
	}
	xt := g.typeOf(e.X)
	if !e.Optional && !(xt.Kind == check.KNullable && check.InOptChain(e.X)) {
		return g.indexOn(g.expr(e.X), xt, e)
	}
	t := g.typeOf(e)
	if rec := check.NonNull(xt); rec.Kind == check.KRecord && !check.IsSymbolRecord(rec) && check.NonNull(g.typeOf(e.Index)).Kind == check.KString {
		// params?.["k"]: undefined when the Record is, or has not the key.
		x := g.expr(e.X)
		return g.optRecordKey(x, g.expr(e.Index), rec, t)
	}
	x := g.expr(e.X)
	if !isSimple(x) {
		tx := g.temp()
		g.line("%s := %s", tx, x)
		x = tx
	}
	recv := x
	if xt.Kind == check.KNullable && !xt.Elem.IsReference() && xt.Elem.Kind != check.KStruct {
		recv = "*" + x
	}
	inner := check.NonNull(xt)
	var it *check.Type
	switch inner.Kind {
	case check.KArray, check.KRecord:
		it = inner.Elem
	case check.KTuple:
		it = inner.Members[int(e.Index.(*syntax.NumberLit).Value)]
	case check.KString:
		it = check.String
	default:
		it = check.NonNull(t)
	}
	tmp := g.temp()
	g.line("var %s %s", tmp, g.goType(t))
	g.line("if %s != nil {", x)
	g.line("%s = %s", tmp, g.convert(g.indexOn(recv, inner, e), it, t))
	g.line("}")
	return tmp
}

// indexOn writes x[i] on an x of type xt that is there.
func (g *gen) indexOn(x string, xt *check.Type, e *syntax.IndexExpr) string {
	switch check.NonNull(xt).Kind {
	case check.KRecord:
		if check.IsSymbolRecord(check.NonNull(xt)) {
			g.helper("godeSymbolGet")
			return fmt.Sprintf("godeSymbolGet[%s](%s, %s)", g.goType(check.NonNull(xt).Elem), x, g.expr(e.Index))
		}
		return fmt.Sprintf("%s.Get(%s)", x, g.expr(e.Index))
	case check.KTuple:
		return fmt.Sprintf("%s.V%d", x, int(e.Index.(*syntax.NumberLit).Value))
	case check.KString:
		g.helper("godeCharAt")
		return fmt.Sprintf("godeCharAt(%s, %s)", x, g.expr(e.Index))
	case check.KLib:
		return g.libIndex(e, x)
	}
	return fmt.Sprintf("%s[int(%s)]", x, g.expr(e.Index))
}

// bitwiseOp writes a bitwise operator as JavaScript computes it, on the
// 32-bit integers its operands convert to.
func (g *gen) bitwiseOp(op, x, y string) string {
	g.helper("godeI32")
	switch op {
	case "<<":
		return fmt.Sprintf("float64(godeI32(%s) << (uint32(godeI32(%s)) & 31))", x, y)
	case ">>":
		return fmt.Sprintf("float64(godeI32(%s) >> (uint32(godeI32(%s)) & 31))", x, y)
	case ">>>":
		return fmt.Sprintf("float64(uint32(godeI32(%s)) >> (uint32(godeI32(%s)) & 31))", x, y)
	case "&^":
		panic("gen: no &^ in JavaScript")
	}
	return fmt.Sprintf("float64(godeI32(%s) %s godeI32(%s))", x, op, y)
}

// bitwise folds a bitwise operator on constants.
func bitwise(op string, x, y float64) float64 {
	a, b := toInt32(x), toInt32(y)
	switch op {
	case "<<":
		return float64(a << (uint32(b) & 31))
	case ">>":
		return float64(a >> (uint32(b) & 31))
	case ">>>":
		return float64(uint32(a) >> (uint32(b) & 31))
	case "&":
		return float64(a & b)
	case "|":
		return float64(a | b)
	}
	return float64(a ^ b)
}

func toInt32(x float64) int32 {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return 0
	}
	return int32(uint32(int64(math.Mod(math.Trunc(x), 4294967296))))
}

// inOp writes key in obj.
func (g *gen) inOp(e *syntax.BinaryExpr) string {
	v := g.seq(2, func(i int) string { return g.expr([]syntax.Expr{e.X, e.Y}[i]) })
	ot := g.typeOf(e.Y)
	if ot.Kind == check.KRecord {
		g.helper("godeRecordHas")
		return fmt.Sprintf("godeRecordHas(%s, %s)", v[1], g.strOf(v[0], g.typeOf(e.X)))
	}
	name := e.X.(*syntax.StringLit).Value
	if ot.Kind == check.KError {
		switch name {
		case "message", "name", "stack":
			return "(" + v[1] + " != nil)"
		case "cause":
			g.helper("godeErrCause")
			return "(godeErrCause(" + v[1] + ") != nil)"
		}
		g.helper("godeHasProp")
		return fmt.Sprintf("godeHasProp(%s, %q)", v[1], name)
	}
	if ot.Kind == check.KUnknown {
		g.helper("godeHasProp")
		return fmt.Sprintf("godeHasProp(%s, %q)", v[1], name)
	}
	if check.IsObjectUnion(ot) || check.IsMixedUnion(ot) {
		// Whether the member it holds has the property.
		u := g.temp()
		var b strings.Builder
		fmt.Fprintf(&b, "func() bool {\nswitch %s := %s.(type) {\n", u, v[1])
		used, result := false, false
		for _, m := range ot.Members {
			if m.Kind == check.KLib && m.Lib == check.LibResult && !result {
				// A Result of neverthrow: its methods, and value or error
				// as it is ok or not.
				g.helper("godeResult")
				fmt.Fprintf(&b, "case *godeResult:\nreturn %s.GodeHas(%q)\n", u, name)
				used, result = true, true
				continue
			}
			if m.Kind != check.KStruct {
				continue
			}
			var f *check.Field
			for _, mf := range m.Struct.Fields {
				if mf.Name == name && !mf.Private {
					f = mf
				}
			}
			switch {
			case f == nil:
				continue
			case f.Optional || f.Type.Kind == check.KNullable && f.Type.Undef:
				fmt.Fprintf(&b, "case %s:\nreturn %s.%s != nil\n", g.goType(m), u, f.GoName)
				used = true
			default:
				fmt.Fprintf(&b, "case %s:\nreturn true\n", g.goType(m))
			}
		}
		if !used {
			fmt.Fprintf(&b, "default:\n_ = %s\n", u)
		}
		b.WriteString("}\nreturn false\n}()")
		return b.String()
	}
	for _, f := range ot.Struct.Fields {
		if f.Name != name || f.Private {
			continue
		}
		if f.Optional || f.Type.Kind == check.KNullable && f.Type.Undef {
			return paren(v[1]) + "." + f.GoName + " != nil"
		}
		break
	}
	for _, f := range ot.Struct.Fields {
		if f.Name == name && !f.Private {
			if !isSimple(v[1]) {
				g.line("_ = %s", v[1])
			}
			return "true"
		}
	}
	if ci := check.ClassOf(ot); ci != nil && ci.Hierarchy() {
		// "summary" in error: whether error is of a subclass that has it.
		if classes, _ := subclassFields(ci, name); len(classes) > 0 {
			var names []string
			for _, sub := range classes {
				names = append(names, "*"+sub.GoName)
			}
			return fmt.Sprintf("func() bool {\nswitch %s.GodeSelf().(type) {\ncase %s:\nreturn true\n}\nreturn false\n}()", paren(v[1]), strings.Join(names, ", "))
		}
	}
	if !isSimple(v[1]) {
		g.line("_ = %s", v[1])
	}
	return "false"
}

// keyedFields writes the fields of a composite literal of st set to the
// values set has for their Go names, in order: those of an interface it
// extends inside the struct it embeds.
func keyedFields(st *check.Struct, set map[string]string) string {
	var parts []string
	fields := st.Fields
	if e := st.Embeds; e != nil {
		if inner := keyedFields(e, set); inner != "" {
			parts = append(parts, e.GoName+": "+e.GoName+"{"+inner+"}")
		}
		fields = fields[len(e.Fields):]
	}
	for _, f := range fields {
		if v, ok := set[f.GoName]; ok {
			parts = append(parts, f.GoName+": "+v)
		}
	}
	return strings.Join(parts, ", ")
}

// unionSpread writes { ...s, x: v } of an object union: a copy of the
// member s holds, with the properties set.
func (g *gen) unionSpread(e *syntax.ObjectLit, t *check.Type) string {
	props := e.Props[1:]
	vals := g.seq(len(e.Props), func(i int) string {
		if i == 0 {
			return g.expr(e.Props[0].Value)
		}
		f := fieldOf(t.Members[0].Struct, props[i-1].Key)
		return g.typedConst(g.valueAs(props[i-1].Value, f.Type), f.Type)
	})
	for i, v := range vals {
		if !isSimple(v) {
			tmp := g.temp()
			g.line("%s := %s", tmp, v)
			vals[i] = tmp
		}
	}
	out, v, cp := g.temp(), g.temp(), g.temp()
	g.line("var %s %s", out, g.goType(t))
	g.line("switch %s := %s.(type) {", v, vals[0])
	for _, m := range t.Members {
		g.line("case %s:", g.goType(m))
		g.line("%s := *%s", cp, v)
		for i, p := range props {
			g.line("%s.%s = %s", cp, fieldOf(m.Struct, p.Key).GoName, vals[i+1])
		}
		g.line("%s = &%s", out, cp)
	}
	g.line("}")
	return out
}

func fieldOf(st *check.Struct, name string) *check.Field {
	for _, f := range st.Fields {
		if f.Name == name {
			return f
		}
	}
	return nil
}

// instanceSrc is x, of type xt, as the any instanceof reads: the instance
// a port was made of, or the value.
func (g *gen) instanceSrc(x string, xt *check.Type) string {
	if t := check.NonNull(xt); t.Kind == check.KStruct && check.ClassOf(t) == nil && t.Struct.Implemented {
		return paren(x) + ".GodeSelf()"
	}
	return "any(" + x + ")"
}

// instanceOfAny writes whether v, an any, is an instance of a class that
// is picks, or of one under it.
func (g *gen) instanceOfAny(v string, is func(*check.ClassInfo) bool) string {
	var checks []string
	tmp := g.temp()
	g.line("%s := %s", tmp, v)
	g.helper("godeInstOf")
	for _, ci := range g.info.Classes {
		if !is(ci) {
			continue
		}
		if ci.Hierarchy() {
			checks = append(checks, "godeInstOf[godeIs"+ci.GoName+"]("+tmp+")")
		} else {
			checks = append(checks, "godeInstOf[*"+ci.GoName+"]("+tmp+")")
		}
	}
	if len(checks) == 0 {
		g.line("_ = %s", tmp)
		return "false"
	}
	return strings.Join(checks, " || ")
}
