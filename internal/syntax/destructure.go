package syntax

import (
	"fmt"
	"strconv"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
)

// Object destructuring is written as the reads it stands for:
//
//	const { a, b: c, d = 1, e: { f } } = v
//
// is const a = v.a; const c = v.b; const d = v.d ?? 1; const gode_d1 =
// v.e; const f = gode_d1.f, with v first in a temporary unless it is a
// name. A destructured parameter is a parameter gode_p0 whose body starts
// with the destructuring, and so is the variable of for...of.

// flat is a block whose statements belong to the list it is in: the
// declarations one statement stands for.
func flat(pos Pos, stmts []Stmt) *Block { return &Block{Pos: pos, Stmts: stmts, Flat: true} }

// appendStmt adds s to stmts, the statements of a flat block one by one.
func appendStmt(stmts []Stmt, s Stmt) []Stmt {
	if b, ok := s.(*Block); ok && b.Flat {
		return append(stmts, b.Stmts...)
	}
	return append(stmts, s)
}

func (c *converter) temp(prefix string) string {
	c.temps++
	return fmt.Sprintf("gode_%s%d", prefix, c.temps)
}

// destructure writes the declarations of pattern, an object or array
// pattern, set from value.
func (c *converter) destructure(pattern *tree_sitter.Node, value Expr, isConst bool) []Stmt {
	pos := c.pos(pattern)
	var out []Stmt
	src := value
	_, member := value.(*MemberExpr)
	path := pattern.Kind() == "object_pattern" && member && isPathExpr(value) && !hasRestPattern(pattern)
	if _, ok := value.(*Ident); !ok && !path {
		name := c.temp("d")
		out = append(out, &VarStmt{Pos: pos, Const: true, Name: name, Value: value})
		src = &Ident{Pos: pos, Name: name}
	}
	read := func(key string) Expr {
		if path {
			// const { tenant } = ctx.value: ctx.value.tenant, read as
			// the path it is, so what narrows it narrows the name.
			return &MemberExpr{Pos: pos, X: clonePath(value), Name: key}
		}
		return &MemberExpr{Pos: pos, X: &Ident{Pos: pos, Name: src.(*Ident).Name}, Name: key}
	}
	switch pattern.Kind() {
	case "object_pattern":
		var keys []string
		for _, p := range namedChildren(pattern) {
			switch p.Kind() {
			case "shorthand_property_identifier_pattern", "object_assignment_pattern":
				if p.Kind() == "object_assignment_pattern" && p.ChildByFieldName("left") != nil {
					keys = append(keys, c.text(p.ChildByFieldName("left")))
				} else {
					keys = append(keys, c.text(p))
				}
			case "pair_pattern":
				if key := p.ChildByFieldName("key"); key != nil {
					k := c.text(key)
					if key.Kind() == "string" {
						k = k[1 : len(k)-1]
					}
					keys = append(keys, k)
				}
			}
		}
		for _, p := range namedChildren(pattern) {
			switch p.Kind() {
			case "comment":
			case "rest_pattern":
				// ...rest: the other properties.
				inner := namedChildren(p)
				if len(inner) != 1 || inner[0].Kind() != "identifier" {
					c.unsupported(p, "destructuring element")
					continue
				}
				rest := &ObjectRest{Pos: c.pos(p), X: &Ident{Pos: pos, Name: src.(*Ident).Name}, Omit: keys}
				out = append(out, &VarStmt{Pos: c.pos(p), Const: isConst, Name: c.text(inner[0]), Value: rest})
			case "shorthand_property_identifier_pattern":
				out = append(out, &VarStmt{Pos: c.pos(p), Const: isConst, Name: c.text(p), Value: read(c.text(p))})
			case "object_assignment_pattern":
				// { d = 1 }: the default where the property is undefined.
				left, right := p.ChildByFieldName("left"), p.ChildByFieldName("right")
				if left == nil || right == nil || left.Kind() != "shorthand_property_identifier_pattern" {
					c.unsupported(p, "destructuring element")
					continue
				}
				v := &BinaryExpr{Pos: c.pos(p), Op: "??", X: read(c.text(left)), Y: c.expr(right)}
				out = append(out, &VarStmt{Pos: c.pos(p), Const: isConst, Name: c.text(left), Value: v})
			case "pair_pattern":
				key, val := p.ChildByFieldName("key"), p.ChildByFieldName("value")
				if key == nil || val == nil {
					c.unsupported(p, "destructuring element")
					continue
				}
				k := c.text(key)
				if key.Kind() == "string" {
					k = k[1 : len(k)-1]
				} else if key.Kind() != "property_identifier" {
					c.unsupported(key, "computed key in a destructuring pattern")
					continue
				}
				out = append(out, c.bindPattern(val, read(k), isConst)...)
			default:
				c.unsupported(p, "destructuring element")
			}
		}
	case "array_pattern":
		names, nested, rest, restAt := c.arrayElems(pattern)
		if names == nil && rest == nil {
			return nil
		}
		if len(names) > 0 {
			out = append(out, &VarStmt{Pos: pos, Const: isConst, Names: names, Value: src})
		}
		for _, n := range nested {
			out = append(out, c.bindPattern(n.pattern, &Ident{Pos: pos, Name: n.name}, isConst)...)
		}
		if rest != nil {
			// [a, ...rest]: the elements after, a new array.
			at := float64(restAt)
			slice := &CallExpr{Pos: c.pos(rest), Fn: &MemberExpr{Pos: c.pos(rest), X: &Ident{Pos: pos, Name: src.(*Ident).Name}, Name: "slice"},
				Args: []Expr{&NumberLit{Pos: c.pos(rest), Text: strconv.FormatFloat(at, 'f', -1, 64), Value: at}}}
			out = append(out, c.bindPattern(rest, slice, isConst)...)
		}
	default:
		c.unsupported(pattern, "destructuring pattern")
	}
	return out
}

