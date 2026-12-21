package check

import "github.com/Gode-Ts/gode-compiler/internal/syntax"

// zodObjectSpreads writes in place the properties a zod object spreads
// from a const of its file, as
//
//	const authFields = { brandId: brandIdSchema.optional() }
//	const login = z.object({ ...authFields, email: z.string() })
//
// whose shape gode reads as written: login's object gets a copy of
// brandId: brandIdSchema.optional(). A schema is immutable, so a copy of
// one is the same schema. The const must hold an object of name: value
// properties only, declared at the top level of the same file.
func zodObjectSpreads(files []*syntax.File) {
	for _, f := range files {
		consts := map[string]*syntax.ObjectLit{}
		for _, s := range f.Stmts {
			v, ok := s.(*syntax.VarStmt)
			if !ok || !v.Const || v.Names != nil || v.Value == nil || v.Type != nil {
				continue
			}
			value := v.Value
			if a, ok := value.(*syntax.AssertExpr); ok && a.Op == "const" {
				value = a.X
			}
			if obj, ok := value.(*syntax.ObjectLit); ok && plainProps(obj) {
				consts[v.Name] = obj
			}
		}
		if len(consts) == 0 {
			continue
		}
		zs := zodLocals(f)
		syntax.Walk(f, func(n any) bool {
			call, ok := n.(*syntax.CallExpr)
			if !ok || len(call.Args) == 0 || !zodObjectCall(call, zs) {
				return true
			}
			lit, ok := call.Args[0].(*syntax.ObjectLit)
			if !ok {
				return true
			}
			var props []*syntax.Prop
			expanded := false
			for _, p := range lit.Props {
				var src *syntax.ObjectLit
				if id, isIdent := p.Value.(*syntax.Ident); isIdent && p.Spread {
					src = consts[id.Name]
				}
				if src == nil {
					props = append(props, p)
					continue
				}
				for _, sp := range src.Props {
					cp := syntax.Clone(sp)
					cp.Pos = p.Pos
					props = append(props, cp)
				}
				expanded = true
			}
			if expanded {
				// A property written after the spread wins, as in
				// JavaScript: the last of a name is kept, where the first was.
				lit.Props = lastOfEach(props)
			}
			return true
		})
	}
}

// zodObjectCall reports z.object(...), z.strictObject(...) or
// z.looseObject(...), of a name zs holds for zod's z.
func zodObjectCall(call *syntax.CallExpr, zs map[string]bool) bool {
	m, ok := call.Fn.(*syntax.MemberExpr)
	if !ok {
		return false
	}
	x, ok := m.X.(*syntax.Ident)
	if !ok || !zs[x.Name] {
		return false
	}
	switch m.Name {
	case "object", "strictObject", "looseObject":
		return true
	}
	return false
}

// plainProps reports an object of name: value properties only.
func plainProps(obj *syntax.ObjectLit) bool {
	for _, p := range obj.Props {
		if p.Spread || p.KeyExpr != nil || p.Value == nil {
			return false
		}
		if _, fn := p.Value.(*syntax.ArrowFunc); fn {
			return false
		}
	}
	return true
}

// lastOfEach keeps each name's last property, at the place of its first.
func lastOfEach(props []*syntax.Prop) []*syntax.Prop {
	at := map[string]int{}
	var out []*syntax.Prop
	for _, p := range props {
		if p.Spread || p.KeyExpr != nil {
			out = append(out, p)
			continue
		}
		if i, ok := at[p.Key]; ok {
			out[i] = p
			continue
		}
		at[p.Key] = len(out)
		out = append(out, p)
	}
	return out
}

// zodLocals are the names f gives zod's z: z, or the name a workspace
// gave it where another file's z is of another module (z__1).
func zodLocals(f *syntax.File) map[string]bool {
	zs := map[string]bool{}
	for _, imp := range f.Imports {
		if imp.Source != "zod" && imp.Source != "zod/v3" {
			continue
		}
		if imp.Namespace != "" {
			zs[imp.Namespace] = true
		}
		if imp.Default != "" {
			zs[imp.Default] = true
		}
		for i, name := range imp.Names {
			if name == "z" && i < len(imp.Locals) {
				zs[imp.Locals[i]] = true
			}
		}
	}
	return zs
}
