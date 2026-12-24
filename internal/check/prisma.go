package check

import (
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/prisma"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// The Prisma clients gode compiles are TypeScript of their own (see
// internal/prisma), whose queries run through five functions of the
// runtime, which Go implements on database/sql and lib/pq. A model's
// delegate's methods are generic in what they give: the checker gives
// each call the type Prisma's would, by its select and include.

// PrismaCall stands for the runtime functions of the client, which throw
// the database's errors.
var PrismaCall = &FuncInfo{Name: "prisma", GoName: "prisma", Type: &Func{Result: String, Throws: true}}

// PrismaIntrinsics are the runtime functions.
var PrismaIntrinsics = []string{"__godePrismaOpen", "__godePrismaQuery", "__godePrismaRaw", "__godePrismaBegin", "__godePrismaEnd", "__godePrismaHook", "__godePrismaAs", "__godePrismaArgs"}

func isPrismaIntrinsic(name string) bool {
	return strings.HasPrefix(name, "__godePrisma")
}

func (c *Checker) prismaCall(e *syntax.CallExpr, name string) *Type {
	params := map[string][]*Type{
		"__godePrismaOpen":  {String, String},
		"__godePrismaQuery": {Number, String, String, Unknown},
		"__godePrismaRaw":   {Number, String, ArrayOf(Unknown), Bool},
		"__godePrismaBegin": {Number, Unknown},
		"__godePrismaEnd":   {Number, Bool},
		// The query extension of $extends's argument, the value a query
		// of one gives read as T, and a query's arguments as a Record.
		"__godePrismaHook": {Unknown},
		"__godePrismaAs":   {Unknown},
		"__godePrismaArgs": {Unknown},
	}[name]
	if params == nil || len(e.Args) != len(params) {
		c.errorf(e.Pos, "GODE_TYPE_002", "%s takes %d arguments", name, len(params))
		c.args(e.Args)
		return Invalid
	}
	for i, a := range e.Args {
		if params[i].Kind == KUnknown || params[i].Kind == KArray {
			c.expr(a, nil)
			continue
		}
		c.want(a, c.expr(a, params[i]), params[i])
	}
	c.Info.UsesPrisma = true
	if name != "__godePrismaOpen" && name != "__godePrismaHook" && name != "__godePrismaArgs" {
		c.noteCall(e.Pos, PrismaCall)
	}
	if c.fn != nil {
		if c.fn.info != nil {
			c.fn.info.UsesModuleState = true
		}
		if c.fn.arrow != nil {
			c.fn.arrow.UsesModuleState = true
		}
	}
	switch name {
	case "__godePrismaOpen", "__godePrismaBegin":
		return Number
	case "__godePrismaArgs":
		return RecordOf(Unknown)
	case "__godePrismaHook":
		if len(e.TypeArgs) != 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "%s takes the type of the hook", name)
			return Invalid
		}
		return NullableOf(c.resolveType(e.TypeArgs[0]))
	case "__godePrismaQuery", "__godePrismaRaw", "__godePrismaAs":
		if len(e.TypeArgs) != 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "%s takes the type of what it gives, as %s<T>(...)", name, name)
			return Invalid
		}
		return c.resolveType(e.TypeArgs[0])
	}
	return Void
}

// prismaDelegate is the model and schema of a class of a model's delegate,
// with the suffix of the client's names in the program.
func prismaDelegate(ci *ClassInfo) (*prisma.Schema, string, string) {
	if ci == nil || ci.Decl == nil || ci.Decl.Prisma() == nil {
		return nil, "", ""
	}
	s := ci.Decl.Prisma()
	for _, m := range s.Models {
		base := prisma.DelegateName(m.Name)
		if strings.HasPrefix(ci.Decl.Name, base) {
			return s, m.Name, strings.TrimPrefix(ci.Decl.Name, base)
		}
	}
	return nil, "", ""
}

// prismaMethodArgs is the type of the arguments of a method of the class
// of a model's delegate, as Parameters<...>[0] reads them: the client's,
// where and data of the model's input. nil of another class.
func (c *Checker) prismaMethodArgs(ci *ClassInfo) *Type {
	s, model, suffix := prismaDelegate(ci)
	if s == nil {
		return nil
	}
	named := func(name string) *Type {
		te := parseTypeText(name)
		if te == nil {
			return nil
		}
		mark := len(c.diags)
		t := c.resolveType(te)
		c.diags = c.diags[:mark]
		if t.Kind != KStruct {
			return nil
		}
		return t
	}
	args, input := named(prisma.Prefix+"Args"+suffix), named(prisma.Prefix+model+"Input"+suffix)
	if args == nil || input == nil {
		return nil
	}
	st := &Struct{}
	for _, f := range args.Struct.Fields {
		copied := *f
		switch f.Name {
		case "where", "data", "create", "update":
			copied.Type = input
		}
		st.Fields = append(st.Fields, &copied)
	}
	return &Type{Kind: KStruct, Struct: st}
}

