package syntax

import (
	"html"
	"regexp"
	"strings"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
)

// JSX, in .tsx files: elements are written as HTML, and components are
// functions of their props.

type (
	// JSXElement is <Tag attrs>children</Tag> or <Tag attrs />, a fragment
	// <>children</> when Tag is "". A tag starting with a lower-case
	// letter, or holding a dash, is an HTML element; any other names a
	// component, as Card or ui.Card.
	JSXElement struct {
		Pos      Pos
		Tag      string
		TagPos   Pos
		Attrs    []*JSXAttr
		Children []Expr
	}
	// JSXAttr is name="text", name={expr}, name (true), or {...expr}
	// when Spread is set.
	JSXAttr struct {
		Pos    Pos
		Name   string
		Value  Expr
		Spread bool
	}
	// JSXText is the text between tags, as JSX reads it: lines trimmed
	// and joined by spaces, entities decoded.
	JSXText struct {
		Pos   Pos
		Value string
	}
)

func (e *JSXElement) ExprPos() Pos { return e.Pos }
func (e *JSXText) ExprPos() Pos    { return e.Pos }

// IsComponent reports whether a tag names a component.
func IsComponent(tag string) bool {
	return tag != "" && !(tag[0] >= 'a' && tag[0] <= 'z') && !strings.Contains(tag, "-")
}

func (c *converter) jsx(n *tree_sitter.Node) Expr {
	el := &JSXElement{Pos: c.pos(n)}
	open := n
	if n.Kind() == "jsx_element" {
		open = n.ChildByFieldName("open_tag")
	}
	if name := open.ChildByFieldName("name"); name != nil {
		el.Tag = c.text(name)
		el.TagPos = c.pos(name)
	}
	for _, a := range namedChildren(open) {
		switch a.Kind() {
		case "jsx_attribute":
			kids := namedChildren(a)
			attr := &JSXAttr{Pos: c.pos(a), Name: c.text(kids[0])}
			if len(kids) > 1 {
				switch v := kids[1]; v.Kind() {
				case "string":
					raw := c.text(v)
					attr.Value = &StringLit{Pos: c.pos(v), Value: html.UnescapeString(raw[1 : len(raw)-1])}
				case "jsx_expression":
					attr.Value = c.jsxExpr(v)
					if attr.Value == nil {
						c.errorf(v, "GODE_PARSE_001", "an attribute's {} holds an expression")
					}
				default:
					attr.Value = c.expr(v)
				}
			}
			el.Attrs = append(el.Attrs, attr)
		case "jsx_expression":
			kids := namedChildren(a)
			if len(kids) == 1 && kids[0].Kind() == "spread_element" {
				el.Attrs = append(el.Attrs, &JSXAttr{Pos: c.pos(a), Spread: true, Value: c.expr(namedChildren(kids[0])[0])})
			}
		}
	}
	if n.Kind() != "jsx_element" {
		return el
	}
	var text strings.Builder
	var textPos Pos
	flush := func() {
		if text.Len() == 0 {
			return
		}
		if s := cleanJSXText(text.String()); s != "" {
			el.Children = append(el.Children, &JSXText{Pos: textPos, Value: html.UnescapeString(s)})
		}
		text.Reset()
	}
	for i := uint(0); i < n.NamedChildCount(); i++ {
		k := n.NamedChild(i)
		switch k.Kind() {
		case "jsx_opening_element", "jsx_closing_element":
		case "jsx_text", "html_character_reference":
			if text.Len() == 0 {
				textPos = c.pos(k)
			}
			text.WriteString(c.text(k))
		case "jsx_expression":
			flush()
			if x := c.jsxExpr(k); x != nil {
				el.Children = append(el.Children, x)
			}
		case "comment":
		default:
			flush()
			el.Children = append(el.Children, c.expr(k))
		}
	}
	flush()
	return el
}

// jsxExpr is the expression of {expr}, nil for {} or a comment.
func (c *converter) jsxExpr(n *tree_sitter.Node) Expr {
	for _, k := range namedChildren(n) {
		switch k.Kind() {
		case "comment":
		case "spread_element":
			c.errorf(k, "GODE_SUBSET_001", "a spread child {...xs} is not supported; write {xs}")
			return nil
		default:
			return c.expr(k)
		}
	}
	return nil
}

var leadingSpace, trailingSpace = regexp.MustCompile(`^[ ]+`), regexp.MustCompile(`[ ]+$`)

// cleanJSXText is the text JSX makes of the text between tags: each line
// trimmed where it meets another, empty lines dropped, the rest joined by
// a space.
func cleanJSXText(s string) string {
	lines := regexp.MustCompile(`\r\n|\n|\r`).Split(s, -1)
	last := 0
	for i, l := range lines {
		if strings.Trim(l, " \t") != "" {
			last = i
		}
	}
	var b strings.Builder
	for i, l := range lines {
		l = strings.ReplaceAll(l, "\t", " ")
		if i != 0 {
			l = leadingSpace.ReplaceAllString(l, "")
		}
		if i != len(lines)-1 {
			l = trailingSpace.ReplaceAllString(l, "")
		}
		if l != "" {
			if i != last {
				l += " "
			}
			b.WriteString(l)
		}
	}
	return b.String()
}
