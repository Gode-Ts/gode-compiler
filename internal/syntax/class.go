package syntax

import (
	"github.com/Gode-Ts/gode-compiler/internal/prisma"

	"fmt"
	"strings"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
)

// ClassDecl is a class of the program.
type ClassDecl struct {
	prisma   *prisma.Schema
	Pos      Pos
	Name     string
	Exported bool
	Abstract bool
	// Extends names the base class, if any, and ExtendsArgs its type
	// arguments: class Products extends Store<Product>.
	Extends     string
	ExtendsPos  Pos
	ExtendsArgs []*TypeExpr
	// Implements are the interfaces of implements I, J.
	Implements []*TypeExpr
	Fields     []*ClassField
	Ctor       *ClassMethod
	Methods    []*ClassMethod
	// TypeParams make a generic class: each use with type arguments,
	// Stack<number>, checks an instance.
	TypeParams []*TypeParam
	// Decorators are the class's @d, in the order written: each is
	// called with the class once it is made, the last one first.
	Decorators []Expr
}

// ClassField is a property declared in a class body, or by a parameter
// property of the constructor (Param.Property).
type ClassField struct {
	Pos      Pos
	Name     string
	Type     *TypeExpr
	Value    Expr
	Static   bool
	Optional bool
	Readonly bool
	// Private is set for #name, which console.log and JSON leave out.
	Private bool
	// Default is the default value of a parameter property.
	Default Expr
	// Decorators are the property's @d, in the order written.
	Decorators []Expr
	// Unset marks a property that is not there until the program sets it,
	// as one Object.assign copies: console.log leaves it out while it is
	// undefined. gode sets it.
	Unset bool
}

// ClassMethod is a method, getter, setter or the constructor.
type ClassMethod struct {
	Pos  Pos
	Name string
	// ThisType is the type of a this parameter, static create<C>(this:
	// C, ...), which is not a parameter.
	ThisType *TypeExpr
	Kind     string // "method", "get", "set", "constructor"
	Static   bool
	Async    bool
	Abstract bool
	// Generator marks *name(), whose body yields its values.
	Generator bool
	// StaticBlock marks the method a static { ... } block is.
	StaticBlock bool
	Params      []*Param
	Result      *TypeExpr
	Body        *Block
	// TypeParams make a generic method, instantiated by each call as a
	// generic function is.
	TypeParams []*TypeParam
	// Decorators are the method's @d, in the order written.
	Decorators []Expr
}

// programClass reads a class declared by the program.
func (c *converter) programClass(n *tree_sitter.Node, exported bool) *ClassDecl {
	cd := &ClassDecl{Pos: c.pos(n), Exported: exported, Abstract: n.Kind() == "abstract_class_declaration"}
	if p := n.Parent(); p != nil && p.Kind() == "export_statement" {
		// @d export class C: the decorators are the export's.
		cd.Decorators = c.decorators(p)
	}
	cd.Decorators = append(cd.Decorators, c.decorators(n)...)
	if name := n.ChildByFieldName("name"); name != nil {
		cd.Name = c.text(name)
	}
	if tp := n.ChildByFieldName("type_parameters"); tp != nil {
		cd.TypeParams = c.typeParams(tp)
	}
	for _, child := range namedChildren(n) {
		if child.Kind() != "class_heritage" {
			continue
		}
		for _, clause := range namedChildren(child) {
			switch clause.Kind() {
			case "extends_clause":
				if v := clause.ChildByFieldName("value"); v != nil {
					if v.Kind() != "identifier" {
						c.unsupported(v, "base class (name a class of the program)")
						continue
					}
					cd.Extends, cd.ExtendsPos = c.text(v), c.pos(v)
					for _, a := range namedChildren(clause.ChildByFieldName("type_arguments")) {
						cd.ExtendsArgs = append(cd.ExtendsArgs, c.typeExpr(a))
					}
				}
			case "implements_clause":
				for _, t := range namedChildren(clause) {
					cd.Implements = append(cd.Implements, c.typeExpr(t))
				}
			}
		}
	}
	statics := 0
	body := n.ChildByFieldName("body")
	if body == nil {
		return cd
	}
	// The decorators of a method come before it in the class body.
	var pending []Expr
	for _, m := range namedChildren(body) {
		switch m.Kind() {
		case "comment", ";":
		case "decorator":
			if inner := namedChildren(m); len(inner) == 1 {
				pending = append(pending, c.expr(inner[0]))
			} else {
				c.unsupported(m, "decorator")
			}
			continue
		case "public_field_definition":
			f := c.classField(m)
			f.Decorators = c.decorators(m)
			cd.Fields = append(cd.Fields, f)
		case "method_definition", "abstract_method_signature":
			cm := c.classMethod(m)
			if cm == nil {
				continue
			}
			cm.Decorators, pending = pending, nil
			if cm.Kind == "constructor" {
				cd.Ctor = cm
				continue
			}
			cd.Methods = append(cd.Methods, cm)
		case "class_static_block":
			// static { ... }: a static method run once the module's
			// variables are set.
			statics++
			body := m.ChildByFieldName("body")
			if body == nil {
				c.unsupported(m, "static block")
				continue
			}
			cd.Methods = append(cd.Methods, &ClassMethod{Pos: c.pos(m), Name: fmt.Sprintf("#godeStatic%d", statics), Kind: "method", Static: true, StaticBlock: true,
				Result: &TypeExpr{Pos: c.pos(m), Kind: TypeName, Name: "void"}, Body: c.block(body)})
		case "method_signature":
			// An overload, m(a: A): X; before the method that implements
			// them all, whose signature is the one read.
			pending = nil
		case "index_signature":
			c.unsupported(m, "index signature in a class")
		default:
			c.unsupported(m, "class member")
		}
	}
	if cd.Ctor != nil {
		// Parameter properties come first, as TypeScript declares them.
		var props []*ClassField
		for _, p := range cd.Ctor.Params {
			if p.Property {
				props = append(props, &ClassField{Pos: p.Pos, Name: p.Name, Type: p.Type, Optional: p.Optional, Readonly: p.Readonly, Default: p.Default})
			}
		}
		cd.Fields = append(props, cd.Fields...)
	}
	return cd
}

