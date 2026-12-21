package check

import (
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// NodeCrypto types node:crypto's randomUUID, which Go's crypto/rand backs,
// createHash and createHmac, of Go's crypto/sha256 and the others, and
// node:util's isDeepStrictEqual.
type NodeCrypto struct{}

// LibNodeHash is the object createHash and createHmac return: update(data)
// adds a string and returns it, digest(encoding) returns the hash.
const LibNodeHash = "node:crypto.Hash"

// nodeCryptoNames are the names gode supports.
var nodeCryptoNames = map[string]bool{"randomUUID": true, "createHash": true, "createHmac": true, "randomBytes": true, "timingSafeEqual": true}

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
		if !nodeCryptoNames[name] {
			c.errorf(imp.Pos, "GODE_BIND_003", "node:crypto's %q is not supported; gode supports randomUUID, createHash, createHmac, randomBytes and timingSafeEqual", name)
			continue
		}
		c.Declare(&Symbol{Name: local, GoName: "godeRandomUUID", Kind: SymLib, Type: &Type{Kind: KLib, Lib: libNodeCrypto + "." + name}, Const: true})
	}
	return true
}

// nodeHashAlgorithms are the algorithms of createHash and createHmac.
var nodeHashAlgorithms = map[string]bool{"md5": true, "sha1": true, "sha224": true, "sha256": true, "sha384": true, "sha512": true}

// nodeDigestEncodings are the encodings digest writes its hash in.
var nodeDigestEncodings = map[string]bool{"hex": true, "base64": true, "base64url": true, "latin1": true, "binary": true}

func a0(args []syntax.Expr) syntax.Expr {
	if len(args) == 0 {
		return nil
	}
	return args[0]
}

// nodeHashThrows stands for the calls of a hash that throw: of an
// algorithm it has not, and after its digest.
var nodeHashThrows = &FuncInfo{Name: "createHash", GoName: "godeCreateHash", Type: &Func{Result: Unknown, Throws: true}}

// freshHash reports whether e is createHash(...) or createHmac(...),
// updated or not: a hash that has not given its digest.
func (c *Checker) freshHash(e syntax.Expr) bool {
	for {
		call, ok := e.(*syntax.CallExpr)
		if !ok {
			return false
		}
		ci := c.Info.Calls[call]
		if ci == nil {
			return false
		}
		switch strings.TrimSuffix(ci.Builtin, "!") {
		case "node:crypto.createHash", "node:crypto.createHmac":
			return true
		case "node:crypto.update":
			e = call.Fn.(*syntax.MemberExpr).X
		default:
			return false
		}
	}
}

// nodeHashMethod types hash.update(data) and hash.digest(encoding). Of a
// hash held in a variable they may throw: its digest may have been given.
func (c *Checker) nodeHashMethod(e *syntax.CallExpr, recv *Type, method string) *Type {
	suffix := ""
	if m, ok := e.Fn.(*syntax.MemberExpr); ok && !c.freshHash(m.X) && (method == "update" || method == "digest") {
		suffix = "!"
		c.noteCall(e.Pos, nodeHashThrows)
	}
	switch method {
	case "update":
		if len(e.Args) != 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "update takes a string")
			c.args(e.Args)
		} else {
			c.want(e.Args[0], c.expr(e.Args[0], String), String)
		}
		c.Info.Calls[e] = &CallInfo{Kind: CallLib, Builtin: "node:crypto.update" + suffix}
		return recv
	case "digest":
		if len(e.Args) != 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "digest takes the encoding of its string, as digest(\"hex\"); a digest() of a Buffer is not supported")
			c.args(e.Args)
		} else {
			c.want(e.Args[0], c.expr(e.Args[0], String), String)
			if enc, ok := e.Args[0].(*syntax.StringLit); ok && !nodeDigestEncodings[enc.Value] {
				c.errorf(enc.Pos, "GODE_TYPE_002", "digest: encoding %q is not supported; gode supports hex, base64, base64url and latin1", enc.Value)
			}
		}
		c.Info.Calls[e] = &CallInfo{Kind: CallLib, Builtin: "node:crypto.digest" + suffix}
		return String
	}
	c.errorf(e.Pos, "GODE_TYPE_002", "a hash has no method %q; gode supports update and digest", method)
	c.args(e.Args)
	return Invalid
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
	if method == "" && recv.Kind == KLib && (recv.Lib == libNodeCrypto+".randomBytes" || recv.Lib == libNodeCrypto+".timingSafeEqual") {
		return c.nodeBufferCall(e, strings.TrimPrefix(recv.Lib, libNodeCrypto+".")), true
	}
	if recv.Kind == KLib && recv.Lib == LibNodeHash && method != "" {
		return c.nodeHashMethod(e, recv, method), true
	}
	if method == "" && recv.Kind == KLib && (recv.Lib == libNodeCrypto+".createHash" || recv.Lib == libNodeCrypto+".createHmac") {
		name := strings.TrimPrefix(recv.Lib, libNodeCrypto+".")
		want := 1
		if name == "createHmac" {
			want = 2
		}
		if len(e.Args) != want {
			c.errorf(e.Pos, "GODE_TYPE_002", "%s takes the algorithm%s", name, map[bool]string{true: " and a string key", false: ""}[want == 2])
			c.args(e.Args)
		} else {
			for _, a := range e.Args {
				c.want(a, c.expr(a, String), String)
			}
		}
		builtin := "node:crypto." + name
		if alg, ok := a0(e.Args).(*syntax.StringLit); ok {
			if !nodeHashAlgorithms[strings.ToLower(alg.Value)] {
				c.errorf(alg.Pos, "GODE_TYPE_002", "%s: algorithm %q is not supported; gode supports md5, sha1, sha224, sha256, sha384 and sha512", name, alg.Value)
			}
		} else {
			// An algorithm read at run time may be one it has not.
			builtin += "!"
			c.noteCall(e.Pos, nodeHashThrows)
		}
		c.Info.Calls[e] = &CallInfo{Kind: CallLib, Builtin: builtin}
		return &Type{Kind: KLib, Lib: LibNodeHash}, true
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
