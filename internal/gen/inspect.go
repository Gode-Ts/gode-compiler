package gen

// console.log writes values that are not strings or numbers as Node's
// util.inspect does: { name: 'a', tags: [ 'x', 'y' ] }, nested objects
// past depth 2 as [Object], one entry a line past 80 columns, and long
// arrays in columns. godeInspect ports the rules of Node's
// lib/internal/util/inspect.js (formatValue, reduceToSingleString,
// isBelowBreakLength, groupArrayElements and strEscape) for the values a
// program holds, read by reflection.

func init() {
	helperDefs["godeInspect"] = helperDef{imports: []string{"math", "reflect", "strings"}, deps: []string{"godeLogNum", "godeJSON", "godeNull"}, code: `
// godeInspect writes v as console.log does with a value that is not a
// string: as Node's util.inspect with its defaults.
func godeInspect(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	c := &godeInspector{}
	return c.value(reflect.ValueOf(v), 0)
}

// godeInspectNil is godeInspect, with missing for a nil value.
func godeInspectNil(v any, missing string) string {
	rv := reflect.ValueOf(v)
	if !rv.IsValid() || (rv.Kind() == reflect.Pointer || rv.Kind() == reflect.Slice || rv.Kind() == reflect.Interface) && rv.IsNil() {
		return missing
	}
	return godeInspect(v)
}

type godeInspector struct {
	indent  int // ctx.indentationLvl
	current int // ctx.currentDepth
	seen    []uintptr
}

type godeEntrier interface {
	godeEntries() (string, []any, []any)
}

type godeKeyed interface {
	Keys() []string
	GetAny(string) any
}

type godeISOer interface {
	ISO() (string, error)
}

func (c *godeInspector) value(v reflect.Value, depth int) string {
	for v.IsValid() && v.Kind() == reflect.Interface {
		if v.IsNil() {
			if v.NumMethod() == 0 {
				return "undefined" // an unknown that is undefined
			}
			return "null"
		}
		v = v.Elem()
	}
	if !v.IsValid() {
		return "undefined"
	}
	if v.Type() == reflect.TypeOf(godeNull) {
		return "null"
	}
	switch v.Kind() {
	case reflect.String:
		return godeInspectStr(v.String(), c.indent)
	case reflect.Float64:
		return godeLogNum(v.Float())
	case reflect.Bool:
		if v.Bool() {
			return "true"
		}
		return "false"
	case reflect.Func:
		if v.IsNil() {
			return "null"
		}
		return "[Function (anonymous)]"
	case reflect.Pointer, reflect.Slice:
		if v.IsNil() {
			return "null"
		}
	}
	if v.Kind() == reflect.Pointer && v.CanInterface() {
		// An instance used as one of a class it extends: written as the
		// class it was made of.
		if s, ok := v.Interface().(interface{ GodeSelf() any }); ok && s.GodeSelf() != nil {
			v = reflect.ValueOf(s.GodeSelf())
		}
	}
	if v.CanInterface() {
		switch x := v.Interface().(type) {
		case godeISOer:
			if s, err := x.ISO(); err == nil {
				return s
			}
			return "Invalid Date"
		case error:
			return "[Error: " + x.Error() + "]"
		case interface{ GodeRx() string }:
			return x.GodeRx()
		case interface{ GodeSym() string }:
			return x.GodeSym()
		case interface{ GodeBig() string }:
			return x.GodeBig()
		case interface{ GodeClassValue() string }:
			return x.GodeClassValue()
		case godeEntrier:
			return c.entries(v, depth, x)
		case godeKeyed:
			keys := x.Keys()
			open := "{"
			np, _ := x.(interface {
				GodeNullProto() bool
				GodeUndef(string) bool
			})
			if np != nil && np.GodeNullProto() {
				open = "[Object: null prototype] {"
			}
			return c.composite(v, depth, "Object", open, "}", len(keys), false, func(i int) string {
				if np != nil && np.GodeUndef(keys[i]) {
					return godeInspectKey(keys[i]) + ": undefined"
				}
				return godeInspectKey(keys[i]) + ": " + c.value(reflect.ValueOf(x.GetAny(keys[i])), depth+1)
			})
		}
	}
	switch v.Kind() {
	case reflect.Pointer:
		e := v.Elem()
		if e.Kind() != reflect.Struct {
			return c.value(e, depth)
		}
		if strings.HasPrefix(e.Type().Name(), "godeTuple") {
			return c.array(v, depth, e.NumField(), func(i int) reflect.Value { return e.Field(i) })
		}
		return c.object(v, e, depth)
	case reflect.Struct:
		return c.object(v, v, depth)
	case reflect.Slice:
		if m, ok := v.Interface().([]string); ok && cap(m)-len(m) >= 5 {
			// A RegExp match, which carries index, input and groups
			// after its strings.
			if meta := m[len(m) : len(m)+5]; meta[0] == "\x00godeRxMatch" && len(meta[3]) == len(m) {
				return c.match(v, m, meta, depth)
			} else if meta[0] == "\x00godeRxUnset" && len(meta[3]) == len(m) {
				return c.composite(v, depth, "Array", "[", "]", len(m), false, func(i int) string {
					if meta[3][i] == '1' {
						return "undefined"
					}
					return c.value(reflect.ValueOf(m[i]), depth+1)
				})
			}
		}
		return c.array(v, depth, v.Len(), v.Index)
	}
	if v.CanInterface() {
		return godeJSON(v.Interface())
	}
	return "[object]"
}

// object writes a struct's fields by their JSON names; an optional field
// that is not there is left out, as a property never set is.
func (c *godeInspector) object(v, s reflect.Value, depth int) string {
	type field struct {
		name string
		v    reflect.Value
		fn   bool
	}
	var fields []field
	var collect func(s reflect.Value)
	collect = func(s reflect.Value) {
		t := s.Type()
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			if f.Anonymous && f.Type.Kind() == reflect.Struct {
				// The properties of the class a class extends.
				collect(s.Field(i))
				continue
			}
			if !f.IsExported() {
				continue
			}
			if g := f.Tag.Get("gode"); strings.HasPrefix(g, "fn") {
				// A function kept in a property: [Function: name].
				key := f.Tag.Get("godekey")
				fv := s.Field(i)
				switch {
				case !fv.IsNil():
					fields = append(fields, field{key, fv, true})
				case strings.Contains(g, "undef"):
					fields = append(fields, field{key, reflect.Value{}, false})
				case !strings.Contains(g, "opt"):
					fields = append(fields, field{key, fv, false})
				}
				continue
			}
			name, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
			if name == "-" {
				continue
			}
			if name == "" {
				name = f.Name
			}
			fv := s.Field(i)
			nilable := fv.Kind() == reflect.Pointer || fv.Kind() == reflect.Interface || fv.Kind() == reflect.Slice || fv.Kind() == reflect.Func
			if f.Tag.Get("gode") == "undef" && nilable && fv.IsNil() {
				fields = append(fields, field{name, reflect.Value{}, false})
				continue
			}
			if strings.Contains(opts, "omitempty") && nilable && fv.IsNil() {
				continue
			}
			fields = append(fields, field{name, fv, false})
		}
	}
	collect(s)
	name, open := "Object", "{"
	if cl, ok := v.Interface().(interface{ GodeClass() string }); ok {
		// An instance of a class: Point { x: 1 }.
		name = cl.GodeClass()
		open = name + " {"
	}
	return c.composite(v, depth, name, open, "}", len(fields), false, func(i int) string {
		if !fields[i].v.IsValid() {
			return godeInspectKey(fields[i].name) + ": undefined"
		}
		if fields[i].fn {
			return godeInspectKey(fields[i].name) + ": [Function: " + fields[i].name + "]"
		}
		return godeInspectKey(fields[i].name) + ": " + c.value(fields[i].v, depth+1)
	})
}

// match writes a RegExp match array: its strings, undefined for groups
// that did not take part, then index, input and groups.
func (c *godeInspector) match(v reflect.Value, m, meta []string, depth int) string {
	item := func(i int) string {
		if meta[3][i] == '1' {
			return "undefined"
		}
		return c.value(reflect.ValueOf(m[i]), depth+1)
	}
	groups := "undefined"
	if meta[4] != "" {
		var names []string
		var at []int
		for i, name := range strings.Split(meta[4], "\x00") {
			if name != "" {
				names = append(names, name)
				at = append(at, i)
			}
		}
		groups = c.composite(reflect.ValueOf(&names), depth+1, "Object", "[Object: null prototype] {", "}", len(names), false, func(i int) string {
			return godeInspectKey(names[i]) + ": " + item(at[i])
		})
	}
	n := len(m)
	return c.composite(v, depth, "Array", "[", "]", n+3, false, func(i int) string {
		switch i - n {
		case 0:
			return "index: " + godeLogNum(godeInspectAtoi(meta[1]))
		case 1:
			return "input: " + c.value(reflect.ValueOf(meta[2]), depth+1)
		case 2:
			return "groups: " + groups
		}
		return item(i)
	})
}

func godeInspectAtoi(s string) float64 {
	n := 0.0
	for _, r := range s {
		n = n*10 + float64(r-'0')
	}
	return n
}

func (c *godeInspector) array(v reflect.Value, depth, n int, at func(int) reflect.Value) string {
	numbers := true
	for i := 0; i < n && numbers; i++ {
		e := at(i)
		for e.Kind() == reflect.Interface && !e.IsNil() {
			e = e.Elem()
		}
		numbers = e.Kind() == reflect.Float64
	}
	return c.composite(v, depth, "Array", "[", "]", n, numbers, func(i int) string { return c.value(at(i), depth+1) })
}

func (c *godeInspector) entries(v reflect.Value, depth int, x godeEntrier) string {
	kind, keys, vals := x.godeEntries()
	open := kind + "(" + godeLogNum(float64(len(keys))) + ") {"
	if len(keys) == 0 {
		return open + "}"
	}
	return c.composite(v, depth, kind, open, "}", len(keys), false, func(i int) string {
		k := c.value(reflect.ValueOf(keys[i]), depth+1)
		if vals == nil {
			return k
		}
		return k + " => " + c.value(reflect.ValueOf(vals[i]), depth+1)
	})
}

// composite writes an object, an array, a Map or a Set of n entries; item
// writes entry i. isArray is set for arrays, with numbers set when every
// element is a number.
func (c *godeInspector) composite(v reflect.Value, depth int, name, open, close string, n int, numbers bool, item func(int) string) string {
	isArray := open == "["
	if n == 0 {
		return open + close
	}
	if depth > 2 {
		return "[" + name + "]"
	}
	if v.Kind() == reflect.Pointer || v.Kind() == reflect.Slice {
		p := v.Pointer()
		for _, s := range c.seen {
			if s == p {
				return "[Circular *1]"
			}
		}
		c.seen = append(c.seen, p)
		defer func() { c.seen = c.seen[:len(c.seen)-1] }()
	}
	depth++
	c.current = depth
	shown := n
	if isArray || name == "Map" || name == "Set" {
		shown = min(n, 100)
	}
	output := make([]string, 0, shown+1)
	for i := 0; i < shown; i++ {
		c.indent += 2
		output = append(output, item(i))
		c.indent -= 2
	}
	if shown < n {
		more := n - shown
		s := "... " + godeLogNum(float64(more)) + " more item"
		if more > 1 {
			s += "s"
		}
		output = append(output, s)
	}
	entries := len(output)
	if isArray && entries > 6 {
		output = c.group(output, n > shown, numbers)
	}
	if c.current-depth < 3 && entries == len(output) {
		start := len(output) + c.indent + godeWidth(open) + 10
		if godeBelowBreak(output, start) {
			joined := strings.Join(output, ", ")
			if !strings.Contains(joined, "\n") {
				return open + " " + joined + " " + close
			}
		}
	}
	ind := "\n" + strings.Repeat(" ", c.indent)
	return open + ind + "  " + strings.Join(output, ","+ind+"  ") + ind + close
}

func godeBelowBreak(output []string, start int) bool {
	total := len(output) + start
	if total+len(output) > 80 {
		return false
	}
	for _, s := range output {
		total += godeWidth(s)
		if total > 80 {
			return false
		}
	}
	return true
}

// group lines up the entries of a long array in columns, as Node's
// groupArrayElements does.
func (c *godeInspector) group(output []string, more, numbers bool) []string {
	total, maxLen := 0, 0
	outLen := len(output)
	if more {
		outLen--
	}
	const sep = 2
	dataLen := make([]int, outLen)
	for i := 0; i < outLen; i++ {
		l := godeWidth(output[i])
		dataLen[i] = l
		total += l + sep
		maxLen = max(maxLen, l)
	}
	actualMax := maxLen + sep
	if !(actualMax*3+c.indent < 80 && (float64(total)/float64(actualMax) > 5 || maxLen <= 6)) {
		return output
	}
	averageBias := math.Sqrt(float64(actualMax) - float64(total)/float64(len(output)))
	biasedMax := math.Max(float64(actualMax)-3-averageBias, 1)
	columns := min(
		int(math.Floor(math.Sqrt(2.5*biasedMax*float64(outLen))/biasedMax+0.5)),
		(80-c.indent)/actualMax,
		12,
		15,
	)
	if columns <= 1 {
		return output
	}
	var maxLine []int
	for i := 0; i < columns; i++ {
		line := 0
		for j := i; j < outLen; j += columns {
			line = max(line, dataLen[j])
		}
		maxLine = append(maxLine, line+sep)
	}
	var tmp []string
	for i := 0; i < outLen; i += columns {
		end := min(i+columns, outLen)
		var b strings.Builder
		j := i
		for ; j < end-1; j++ {
			cell := output[j] + ", "
			pad := strings.Repeat(" ", max(0, maxLine[j-i]-godeWidth(cell)))
			if numbers {
				b.WriteString(pad + cell)
			} else {
				b.WriteString(cell + pad)
			}
		}
		if numbers {
			b.WriteString(strings.Repeat(" ", max(0, maxLine[j-i]-sep-godeWidth(output[j]))) + output[j])
		} else {
			b.WriteString(output[j])
		}
		tmp = append(tmp, b.String())
	}
	if more {
		tmp = append(tmp, output[outLen])
	}
	return tmp
}

// godeWidth is the length JavaScript gives s, in UTF-16 code units.
func godeWidth(s string) int {
	n := 0
	for _, r := range s {
		n++
		if r > 0xFFFF {
			n++
		}
	}
	return n
}

// godeInspectKey writes a property name: bare when it is an identifier,
// else quoted.
func godeInspectKey(k string) string {
	for i, r := range k {
		if !(r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || i > 0 && r >= '0' && r <= '9') {
			return godeQuote(k)
		}
	}
	if k == "" {
		return "''"
	}
	return k
}

// godeInspectStr writes a string inside a value: quoted, and a long one
// split after its newlines.
func godeInspectStr(s string, indent int) string {
	n := godeWidth(s)
	if n > 16 && n > 80-indent-4 && strings.Contains(s[:len(s)-1], "\n") {
		var parts []string
		for len(s) > 0 {
			i := strings.IndexByte(s, '\n')
			if i < 0 || i == len(s)-1 {
				parts = append(parts, godeQuote(s))
				break
			}
			parts = append(parts, godeQuote(s[:i+1]))
			s = s[i+1:]
		}
		return strings.Join(parts, " +\n"+strings.Repeat(" ", indent+2))
	}
	return godeQuote(s)
}

// godeQuote quotes s as Node's strEscape does: in single quotes, or in
// double quotes or backticks when that avoids escaping.
func godeQuote(s string) string {
	q := byte('\'')
	if strings.IndexByte(s, '\'') >= 0 {
		switch {
		case strings.IndexByte(s, '"') < 0:
			q = '"'
		case strings.IndexByte(s, '` + "`" + `') < 0 && !strings.Contains(s, "${"):
			q = '` + "`" + `'
		}
	}
	var b strings.Builder
	b.WriteByte(q)
	for _, r := range s {
		switch {
		case r == rune(q) || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\b':
			b.WriteString("\\b")
		case r == '\t':
			b.WriteString("\\t")
		case r == '\n':
			b.WriteString("\\n")
		case r == '\f':
			b.WriteString("\\f")
		case r == '\r':
			b.WriteString("\\r")
		case r < 0x20 || r >= 0x7f && r <= 0x9f:
			b.WriteString("\\x")
			b.WriteByte("0123456789ABCDEF"[r>>4])
			b.WriteByte("0123456789ABCDEF"[r&15])
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte(q)
	return b.String()
}
`}
}
