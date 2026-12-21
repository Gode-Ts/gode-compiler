package gen

import (
	"fmt"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// bufferCall is the Go of a call of Node's Buffer, and of node:crypto's
// randomBytes and timingSafeEqual.
func (g *gen) bufferCall(e *syntax.CallExpr, builtin string) (string, bool) {
	enc := func(i int) string {
		if i < len(e.Args) {
			return g.valueAs(e.Args[i], check.String)
		}
		return `"utf8"`
	}
	switch builtin {
	case "node:buffer.from":
		g.helper("godeBuffer")
		return fmt.Sprintf("godeBufferFrom(%s, %s)", g.valueAs(e.Args[0], check.String), enc(1)), true
	case "node:buffer.byteLength":
		g.helper("godeBuffer")
		return fmt.Sprintf("float64(len(godeBufferFrom(%s, %s).b))", g.valueAs(e.Args[0], check.String), enc(1)), true
	case "node:buffer.toString":
		g.helper("godeBuffer")
		return fmt.Sprintf("%s.String(%s)", g.expr(e.Fn.(*syntax.MemberExpr).X), enc(0)), true
	case "node:crypto.randomBytes":
		g.helper("godeBuffer")
		return fmt.Sprintf("godeRandomBytes(%s)", g.valueAs(e.Args[0], check.Number)), true
	case "node:crypto.timingSafeEqual":
		g.helper("godeBuffer")
		call := fmt.Sprintf("godeTimingSafeEqualErr(%s, %s)", g.valueAs(e.Args[0], check.BufferT), g.valueAs(e.Args[1], check.BufferT))
		return g.checkErr(call, &check.Func{Result: check.Bool, Throws: true}), true
	}
	return "", false
}

func init() {
	helperDefs["godeBuffer"] = helperDef{deps: []string{"godeNamedError"}, imports: []string{"crypto/rand", "crypto/subtle", "encoding/base64", "encoding/hex", "strings", "unicode/utf16"}, code: `
// godeBuffer is Node's Buffer: bytes.
type godeBuffer struct{ b []byte }

// godeBufferFrom is Buffer.from(s, encoding): base64 and base64url read
// either alphabet, skip what is not of it and end at =; hex reads pairs
// up to the first that is not; latin1 keeps a byte of each UTF-16 unit.
func godeBufferFrom(s, encoding string) *godeBuffer {
	switch strings.ToLower(encoding) {
	case "base64", "base64url":
		var out []byte
		acc, bits := 0, 0
		for i := 0; i < len(s); i++ {
			c := s[i]
			var v int
			switch {
			case c == '=':
				i = len(s)
				continue
			case c >= 'A' && c <= 'Z':
				v = int(c - 'A')
			case c >= 'a' && c <= 'z':
				v = int(c-'a') + 26
			case c >= '0' && c <= '9':
				v = int(c-'0') + 52
			case c == '+' || c == '-':
				v = 62
			case c == '/' || c == '_':
				v = 63
			default:
				continue
			}
			acc = acc<<6 | v
			bits += 6
			if bits >= 8 {
				bits -= 8
				out = append(out, byte(acc>>bits))
				acc &= 1<<bits - 1
			}
		}
		return &godeBuffer{b: out}
	case "hex":
		var out []byte
		for i := 0; i+1 < len(s); i += 2 {
			b, err := hex.DecodeString(s[i : i+2])
			if err != nil {
				break
			}
			out = append(out, b[0])
		}
		return &godeBuffer{b: out}
	case "latin1", "binary":
		units := utf16.Encode([]rune(s))
		out := make([]byte, len(units))
		for i, u := range units {
			out[i] = byte(u)
		}
		return &godeBuffer{b: out}
	}
	return &godeBuffer{b: []byte(s)}
}

// String is buf.toString(encoding): UTF-8 read as the WHATWG decoder
// does, a U+FFFD for each bad sequence.
func (x *godeBuffer) String(encoding string) string {
	switch strings.ToLower(encoding) {
	case "base64":
		return base64.StdEncoding.EncodeToString(x.b)
	case "base64url":
		return base64.RawURLEncoding.EncodeToString(x.b)
	case "hex":
		return hex.EncodeToString(x.b)
	case "latin1", "binary":
		r := make([]rune, len(x.b))
		for i, c := range x.b {
			r[i] = rune(c)
		}
		return string(r)
	}
	b := x.b
	var sb strings.Builder
	for i := 0; i < len(b); {
		c := b[i]
		if c < 0x80 {
			sb.WriteByte(c)
			i++
			continue
		}
		need, lower, upper := 0, byte(0x80), byte(0xBF)
		var cp rune
		switch {
		case c >= 0xC2 && c <= 0xDF:
			need, cp = 1, rune(c&0x1F)
		case c >= 0xE0 && c <= 0xEF:
			need, cp = 2, rune(c&0x0F)
			if c == 0xE0 {
				lower = 0xA0
			} else if c == 0xED {
				upper = 0x9F
			}
		case c >= 0xF0 && c <= 0xF4:
			need, cp = 3, rune(c&0x07)
			if c == 0xF0 {
				lower = 0x90
			} else if c == 0xF4 {
				upper = 0x8F
			}
		default:
			sb.WriteRune(0xFFFD)
			i++
			continue
		}
		j, ok := i+1, true
		for k := 0; k < need; k++ {
			if j >= len(b) || b[j] < lower || b[j] > upper {
				ok = false
				break
			}
			cp = cp<<6 | rune(b[j]&0x3F)
			lower, upper = 0x80, 0xBF
			j++
		}
		if !ok {
			sb.WriteRune(0xFFFD)
		} else {
			sb.WriteRune(cp)
		}
		i = j
	}
	return sb.String()
}

// godeRandomBytes is node:crypto's randomBytes(n).
func godeRandomBytes(n float64) *godeBuffer {
	b := make([]byte, max(0, int(n)))
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return &godeBuffer{b: b}
}

// godeTimingSafeEqualErr is node:crypto's timingSafeEqual(a, b): a
// RangeError of buffers of different lengths.
func godeTimingSafeEqualErr(a, b *godeBuffer) (bool, error) {
	if len(a.b) != len(b.b) {
		return false, &godeNamedError{name: "RangeError", msg: "Input buffers must have the same byte length"}
	}
	return subtle.ConstantTimeCompare(a.b, b.b) == 1, nil
}`}
}