// bindPattern declares what a property read binds: a name, a name with a
// default, or a pattern of its own.
func (c *converter) bindPattern(n *tree_sitter.Node, value Expr, isConst bool) []Stmt {
	pos := c.pos(n)
	switch n.Kind() {
	case "identifier":
		return []Stmt{&VarStmt{Pos: pos, Const: isConst, Name: c.text(n), Value: value}}
	case "assignment_pattern":
		left, right := n.ChildByFieldName("left"), n.ChildByFieldName("right")
		if left == nil || right == nil {
			break
		}
		return c.bindPattern(left, &BinaryExpr{Pos: pos, Op: "??", X: value, Y: c.expr(right)}, isConst)
	case "object_pattern", "array_pattern":
		return c.destructure(n, value, isConst)
	}
	c.unsupported(n, "destructuring element")
	return nil
}

type nestedPattern struct {
	name    string
	pattern *tree_sitter.Node
}

// arrayElems reads [a, , { b }]: the names by position, "" for a hole,
// with a temporary for each element that is a pattern of its own.
func (c *converter) arrayElems(n *tree_sitter.Node) ([]string, []nestedPattern, *tree_sitter.Node, int) {
	names := []string{""}
	var nested []nestedPattern
	var rest *tree_sitter.Node
	restAt := 0
	for i := uint(0); i < n.ChildCount(); i++ {
		child := n.Child(i)
		switch child.Kind() {
		case "[", "]", "comment":
		case ",":
			names = append(names, "")
		case "identifier":
			names[len(names)-1] = c.text(child)
		case "object_pattern", "array_pattern", "assignment_pattern":
			// A pattern, or a name with a default: bound from a
			// temporary.
			name := c.temp("d")
			names[len(names)-1] = name
			nested = append(nested, nestedPattern{name, child})
		case "rest_pattern":
			inner := namedChildren(child)
			if len(inner) != 1 {
				c.unsupported(child, "destructuring element")
				return nil, nil, nil, 0
			}
			rest = inner[0]
			names = names[:len(names)-1]
			restAt = len(names)
		default:
			c.unsupported(child, "destructuring element")
			return nil, nil, nil, 0
		}
	}
	for len(names) > 0 && names[len(names)-1] == "" {
		names = names[:len(names)-1] // [a, b,], [] or [, ...rest]
	}
	return names, nested, rest, restAt
}

// patternParams puts the destructuring of each destructured parameter
// at the start of its function's body; an arrow returning an expression
// gets a body that returns it.
func patternParams(file *File) {
	fill := func(params []*Param, body *Block) {
		var pre []Stmt
		for _, p := range params {
			pre = append(pre, p.Destructure...)
			p.Destructure = nil
		}
		if len(pre) > 0 && body != nil {
			body.Stmts = append(pre, body.Stmts...)
		}
	}
	for _, fd := range file.Funcs {
		fill(fd.Params, fd.Body)
	}
	for _, cd := range file.Classes {
		for _, m := range cd.Methods {
			fill(m.Params, m.Body)
		}
		if cd.Ctor != nil {
			fill(cd.Ctor.Params, cd.Ctor.Body)
		}
	}
	Walk(file, func(n any) bool {
		a, ok := n.(*ArrowFunc)
		if !ok {
			return true
		}
		has := false
		for _, p := range a.Params {
			has = has || len(p.Destructure) > 0
		}
		if has && a.Expr != nil {
			a.Body = &Block{Pos: a.Pos, Stmts: []Stmt{&ReturnStmt{Pos: a.Expr.ExprPos(), Value: a.Expr, Body: true}}}
			a.Expr = nil
		}
		fill(a.Params, a.Body)
		return true
	})
}

// simpleArrayPattern reports whether n is [a, , b]: names and holes,
// which tuples destructure as they are.
func simpleArrayPattern(n *tree_sitter.Node) bool {
	if n.Kind() != "array_pattern" {
		return false
	}
	for i := uint(0); i < n.ChildCount(); i++ {
		switch n.Child(i).Kind() {
		case "[", "]", "comment", ",", "identifier":
		default:
			return false
		}
	}
	return true
}