func (c *converter) classField(m *tree_sitter.Node) *ClassField {
	f := &ClassField{Pos: c.pos(m), Static: hasToken(m, "static"), Optional: hasToken(m, "?"), Readonly: hasToken(m, "readonly")}
	if name := m.ChildByFieldName("name"); name != nil {
		if name.Kind() == "private_property_identifier" {
			f.Private = true
		}
		f.Name = c.text(name)
		if name.Kind() != "private_property_identifier" {
			f.Name = c.propertyName(name)
		}
	}
	if t := m.ChildByFieldName("type"); t != nil {
		f.Type = c.typeAnnotation(t)
	}
	if v := m.ChildByFieldName("value"); v != nil {
		f.Value = c.expr(v)
	}
	if hasToken(m, "declare") || hasToken(m, "!") {
		// declare x: T and x!: T only type the property.
		f.Value = nil
	}
	return f
}

func (c *converter) classMethod(m *tree_sitter.Node) *ClassMethod {
	nameNode := m.ChildByFieldName("name")
	if nameNode == nil {
		return nil
	}
	cm := &ClassMethod{Pos: c.pos(m), Kind: "method", Static: hasToken(m, "static"), Async: hasToken(m, "async"), Abstract: m.Kind() == "abstract_method_signature"}
	if nameNode.Kind() == "private_property_identifier" {
		cm.Name = c.text(nameNode)
	} else if nameNode.Kind() == "computed_property_name" {
		// *[Symbol.iterator](): the class is iterable.
		if strings.Join(strings.Fields(c.text(nameNode)), "") != "[Symbol.iterator]" {
			c.unsupported(nameNode, "computed method name")
		}
		cm.Name = IteratorMethod
	} else {
		cm.Name = c.propertyName(nameNode)
	}
	switch {
	case cm.Name == "constructor" && !cm.Static:
		cm.Kind = "constructor"
	case hasToken(m, "get"):
		cm.Kind = "get"
	case hasToken(m, "set"):
		cm.Kind = "set"
	}
	cm.Generator = hasToken(m, "*")
	if cm.Generator && hasToken(m, "async") {
		c.unsupported(m, "async generator method")
	}
	if tp := m.ChildByFieldName("type_parameters"); tp != nil {
		cm.TypeParams = c.typeParams(tp)
	}
	cm.Params = c.params(m.ChildByFieldName("parameters"))
	cm.ThisType = c.thisParamType(m.ChildByFieldName("parameters"))
	if ret := m.ChildByFieldName("return_type"); ret != nil {
		cm.Result = c.typeAnnotation(ret)
	}
	if body := m.ChildByFieldName("body"); body != nil {
		cm.Body = c.block(body)
	}
	return cm
}

// decorators reads the @d of a declaration, in the order written.
func (c *converter) decorators(n *tree_sitter.Node) []Expr {
	var out []Expr
	for _, d := range namedChildren(n) {
		if d.Kind() != "decorator" {
			continue
		}
		if inner := namedChildren(d); len(inner) == 1 {
			out = append(out, c.expr(inner[0]))
			continue
		}
		c.unsupported(d, "decorator")
	}
	return out
}

// IteratorMethod names the method [Symbol.iterator] of a class.
const IteratorMethod = "@@iterator"

// Prisma is the schema of the Prisma client the class is of (a model's
// delegate), which gode writes; nil for others.
func (d *ClassDecl) Prisma() *prisma.Schema { return d.prisma }

// SetPrisma marks the class as one of the Prisma client of s.
func (d *ClassDecl) SetPrisma(s *prisma.Schema) { d.prisma = s }
