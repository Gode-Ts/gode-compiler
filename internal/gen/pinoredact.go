package gen

// pino's redact option: paths of the log object whose values are written
// as a censor, "[Redacted]", or left out.
func init() {
	helperDefs["godePinoRedact"] = helperDef{imports: []string{"bytes", "encoding/json", "strconv", "strings", "sync"}, code: `
type godePinoRedactSpec struct {
	paths  [][]string
	censor string
	remove bool
}

var godePinoRedactSpecs sync.Map

// godePinoRedaction is the redact option, string paths or { paths,
// censor, remove }, written as JSON, which loggers keep.
func godePinoRedaction(v any) string {
	text, ok := godePinoStringify(v)
	if !ok {
		return ""
	}
	var raw any
	if json.Unmarshal([]byte(text), &raw) != nil {
		return ""
	}
	spec := map[string]any{"censor": "[Redacted]", "remove": false}
	paths := raw
	if o, ok := raw.(map[string]any); ok {
		paths = o["paths"]
		if c, ok := o["censor"].(string); ok {
			spec["censor"] = c
		}
		if r, ok := o["remove"].(bool); ok {
			spec["remove"] = r
		}
	}
	list, _ := paths.([]any)
	var out []string
	for _, p := range list {
		if s, ok := p.(string); ok {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return ""
	}
	spec["paths"] = out
	b, _ := json.Marshal(spec)
	return string(b)
}

func godePinoRedactOf(redaction string) *godePinoRedactSpec {
	if redaction == "" {
		return nil
	}
	if s, ok := godePinoRedactSpecs.Load(redaction); ok {
		return s.(*godePinoRedactSpec)
	}
	var raw struct {
		Paths  []string
		Censor string
		Remove bool
	}
	json.Unmarshal([]byte(redaction), &raw)
	spec := &godePinoRedactSpec{censor: raw.Censor, remove: raw.Remove}
	for _, p := range raw.Paths {
		spec.paths = append(spec.paths, godePinoPath(p))
	}
	godePinoRedactSpecs.Store(redaction, spec)
	return spec
}

// godePinoPath splits a.b, a["b-c"] and a[*].b into their keys.
func godePinoPath(p string) []string {
	var keys []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			keys = append(keys, cur.String())
			cur.Reset()
		}
	}
	for i := 0; i < len(p); i++ {
		switch p[i] {
		case '.':
			flush()
		case '[':
			flush()
			end := strings.IndexByte(p[i:], ']')
			if end < 0 {
				cur.WriteString(p[i:])
				i = len(p)
				continue
			}
			inner := p[i+1 : i+end]
			if u, err := strconv.Unquote(inner); err == nil {
				inner = u
			} else if len(inner) >= 2 && inner[0] == '\'' && inner[len(inner)-1] == '\'' {
				inner = inner[1 : len(inner)-1]
			}
			keys = append(keys, inner)
			i += end
		default:
			cur.WriteByte(p[i])
		}
	}
	flush()
	return keys
}

// godePinoRedactKey is what to write of key k, of value v, in the log
// object: drop, the censor, v redacted below k, or v as it is (nil).
func (s *godePinoRedactSpec) key(k string, v any) (drop bool, out *string) {
	var below [][]string
	for _, p := range s.paths {
		if len(p) == 0 || p[0] != k && p[0] != "*" {
			continue
		}
		if len(p) == 1 {
			if s.remove {
				return true, nil
			}
			c := strconv.Quote(s.censor)
			return false, &c
		}
		below = append(below, p[1:])
	}
	if len(below) == 0 {
		return false, nil
	}
	text, ok := godePinoStringify(v)
	if !ok {
		return false, nil
	}
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	node, err := godePinoDecode(dec)
	if err != nil {
		return false, nil
	}
	for _, p := range below {
		node = s.apply(node, p)
	}
	var b bytes.Buffer
	godePinoEncode(&b, node)
	r := b.String()
	return false, &r
}

// godePinoObj is a JSON object read in order.
type godePinoObj struct {
	keys []string
	vals []any
}

func godePinoDecode(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		if t == '{' {
			o := &godePinoObj{}
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, err
				}
				v, err := godePinoDecode(dec)
				if err != nil {
					return nil, err
				}
				o.keys = append(o.keys, kt.(string))
				o.vals = append(o.vals, v)
			}
			_, err := dec.Token()
			return o, err
		}
		var a []any
		for dec.More() {
			v, err := godePinoDecode(dec)
			if err != nil {
				return nil, err
			}
			a = append(a, v)
		}
		_, err := dec.Token()
		return a, err
	}
	return tok, nil
}

func godePinoEncode(b *bytes.Buffer, v any) {
	switch x := v.(type) {
	case *godePinoObj:
		b.WriteByte('{')
		for i, k := range x.keys {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(strconv.Quote(k))
			b.WriteByte(':')
			godePinoEncode(b, x.vals[i])
		}
		b.WriteByte('}')
	case []any:
		b.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			godePinoEncode(b, e)
		}
		b.WriteByte(']')
	default:
		j, _ := json.Marshal(x)
		b.Write(j)
	}
}

// apply redacts the path p below node.
func (s *godePinoRedactSpec) apply(node any, p []string) any {
	switch x := node.(type) {
	case *godePinoObj:
		for i := 0; i < len(x.keys); i++ {
			if p[0] != "*" && x.keys[i] != p[0] {
				continue
			}
			if len(p) > 1 {
				x.vals[i] = s.apply(x.vals[i], p[1:])
				continue
			}
			if s.remove {
				x.keys = append(x.keys[:i], x.keys[i+1:]...)
				x.vals = append(x.vals[:i], x.vals[i+1:]...)
				i--
				continue
			}
			x.vals[i] = s.censor
		}
	case []any:
		for i := range x {
			if p[0] != "*" && p[0] != strconv.Itoa(i) {
				continue
			}
			if len(p) > 1 {
				x[i] = s.apply(x[i], p[1:])
			} else if !s.remove {
				x[i] = s.censor
			}
		}
	}
	return node
}`}
}