// prismaTypeArgs gives a call of a delegate's method (prisma.customer.
// findMany({ ... })) the type of what it gives as its type argument.
func (c *Checker) prismaTypeArgs(e *syntax.CallExpr, fn *syntax.MemberExpr, ci *ClassInfo) {
	if len(e.TypeArgs) > 0 {
		return
	}
	s, model, suffix := prismaDelegate(ci)
	if s == nil {
		return
	}
	var args *prisma.Node
	if len(e.Args) > 0 {
		args = c.prismaNode(e.Args[0])
	}
	text := s.Payload(model, fn.Name, args, suffix)
	if t := parseTypeText(text); t != nil {
		e.TypeArgs = []*syntax.TypeExpr{t}
	}
}

// prismaNode reads an argument of a query: an object literal by its
// keys, a value of another kind by its type.
func (c *Checker) prismaNode(e syntax.Expr) *prisma.Node {
	switch x := e.(type) {
	case *syntax.ObjectLit:
		n := &prisma.Node{Vals: map[string]*prisma.Node{}}
		for _, p := range x.Props {
			if p.Spread || p.KeyExpr != nil {
				if p.Spread {
					// { ...base, take: 1 }: the keys of base's type.
					if sub := c.prismaNodeOfType(c.typeOfExpr(p.Value), 0); sub != nil {
						for _, k := range sub.Keys {
							if _, ok := n.Vals[k]; !ok {
								n.Keys = append(n.Keys, k)
							}
							n.Vals[k] = sub.Vals[k]
						}
					}
				}
				continue
			}
			v := p.Value
			if v == nil {
				v = &syntax.Ident{Pos: p.Pos, Name: p.Key}
			}
			if b, ok := v.(*syntax.BoolLit); ok && !b.Value {
				continue
			}
			if _, ok := n.Vals[p.Key]; !ok {
				n.Keys = append(n.Keys, p.Key)
			}
			n.Vals[p.Key] = c.prismaNode(v)
		}
		return n
	case *syntax.ArrayLit:
		n := &prisma.Node{True: true}
		for _, el := range x.Elems {
			n.List = append(n.List, c.prismaNode(el))
		}
		return n
	case *syntax.StringLit:
		return &prisma.Node{True: true, Str: x.Value}
	case *syntax.AssertExpr:
		if x.Op == "const" || x.Op == "satisfies" {
			return c.prismaNode(x.X)
		}
	case *syntax.BoolLit:
		if !x.Value {
			return nil
		}
		return &prisma.Node{True: true}
	}
	if n := c.prismaNodeOfType(c.typeOfExpr(e), 0); n != nil {
		return n
	}
	return &prisma.Node{True: true}
}

func (c *Checker) typeOfExpr(e syntax.Expr) *Type {
	if t := c.Info.Types[e]; t != nil {
		return t
	}
	mark := len(c.diags)
	t := c.expr(e, nil)
	c.diags = c.diags[:mark]
	return t
}

// prismaNodeOfType reads an argument by its type: an object's fields
// (each set, unless it is the literal false), a string literal's value.
func (c *Checker) prismaNodeOfType(t *Type, depth int) *prisma.Node {
	if t == nil || depth > 8 {
		return nil
	}
	t = NonNull(t)
	switch t.Kind {
	case KStruct:
		n := &prisma.Node{Vals: map[string]*prisma.Node{}}
		for _, f := range t.Struct.Fields {
			n.Keys = append(n.Keys, f.Name)
			sub := c.prismaNodeOfType(f.Type, depth+1)
			if sub == nil {
				sub = &prisma.Node{True: true}
			}
			n.Vals[f.Name] = sub
		}
		return n
	case KArray:
		n := &prisma.Node{True: true}
		if t.Elem != nil && t.Elem.Kind == KString {
			for _, k := range t.Elem.Keys {
				n.List = append(n.List, &prisma.Node{True: true, Str: k})
			}
		}
		return n
	case KString:
		if len(t.Keys) == 1 {
			return &prisma.Node{True: true, Str: t.Keys[0]}
		}
	}
	return nil
}

