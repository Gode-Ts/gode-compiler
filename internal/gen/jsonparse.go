package gen

// JSON.parse follows V8's src/json/json-parser.cc: the same values, objects
// in key order, and the same SyntaxError messages, with positions in
// UTF-16 code units, line and column, and the text around the unexpected
// token.

func init() {
	helperDefs["godeJSONParse"] = helperDef{imports: []string{"encoding/json", "strconv", "strings", "unicode/utf16"}, deps: []string{"godeRecord", "godeNamedError", "godeNull"}, code: `
// godeJSONParse is JSON.parse(s) read as a T: unknown keeps the values as
// JavaScript has them, other types decode them.
func godeJSONParse[T any](s string) (T, error) {
	var out T
	tree, err := godeJSONRead(s)
	if err != nil {
		return out, err
	}
	if p, ok := any(&out).(*any); ok {
		*p = tree
		return out, nil
	}
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		return out, err
	}
	return out, godeOrderAny(&out, []byte(s))
}

type godeJSONScanner struct {
	src []uint16
	pos int
	err error
}

// godeJSONRead parses s as V8 does, into nil, bool, float64, string,
// []any and *godeRecord[any].
func godeJSONRead(s string) (any, error) {
	p := &godeJSONScanner{src: utf16.Encode([]rune(s))}
	p.space()
	v := p.value()
	if p.err == nil {
		p.space()
		if p.pos < len(p.src) {
			p.fail("Unexpected non-whitespace character after JSON")
		}
	}
	return v, p.err
}

func (p *godeJSONScanner) space() {
	for p.pos < len(p.src) {
		switch p.src[p.pos] {
		case ' ', '\t', '\n', '\r':
			p.pos++
		default:
			return
		}
	}
}

// fail reports msg at the current position, as "msg in JSON at position
// N (line L column C)".
func (p *godeJSONScanner) fail(msg string) {
	if p.err != nil {
		return
	}
	line, last := 1, 0
	for i := 0; i < p.pos; i++ {
		c := p.src[i]
		if c == '\r' && i < p.pos-1 && p.src[i+1] == '\n' {
			i++
			c = '\n'
		}
		if c == '\r' || c == '\n' {
			line++
			last = i + 1
		}
	}
	in := " in JSON"
	if strings.HasSuffix(msg, "after JSON") {
		in = ""
	}
	p.err = &godeNamedError{"SyntaxError", msg + in + " at position " + strconv.Itoa(p.pos) + " (line " + strconv.Itoa(line) + " column " + strconv.Itoa(p.pos-last+1) + ")"}
}

// unexpected reports the token at the current position, which no rule
// expected.
func (p *godeJSONScanner) unexpected() {
	if p.err != nil {
		return
	}
	if p.pos >= len(p.src) {
		p.err = &godeNamedError{"SyntaxError", "Unexpected end of JSON input"}
		return
	}
	c := p.src[p.pos]
	switch {
	case c == '-' || c >= '0' && c <= '9':
		p.fail("Unexpected number")
		return
	case c == '"':
		p.fail("Unexpected string")
		return
	}
	src := string(utf16.Decode(p.src))
	switch src {
	case "NaN", "Infinity", "undefined", "[object Object]":
		p.err = &godeNamedError{"SyntaxError", "\"" + src + "\" is not valid JSON"}
		return
	}
	tok := "Unexpected token '" + string(utf16.Decode(p.src[p.pos:p.pos+1])) + "', "
	n := len(p.src)
	const ctx = 10
	switch {
	case n < 2*ctx+1:
		p.err = &godeNamedError{"SyntaxError", tok + "\"" + src + "\" is not valid JSON"}
	case p.pos < ctx:
		p.err = &godeNamedError{"SyntaxError", tok + "\"" + string(utf16.Decode(p.src[:p.pos+ctx])) + "\"... is not valid JSON"}
	case p.pos < n-ctx:
		p.err = &godeNamedError{"SyntaxError", tok + "...\"" + string(utf16.Decode(p.src[p.pos-ctx:p.pos+ctx])) + "\"... is not valid JSON"}
	default:
		p.err = &godeNamedError{"SyntaxError", tok + "...\"" + string(utf16.Decode(p.src[p.pos-ctx:])) + "\" is not valid JSON"}
	}
}

// expect consumes c after whitespace, or reports msg.
func (p *godeJSONScanner) expect(c uint16, msg string) bool {
	p.space()
	if p.pos < len(p.src) && p.src[p.pos] == c {
		p.pos++
		return true
	}
	p.fail(msg)
	return false
}

func (p *godeJSONScanner) peek(c uint16) bool {
	p.space()
	if p.pos < len(p.src) && p.src[p.pos] == c {
		p.pos++
		return true
	}
	return false
}

func (p *godeJSONScanner) value() any {
	p.space()
	if p.err != nil {
		return nil
	}
	if p.pos >= len(p.src) {
		p.unexpected()
		return nil
	}
	switch c := p.src[p.pos]; {
	case c == '"':
		p.pos++
		return p.str()
	case c == '-' || c >= '0' && c <= '9':
		return p.number()
	case c == '{':
		p.pos++
		r := godeNewRecord[any]()
		if p.peek('}') {
			return r
		}
		msg := "Expected property name or '}'"
		for {
			p.space()
			if p.pos >= len(p.src) || p.src[p.pos] != '"' {
				p.fail(msg)
				return nil
			}
			p.pos++
			k := p.str()
			if p.err != nil || !p.expect(':', "Expected ':' after property name") {
				return nil
			}
			v := p.value()
			if p.err != nil {
				return nil
			}
			r.Set(k, v)
			if p.peek(',') {
				msg = "Expected double-quoted property name"
				continue
			}
			if !p.expect('}', "Expected ',' or '}' after property value") {
				return nil
			}
			return r
		}
	case c == '[':
		p.pos++
		out := []any{}
		if p.peek(']') {
			return out
		}
		for {
			v := p.value()
			if p.err != nil {
				return nil
			}
			out = append(out, v)
			if p.peek(',') {
				continue
			}
			if !p.expect(']', "Expected ',' or ']' after array element") {
				return nil
			}
			return out
		}
	case c == 't':
		p.literal("true")
		return true
	case c == 'f':
		p.literal("false")
		return false
	case c == 'n':
		p.literal("null")
		return godeNull
	}
	p.unexpected()
	return nil
}

func (p *godeJSONScanner) literal(word string) {
	for i := 0; i < len(word); i++ {
		if p.pos >= len(p.src) {
			p.unexpected()
			return
		}
		if p.src[p.pos] != uint16(word[i]) {
			p.unexpected()
			return
		}
		p.pos++
	}
}

func (p *godeJSONScanner) digit() bool {
	return p.pos < len(p.src) && p.src[p.pos] >= '0' && p.src[p.pos] <= '9'
}

func (p *godeJSONScanner) digits() {
	for p.digit() {
		p.pos++
	}
}

func (p *godeJSONScanner) number() any {
	start := p.pos
	if p.src[p.pos] == '-' {
		p.pos++
	}
	if p.pos < len(p.src) && p.src[p.pos] == '0' {
		p.pos++
		if p.digit() {
			p.unexpected()
			return nil
		}
	} else {
		if !p.digit() {
			p.fail("No number after minus sign")
			return nil
		}
		p.digits()
	}
	if p.pos < len(p.src) && p.src[p.pos] == '.' {
		p.pos++
		if !p.digit() {
			p.fail("Unterminated fractional number")
			return nil
		}
		p.digits()
	}
	if p.pos < len(p.src) && (p.src[p.pos] == 'e' || p.src[p.pos] == 'E') {
		p.pos++
		if p.pos < len(p.src) && (p.src[p.pos] == '+' || p.src[p.pos] == '-') {
			p.pos++
		}
		if !p.digit() {
			p.fail("Exponent part is missing a number")
			return nil
		}
		p.digits()
	}
	f, _ := strconv.ParseFloat(string(utf16.Decode(p.src[start:p.pos])), 64)
	return f
}

// str reads a string after its opening quote.
func (p *godeJSONScanner) str() string {
	var out []uint16
	for {
		if p.pos >= len(p.src) {
			p.fail("Unterminated string")
			return ""
		}
		c := p.src[p.pos]
		switch {
		case c == '"':
			p.pos++
			return string(utf16.Decode(out))
		case c < 0x20:
			p.fail("Bad control character in string literal")
			return ""
		case c != '\\':
			out = append(out, c)
			p.pos++
			continue
		}
		p.pos++
		if p.pos >= len(p.src) {
			p.unexpected() // the end
			return ""
		}
		switch e := p.src[p.pos]; e {
		case '"', '\\', '/':
			out = append(out, e)
		case 'b':
			out = append(out, '\b')
		case 'f':
			out = append(out, '\f')
		case 'n':
			out = append(out, '\n')
		case 'r':
			out = append(out, '\r')
		case 't':
			out = append(out, '\t')
		case 'u':
			var v uint16
			for i := 0; i < 4; i++ {
				p.pos++
				d := -1
				if p.pos < len(p.src) {
					switch h := p.src[p.pos]; {
					case h >= '0' && h <= '9':
						d = int(h - '0')
					case h >= 'a' && h <= 'f':
						d = int(h-'a') + 10
					case h >= 'A' && h <= 'F':
						d = int(h-'A') + 10
					}
				}
				if d < 0 {
					p.fail("Bad Unicode escape")
					return ""
				}
				v = v*16 + uint16(d)
			}
			out = append(out, v)
		default:
			p.fail("Bad escaped character")
			return ""
		}
		p.pos++
	}
}
`}
}
