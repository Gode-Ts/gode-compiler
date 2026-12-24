package check

import (
	"github.com/Gode-Ts/gode-compiler/internal/names"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// JSX: an element is HTML, written as React's renderToStaticMarkup writes
// it. A component is a function of its props called where its element is,
// awaited when it is async.

// HTML is a React node: HTML text, as JSX makes it. A string is not one;
// JSX escapes the strings it is given.
var HTML = &Type{Kind: KString, HTML: true}

// IsHTML reports whether t is a React node.
func IsHTML(t *Type) bool { return t != nil && t.Kind == KString && t.HTML }

// reactExports are what the program may import of react and
// react-dom/server.
var reactExports = map[string]map[string]bool{
	"react": {"ReactNode": true, "ReactElement": true, "JSX": true, "Suspense": true, "CSSProperties": true, "HTMLAttributes": true, "ComponentType": true, "ElementType": true,
		"FC": true, "FunctionComponent": true, "ComponentClass": true, "ForwardRefExoticComponent": true, "ExoticComponent": true, "Key": true, "Ref": true, "RefObject": true,
		"DetailedHTMLProps": true, "ComponentProps": true, "ComponentPropsWithRef": true, "ComponentPropsWithoutRef": true, "MouseEventHandler": true,
		"AllHTMLAttributes": true, "AnchorHTMLAttributes": true, "ButtonHTMLAttributes": true, "TdHTMLAttributes": true, "ThHTMLAttributes": true,
		"InputHTMLAttributes": true, "ImgHTMLAttributes": true, "LabelHTMLAttributes": true, "FormHTMLAttributes": true, "SelectHTMLAttributes": true,
		"TextareaHTMLAttributes": true, "TableHTMLAttributes": true, "LiHTMLAttributes": true, "SVGProps": true, "SVGAttributes": true},
	"react-dom/server": {"renderToStaticMarkup": true},
}

// JSX lists how the elements of the program are made.
type JSXInfo struct {
	// Call is the call of a component's element: Card({...props}), in an
	// await when Card is async.
	Call syntax.Expr
	// Ref is, of <Icon className="size-4" /> of an Icon holding a
	// component given as a value, Icon, and Props the object of its
	// props.
	Ref   syntax.Expr
	Props *syntax.ObjectLit
}

func (c *Checker) jsxElement(e *syntax.JSXElement) *Type {
	if syntax.IsComponent(e.Tag) {
		return c.jsxComponent(e)
	}
	for _, a := range e.Attrs {
		c.jsxAttr(e, a)
	}
	for _, k := range e.Children {
		c.jsxChild(k)
	}
	return HTML
}

// jsxAttr checks an attribute of an HTML element.
func (c *Checker) jsxAttr(e *syntax.JSXElement, a *syntax.JSXAttr) {
	if a.Spread {
		t := c.expr(a.Value, nil)
		if t.Kind == KInvalid {
			return
		}
		if !SpreadAttrs(t) {
			c.errorf(a.Pos, "GODE_SUBSET_001", "spreading attributes on <%s> takes an object type of attributes, strings, numbers, booleans and a style, as React's HTMLAttributes, got %s; write them out", e.Tag, t)
			return
		}
		for _, f := range t.Struct.Fields {
			for _, o := range e.Attrs {
				if !o.Spread && o.Name == f.Name {
					c.errorf(a.Pos, "GODE_SUBSET_001", "%s is both written on <%s> and in the attributes spread on it; leave it out of one", f.Name, e.Tag)
				}
			}
		}
		return
	}
	if a.Value == nil {
		return
	}
	switch a.Name {
	case "key", "ref", "suppressHydrationWarning", "suppressContentEditableWarning":
		c.expr(a.Value, nil)
		return
	case "style":
		lit, ok := a.Value.(*syntax.ObjectLit)
		if !ok {
			if t := c.expr(a.Value, nil); NonNull(t).Kind != KString && t.Kind != KInvalid && !StyleObject(t) && !StyleRecord(NonNull(t)) {
				c.errorf(a.Value.ExprPos(), "GODE_SUBSET_001", "style is an object literal, as style={{ color: \"red\" }}, an object of strings and numbers, as style={styles.page}, or a string")
			}
			return
		}
		for _, p := range lit.Props {
			if p.Spread || p.KeyExpr != nil {
				c.errorf(p.Pos, "GODE_SUBSET_001", "style properties are written out")
				continue
			}
			c.jsxValue(p.Value, "style property "+p.Key)
		}
		return
	case "dangerouslySetInnerHTML":
		lit, ok := a.Value.(*syntax.ObjectLit)
		if !ok || len(lit.Props) != 1 || lit.Props[0].Key != "__html" {
			c.expr(a.Value, nil)
			c.errorf(a.Value.ExprPos(), "GODE_SUBSET_001", "dangerouslySetInnerHTML is written {{ __html: text }}")
			return
		}
		c.want(lit.Props[0].Value, c.expr(lit.Props[0].Value, String), String)
		if len(e.Children) > 0 {
			c.errorf(a.Pos, "GODE_TYPE_002", "an element with dangerouslySetInnerHTML has no children")
		}
		return
	}
	if (a.Name == "action" || a.Name == "formAction") && c.jsxServerAction(a) {
		return
	}
	t := c.expr(a.Value, nil)
	if t.Kind == KFunc {
		if strings.HasPrefix(a.Name, "on") {
			c.errorf(a.Pos, "GODE_SUBSET_001", "%s: event handlers run in the browser: move this JSX to a client component, a file starting with \"use client\", or use a <form> with a server action", a.Name)
		} else if a.Name == "action" || a.Name == "formAction" {
			c.errorf(a.Pos, "GODE_SUBSET_001", "%s takes a server action of gonext: a function of a \"use server\" file", a.Name)
		} else {
			c.errorf(a.Pos, "GODE_TYPE_002", "%s takes a string, a number or a boolean, got %s", a.Name, t)
		}
		return
	}
	c.jsxValueType(a.Value.ExprPos(), t, a.Name)
}

func (c *Checker) jsxValue(e syntax.Expr, what string) {
	c.jsxValueType(e.ExprPos(), c.expr(e, nil), what)
}

func (c *Checker) jsxValueType(pos syntax.Pos, t *Type, what string) {
	switch NonNull(t).Kind {
	case KString, KNumber, KBool, KNull, KInvalid:
		if IsHTML(NonNull(t)) {
			c.errorf(pos, "GODE_TYPE_002", "%s takes text, not a React node", what)
		}
		return
	case KUnknown:
		if len(t.Members) > 0 {
			return
		}
	}
	c.errorf(pos, "GODE_TYPE_002", "%s takes a string, a number or a boolean, got %s", what, t)
}

// jsxChild checks a child of an element: text, a string, a number, a
// node, an array of them, or nothing (null, undefined, a boolean). In
// c ? a : b, a && b, a || b and a ?? b each side is a child.
func (c *Checker) jsxChild(e syntax.Expr) {
	switch e := e.(type) {
	case *syntax.JSXText:
		return
	case *syntax.CondExpr:
		c.truthy(e.Cond)
		for i, x := range []syntax.Expr{e.Then, e.Else} {
			c.push()
			for _, sym := range c.narrowing(e.Cond, i == 0) {
				c.scope.syms[sym.Name] = sym
			}
			c.jsxChild(x)
			c.pop()
		}
		return
	case *syntax.BinaryExpr:
		switch e.Op {
		case "&&", "||":
			c.jsxChild(e.X)
			c.push()
			for _, sym := range c.narrowing(e.X, e.Op == "&&") {
				c.scope.syms[sym.Name] = sym
			}
			c.jsxChild(e.Y)
			c.pop()
			return
		case "??":
			if _, lookup := e.X.(*syntax.IndexExpr); lookup {
				// LABELS[k] ?? k: a value, checked as the expression.
				break
			}
			c.jsxChild(e.X)
			c.jsxChild(e.Y)
			return
		}
	}
	t := c.expr(e, nil)
	if !renderable(t) {
		c.errorf(e.ExprPos(), "GODE_TYPE_002", "JSX cannot show a %s; give it a string, a number, an element or an array of them", t)
	}
}

// renderable reports whether a value of type t can be a child.
func renderable(t *Type) bool {
	switch t.Kind {
	case KString, KNumber, KBool, KNull, KInvalid, KVoid:
		return true
	case KNullable, KArray:
		return renderable(t.Elem)
	case KUnknown:
		return len(t.Members) > 0
	}
	return false
}

// jsxComponent checks <Card a={1}>children</Card> as Card({ a: 1,
// children: <>children</> }).
func (c *Checker) jsxComponent(e *syntax.JSXElement) *Type {
	var fn syntax.Expr = &syntax.Ident{Pos: e.TagPos, Name: e.Tag}
	if parts := strings.Split(e.Tag, "."); len(parts) > 1 && c.module.syms[e.Tag] == nil {
		// <Table.Cell>: a member of Table, unless a component is
		// declared by that name (a package's client component).
		fn = &syntax.Ident{Pos: e.TagPos, Name: parts[0]}
		for _, p := range parts[1:] {
			fn = &syntax.MemberExpr{Pos: e.TagPos, X: fn, Name: p}
		}
	}
	if e.Tag == "Suspense" && c.reactSuspense {
		return c.jsxSuspense(e)
	}
	if b := c.builtinComponent(e); b != nil {
		return b
	}
	mark := len(c.diags)
	c.jsxTag = true
	ft := c.expr(fn, nil)
	c.jsxTag = false
	c.diags = c.diags[:mark]
	if ft.Kind == KUnknown && len(ft.Members) == 0 {
		return c.jsxComponentValue(e, fn)
	}
	if ft.Kind != KFunc {
		if ft.Kind != KInvalid {
			c.errorf(e.TagPos, "GODE_TYPE_002", "<%s> needs a component: a function of its props returning JSX, got %s", e.Tag, ft)
		} else {
			c.unknownName(e.TagPos, "component", e.Tag)
		}
		for _, a := range e.Attrs {
			if a.Value != nil {
				c.expr(a.Value, nil)
			}
		}
		return HTML
	}
	var props *Type
	if len(ft.Func.Params) > 0 {
		props = NonNull(ft.Func.Params[0])
	}
	field := func(name string) *Type {
		if props != nil && props.Kind == KStruct {
			for _, f := range props.Struct.Fields {
				if f.Name == name {
					return NonNull(f.Type)
				}
			}
		}
		return nil
	}
	call := &syntax.CallExpr{Pos: e.Pos, Fn: fn}
	if len(ft.Func.Params) > 0 {
		obj := &syntax.ObjectLit{Pos: e.Pos}
		c.jsxProps[obj] = true
		for _, a := range e.Attrs {
			if a.Spread {
				obj.Props = append(obj.Props, &syntax.Prop{Pos: a.Pos, Value: a.Value, Spread: true})
				continue
			}
			if a.Name == "key" {
				if a.Value != nil {
					c.expr(a.Value, nil)
				}
				continue
			}
			v := a.Value
			if v == nil {
				v = &syntax.BoolLit{Pos: a.Pos, Value: true}
			}
			if props != nil && props.Kind == KStruct && fieldOf(props.Struct, a.Name) != nil && fieldOf(props.Struct, a.Name).Action {
				// A server action given to a client component: the
				// reference the browser calls it by.
				obj.Props = append(obj.Props, &syntax.Prop{Pos: a.Pos, Key: a.Name, Value: c.actionRef(e.Tag, a)})
				continue
			}
			if _, isEl := v.(*syntax.JSXElement); !isEl && IsHTML(field(a.Name)) {
				// A string or a number where a node is expected: JSX
				// shows it as text.
				v = &syntax.JSXElement{Pos: v.ExprPos(), Children: []syntax.Expr{v}}
			}
			obj.Props = append(obj.Props, &syntax.Prop{Pos: a.Pos, Key: a.Name, Value: v})
		}
		if len(e.Children) > 0 {
			obj.Props = append(obj.Props, &syntax.Prop{Pos: e.Pos, Key: "children", Value: &syntax.JSXElement{Pos: e.Pos, Children: e.Children}})
		}
		client := false
		if id, ok := fn.(*syntax.Ident); ok {
			if sym := c.lookupDeclaring(id.Name); sym != nil && sym.Kind == SymFunc && sym.Func != nil {
				client = sym.Func.Client > 0
			}
		}
		if props != nil && props.Kind == KRecord && props.Elem.Kind == KUnknown && client {
			// A package's client component, of any props: the names of
			// those given JSX, which it shows as server HTML.
			var slots []string
			for _, p := range obj.Props {
				if _, isEl := p.Value.(*syntax.JSXElement); isEl && !p.Spread {
					slots = append(slots, p.Key)
				}
			}
			if len(slots) > 0 {
				obj.Props = append(obj.Props, &syntax.Prop{Pos: e.Pos, Key: "__godeSlots", Value: &syntax.StringLit{Pos: e.Pos, Value: strings.Join(slots, ",")}})
			}
		}
		call.Args = []syntax.Expr{obj}
	} else if len(e.Attrs) > 0 || len(e.Children) > 0 {
		c.errorf(e.Pos, "GODE_TYPE_002", "<%s> takes no props", e.Tag)
	}
	var x syntax.Expr = call
	if ft.Func.Async {
		x = &syntax.AwaitExpr{Pos: e.Pos, X: call}
	}
	t := c.expr(x, nil)
	c.Info.JSX[e] = &JSXInfo{Call: x}
	if !IsHTML(NonNull(t)) && t.Kind != KInvalid && t.Kind != KNull {
		c.errorf(e.TagPos, "GODE_TYPE_002", "<%s> needs a component returning JSX (React.ReactNode), got %s", e.Tag, t)
	}
	return HTML
}

// jsxComponentValue checks <Icon className="size-4" /> of an Icon holding
// a component given as a value (icon={Star}, a ComponentType<P>): the
// client component it is, rendered with the props written, which are
// data.
func (c *Checker) jsxComponentValue(e *syntax.JSXElement, fn syntax.Expr) *Type {
	obj := &syntax.ObjectLit{Pos: e.Pos}
	for _, a := range e.Attrs {
		if a.Spread || a.Name == "key" {
			if a.Spread {
				c.errorf(a.Pos, "GODE_SUBSET_001", "<%s> is a component given as a value: write its props, not a spread", e.Tag)
			}
			if a.Value != nil {
				c.expr(a.Value, nil)
			}
			continue
		}
		v := a.Value
		if v == nil {
			v = &syntax.BoolLit{Pos: a.Pos, Value: true}
		}
		if _, isEl := v.(*syntax.JSXElement); isEl {
			c.errorf(a.Pos, "GODE_SUBSET_001", "<%s> is a component given as a value: its props are data, not JSX", e.Tag)
			continue
		}
		obj.Props = append(obj.Props, &syntax.Prop{Pos: a.Pos, Key: a.Name, Value: v})
	}
	if len(e.Children) > 0 {
		c.errorf(e.Pos, "GODE_SUBSET_001", "<%s> is a component given as a value: it takes props, not children", e.Tag)
	}
	t := c.expr(obj, nil)
	if t.Kind == KFunc || IsHTML(t) {
		c.errorf(e.Pos, "GODE_SUBSET_001", "<%s> is a component given as a value: its props are data", e.Tag)
	}
	c.Info.JSX[e] = &JSXInfo{Ref: fn, Props: obj}
	return HTML
}

// actionRef checks the value of a, a prop of the client component comp
// holding a server action (fn or fn.bind(null, ...)), and is the
// expression of its reference: __gonextActionRef("fn", ...bound).
func (c *Checker) actionRef(comp string, a *syntax.JSXAttr) syntax.Expr {
	ref := &syntax.CallExpr{Pos: a.Pos, Fn: &syntax.Ident{Pos: a.Pos, Name: "__gonextActionRef"}}
	if a.Value == nil || !c.jsxServerActionOf(a, true) {
		c.errorf(a.Pos, "GODE_SUBSET_001", "the prop %s of the client component %s is a function: give it a server action, or fn.bind(null, ...) of one", a.Name, comp)
		return &syntax.StringLit{Pos: a.Pos}
	}
	ai := c.Info.Actions[a]
	if ai == nil {
		return &syntax.StringLit{Pos: a.Pos}
	}
	ref.Args = append([]syntax.Expr{&syntax.StringLit{Pos: a.Pos, Value: ai.Func.Name}}, ai.Bound...)
	return ref
}

// builtinComponent checks the components a library gives, as next/link's
// Link; nil for others.
func (c *Checker) builtinComponent(e *syntax.JSXElement) *Type {
	if c.componentHook == nil {
		return nil
	}
	return c.componentHook(c, e)
}

// IsReactModule reports whether name is react or react-dom/server, which
// gode gives itself.
func IsReactModule(name string) bool {
	_, ok := reactExports[name]
	return ok
}

// jsxSuspense checks <Suspense fallback={f}>{children}</Suspense> of
// react, which gonext streams: the page is sent with the fallback where
// the children go, and the children once they are rendered.
func (c *Checker) jsxSuspense(e *syntax.JSXElement) *Type {
	var fallback syntax.Expr = &syntax.JSXElement{Pos: e.Pos}
	for _, a := range e.Attrs {
		switch {
		case a.Name == "fallback" && a.Value != nil:
			if _, null := a.Value.(*syntax.NullLit); null {
				continue
			}
			fallback = a.Value
			if _, isEl := a.Value.(*syntax.JSXElement); !isEl {
				fallback = &syntax.JSXElement{Pos: a.Value.ExprPos(), Children: []syntax.Expr{a.Value}}
			}
		case a.Name == "key" && a.Value != nil:
			c.expr(a.Value, nil)
		default:
			c.errorf(a.Pos, "GODE_SUBSET_001", "<Suspense> takes fallback and children")
		}
	}
	if _, ok := c.module.syms["NextResponse"]; !ok {
		c.errorf(e.TagPos, "GODE_SUBSET_001", "<Suspense> streams in gonext apps (a Next.js app/ folder); elsewhere render its children")
		for _, k := range e.Children {
			c.jsxChild(k)
		}
		return HTML
	}
	content := &syntax.ArrowFunc{Pos: e.Pos, Async: true, Expr: &syntax.JSXElement{Pos: e.Pos, Children: e.Children}}
	handle := &syntax.CallExpr{Pos: e.Pos, Fn: &syntax.Ident{Pos: e.Pos, Name: "__gonextCtxHandle"}}
	call := &syntax.CallExpr{Pos: e.Pos, Fn: &syntax.Ident{Pos: e.Pos, Name: "__gonextSuspense"}, Args: []syntax.Expr{handle, fallback, content}}
	c.expr(call, nil)
	c.Info.JSX[e] = &JSXInfo{Call: call}
	return HTML
}

// CSSProperties is React's CSSProperties: a Record of strings and
// numbers, which keeps the order its properties are written in.
var CSSProperties = RecordOf(&Type{Kind: KUnknown, Members: []*Type{String, Number}})

// StyleRecord reports a Record a style can be read from, as a
// CSSProperties: its values strings, numbers, or either.
func StyleRecord(t *Type) bool {
	if t.Kind != KRecord {
		return false
	}
	switch e := t.Elem; e.Kind {
	case KString, KNumber:
		return true
	case KUnknown:
		if len(e.Members) == 0 {
			return false
		}
		for _, m := range e.Members {
			if m.Kind != KString && m.Kind != KNumber {
				return false
			}
		}
		return true
	}
	return false
}

// StyleObject reports an object type a style can be read from, as
// style={styles.page} of const styles = { page: { padding: 24 } }: its
// properties strings and numbers, or null.
func StyleObject(t *Type) bool {
	if t.Kind != KStruct || t.Struct.Class != nil || t.Struct.External {
		return false
	}
	for _, f := range t.Struct.Fields {
		if k := NonNull(f.Type).Kind; k != KString && k != KNumber {
			return false
		}
	}
	return true
}

// SpreadAttrs reports an object type whose properties <div {...props}>
// writes as attributes: strings, numbers, booleans, and a style.
func SpreadAttrs(t *Type) bool {
	if t.Kind != KStruct || t.Struct.Class != nil || t.Struct.External {
		return false
	}
	for _, f := range t.Struct.Fields {
		ft := NonNull(f.Type)
		switch {
		case f.Name == "style" && (ft == CSSProperties || StyleObject(ft) || StyleRecord(ft) || ft.Kind == KString):
		case ft.Kind == KString, ft.Kind == KNumber, ft.Kind == KBool:
		default:
			return false
		}
	}
	return true
}

// elementAttributes are React's attribute types of elements and of SVG,
// ButtonHTMLAttributes<T> and the others, which gode reads as one:
// elementAttributesType.
var elementAttributes = map[string]bool{
	"AllHTMLAttributes": true, "AnchorHTMLAttributes": true, "ButtonHTMLAttributes": true, "TdHTMLAttributes": true, "ThHTMLAttributes": true,
	"InputHTMLAttributes": true, "ImgHTMLAttributes": true, "LabelHTMLAttributes": true, "FormHTMLAttributes": true, "SelectHTMLAttributes": true,
	"TextareaHTMLAttributes": true, "TableHTMLAttributes": true, "LiHTMLAttributes": true, "SVGProps": true, "SVGAttributes": true,
}

// elementAttributesType is the attributes of React's types of elements,
// ButtonHTMLAttributes<T>, AnchorHTMLAttributes<T> and the others: those
// of HTMLAttributes, and the ones of links, buttons, inputs, images and
// cells, which <button {...props}> writes.
func (c *Checker) elementAttributesType() *Type {
	if c.elementAttributes == nil {
		str := func(name string) *Field {
			return &Field{Name: name, GoName: names.Exported(name), Type: String, Optional: true}
		}
		fields := append([]*Field(nil), c.htmlAttributesType().Struct.Fields...)
		fields = append(fields,
			str("href"), str("target"), str("rel"), str("download"), str("type"), str("name"), str("value"),
			str("placeholder"), str("src"), str("alt"), str("htmlFor"), str("form"),
			&Field{Name: "disabled", GoName: "Disabled", Type: Bool, Optional: true},
			&Field{Name: "colSpan", GoName: "ColSpan", Type: Number, Optional: true},
			&Field{Name: "rowSpan", GoName: "RowSpan", Type: Number, Optional: true},
		)
		st := &Struct{Name: "AllHTMLAttributes", GoName: "GodeAllHTMLAttributes", Fields: fields}
		c.elementAttributes = &Type{Kind: KStruct, Struct: st}
		c.Info.Structs = append(c.Info.Structs, st)
	}
	return c.elementAttributes
}

// htmlAttributesType is React's HTMLAttributes<T>: the attributes any
// element takes, of the ones gode writes.
func (c *Checker) htmlAttributesType() *Type {
	if c.htmlAttributes == nil {
		str := func(name string) *Field {
			return &Field{Name: name, GoName: names.Exported(name), Type: String, Optional: true}
		}
		fields := []*Field{
			str("id"), str("className"), str("title"), str("role"), str("lang"), str("dir"),
			{Name: "hidden", GoName: "Hidden", Type: Bool, Optional: true},
			{Name: "tabIndex", GoName: "TabIndex", Type: Number, Optional: true},
			{Name: "style", GoName: "Style", Type: CSSProperties, Optional: true},
			str("aria-label"), str("aria-labelledby"), str("aria-describedby"), str("aria-hidden"),
		}
		st := &Struct{Name: "HTMLAttributes", GoName: "GodeHTMLAttributes", Fields: fields}
		c.htmlAttributes = &Type{Kind: KStruct, Struct: st}
		c.Info.Structs = append(c.Info.Structs, st)
	}
	return c.htmlAttributes
}
