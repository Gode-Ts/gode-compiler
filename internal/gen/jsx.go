package gen

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// JSX is written as React's renderToStaticMarkup writes it: an element
// adds its HTML to a strings.Builder, its static parts joined as one
// string, and its value is the builder's text.

func init() {
	helperDefs["godeEscHTML"] = helperDef{imports: []string{"strings"}, code: `
// godeEscHTML escapes text for HTML, as React does.
var godeHTMLEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;", "'", "&#x27;")

func godeEscHTML(s string) string {
	if !strings.ContainsAny(s, "&<>\"'") {
		return s
	}
	return godeHTMLEscaper.Replace(s)
}
`}
}

// escHTML is godeEscHTML, for the text the compiler knows.
func escHTML(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;", "'", "&#x27;").Replace(s)
}

var voidElements = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true, "input": true,
	"link": true, "meta": true, "param": true, "source": true, "track": true, "wbr": true,
}

// booleanAttrs are the attributes React writes as name="" when true and
// leaves out when false.
var booleanAttrs = map[string]bool{
	"allowFullScreen": true, "async": true, "autoFocus": true, "autoPlay": true, "controls": true, "default": true,
	"defer": true, "disabled": true, "disablePictureInPicture": true, "disableRemotePlayback": true,
	"formNoValidate": true, "hidden": true, "loop": true, "noModule": true, "noValidate": true, "open": true,
	"playsInline": true, "readOnly": true, "required": true, "reversed": true, "scoped": true, "seamless": true,
	"itemScope": true, "checked": true, "multiple": true, "muted": true, "selected": true,
}

// booleanishAttrs take true and false as text.
var booleanishAttrs = map[string]bool{
	"contentEditable": true, "draggable": true, "spellCheck": true, "value": true,
	"autoReverse": true, "externalResourcesRequired": true, "focusable": true, "preserveAlpha": true,
}

// attrNames are the props React writes under another name.
var attrNames = map[string]string{
	"className": "class", "htmlFor": "for", "tabIndex": "tabindex", "autoFocus": "autofocus",
	"acceptCharset": "accept-charset", "httpEquiv": "http-equiv", "defaultValue": "value", "defaultChecked": "checked",
	"strokeWidth": "stroke-width", "strokeLinecap": "stroke-linecap", "strokeLinejoin": "stroke-linejoin",
	"strokeDasharray": "stroke-dasharray", "strokeDashoffset": "stroke-dashoffset", "strokeMiterlimit": "stroke-miterlimit",
	"strokeOpacity": "stroke-opacity", "fillRule": "fill-rule", "fillOpacity": "fill-opacity", "clipRule": "clip-rule",
	"clipPath": "clip-path", "stopColor": "stop-color", "stopOpacity": "stop-opacity", "textAnchor": "text-anchor",
	"dominantBaseline": "dominant-baseline", "fontFamily": "font-family", "fontSize": "font-size", "fontWeight": "font-weight",
	"xlinkHref": "xlink:href", "xmlLang": "xml:lang", "xmlSpace": "xml:space",
}

// unitless are the CSS properties whose numbers take no px.
var unitless = map[string]bool{
	"animationIterationCount": true, "aspectRatio": true, "borderImageOutset": true, "borderImageSlice": true,
	"borderImageWidth": true, "boxFlex": true, "boxFlexGroup": true, "boxOrdinalGroup": true, "columnCount": true,
	"columns": true, "flex": true, "flexGrow": true, "flexPositive": true, "flexShrink": true, "flexNegative": true,
	"flexOrder": true, "gridArea": true, "gridRow": true, "gridRowEnd": true, "gridRowSpan": true, "gridRowStart": true,
	"gridColumn": true, "gridColumnEnd": true, "gridColumnSpan": true, "gridColumnStart": true, "fontWeight": true,
	"lineClamp": true, "lineHeight": true, "opacity": true, "order": true, "orphans": true, "scale": true, "tabSize": true,
	"widows": true, "zIndex": true, "zoom": true, "fillOpacity": true, "floodOpacity": true, "stopOpacity": true,
	"strokeDasharray": true, "strokeDashoffset": true, "strokeMiterlimit": true, "strokeOpacity": true, "strokeWidth": true,
}

