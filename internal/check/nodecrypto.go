package check

import "github.com/Gode-Ts/gode-compiler/internal/syntax"

// NodeCrypto types node:crypto's randomUUID, which Go's crypto/rand backs,
// and node:util's isDeepStrictEqual.
type NodeCrypto struct{}

const libNodeUtil = "node:util.fn"

const libNodeCrypto = "node:crypto.fn"

func (NodeCrypto) Bind(c *Checker, imp *syntax.Import) bool {
	if imp.Source == "node:util" || imp.Source == "util" {
		if imp.Namespace != "" || imp.Default != "" {
			c.errorf(imp.Pos, "GODE_BIND_003", "gode supports node:util through its names, as import { isDeepStrictEqual } from \"node:util\"")
		}
		for i, name := range imp.Names {
			local := name
			if i < len(imp.Locals) {
				local = imp.Locals[i]
			}
			if name != "isDeepStrictEqual" {
				c.errorf(imp.Pos, "GODE_BIND_003", "node:util's %q is not supported; gode supports isDeepStrictEqual", name)
				continue
			}
			c.Declare(&Symbol{Name: local, GoName: "godeDeepEqual", Kind: SymLib, Type: &Type{Kind: KLib, Lib: libNodeUtil + "." + name}, Const: true})
		}
		return true
	}
	if imp.Source != "node:crypto" && imp.Source != "crypto" {
		return false
	}
	if imp.Namespace != "" || imp.Default != "" {
		c.errorf(imp.Pos, "GODE_BIND_003", "gode supports node:crypto through its names, as import { randomUUID } from \"node:crypto\"")
	}
	for i, name := range imp.Names {
		local := name
		if i < len(imp.Locals) {
			local = imp.Locals[i]
		}
		if name != "randomUUID" {
			c.errorf(imp.Pos, "GODE_BIND_003", "node:crypto's %q is not supported; gode supports randomUUID", name)
			continue
		}
		c.Declare(&Symbol{Name: local, GoName: "godeRandomUUID", Kind: SymLib, Type: &Type{Kind: KLib, Lib: libNodeCrypto + "." + name}, Const: true})
	}
	return true
}

func (NodeCrypto) TypeNamed(name string) (*Type, bool) { return nil, false }

func (NodeCrypto) Member(c *Checker, e *syntax.MemberExpr, recv *Type) (*Type, bool) {
	return nil, false
}

func (NodeCrypto) TopLevel(c *Checker, stmt syntax.Stmt) bool { return false }

func (NodeCrypto) Finish(c *Checker) {}

func (NodeCrypto) Call(c *Checker, e *syntax.CallExpr, recv *Type, method string) (*Type, bool) {
	if method == "" && recv.Kind == KLib && recv.Lib == libNodeUtil+".isDeepStrictEqual" {
		if len(e.Args) != 2 {
			c.errorf(e.Pos, "GODE_TYPE_002", "isDeepStrictEqual takes two values")
			c.args(e.Args)
			return Bool, true
		}
		c.args(e.Args)
		c.Info.Calls[e] = &CallInfo{Kind: CallLib, Builtin: "node:util.isDeepStrictEqual"}
		return Bool, true
	}
	if method != "" || recv.Kind != KLib || recv.Lib != libNodeCrypto+".randomUUID" {
		return nil, false
	}
	if len(e.Args) != 0 {
		c.errorf(e.Pos, "GODE_TYPE_002", "randomUUID takes no arguments")
		c.args(e.Args)
	}
	c.Info.Calls[e] = &CallInfo{Kind: CallLib, Builtin: "node:crypto.randomUUID"}
	return String, true
}
