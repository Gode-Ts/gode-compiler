package check

import (
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// LibNodeBuffer is Node's Buffer: bytes, made with Buffer.from(text,
// encoding) or node:crypto's randomBytes(n), read with toString(encoding)
// and length.
const LibNodeBuffer = "node:buffer.Buffer"

// BufferT is the type of a Buffer.
var BufferT = &Type{Kind: KLib, Lib: LibNodeBuffer}

// bufferEncodings are the encodings Buffer.from and toString take.
var bufferEncodings = map[string]bool{"utf8": true, "utf-8": true, "base64": true, "base64url": true, "hex": true, "latin1": true, "binary": true}

// globalBuffer reports whether x is Buffer, of no name of the program.
func (c *Checker) globalBuffer(x syntax.Expr) bool {
	id, ok := x.(*syntax.Ident)
	return ok && id.Name == "Buffer" && c.scope.lookup("Buffer") == nil
}

// bufferEncoding checks the encoding argument of a Buffer call: a string,
// one gode knows when written out.
func (c *Checker) bufferEncoding(arg syntax.Expr) {
	c.want(arg, c.expr(arg, String), String)
	if enc, ok := arg.(*syntax.StringLit); ok && !bufferEncodings[strings.ToLower(enc.Value)] {
		c.errorf(enc.Pos, "GODE_TYPE_002", "encoding %q is not supported; gode supports utf8, base64, base64url, hex and latin1", enc.Value)
	}
}

// bufferStatic types Buffer.from(text, encoding?) and
// Buffer.byteLength(text, encoding?).
func (c *Checker) bufferStatic(e *syntax.CallExpr, name string) *Type {
	switch name {
	case "from", "byteLength":
		if len(e.Args) < 1 || len(e.Args) > 2 {
			c.errorf(e.Pos, "GODE_TYPE_002", "Buffer.%s takes a string and its encoding", name)
			c.args(e.Args)
			return Invalid
		}
		if t := c.expr(e.Args[0], String); t.Kind != KString && t.Kind != KInvalid {
			c.errorf(e.Args[0].ExprPos(), "GODE_SUBSET_001", "Buffer.%s is supported on a string, not %s", name, t)
		}
		if len(e.Args) == 2 {
			c.bufferEncoding(e.Args[1])
		}
		c.Info.Calls[e] = &CallInfo{Kind: CallLib, Builtin: "node:buffer." + name}
		if name == "from" {
			return BufferT
		}
		return Number
	}
	c.errorf(e.Pos, "GODE_SUBSET_001", "Buffer.%s is not supported; gode supports Buffer.from and Buffer.byteLength", name)
	c.args(e.Args)
	return Invalid
}

// bufferMethod types buf.toString(encoding?).
func (c *Checker) bufferMethod(e *syntax.CallExpr, method string) *Type {
	if method != "toString" {
		c.errorf(e.Pos, "GODE_SUBSET_001", "a Buffer's %s() is not supported; gode supports toString and length", method)
		c.args(e.Args)
		return Invalid
	}
	if len(e.Args) > 1 {
		c.errorf(e.Pos, "GODE_TYPE_002", "toString takes the encoding of the string")
		c.args(e.Args)
		return String
	}
	if len(e.Args) == 1 {
		c.bufferEncoding(e.Args[0])
	}
	c.Info.Calls[e] = &CallInfo{Kind: CallLib, Builtin: "node:buffer.toString"}
	return String
}

// timingSafeEqualThrows stands for timingSafeEqual(a, b), which throws a
// RangeError of buffers of different lengths.
var timingSafeEqualThrows = &FuncInfo{Name: "timingSafeEqual", GoName: "godeTimingSafeEqual", Type: &Func{Result: Bool, Throws: true}}

// nodeBufferCall types node:crypto's randomBytes(n) and
// timingSafeEqual(a, b).
func (c *Checker) nodeBufferCall(e *syntax.CallExpr, name string) *Type {
	switch name {
	case "randomBytes":
		if len(e.Args) != 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "randomBytes takes the number of bytes")
			c.args(e.Args)
			return BufferT
		}
		c.want(e.Args[0], c.expr(e.Args[0], Number), Number)
		c.Info.Calls[e] = &CallInfo{Kind: CallLib, Builtin: "node:crypto.randomBytes"}
		return BufferT
	case "timingSafeEqual":
		if len(e.Args) != 2 {
			c.errorf(e.Pos, "GODE_TYPE_002", "timingSafeEqual takes two Buffers")
			c.args(e.Args)
			return Bool
		}
		for _, a := range e.Args {
			c.want(a, c.expr(a, BufferT), BufferT)
		}
		c.noteCall(e.Pos, timingSafeEqualThrows)
		c.Info.Calls[e] = &CallInfo{Kind: CallLib, Builtin: "node:crypto.timingSafeEqual"}
		return Bool
	}
	return nil
}