// prismaPayloadType is the type GetPayload<S> names: of the model, read
// with S's select and include.
func (c *Checker) prismaPayloadType(te *syntax.TypeExpr, s *prisma.Schema, model, suffix string) *Type {
	var args *prisma.Node
	if len(te.Args) > 0 {
		args = c.typeExprNode(te.Args[0])
	}
	text := s.Payload(model, "findUniqueOrThrow", args, suffix)
	if t := parseTypeText(text); t != nil {
		return c.resolveType(t)
	}
	return Invalid
}

// typeExprNode reads an object type of true and object types, as
// { include: { orders: true } }, and typeof of a variable of its file, as
// { select: typeof rowSelect }: the object it is set to.
func (c *Checker) typeExprNode(t *syntax.TypeExpr) *prisma.Node {
	if t == nil {
		return nil
	}
	switch t.Kind {
	case syntax.TypeObject:
		n := &prisma.Node{Vals: map[string]*prisma.Node{}}
		for _, f := range t.Fields {
			sub := c.typeExprNode(f.Type)
			if sub == nil {
				continue
			}
			n.Keys = append(n.Keys, f.Name)
			n.Vals[f.Name] = sub
		}
		return n
	case syntax.TypeLiteral:
		if t.Name == "false" {
			return nil
		}
		return &prisma.Node{True: true, Str: strings.Trim(t.Name, `"'`)}
	case syntax.TypeQuery:
		if top := c.topVars[t.Name]; top != nil && top.path == c.path && top.stmt.Value != nil && len(t.Args) == 0 {
			if isConstObject(top.stmt.Value) {
				return c.prismaNode(top.stmt.Value)
			}
		}
	}
	return &prisma.Node{True: true}
}

// isConstObject reports an object literal as const or satisfies a type,
// as a Prisma select is written.
func isConstObject(e syntax.Expr) bool {
	for {
		a, ok := e.(*syntax.AssertExpr)
		if !ok || a.Op != "const" && a.Op != "satisfies" {
			break
		}
		e = a.X
	}
	_, ok := e.(*syntax.ObjectLit)
	return ok
}

// parseTypeText reads the TypeScript of a type.
func parseTypeText(text string) *syntax.TypeExpr {
	f, diags := syntax.Parse("gode_prisma_payload.ts", []byte("type T = "+text+"\n"))
	if diags.HasErrors() || f == nil || len(f.Types) != 1 {
		return nil
	}
	return f.Types[0].Type
}

type prismaPayloadRef struct {
	schema        *prisma.Schema
	model, suffix string
}

// prismaPayloadRefs are the GetPayload types of the Prisma clients of the
// files, by their names in the program.
func prismaPayloadRefs(files []*syntax.File) map[string]prismaPayloadRef {
	out := map[string]prismaPayloadRef{}
	for _, f := range files {
		for _, td := range f.Types {
			s := td.Prisma()
			if s == nil {
				continue
			}
			for _, m := range s.Models {
				base := prisma.Prefix + m.Name + "GetPayload"
				if rest, ok := strings.CutPrefix(td.Name, base); ok && !strings.HasPrefix(rest, "GetPayload") {
					if _, isModel := modelSuffix(s, td.Name); isModel {
						out[td.Name] = prismaPayloadRef{schema: s, model: m.Name, suffix: rest}
					}
				}
			}
		}
	}
	return out
}

// modelSuffix finds the model whose GetPayload name is the longest prefix
// of name (OrderGetPayload, not OrderLineGetPayload's Order).
func modelSuffix(s *prisma.Schema, name string) (string, bool) {
	best := ""
	for _, m := range s.Models {
		base := prisma.Prefix + m.Name + "GetPayload"
		if strings.HasPrefix(name, base) && len(base) > len(best) {
			best = base
		}
	}
	return best, best != ""
}

// JSONArg is the type __GodeJSON names, of a value given as JSON.
var JSONArg = &Type{Kind: KUnknown, JSONArg: true}

// jsonArgTarget is the type an object (or array) literal is read as where
// JSON is expected; expected otherwise.
func jsonArgTarget(expected *Type, array bool) *Type {
	if expected == nil || expected.Kind != KUnknown || !expected.JSONArg {
		return expected
	}
	if array {
		return ArrayOf(JSONArg)
	}
	return &Type{Kind: KRecord, Elem: JSONArg}
}
