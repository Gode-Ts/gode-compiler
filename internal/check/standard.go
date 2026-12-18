package check

import "github.com/Gode-Ts/gode-compiler/internal/syntax"

// A zod schema passes as a Standard Schema, { "~standard": { version,
// vendor, validate } }, as zod's schemas implement it: validate parses
// the value and gives { value } or { issues }, each issue a message and a
// path.

// StandardShape is what the Standard Schema type t reads, when it is
// one: the props, the union validate returns, its member with the value
// and the one with the issues, and the issue type.
type StandardShape struct {
	Props, Result, Success, Failure, Issue *Type
}

// StandardOf is the shape of t, or nil when t is no Standard Schema.
func StandardOf(t *Type) *StandardShape {
	if t == nil || t.Kind != KStruct || t.Struct.Class != nil {
		return nil
	}
	std := fieldOf(t.Struct, "~standard")
	if std == nil || std.Type.Kind != KStruct {
		return nil
	}
	validate := fieldOf(std.Type.Struct, "validate")
	if validate == nil || validate.Type.Kind != KFunc || len(validate.Type.Func.Params) != 1 {
		return nil
	}
	res := validate.Type.Func.Result
	has, lacks := presenceOf(res, "issues")
	if has == nil {
		return nil
	}
	issues := fieldOf(has.Struct, "issues")
	if issues.Type.Kind != KArray || issues.Type.Elem.Kind != KStruct || fieldOf(lacks.Struct, "value") == nil {
		return nil
	}
	return &StandardShape{Props: std.Type, Result: res, Success: lacks, Failure: has, Issue: issues.Type.Elem}
}

// zodStandard reports whether the zod schema src passes as the Standard
// Schema dst: what it reads passes as dst's value.
func zodStandard(src, dst *Type) bool {
	if !IsZodSchema(src) {
		return false
	}
	sh := StandardOf(dst)
	if sh == nil {
		return false
	}
	value := fieldOf(sh.Success.Struct, "value").Type
	return value.Kind == KUnknown && len(value.Members) == 0 || Assignable(src.Zod.Out, value)
}

// zodAsStandard binds S extends StandardSchemaV1, inferred as a zod
// schema, to StandardSchemaV1<In, Out> of what the schema reads, which the
// schema passes as: S["~standard"] is then the props, and the output
// types read from it the schema's.
func (c *Checker) zodAsStandard(params []*syntax.TypeParam, bind map[string]*Type) {
	for _, tp := range params {
		t := bind[tp.Name]
		if !IsZodSchema(t) || tp.Constraint == nil || tp.Constraint.Kind != syntax.TypeName {
			continue
		}
		in := t.Zod.In
		if in == nil {
			in = t.Zod.Out
		}
		args := map[string]*Type{}
		for name, x := range bind {
			args[name] = x
		}
		args["__godeIn"], args["__godeOut"] = in, t.Zod.Out
		te := &syntax.TypeExpr{Pos: tp.Constraint.Pos, Kind: syntax.TypeName, Name: tp.Constraint.Name,
			Args: []*syntax.TypeExpr{{Kind: syntax.TypeName, Name: "__godeIn"}, {Kind: syntax.TypeName, Name: "__godeOut"}}}
		var std *Type
		mark := len(c.diags)
		c.withTypeArgs(args, func() { std = c.resolveType(te) })
		if len(c.diags) > mark || StandardOf(std) == nil || !zodStandard(t, std) {
			c.diags = c.diags[:mark]
			continue
		}
		bind[tp.Name] = std
	}
}