// isTemp reports whether name is one destructuring made.
func isTemp(name string) bool { return len(name) > 5 && name[:5] == "gode_" }

// enumDecl reads enum E { A, B = 2, C = "c" }.
func (c *converter) enumDecl(n *tree_sitter.Node, exported bool) *EnumDecl {
	d := &EnumDecl{Pos: c.pos(n), Name: c.text(n.ChildByFieldName("name")), Exported: exported}
	body := n.ChildByFieldName("body")
	if body == nil {
		return d
	}
	for _, m := range namedChildren(body) {
		switch m.Kind() {
		case "comment":
		case "property_identifier":
			d.Members = append(d.Members, &EnumMember{Pos: c.pos(m), Name: c.text(m)})
		case "enum_assignment":
			name := m.ChildByFieldName("name")
			if name == nil || name.Kind() != "property_identifier" {
				c.unsupported(m, "enum member")
				continue
			}
			d.Members = append(d.Members, &EnumMember{Pos: c.pos(m), Name: c.text(name), Value: c.expr(m.ChildByFieldName("value"))})
		default:
			c.unsupported(m, "enum member")
		}
	}
	return d
}

// arrayAssign is [a, b] = [b, a]: every value computed into a temporary
// before any target is set; from an array literal its values, else the
// elements of the value.
func (c *converter) arrayAssign(pos Pos, left, right *tree_sitter.Node) Stmt {
	var targets []Expr // nil for a hole
	targets = append(targets, nil)
	for i := uint(0); i < left.ChildCount(); i++ {
		child := left.Child(i)
		switch child.Kind() {
		case "[", "]", "comment":
		case ",":
			targets = append(targets, nil)
		case "identifier", "member_expression", "subscript_expression":
			targets[len(targets)-1] = c.expr(child)
		default:
			c.unsupported(child, "destructuring assignment element")
			return nil
		}
	}
	out := &Block{Pos: pos, Flat: true}
	var values []Expr
	if right.Kind() == "array" && len(namedChildren(right)) == len(targets) {
		for _, v := range namedChildren(right) {
			if v.Kind() == "spread_element" {
				values = nil
				break
			}
			values = append(values, c.expr(v))
		}
	}
	if values == nil {
		src := c.temp("d")
		out.Stmts = append(out.Stmts, &VarStmt{Pos: pos, Const: true, Name: src, Value: c.expr(right)})
		for i := range targets {
			at := float64(i)
			values = append(values, &IndexExpr{Pos: pos, X: &Ident{Pos: pos, Name: src}, Index: &NumberLit{Pos: pos, Text: strconv.Itoa(i), Value: at}})
		}
	} else {
		for i, v := range values {
			if targets[i] == nil {
				out.Stmts = append(out.Stmts, &ExprStmt{Pos: pos, X: v})
				continue
			}
			tmp := c.temp("d")
			out.Stmts = append(out.Stmts, &VarStmt{Pos: pos, Const: true, Name: tmp, Value: v})
			values[i] = &Ident{Pos: pos, Name: tmp}
		}
	}
	for i, t := range targets {
		if t != nil {
			out.Stmts = append(out.Stmts, &AssignStmt{Pos: pos, Op: "=", Target: t, Value: values[i]})
		}
	}
	return out
}

// literalDecls declares names from the values of an array literal, one
// for each, when there is one value for each name and the holes hold
// values without effects; nil otherwise.
func (c *converter) literalDecls(pos Pos, names []string, arr *tree_sitter.Node, isConst bool) Stmt {
	vals := namedChildren(arr)
	if len(vals) != len(names) {
		return nil
	}
	out := &Block{Pos: pos, Flat: true}
	for i, v := range vals {
		switch v.Kind() {
		case "spread_element", "comment":
			return nil
		}
		if names[i] == "" {
			switch v.Kind() {
			case "number", "string", "identifier", "true", "false", "null", "undefined":
				continue
			}
			return nil
		}
		out.Stmts = append(out.Stmts, &VarStmt{Pos: c.pos(v), Const: isConst, Name: names[i], Value: c.expr(v)})
	}
	return out
}

// clonePath copies the property path e, an isPathExpr, for one more
// read.
func clonePath(e Expr) Expr {
	switch x := e.(type) {
	case *Ident:
		return &Ident{Pos: x.Pos, Name: x.Name}
	case *MemberExpr:
		return &MemberExpr{Pos: x.Pos, X: clonePath(x.X), Name: x.Name}
	}
	return e
}

// hasRestPattern reports an object pattern with ...rest, which copies
// the object the others are read from.
func hasRestPattern(pattern *tree_sitter.Node) bool {
	for _, p := range namedChildren(pattern) {
		if p.Kind() == "rest_pattern" {
			return true
		}
	}
	return false
}