// unitlessLiteral is unitless written as a Go map's entries, for the
// helper that writes a style read as the program runs.
func unitlessLiteral() string {
	names := make([]string, 0, len(unitless))
	for n := range unitless {
		names = append(names, strconv.Quote(n)+": true")
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

var upper = regexp.MustCompile(`([A-Z])`)

// cssName is a style property as CSS names it: fontSize is font-size,
// WebkitTransition -webkit-transition, msTransform -ms-transform.
func cssName(p string) string {
	if strings.HasPrefix(p, "--") {
		return p
	}
	s := strings.ToLower(upper.ReplaceAllString(p, "-$1"))
	if strings.HasPrefix(s, "ms-") {
		s = "-" + s
	}
	return s
}

// jsxWriter writes an element's HTML: text known as the compiler runs
// is kept until code needs the builder.
type jsxWriter struct {
	g       *gen
	b       string // the builder, once there is code
	pending strings.Builder
}

func (w *jsxWriter) lit(s string) { w.pending.WriteString(s) }

func (w *jsxWriter) builder() string {
	if w.b == "" {
		w.b = w.g.temp()
		w.g.use("strings")
		w.g.line("var %s strings.Builder", w.b)
	}
	return w.b
}

func (w *jsxWriter) flush() {
	if w.pending.Len() > 0 {
		w.g.line("%s.WriteString(%s)", w.builder(), strconv.Quote(w.pending.String()))
		w.pending.Reset()
	}
}

// code writes the string x.
func (w *jsxWriter) code(x string) {
	w.flush()
	w.g.line("%s.WriteString(%s)", w.builder(), x)
}

func (w *jsxWriter) value() string {
	if w.b == "" {
		return strconv.Quote(w.pending.String())
	}
	w.flush()
	return w.b + ".String()"
}

func (g *gen) jsx(e *syntax.JSXElement) string {
	if info := g.info.JSX[e]; info != nil && info.Ref == nil {
		return g.htmlOf(g.expr(info.Call), g.typeOf(info.Call))
	}
	w := &jsxWriter{g: g}
	g.jsxElement(w, e)
	return w.value()
}

// htmlOf is the HTML of x, a node or nothing.
func (g *gen) htmlOf(x string, t *check.Type) string {
	if t.Kind == check.KNullable {
		g.helper("godeDeref")
		tmp := g.temp()
		g.line("%s := %s", tmp, x)
		v := g.temp()
		g.line("%s := \"\"", v)
		g.line("if %s != nil {", tmp)
		g.line("%s = %s", v, g.narrowTo(tmp, t, t.Elem))
		g.line("}")
		return v
	}
	if t.Kind == check.KNull {
		if !isSimple(x) {
			g.line("_ = %s", x)
		}
		return `""`
	}
	return x
}

func (g *gen) jsxElement(w *jsxWriter, e *syntax.JSXElement) {
	if e.Tag == "" {
		for _, k := range e.Children {
			g.jsxChild(w, k)
		}
		return
	}
	if info := g.info.JSX[e]; info != nil {
		if info.Ref != nil {
			// <Icon className="size-4" />, of a component given as a
			// value: the client component's, rendered.
			g.helper("godeIslandRef")
			ref := g.expr(info.Ref)
			w.code(fmt.Sprintf("godeIslandRef(%s, %s)", ref, g.jsonString(g.expr(info.Props), g.typeOf(info.Props))))
			return
		}
		w.code(g.htmlOf(g.expr(info.Call), g.typeOf(info.Call)))
		return
	}
	tag := e.Tag
	if g.jsxTag != nil {
		if t, ok := g.jsxTag(e); ok {
			tag = t
		}
	}
	w.lit("<" + tag)
	var inner syntax.Expr // dangerouslySetInnerHTML, or a textarea's value
	var last []*syntax.JSXAttr
	selectValue := ""
	for _, a := range e.Attrs {
		if a.Spread {
			g.jsxSpread(w, a.Value)
			continue
		}
		switch a.Name {
		case "key", "ref", "suppressHydrationWarning", "suppressContentEditableWarning", "children":
			if a.Value != nil {
				if v := g.expr(a.Value); !isSimple(v) {
					g.line("_ = %s", v)
				}
			}
			continue
		case "dangerouslySetInnerHTML":
			inner = a.Value.(*syntax.ObjectLit).Props[0].Value
			continue
		case "value", "defaultValue", "checked", "defaultChecked":
			switch tag {
			case "input":
				last = append(last, a)
				continue
			case "textarea":
				if a.Name == "value" || a.Name == "defaultValue" {
					inner = a.Value
					continue
				}
			case "select":
				if a.Name == "value" || a.Name == "defaultValue" {
					selectValue = g.temp()
					g.line("%s := %s", selectValue, g.str(a.Value))
					continue
				}
			}
		}
		g.jsxAttr(w, tag, a)
	}
	// React writes an input's checked, then its value, last.
	sort.SliceStable(last, func(i, j int) bool {
		return strings.Contains(last[i].Name, "hecked") && !strings.Contains(last[j].Name, "hecked")
	})
	for _, a := range last {
		g.jsxAttr(w, tag, a)
	}
	if tag == "option" && g.jsxSelect != "" {
		for _, a := range e.Attrs {
			if a.Name == "value" && a.Value != nil {
				w.flush()
				w.builder() // declared before the branches write to it
				g.line("if %s == %s {", g.jsxSelect, g.str(a.Value))
				w.code(`" selected=\"\""`)
				g.line("}")
			}
		}
	}
	if voidElements[tag] {
		w.lit("/>")
		return
	}
	w.lit(">")
	switch {
	case inner != nil && tag == "textarea":
		g.jsxChild(w, inner)
	case inner != nil:
		w.code(g.expr(inner))
	default:
		saved := g.jsxSelect
		if selectValue != "" {
			g.jsxSelect = selectValue
		}
		for _, k := range e.Children {
			g.jsxChild(w, k)
		}
		g.jsxSelect = saved
	}
	w.lit("</" + tag + ">")
}

func (g *gen) jsxAttr(w *jsxWriter, tag string, a *syntax.JSXAttr) {
	name := a.Name
	if n, ok := attrNames[name]; ok {
		name = n
	}
	if a.Value == nil {
		// <input disabled />: true.
		a = &syntax.JSXAttr{Pos: a.Pos, Name: a.Name, Value: &syntax.BoolLit{Pos: a.Pos, Value: true}}
	}
	if ai := g.info.Actions[a]; ai != nil {
		g.jsxServerAction(w, name, ai)
		return
	}
	if a.Name == "style" {
		g.jsxStyle(w, a.Value)
		return
	}
	booleanish := booleanishAttrs[a.Name] || strings.HasPrefix(a.Name, "aria-") || strings.HasPrefix(a.Name, "data-")
	t := g.typeOf(a.Value)
	switch v := a.Value.(type) {
	case *syntax.StringLit:
		w.lit(" " + name + `="` + escHTML(v.Value) + `"`)
		return
	case *syntax.BoolLit:
		switch {
		case booleanAttrs[a.Name] || booleanAttrs[name]:
			if v.Value {
				w.lit(" " + name + `=""`)
			}
		case booleanish:
			w.lit(" " + name + `="` + strconv.FormatBool(v.Value) + `"`)
		}
		return
	case *syntax.NullLit:
		return
	}
	x := g.expr(a.Value)
	if t.Kind == check.KNullable {
		tmp := g.temp()
		g.line("%s := %s", tmp, x)
		w.flush()
		w.builder() // declared before the branches write to it
		g.line("if %s != nil {", tmp)
		g.jsxAttrValue(w, name, a.Name, g.narrowTo(tmp, t, t.Elem), t.Elem, booleanish)
		w.flush()
		g.line("}")
		return
	}
	g.jsxAttrValue(w, name, a.Name, x, t, booleanish)
}

// jsxSpread writes the attributes of <div {...props}>: each property
// that is there, as the attribute of its name.
func (g *gen) jsxSpread(w *jsxWriter, v syntax.Expr) {
	t := g.typeOf(v)
	obj := g.temp()
	g.line("%s := %s", obj, g.expr(v))
	w.flush()
	w.builder() // declared before the branches write to it
	g.line("if %s != nil {", obj)
	for _, f := range t.Struct.Fields {
		ft := f.Type
		if f.Optional {
			ft = check.NullableOf(ft)
		}
		name := f.Name
		if n, ok := attrNames[name]; ok {
			name = n
		}
		x := obj + "." + f.GoName
		booleanish := booleanishAttrs[f.Name] || strings.HasPrefix(f.Name, "aria-") || strings.HasPrefix(f.Name, "data-")
		if ft.Kind == check.KNullable {
			w.flush()
			w.builder() // declared before the branches write to it
			g.line("if %s != nil {", x)
			g.jsxSpreadValue(w, name, f.Name, g.narrowTo(x, ft, ft.Elem), ft.Elem, booleanish)
			w.flush()
			g.line("}")
			continue
		}
		g.jsxSpreadValue(w, name, f.Name, x, ft, booleanish)
	}
	w.flush()
	g.line("}")
}

func (g *gen) jsxSpreadValue(w *jsxWriter, name, prop, x string, t *check.Type, booleanish bool) {
	switch {
	case prop == "style" && check.StyleObject(t):
		g.jsxStyleObject(w, x, t)
		return
	case prop == "style" && check.StyleRecord(t):
		g.helper("godeStyleRecord")
		w.flush()
		w.builder() // declared before the branches write to it
		g.line("if css := godeStyleRecord(%s); css != \"\" {", x)
		w.lit(` style="`)
		w.code("godeEscHTML(css)")
		w.lit(`"`)
		w.flush()
		g.line("}")
		return
	}
	g.jsxAttrValue(w, name, prop, x, t, booleanish)
}

func (g *gen) jsxAttrValue(w *jsxWriter, name, prop, x string, t *check.Type, booleanish bool) {
	g.helper("godeEscHTML")
	switch t.Kind {
	case check.KBool:
		switch {
		case booleanAttrs[prop] || booleanAttrs[name]:
			w.flush()
			w.builder() // declared before the branches write to it
			g.line("if %s {", x)
			w.lit(" " + name + `=""`)
			w.flush()
			g.line("}")
		case booleanish:
			g.use("strconv")
			w.lit(" " + name + `="`)
			w.code("strconv.FormatBool(" + x + ")")
			w.lit(`"`)
		default:
			if !isSimple(x) {
				g.line("_ = %s", x)
			}
		}
	case check.KNull:
	default:
		w.lit(" " + name + `="`)
		w.code("godeEscHTML(" + g.strOf(x, t) + ")")
		w.lit(`"`)
	}
}

// jsxStyle writes style={{ fontSize: 12 }} as style="font-size:12px".
func (g *gen) jsxStyle(w *jsxWriter, v syntax.Expr) {
	lit, ok := v.(*syntax.ObjectLit)
	if !ok {
		if t := g.typeOf(v); check.StyleObject(t) {
			g.jsxStyleObject(w, g.expr(v), t)
			return
		}
		if t := g.typeOf(v); check.StyleRecord(check.NonNull(t)) {
			// style={toneStyle(status)}, a CSSProperties: its properties
			// as the program wrote them, read as it runs.
			g.helper("godeStyleRecord")
			g.use("strings")
			attr := g.temp()
			g.line("%s := \"\"", attr)
			x := g.expr(v)
			if t.Kind == check.KNullable {
				g.line("if %s != nil {", x)
				x = g.narrowTo(x, t, t.Elem)
			} else {
				g.line("{")
			}
			g.line("if css := godeStyleRecord(%s); css != \"\" {", x)
			g.line("%s = %s + godeEscHTML(css) + %s", attr, strconv.Quote(` style="`), strconv.Quote(`"`))
			g.line("}")
			g.line("}")
			w.code(attr)
			return
		}
		g.jsxAttrValue(w, "style", "style", g.expr(v), g.typeOf(v), false)
		return
	}
	if len(lit.Props) == 0 {
		return
	}
	g.helper("godeEscHTML")
	w.lit(` style="`)
	first := true
	for _, p := range lit.Props {
		sep := ";"
		if first {
			sep = ""
		}
		t := g.typeOf(p.Value)
		switch val := p.Value.(type) {
		case *syntax.StringLit:
			w.lit(sep + cssName(p.Key) + ":" + escHTML(strings.TrimSpace(val.Value)))
			first = false
			continue
		case *syntax.NumberLit:
			s := formatNumber(val.Value)
			if val.Value != 0 && !unitless[p.Key] && !strings.HasPrefix(p.Key, "--") {
				s += "px"
			}
			w.lit(sep + cssName(p.Key) + ":" + s)
			first = false
			continue
		}
		// A value known as the program runs: React leaves out null and
		// booleans; the separator is written before all but the first.
		x := g.expr(p.Value)
		if t.Kind == check.KNullable {
			x = g.htmlNullable(x, t)
			t = t.Elem
		}
		var css string
		switch t.Kind {
		case check.KNumber:
			unit := `"px"`
			if unitless[p.Key] {
				unit = `""`
			}
			g.helper("godeNumStr")
			css = fmt.Sprintf("godeCSSNum(%s, %s)", x, unit)
			g.helper("godeCSSNum")
		default:
			css = "godeEscHTML(strings.TrimSpace(" + g.strOf(x, t) + "))"
			g.use("strings")
		}
		if first {
			w.code(strconv.Quote(cssName(p.Key)+":") + " + " + css)
		} else {
			w.code(strconv.Quote(";"+cssName(p.Key)+":") + " + " + css)
		}
		first = false
	}
	w.lit(`"`)
}

// jsxStyleObject writes the style of an object x of type t, as
// style={styles.page}: its properties, which React writes but for those
// null or missing.
func (g *gen) jsxStyleObject(w *jsxWriter, x string, t *check.Type) {
	if len(t.Struct.Fields) == 0 {
		return
	}
	g.helper("godeEscHTML")
	obj := g.temp()
	g.line("%s := %s", obj, x)
	parts := g.temp()
	g.line("var %s []string", parts)
	for _, f := range t.Struct.Fields {
		ft := f.Type
		if f.Optional && ft.Kind != check.KNullable && !ft.IsReference() {
			ft = check.NullableOf(ft) // Go holds it as a pointer
		}
		v := obj + "." + f.GoName
		var css func(string) string
		switch check.NonNull(ft).Kind {
		case check.KNumber:
			unit := `"px"`
			if unitless[f.Name] || strings.HasPrefix(f.Name, "--") {
				unit = `""`
			}
			g.helper("godeNumStr")
			g.helper("godeCSSNum")
			css = func(x string) string { return fmt.Sprintf("godeCSSNum(%s, %s)", x, unit) }
		default:
			g.use("strings")
			css = func(x string) string { return "godeEscHTML(strings.TrimSpace(" + x + "))" }
		}
		if ft.Kind == check.KNullable {
			g.line("if %s != nil {", v)
			g.line("%s = append(%s, %s + %s)", parts, parts, strconv.Quote(cssName(f.Name)+":"), css(g.narrowTo(v, ft, ft.Elem)))
			g.line("}")
			continue
		}
		g.line("%s = append(%s, %s + %s)", parts, parts, strconv.Quote(cssName(f.Name)+":"), css(v))
	}
	g.use("strings")
	attr := g.temp()
	g.line("%s := \"\"", attr)
	g.line("if len(%s) > 0 {", parts)
	g.line("%s = %s + strings.Join(%s, \";\") + %s", attr, strconv.Quote(` style="`), parts, strconv.Quote(`"`))
	g.line("}")
	w.code(attr)
}

// htmlNullable is a nullable style value, its zero when missing.
func (g *gen) htmlNullable(x string, t *check.Type) string {
	tmp := g.temp()
	g.line("%s := %s", tmp, x)
	v := g.temp()
	g.line("var %s %s", v, g.goType(t.Elem))
	g.line("if %s != nil {", tmp)
	g.line("%s = %s", v, g.narrowTo(tmp, t, t.Elem))
	g.line("}")
	return v
}

func init() {
	helperDefs["godeStyleRecord"] = helperDef{imports: []string{"strings"}, deps: []string{"godeRecord", "godeCSSNum", "godeEscHTML"}, code: `
// godeStyleRecord is the CSS of a style held in a Record, as React writes
// it: each property in order, but those null, true or false, or "".
func godeStyleRecord[T any](r *godeRecord[T]) string {
	var parts []string
	for _, k := range r.keys {
		v, ok := r.Lookup(k)
		if !ok {
			continue
		}
		var css string
		switch v := any(v).(type) {
		case string:
			if v == "" {
				continue
			}
			css = strings.TrimSpace(v)
		case float64:
			unit := "px"
			if godeUnitless[k] || strings.HasPrefix(k, "--") {
				unit = ""
			}
			css = godeCSSNum(v, unit)
		default:
			continue
		}
		parts = append(parts, godeCSSName(k)+":"+css)
	}
	return strings.Join(parts, ";")
}

// godeCSSName is a style property as CSS names it: fontSize is
// font-size, msTransform -ms-transform.
func godeCSSName(p string) string {
	if strings.HasPrefix(p, "--") {
		return p
	}
	var b strings.Builder
	for _, r := range p {
		if r >= 'A' && r <= 'Z' {
			b.WriteByte('-')
			r += 'a' - 'A'
		}
		b.WriteRune(r)
	}
	s := b.String()
	if strings.HasPrefix(s, "ms-") {
		s = "-" + s
	}
	return s
}

var godeUnitless = map[string]bool{` + unitlessLiteral() + `}
`}
	helperDefs["godeCSSNum"] = helperDef{deps: []string{"godeNumStr"}, code: `
// godeCSSNum is a number in a style, with its unit unless it is 0.
func godeCSSNum(n float64, unit string) string {
	if n == 0 {
		return "0"
	}
	return godeNumStr(n) + unit
}
`}
}

// jsxChild writes a child: text, a string escaped, a number, a node, an
// array of them, or nothing.
func (g *gen) jsxChild(w *jsxWriter, e syntax.Expr) {
	switch e := e.(type) {
	case *syntax.JSXText:
		w.lit(escHTML(e.Value))
		return
	case *syntax.StringLit:
		w.lit(escHTML(e.Value))
		return
	case *syntax.NumberLit:
		w.lit(formatNumber(e.Value))
		return
	case *syntax.NullLit, *syntax.BoolLit:
		return
	case *syntax.JSXElement:
		if info := g.info.JSX[e]; info == nil || info.Ref != nil {
			g.jsxElement(w, e)
			return
		}
	case *syntax.CondExpr:
		w.flush()
		w.builder() // declared before the branches write to it
		g.line("if %s {", g.cond(e.Cond))
		g.jsxChild(w, e.Then)
		w.flush()
		g.line("} else {")
		g.jsxChild(w, e.Else)
		w.flush()
		g.line("}")
		return
	case *syntax.BinaryExpr:
		switch e.Op {
		case "&&", "||":
			// a && b shows b when a is truthy, else a: 0 shows as 0.
			x := g.expr(e.X)
			xt := g.typeOf(e.X)
			if !isSimple(x) {
				tmp := g.temp()
				g.line("%s := %s", tmp, x)
				x = tmp
			}
			id := &syntax.Ident{Pos: e.Pos, Name: x}
			_ = id
			cond := g.truthOf(x, xt)
			w.flush()
			w.builder() // declared before the branches write to it
			if e.Op == "&&" {
				g.line("if %s {", cond)
				g.jsxChild(w, e.Y)
				w.flush()
				g.line("} else {")
				g.jsxValue(w, x, xt)
			} else {
				g.line("if %s {", cond)
				g.jsxValue(w, x, xt)
				w.flush()
				g.line("} else {")
				g.jsxChild(w, e.Y)
			}
			w.flush()
			g.line("}")
			return
		case "??":
			if check.IsRecordLookup(g.info, e.X) || check.IsArrayLookup(g.info, e.X) {
				// LABELS[k] ?? k: a lookup, which the expression's own
				// code tells apart from a missing key.
				w.flush()
				v := g.expr(e)
				g.jsxValue(w, v, g.typeOf(e))
				return
			}
			x := g.expr(e.X)
			xt := g.typeOf(e.X)
			tmp := g.temp()
			g.line("%s := %s", tmp, x)
			w.flush()
			w.builder() // declared before the branches write to it
			g.line("if %s != nil {", tmp)
			g.jsxValue(w, g.narrowTo(tmp, xt, check.NonNull(xt)), check.NonNull(xt))
			w.flush()
			g.line("} else {")
			g.jsxChild(w, e.Y)
			w.flush()
			g.line("}")
			return
		}
	}
	g.jsxValue(w, g.expr(e), g.typeOf(e))
}

// jsxValue writes the Go value x of type t as a child.
func (g *gen) jsxValue(w *jsxWriter, x string, t *check.Type) {
	switch t.Kind {
	case check.KString:
		if t.HTML {
			w.code(x)
			return
		}
		g.helper("godeEscHTML")
		w.code("godeEscHTML(" + x + ")")
	case check.KNumber, check.KUnknown:
		g.helper("godeEscHTML")
		w.code("godeEscHTML(" + g.strOf(x, t) + ")")
	case check.KNullable:
		tmp := g.temp()
		g.line("%s := %s", tmp, x)
		w.flush()
		w.builder() // declared before the branches write to it
		g.line("if %s != nil {", tmp)
		g.jsxValue(w, g.narrowTo(tmp, t, t.Elem), t.Elem)
		w.flush()
		g.line("}")
	case check.KArray:
		v := g.temp()
		w.flush()
		w.builder() // declared before the loop writes to it
		g.line("for _, %s := range %s {", v, x)
		g.jsxValue(w, v, t.Elem)
		w.flush()
		g.line("}")
	default:
		if !isSimple(x) {
			g.line("_ = %s", x)
		}
	}
}

// truthOf is the Go test of whether x of type t is truthy.
func (g *gen) truthOf(x string, t *check.Type) string {
	switch t.Kind {
	case check.KBool:
		return x
	case check.KString:
		return x + ` != ""`
	case check.KNumber:
		return fmt.Sprintf("(%s != 0 && %s == %s)", x, x, x)
	case check.KNullable:
		inner := g.truthOf("(*"+x+")", t.Elem)
		if t.Elem.IsReference() {
			return x + " != nil"
		}
		return x + " != nil && " + inner
	case check.KNull:
		return "false"
	}
	return "true"
}

// jsxServerAction writes a form's server action: the form posts to the
// action's path of gonext, with the arguments bound to it, as JSON, in
// the query.
func (g *gen) jsxServerAction(w *jsxWriter, name string, ai *check.ActionInfo) {
	w.lit(" " + name + `="/_gonext/action/` + escHTML(ai.Func.Name))
	if len(ai.Bound) > 0 {
		args := g.seq(len(ai.Bound), func(i int) string { return g.expr(ai.Bound[i]) })
		parts := make([]string, len(args))
		for i, x := range args {
			if enc := g.jsonBytes(x, g.typeOf(ai.Bound[i]), 64); enc != "" {
				parts[i] = "string(" + enc + ")"
			} else {
				g.helper("godeJSON")
				parts[i] = "godeJSON(" + x + ")"
			}
		}
		g.use("net/url")
		w.code(`"?args=" + url.QueryEscape("[" + ` + strings.Join(parts, ` + "," + `) + ` + "]")`)
	}
	w.lit(`"`)
	if name == "action" {
		w.lit(` method="post"`)
	} else {
		w.lit(` formMethod="post"`)
	}
}
