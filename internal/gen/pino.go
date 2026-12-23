package gen

func init() {
	helperDefs["godePino"] = helperDef{imports: []string{"bytes", "encoding/json", "os", "reflect", "strconv", "strings", "time"}, deps: []string{"godeJSON", "godeAppendStr", "godeErrName", "godeErrStack", "godeErrCause", "godeNull", "godeRecord", "godePinoRedact"}, code: `
// godePinoBase is pino's default base: the process's pid and hostname.
func godePinoBase() *godeRecord[any] {
	host, _ := os.Hostname()
	r := &godeRecord[any]{}
	r.Set("pid", float64(os.Getpid()))
	r.Set("hostname", host)
	return r
}

// godePinoEach calls fn with the own enumerable properties of v, an
// object, in order, as for...in reads them.
func godePinoEach(v any, fn func(k string, x any)) {
	if v == nil {
		return
	}
	if s, ok := v.(interface{ GodeSelf() any }); ok {
		if self := s.GodeSelf(); self != nil && self != v {
			godePinoEach(self, fn)
			return
		}
	}
	if x, ok := v.(godeJSONKeyed); ok {
		undef, _ := x.(interface{ GodeUndef(string) bool })
		for _, k := range x.Keys() {
			if undef == nil || !undef.GodeUndef(k) {
				fn(k, x.GetAny(k))
			}
		}
		return
	}
	if _, ok := v.(error); ok {
		// An error's own properties are those JSON.stringify writes.
		godePinoJSONEach(godeJSON(v), fn)
		return
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct || strings.HasPrefix(rv.Type().Name(), "godeTuple") {
		return
	}
	godePinoFields(rv, fn)
}

func godePinoFields(s reflect.Value, fn func(k string, x any)) {
	t := s.Type()
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.Anonymous && f.Type.Kind() == reflect.Struct {
			godePinoFields(s.Field(i), fn)
			continue
		}
		if !f.IsExported() {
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
		if strings.Contains(opts, "omitempty") && (fv.Kind() == reflect.Pointer || fv.Kind() == reflect.Interface || fv.Kind() == reflect.Slice) && fv.IsNil() {
			continue
		}
		if fv.Kind() == reflect.Pointer && fv.Type().Elem().Kind() != reflect.Struct {
			// An optional property that is there: its value.
			fv = fv.Elem()
		}
		fn(name, fv.Interface())
	}
}

// godePinoJSONEach calls fn with the properties of the JSON object text,
// each its JSON.
func godePinoJSONEach(text string, fn func(k string, x any)) {
	dec := json.NewDecoder(strings.NewReader(text))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return
	}
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return
		}
		var raw json.RawMessage
		if dec.Decode(&raw) != nil {
			return
		}
		fn(t.(string), raw)
	}
}

// godePinoStringify is a value of a log line: JSON.stringify of it, ok
// false when it writes nothing (undefined, a function).
func godePinoStringify(v any) (string, bool) {
	switch x := v.(type) {
	case nil:
		return "", false
	case json.RawMessage:
		return string(x), true
	}
	if reflect.ValueOf(v).Kind() == reflect.Func {
		return "", false
	}
	return godeJSON(v), true
}

// godePinoErr is pino's err serializer: the error's type, its message
// and stack with those of its causes, then its own properties.
func godePinoErr(err error) string {
	var b bytes.Buffer
	// Its type is its constructor's name.
	typ := godeErrName(err)
	if s, ok := err.(interface{ GodeSelf() any }); ok {
		if c, ok := s.GodeSelf().(interface{ GodeClass() string }); ok {
			typ = c.GodeClass()
		}
	}
	b.WriteString("{\"type\":")
	b.Write(godeAppendStr(nil, typ))
	msg, stack := err.Error(), godeErrStack(err)
	seen := map[error]bool{err: true}
	for c := err; ; {
		cause, ok := godeErrCause(c).(error)
		if !ok || cause == nil {
			break
		}
		if seen[cause] {
			msg += ": ..."
			stack += "\ncauses have become circular..."
			break
		}
		seen[cause] = true
		msg += ": " + cause.Error()
		stack += "\ncaused by: " + godeErrStack(cause)
		c = cause
	}
	b.WriteString(",\"message\":")
	b.Write(godeAppendStr(nil, msg))
	b.WriteString(",\"stack\":")
	b.Write(godeAppendStr(nil, stack))
	godePinoJSONEach(godeJSON(err), func(k string, x any) {
		if k == "type" || k == "message" || k == "stack" {
			return
		}
		b.WriteString(",")
		b.Write(godeAppendStr(nil, k))
		b.WriteString(":")
		b.Write(x.(json.RawMessage))
	})
	b.WriteString("}")
	return b.String()
}

// godePinoBindings is the text a logger's bindings add to each line,
// with name, when it is a string, set among them.
func godePinoBindings(bindings, name any) string {
	var b strings.Builder
	named := false
	add := func(k string, v any) {
		if k == "level" || k == "serializers" || k == "formatters" || k == "customLevels" {
			return
		}
		if k == "name" && name != nil {
			v, named = name, true
		}
		if e, ok := v.(error); ok && k == "err" {
			b.WriteString(",\"" + k + "\":" + godePinoErr(e))
			return
		}
		if s, ok := godePinoStringify(v); ok {
			b.WriteString(",\"" + k + "\":" + s)
		}
	}
	godePinoEach(bindings, add)
	if name != nil && !named {
		add("name", name)
	}
	return b.String()
}

// godePinoWrite writes the line of logger.<level>(obj, msg) to stdout.
func godePinoWrite(level float64, withTime bool, chindings, messageKey, errorKey, redaction string, obj, msg any) {
	red := godePinoRedactOf(redaction)
	switch obj.(type) {
	case nil, string, float64, bool:
		// logger.info("message"): the message alone.
		if obj != nil {
			msg = obj
		}
		obj = nil
	default:
		if obj == godeNull && msg == nil {
			msg = godeNull
		}
		if obj == godeNull {
			obj = nil
		}
	}
	var b strings.Builder
	b.WriteString("{\"level\":")
	b.WriteString(strconv.FormatFloat(level, 'f', -1, 64))
	if withTime {
		b.WriteString(",\"time\":")
		b.WriteString(strconv.FormatInt(time.Now().UnixMilli(), 10))
	}
	b.WriteString(chindings)
	if e, ok := obj.(error); ok {
		b.WriteString(",")
		b.Write(godeAppendStr(nil, errorKey))
		b.WriteString(":" + godePinoErr(e))
		if msg == nil {
			msg = e.Error()
		}
	} else if obj != nil {
		hasMsg := false
		var errMsg any
		godePinoEach(obj, func(k string, v any) {
			if red != nil {
				// redact's paths: left out, or the censor.
				drop, out := red.key(k, v)
				if drop {
					return
				}
				if out != nil {
					if k == messageKey {
						hasMsg = true
					}
					b.WriteString(",")
					b.Write(godeAppendStr(nil, k))
					b.WriteString(":" + *out)
					return
				}
			}
			if k == messageKey && v != nil {
				hasMsg = true
			}
			if e, ok := v.(error); ok && (k == errorKey || k == "err") {
				if k == errorKey {
					errMsg = e.Error()
				}
				b.WriteString(",")
				b.Write(godeAppendStr(nil, k))
				b.WriteString(":" + godePinoErr(e))
				return
			}
			if s, ok := godePinoStringify(v); ok {
				b.WriteString(",")
				b.Write(godeAppendStr(nil, k))
				b.WriteString(":" + s)
			}
		})
		if msg == nil && !hasMsg && errMsg != nil {
			msg = errMsg
		}
	}
	if s, ok := godePinoStringify(msg); ok {
		b.WriteString(",")
		b.Write(godeAppendStr(nil, messageKey))
		b.WriteString(":" + s)
	}
	b.WriteString("}\n")
	os.Stdout.WriteString(b.String())
}`}
}
