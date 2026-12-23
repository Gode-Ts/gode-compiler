package check

import "github.com/Gode-Ts/gode-compiler/internal/syntax"

// readsParam reports whether fd only reads its parameter i: through its
// properties, a spread of it, or as the argument of a function of the
// program that only reads it, and never writes to it or a property of
// it, nor keeps it. A copy of an argument with more properties, as the
// parameter's type, then reads the same: TypeScript passes the object,
// Go a copy of what the function reads.
func (c *Checker) readsParam(fd *syntax.FuncDecl, i int) bool {
	return c.readsParamDepth(fd, i, 0)
}

type paramKey struct {
	fd *syntax.FuncDecl
	i  int
}

func (c *Checker) readsParamDepth(fd *syntax.FuncDecl, i, depth int) bool {
	if fd == nil || fd.Body == nil || i >= len(fd.Params) || depth > 4 {
		return false
	}
	p := fd.Params[i]
	if p.Name == "" || p.Rest || p.Property {
		return false
	}
	key := paramKey{fd, i}
	if r, ok := c.readParams[key]; ok {
		return r
	}
	if c.readParams == nil {
		c.readParams = map[paramKey]bool{}
	}
	c.readParams[key] = false // a cycle reads as a write
	name := p.Name
	root := func(e syntax.Expr) *syntax.Ident {
		for {
			switch x := e.(type) {
			case *syntax.MemberExpr:
				e = x.X
			case *syntax.IndexExpr:
				e = x.X
			case *syntax.Ident:
				if x.Name == name {
					return x
				}
				return nil
			default:
				return nil
			}
		}
	}
	bad := false
	ok := map[*syntax.Ident]bool{}
	syntax.Walk(fd.Body, func(n any) bool {
		switch x := n.(type) {
		case *syntax.AssignStmt:
			if root(x.Target) != nil {
				bad = true
			}
		case *syntax.UnaryExpr:
			if x.Op == "delete" && root(x.X) != nil {
				bad = true
			}
		case *syntax.CallExpr:
			if m, isMember := x.Fn.(*syntax.MemberExpr); isMember && (mutators[m.Name] || m.Name == "copyWithin") && root(m.X) != nil {
				bad = true
			}
			if fn, isIdent := x.Fn.(*syntax.Ident); isIdent {
				for j, a := range x.Args {
					id, isArg := a.(*syntax.Ident)
					if !isArg || id.Name != name {
						continue
					}
					if sym := c.scope.lookup(fn.Name); sym != nil && sym.Kind == SymFunc && sym.Func != nil && c.readsParamDepth(sym.Func.Decl, j, depth+1) {
						ok[id] = true
					}
				}
			}
		case *syntax.MemberExpr:
			if id, isIdent := x.X.(*syntax.Ident); isIdent && id.Name == name {
				ok[id] = true
			}
		case *syntax.IndexExpr:
			if id, isIdent := x.X.(*syntax.Ident); isIdent && id.Name == name {
				ok[id] = true
			}
		case *syntax.ObjectLit:
			for _, pr := range x.Props {
				if id, isIdent := pr.Value.(*syntax.Ident); isIdent && pr.Spread && id.Name == name {
					ok[id] = true
				}
			}
		case *syntax.SpreadExpr:
			if id, isIdent := x.X.(*syntax.Ident); isIdent && id.Name == name {
				ok[id] = true
			}
		}
		return true
	})
	syntax.Walk(fd.Body, func(n any) bool {
		if id, isIdent := n.(*syntax.Ident); isIdent && id.Name == name && !ok[id] {
			bad = true
		}
		return !bad
	})
	c.readParams[key] = !bad
	return !bad
}

// writesParam reports whether fd writes to its parameter i or a property
// of it: x.a = v, delete x.a, or x.items.push(v).
func writesParam(fd *syntax.FuncDecl, i int) bool {
	if fd == nil || fd.Body == nil || i >= len(fd.Params) || fd.Params[i].Name == "" {
		return false
	}
	name := fd.Params[i].Name
	rooted := func(e syntax.Expr) bool {
		for {
			switch x := e.(type) {
			case *syntax.MemberExpr:
				e = x.X
			case *syntax.IndexExpr:
				e = x.X
			case *syntax.Ident:
				return x.Name == name
			default:
				return false
			}
		}
	}
	writes := false
	syntax.Walk(fd.Body, func(n any) bool {
		switch x := n.(type) {
		case *syntax.AssignStmt:
			_, member := x.Target.(*syntax.MemberExpr)
			_, index := x.Target.(*syntax.IndexExpr)
			writes = writes || (member || index) && rooted(x.Target)
		case *syntax.UnaryExpr:
			writes = writes || x.Op == "delete" && rooted(x.X)
		case *syntax.CallExpr:
			if m, ok := x.Fn.(*syntax.MemberExpr); ok && (mutators[m.Name] || m.Name == "copyWithin") {
				_, own := m.X.(*syntax.Ident)
				writes = writes || !own && rooted(m.X)
			}
		}
		return !writes
	})
	return writes
}
