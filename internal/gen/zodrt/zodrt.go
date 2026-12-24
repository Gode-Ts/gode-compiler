// Package zodrt is the runtime of zod schemas in the Go gode writes: it
// validates values as zod 4 does, with its issues, in the order and with
// the messages zod gives. The generator copies this file into the program
// it writes (without the package clause), so its names start with godeZ.
package zodrt

import (
	"math"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// godeZNormalize turns a value the runtime does not know, as an instance
// of a type of the program, into the plain values it reads: the program
// sets it to read the value's JSON.
var godeZNormalize = func(v any) any { return v }

// godeZUndefined is undefined, as the value of a key the input does not
// have. gode holds both null and undefined as nil elsewhere.
type godeZUndefined struct{}

var godeZUndef any = godeZUndefined{}

// godeZNull is null as the program holds it in an unknown, where nil is
// undefined; the program sets it. Left nil, nil is null.
var godeZNull any

// godeZIn is v of the program as the runtime holds it: null nil and
// undefined godeZUndef.
func godeZIn(v any) any {
	switch {
	case godeZNull == nil:
		return v
	case v == nil:
		return godeZUndef
	case v == godeZNull:
		return nil
	}
	return v
}

// godeZDateMS reads a Date of the program: its time, and whether v is one.
// The program sets it when it has dates.
var godeZDateMS = func(v any) (float64, bool) { return 0, false }

// godeZCtx is the ctx of transform((v, ctx) => ...): the issues it adds.
type godeZCtx struct {
	iss []*godeZIss
}

// AddIssue adds an issue of a code and a message, at a path: a fatal one
// stops the checks after it.
func (c *godeZCtx) AddIssue(code, message string, path []any, fatal bool) {
	cont := int8(1)
	if fatal {
		cont = -1
	}
	c.iss = append(c.iss, &godeZIss{code: code, props: godeZProps("code", code), path: path, cont: cont, own: &message, def: message})
}

// godeZObj is an object the runtime makes, with its keys in order.
type godeZObj struct {
	keys []string
	vals map[string]any
}

func godeZNewObj() *godeZObj { return &godeZObj{vals: map[string]any{}} }

func (o *godeZObj) Keys() []string { return o.keys }

func (o *godeZObj) GetAny(k string) any { return o.vals[k] }

func (o *godeZObj) Get(k string) any { return o.vals[k] }

func (o *godeZObj) set(k string, v any) {
	if _, ok := o.vals[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.vals[k] = v
}

// godeZKeyed is an object of the program, as a record.
type godeZKeyed interface {
	Keys() []string
	GetAny(string) any
}

// godeZKV is a property of an issue.
type godeZKV struct {
	k string
	v any
}

// GodeZodIssue is an issue zod reports: its code, where in the input, the
// message and what the code tells, in the order zod writes them.
type GodeZodIssue struct {
	Code     string
	Path     []any
	Message  string
	Expected *string
	Origin   *string
	Format   *string
	Minimum  *float64
	Maximum  *float64
	Keys_    []string
	props    []godeZKV
}

// Keys and GetAny show the issue as the object zod makes.
func (i GodeZodIssue) Keys() []string {
	out := make([]string, 0, len(i.props)+2)
	for _, p := range i.props {
		out = append(out, p.k)
	}
	return append(out, "path", "message")
}

func (i GodeZodIssue) GetAny(k string) any {
	switch k {
	case "path":
		return i.Path
	case "message":
		return i.Message
	}
	for _, p := range i.props {
		if p.k == k {
			return p.v
		}
	}
	return nil
}

// GodeZodError is the error parse throws.
type GodeZodError struct {
	Issues []GodeZodIssue
}

func (e *GodeZodError) Error() string { return godeZPretty(e.Issues, "") }

func (e *GodeZodError) GodeErrName() string { return "ZodError" }

// GodeToJSON is what JSON.stringify writes of the error: its name and
// message, the properties zod sets on it.
func (e *GodeZodError) GodeToJSON() any {
	o := godeZNewObj()
	o.set("name", "ZodError")
	o.set("message", e.Error())
	return o
}

// godeZIss is an issue while a value is read: what it says, and how the
// message is chosen once it is done.
type godeZIss struct {
	code  string
	props []godeZKV
	path  []any
	// cont is the issue's continue: 0 unset, which stops the checks of the
	// schema, 1 true, -1 false.
	cont int8
	// own is the message the check or schema that raised it was given;
	// owner that of the schema the check belongs to; def the English one.
	own, owner *string
	def        string
}

func (i *godeZIss) finish() GodeZodIssue {
	out := GodeZodIssue{Code: i.code, Path: i.path, props: i.props}
	if out.Path == nil {
		out.Path = []any{}
	}
	switch {
	case i.own != nil:
		out.Message = *i.own
	case i.owner != nil:
		out.Message = *i.owner
	default:
		out.Message = i.def
	}
	for _, p := range i.props {
		switch p.k {
		case "expected":
			s := p.v.(string)
			out.Expected = &s
		case "origin":
			s := p.v.(string)
			out.Origin = &s
		case "format":
			s := p.v.(string)
			out.Format = &s
		case "minimum":
			n := p.v.(float64)
			out.Minimum = &n
		case "maximum":
			n := p.v.(float64)
			out.Maximum = &n
		case "keys":
			out.Keys_ = p.v.([]string)
		}
	}
	return out
}

func godeZFinish(iss []*godeZIss) []GodeZodIssue {
	out := make([]GodeZodIssue, len(iss))
	for i, x := range iss {
		out[i] = x.finish()
	}
	return out
}

// godeZAborted reports whether an issue from start on stops the checks.
func godeZAborted(iss []*godeZIss, start int) bool {
	for _, i := range iss[start:] {
		if i.cont != 1 {
			return true
		}
	}
	return false
}

func godeZExplicitlyAborted(iss []*godeZIss, start int) bool {
	for _, i := range iss[start:] {
		if i.cont == -1 {
			return true
		}
	}
	return false
}

// godeZCheck is a check of a schema, as min(2) or email().
type godeZCheck struct {
	kind      string
	n         float64
	inclusive bool
	s         string
	format    string
	pattern   string
	test      func(string) bool
	tx        func(any) any
	refine    func(any) bool
	sref      func(any, *godeZCtx)
	path      []any
	msg       *string
	abort     bool
	v3        bool
}

// godeZField is a property of an object schema.
type godeZField struct {
	key string
	s   *godeZod
}

// godeZod is a schema.
type godeZod struct {
	kind    string
	coerce  bool
	msg     *string
	checks  []*godeZCheck
	inner   *godeZod
	out     *godeZod
	shape   []godeZField
	catch   string // object: "" strips unknown keys, "never" reports them, "any" keeps them
	options []*godeZod
	values  []any
	def     func() any
	tx      func(any) any
	txc     func(any, *godeZCtx) any
	// v3 marks a schema of zod/v3: its issues have zod 3's codes and
	// messages. The schemas made from it are too.
	v3 bool
	// disc is the key of a discriminated union.
	disc string
	// lazy is z.lazy's function, which gives the schema when it reads
	// first (a schema of itself, as a JSON value's).
	lazy *func() *godeZod
	got  *godeZod
}

// godeZLazy is z.lazy(get): the schema get gives, asked when it first
// reads. get is held where Go sets it once the program's values are
// made, so get may name the schema it is the value of.
func godeZLazy(get *func() *godeZod) *godeZod { return &godeZod{kind: "lazy", lazy: get} }

// target is a lazy schema's: nil while its function is not there yet.
func (s *godeZod) target() *godeZod {
	if s.got == nil && s.lazy != nil && *s.lazy != nil {
		s.got = (*s.lazy)()
	}
	return s.got
}

// godeZ3 marks a schema z of zod/v3 made.
func godeZ3(s *godeZod) *godeZod {
	s.v3 = true
	return s
}

// GodeZNew makes a schema of a kind: string, number, boolean, unknown,
// any, null, undefined.
func godeZNew(kind string, msg *string) *godeZod { return &godeZod{kind: kind, msg: msg} }

func godeZCoerce(kind string, msg *string) *godeZod {
	return &godeZod{kind: kind, msg: msg, coerce: true}
}

// godeZToDate is new Date(v) of the program, for z.coerce.date(): the
// program sets it when it has dates.
var godeZToDate = func(v any) any { return v }

func godeZLiteral(msg *string, values ...any) *godeZod {
	return &godeZod{kind: "literal", msg: msg, values: values}
}

func godeZEnum(msg *string, values ...string) *godeZod {
	s := &godeZod{kind: "enum", msg: msg}
	for _, v := range values {
		s.values = append(s.values, v)
	}
	return s
}

func godeZArray(elem *godeZod, msg *string) *godeZod {
	return &godeZod{kind: "array", inner: elem, msg: msg}
}

// godeZRecord is z.record(key, value), of string keys.
func godeZRecord(key, value *godeZod, msg *string) *godeZod {
	return &godeZod{kind: "record", inner: value, out: key, msg: msg}
}

func godeZObject(msg *string, fields ...any) *godeZod {
	s := &godeZod{kind: "object", msg: msg}
	for i := 0; i+1 < len(fields); i += 2 {
		name, schema := fields[i].(string), fields[i+1].(*godeZod)
		// A key given again, by ...other.shape or [key], takes the
		// first one's place, as an object literal's does.
		if j := slices.IndexFunc(s.shape, func(f godeZField) bool { return f.key == name }); j >= 0 {
			s.shape[j].s = schema
			continue
		}
		s.shape = append(s.shape, godeZField{name, schema})
	}
	return s
}

// godeZShapeOf is the properties of the object schema s, name and schema
// one after the other, as ...s.shape spreads them.
func godeZShapeOf(s *godeZod) []any {
	var out []any
	for _, f := range s.shape {
		out = append(out, f.key, f.s)
	}
	return out
}

func godeZUnion(msg *string, options ...*godeZod) *godeZod {
	return &godeZod{kind: "union", msg: msg, options: options}
}

// godeZDiscriminated makes z.discriminatedUnion(key, options): the
// option whose key's literal the value has reads it.
func godeZDiscriminated(msg *string, key string, options ...*godeZod) *godeZod {
	return &godeZod{kind: "discriminated", msg: msg, options: options, disc: key}
}

// discValues are the values the property key of s, an object schema,
// takes: its literal's or enum's.
func (s *godeZod) discValues(key string) []any {
	for _, f := range s.shape {
		if f.key == key && (f.s.kind == "literal" || f.s.kind == "enum") {
			return f.s.values
		}
	}
	return nil
}

func (s *godeZod) discriminated(v any, iss *[]*godeZIss) any {
	in, ok := v.(godeZKeyed)
	if !ok {
		s.typeIssue(iss, "object", v)
		return v
	}
	var d any = godeZUndef
	if slices.Contains(in.Keys(), s.disc) {
		d = godeZPlain(in.GetAny(s.disc))
	}
	var values []any
	for _, o := range s.options {
		vals := o.discValues(s.disc)
		if slices.ContainsFunc(vals, func(x any) bool { return godeZSame(x, d) }) {
			return o.run(v, iss)
		}
		values = append(values, vals...)
	}
	parts := make([]string, len(values))
	for i, x := range values {
		parts[i] = "'" + godeZString(x).(string) + "'"
	}
	def := "Invalid discriminator value. Expected " + strings.Join(parts, " | ")
	props := godeZProps("code", "invalid_union", "errors", [][]GodeZodIssue{}, "note", "No matching discriminator", "discriminator", s.disc)
	code := "invalid_union"
	if s.v3 {
		code = "invalid_union_discriminator"
		props = godeZProps("code", code, "options", values)
	}
	*iss = append(*iss, &godeZIss{code: code, props: props, path: []any{s.disc}, own: s.msg, def: def})
	return v
}

// godeZEmail makes z.email(), a string schema checked as an email: the
// message is both the schema's and the check's.
func godeZFormatSchema(format string, msg *string) *godeZod {
	return godeZNew("string", msg).Format(format, msg)
}

func (s *godeZod) clone() *godeZod {
	c := *s
	c.checks = slices.Clip(s.checks)
	c.shape = slices.Clip(s.shape)
	return &c
}

func (s *godeZod) with(ch *godeZCheck) *godeZod {
	c := s.clone()
	ch.v3 = s.v3
	c.checks = append(c.checks, ch)
	return c
}

func (s *godeZod) wrap(kind string) *godeZod { return &godeZod{kind: kind, inner: s, v3: s.v3} }

// Optional, Nullable, Nullish, Default wrap the schema.
func (s *godeZod) Optional() *godeZod { return s.wrap("optional") }

func (s *godeZod) Nullable() *godeZod { return s.wrap("nullable") }

func (s *godeZod) Nullish() *godeZod { return s.wrap("nullable").wrap("optional") }

func (s *godeZod) Default(v func() any) *godeZod {
	w := s.wrap("default")
	w.def = v
	return w
}

func (s *godeZod) Array() *godeZod {
	a := godeZArray(s, nil)
	a.v3 = s.v3
	return a
}

func (s *godeZod) Or(o *godeZod) *godeZod {
	u := godeZUnion(nil, s, o)
	u.v3 = s.v3
	return u
}

// Transform pipes the schema into a function of its value.
func (s *godeZod) Transform(tx func(any) any) *godeZod {
	return &godeZod{kind: "pipe", inner: s, out: &godeZod{kind: "transform", tx: tx, v3: s.v3}, v3: s.v3}
}

func (s *godeZod) Pipe(o *godeZod) *godeZod {
	return &godeZod{kind: "pipe", inner: s, out: o, v3: s.v3}
}

// TransformCtx is transform((v, ctx) => ...): the issues ctx adds fail
// the value.
func (s *godeZod) TransformCtx(tx func(any, *godeZCtx) any) *godeZod {
	return &godeZod{kind: "pipe", inner: s, out: &godeZod{kind: "transform", txc: tx, v3: s.v3}, v3: s.v3}
}

// godeZPreprocess is z.preprocess(f, s): f's value of the input, read by s.
func godeZPreprocess(f func(any) any, s *godeZod) *godeZod {
	return &godeZod{kind: "pipe", inner: &godeZod{kind: "transform", tx: f, v3: s.v3}, out: s, v3: s.v3}
}

// godeZDate is z.date(): a Date, a valid one.
func godeZDate(msg *string) *godeZod { return &godeZod{kind: "date", msg: msg} }

// Refine checks the value with a function; path and the message are its
// options.
func (s *godeZod) Refine(f func(any) bool, msg *string, path []any, abort bool) *godeZod {
	return s.with(&godeZCheck{kind: "refine", refine: f, msg: msg, path: path, abort: abort})
}

// SuperRefine is superRefine((v, ctx) => ...): the issues ctx adds.
func (s *godeZod) SuperRefine(f func(any, *godeZCtx)) *godeZod {
	return s.with(&godeZCheck{kind: "super_refine", sref: f})
}

// MinLength, MaxLength, Length check strings and arrays.
func (s *godeZod) MinLength(n float64, msg *string) *godeZod {
	return s.with(&godeZCheck{kind: "min_length", n: n, msg: msg})
}

func (s *godeZod) MaxLength(n float64, msg *string) *godeZod {
	return s.with(&godeZCheck{kind: "max_length", n: n, msg: msg})
}

func (s *godeZod) Length(n float64, msg *string) *godeZod {
	return s.with(&godeZCheck{kind: "length", n: n, msg: msg})
}

// Gt checks a number: inclusive for >=.
func (s *godeZod) Gt(n float64, inclusive bool, msg *string) *godeZod {
	return s.with(&godeZCheck{kind: "gt", n: n, inclusive: inclusive, msg: msg})
}

func (s *godeZod) Lt(n float64, inclusive bool, msg *string) *godeZod {
	return s.with(&godeZCheck{kind: "lt", n: n, inclusive: inclusive, msg: msg})
}

func (s *godeZod) Int(msg *string) *godeZod {
	return s.with(&godeZCheck{kind: "int", msg: msg})
}

func (s *godeZod) MultipleOf(n float64, msg *string) *godeZod {
	return s.with(&godeZCheck{kind: "multiple_of", n: n, msg: msg})
}

var godeZFormats = map[string][2]string{
	"email":     {`^(?:[A-Za-z0-9_'+\-]+\.)*[A-Za-z0-9_'+\-]*[A-Za-z0-9_+-]@(?:[A-Za-z0-9][A-Za-z0-9\-]*\.)+[A-Za-z]{2,}$`, ""},
	"uuid":      {`^([0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-8][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}|00000000-0000-0000-0000-000000000000|ffffffff-ffff-ffff-ffff-ffffffffffff)$`, ""},
	"guid":      {`^([0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})$`, ""},
	"ipv4":      {`^(?:(?:25[0-5]|2[0-4][0-9]|1[0-9][0-9]|[1-9][0-9]|[0-9])\.){3}(?:25[0-5]|2[0-4][0-9]|1[0-9][0-9]|[1-9][0-9]|[0-9])$`, ""},
	"lowercase": {`^[^A-Z]*$`, ""},
	"uppercase": {`^[^a-z]*$`, ""},
	// date(): YYYY-MM-DD of a day there is.
	"date": {`^((\d\d[2468][048]|\d\d[13579][26]|\d\d0[48]|[02468][048]00|[13579][26]00)-02-29|\d{4}-((0[13578]|1[02])-(0[1-9]|[12]\d|3[01])|(0[469]|11)-(0[1-9]|[12]\d|30)|(02)-(0[1-9]|1\d|2[0-8])))$`, ""},
	// zod 3's datetime(), and datetime({ offset: true })
	"datetime":        {`^((\d\d[2468][048]|\d\d[13579][26]|\d\d0[48]|[02468][048]00|[13579][26]00)-02-29|\d{4}-((0[13578]|1[02])-(0[1-9]|[12]\d|3[01])|(0[469]|11)-(0[1-9]|[12]\d|30)|(02)-(0[1-9]|1\d|2[0-8])))T([01]\d|2[0-3]):[0-5]\d(:[0-5]\d(\.\d+)?)?(Z)$`, ""},
	"datetime_offset": {`^((\d\d[2468][048]|\d\d[13579][26]|\d\d0[48]|[02468][048]00|[13579][26]00)-02-29|\d{4}-((0[13578]|1[02])-(0[1-9]|[12]\d|3[01])|(0[469]|11)-(0[1-9]|[12]\d|30)|(02)-(0[1-9]|1\d|2[0-8])))T([01]\d|2[0-3]):[0-5]\d(:[0-5]\d(\.\d+)?)?(Z|([+-]\d{2}:?\d{2}))$`, ""},
}

// godeZCompiled is set before the program's schemas are made, which Go
// orders by what each variable reads.
var godeZCompiled = func() map[string]*regexp.Regexp {
	out := map[string]*regexp.Regexp{}
	for k, v := range godeZFormats {
		out[k] = regexp.MustCompile(v[0])
	}
	return out
}()

// Format checks a string format: email, uuid, guid, ipv4, lowercase,
// uppercase or url.
func (s *godeZod) Format(format string, msg *string) *godeZod {
	ch := &godeZCheck{kind: "format", format: format, msg: msg}
	if p, ok := godeZFormats[format]; ok {
		rx := godeZCompiled[format]
		ch.pattern = "/" + p[0] + "/"
		ch.test = rx.MatchString
	}
	return s.with(ch)
}

// Regex checks a pattern; text is the RegExp written as JavaScript does.
func (s *godeZod) Regex(test func(string) bool, text string, msg *string) *godeZod {
	return s.with(&godeZCheck{kind: "regex", test: test, pattern: text, msg: msg})
}

// StrCheck checks includes, starts_with and ends_with.
func (s *godeZod) StrCheck(kind, arg string, msg *string) *godeZod {
	return s.with(&godeZCheck{kind: kind, s: arg, msg: msg})
}

// Overwrite changes the string: trim, toLowerCase, toUpperCase.
func (s *godeZod) Overwrite(kind string) *godeZod {
	var tx func(any) any
	switch kind {
	case "trim":
		tx = func(v any) any { return strings.TrimFunc(v.(string), godeZSpace) }
	case "toLowerCase":
		tx = func(v any) any { return strings.ToLower(v.(string)) }
	case "toUpperCase":
		tx = func(v any) any { return strings.ToUpper(v.(string)) }
	}
	return s.with(&godeZCheck{kind: "overwrite", tx: tx})
}

// godeZSpace is a white space character trim() removes.
func godeZSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

// Strict reports unknown keys; Passthrough keeps them; Strip drops them.
func (s *godeZod) Strict() *godeZod { c := s.clone(); c.catch = "never"; return c }

func (s *godeZod) Passthrough() *godeZod { c := s.clone(); c.catch = "any"; return c }

func (s *godeZod) Strip() *godeZod { c := s.clone(); c.catch = ""; return c }

// Extend adds or replaces properties.
func (s *godeZod) Extend(fields ...any) *godeZod {
	c := s.clone()
	c.checks = nil
	for i := 0; i+1 < len(fields); i += 2 {
		key, f := fields[i].(string), fields[i+1].(*godeZod)
		if j := slices.IndexFunc(c.shape, func(x godeZField) bool { return x.key == key }); j >= 0 {
			c.shape[j] = godeZField{key, f}
		} else {
			c.shape = append(c.shape, godeZField{key, f})
		}
	}
	return c
}

// Pick and Omit keep or leave out properties.
// Field is s.shape[key], the schema of a property of an object schema.
func (s *godeZod) Field(key string) *godeZod {
	for _, f := range s.shape {
		if f.key == key {
			return f.s
		}
	}
	panic("zod: no property " + key)
}

func (s *godeZod) Pick(keys ...string) *godeZod {
	c := s.clone()
	c.checks = nil
	c.shape = nil
	for _, f := range s.shape {
		if slices.Contains(keys, f.key) {
			c.shape = append(c.shape, f)
		}
	}
	return c
}

func (s *godeZod) Omit(keys ...string) *godeZod {
	c := s.clone()
	c.checks = nil
	c.shape = nil
	for _, f := range s.shape {
		if !slices.Contains(keys, f.key) {
			c.shape = append(c.shape, f)
		}
	}
	return c
}

// Partial makes every property, or those of keys, optional.
func (s *godeZod) Partial(keys ...string) *godeZod {
	c := s.clone()
	c.checks = nil
	c.shape = nil
	for _, f := range s.shape {
		if len(keys) == 0 || slices.Contains(keys, f.key) {
			f.s = f.s.Optional()
		}
		c.shape = append(c.shape, f)
	}
	return c
}

// optin is how a missing property reads: "" required, "optional" or
// "defaulted".
func (s *godeZod) optin() string {
	switch s.kind {
	case "optional":
		if s.inner.optin() == "defaulted" {
			return "defaulted"
		}
		return "optional"
	case "default":
		return "defaulted"
	case "nullable":
		return s.inner.optin()
	case "pipe":
		return s.inner.optin()
	case "transform":
		return "optional"
	case "lazy":
		if t := s.target(); t != nil {
			return t.optin()
		}
	case "union":
		out := ""
		for _, o := range s.options {
			switch o.optin() {
			case "defaulted":
				return "defaulted"
			case "optional":
				out = "optional"
			}
		}
		return out
	}
	return ""
}

func (s *godeZod) optout() bool {
	switch s.kind {
	case "optional":
		return true
	case "nullable":
		return s.inner.optout()
	case "pipe":
		return s.out.optout()
	case "lazy":
		t := s.target()
		return t != nil && t.optout()
	case "union":
		return slices.ContainsFunc(s.options, (*godeZod).optout)
	}
	return false
}

// godeZParse reads v with s: its value, or the issues.
func godeZParse(s *godeZod, v any) (any, *GodeZodError) {
	var iss []*godeZIss
	out := s.run(godeZPlain(v), &iss)
	if len(iss) > 0 {
		return nil, &GodeZodError{Issues: godeZFinish(iss)}
	}
	return godeZOut(out), nil
}

// godeZOut is v as the program holds it: undefined nil, and null
// godeZNull.
func godeZOut(v any) any {
	switch v {
	case godeZUndef:
		return nil
	case nil:
		return godeZNull
	}
	return v
}

// godeZPlain is v as the runtime reads it.
func godeZPlain(v any) any {
	v = godeZIn(v)
	if _, ok := godeZDateMS(v); ok {
		return v
	}
	switch v.(type) {
	case nil, float64, string, bool, []any, godeZKeyed, godeZUndefined:
		return v
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Slice {
		out := make([]any, rv.Len())
		for i := range out {
			out[i] = rv.Index(i).Interface()
		}
		return out
	}
	if rv.Kind() == reflect.Func {
		return v
	}
	if (rv.Kind() == reflect.Pointer || rv.Kind() == reflect.Map) && rv.IsNil() {
		return nil
	}
	return godeZNormalize(v)
}

func (s *godeZod) run(v any, iss *[]*godeZIss) any {
	start := len(*iss)
	v = s.parse(v, iss)
	if len(s.checks) == 0 {
		return v
	}
	aborted := godeZAborted(*iss, start)
	for _, ch := range s.checks {
		if ch.kind == "min_length" || ch.kind == "max_length" || ch.kind == "length" {
			if godeZExplicitlyAborted(*iss, start) || godeZLen(v) < 0 {
				continue
			}
		} else if aborted {
			continue
		}
		n := len(*iss)
		v = ch.run(v, iss)
		for _, i := range (*iss)[n:] {
			if i.owner == nil {
				i.owner = s.msg
			}
		}
		if len(*iss) > n && !aborted {
			aborted = godeZAborted(*iss, n)
		}
	}
	return v
}

func godeZProps(kv ...any) []godeZKV {
	out := make([]godeZKV, 0, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		out = append(out, godeZKV{kv[i].(string), kv[i+1]})
	}
	return out
}

func (s *godeZod) typeIssue(iss *[]*godeZIss, expected string, input any) {
	props := godeZProps("expected", expected, "code", "invalid_type")
	if f, ok := input.(float64); ok && expected == "number" && (math.IsNaN(f) || math.IsInf(f, 0)) {
		props = append(props, godeZKV{"received", godeZTypeName("number", f)})
	}
	def := "Invalid input: expected " + godeZTypeName(expected, nil) + ", received " + godeZTypeName(godeZParsedType(input), input)
	if s.v3 {
		def = "Expected " + expected + ", received " + godeZParsedType(input)
		if input == godeZUndef {
			def = "Required"
		}
	}
	*iss = append(*iss, &godeZIss{code: "invalid_type", props: props, own: s.msg, def: def})
}

func (s *godeZod) parse(v any, iss *[]*godeZIss) any {
	switch s.kind {
	case "lazy":
		return s.target().run(v, iss)
	case "string":
		if s.coerce {
			v = godeZString(v)
		}
		if _, ok := v.(string); !ok {
			s.typeIssue(iss, "string", v)
		}
	case "number":
		if s.coerce {
			v = godeZNumber(v)
		}
		if f, ok := v.(float64); !ok || math.IsNaN(f) || math.IsInf(f, 0) {
			s.typeIssue(iss, "number", v)
		}
	case "boolean":
		if s.coerce {
			v = godeZTruthy(v)
		}
		if _, ok := v.(bool); !ok {
			s.typeIssue(iss, "boolean", v)
		}
	case "null":
		if v != nil {
			s.typeIssue(iss, "null", v)
		}
	case "undefined":
		if v != godeZUndef {
			s.typeIssue(iss, "undefined", v)
		}
	case "unknown", "any":
	case "date":
		if s.coerce {
			v = godeZToDate(v)
		}
		ms, ok := godeZDateMS(v)
		switch {
		case !ok:
			s.typeIssue(iss, "date", v)
		case math.IsNaN(ms) && s.v3:
			*iss = append(*iss, &godeZIss{code: "invalid_date", props: godeZProps("code", "invalid_date"), own: s.msg, def: "Invalid date"})
		case math.IsNaN(ms):
			*iss = append(*iss, &godeZIss{code: "invalid_type", props: godeZProps("expected", "date", "code", "invalid_type", "received", "Invalid Date"), own: s.msg, def: "Invalid input: expected date, received Date"})
		}
	case "literal", "enum":
		if _, isStr := v.(string); s.v3 && s.kind == "enum" && !isStr {
			// zod 3 reads an enum's input as a string first.
			parts := make([]string, len(s.values))
			for i, x := range s.values {
				parts[i] = "'" + godeZString(x).(string) + "'"
			}
			def := "Expected " + strings.Join(parts, " | ") + ", received " + godeZParsedType(v)
			if v == godeZUndef {
				def = "Required"
			}
			*iss = append(*iss, &godeZIss{code: "invalid_type", props: godeZProps("expected", strings.Join(parts, " | "), "received", godeZParsedType(v), "code", "invalid_type"), own: s.msg, def: def})
			return v
		}
		if !slices.ContainsFunc(s.values, func(x any) bool { return godeZSame(x, v) }) {
			values := slices.Clone(s.values)
			def := ""
			if len(values) == 1 {
				def = "Invalid input: expected " + godeZPrimitive(values[0])
			} else {
				parts := make([]string, len(values))
				for i, x := range values {
					parts[i] = godeZPrimitive(x)
				}
				def = "Invalid option: expected one of " + strings.Join(parts, "|")
			}
			code := "invalid_value"
			if s.v3 && s.kind == "literal" {
				code, def = "invalid_literal", "Invalid literal value, expected "+godeZPrimitive(values[0])
			} else if s.v3 {
				parts := make([]string, len(values))
				for i, x := range values {
					parts[i] = "'" + godeZString(x).(string) + "'"
				}
				received := godeZString(v).(string)
				if _, ok := v.(string); ok {
					received = "'" + received + "'"
				}
				code, def = "invalid_enum_value", "Invalid enum value. Expected "+strings.Join(parts, " | ")+", received "+received
			}
			*iss = append(*iss, &godeZIss{code: code, props: godeZProps("code", code, "values", values), own: s.msg, def: def})
		}
	case "array":
		arr, ok := v.([]any)
		if !ok {
			s.typeIssue(iss, "array", v)
			return v
		}
		out := make([]any, len(arr))
		for i, x := range arr {
			var sub []*godeZIss
			out[i] = godeZOut(s.inner.run(godeZPlain(x), &sub))
			*iss = append(*iss, godeZPrefix(float64(i), sub)...)
		}
		return out
	case "object":
		return s.object(v, iss)
	case "discriminated":
		return s.discriminated(v, iss)
	case "record":
		return s.record(v, iss)
	case "union":
		if len(s.options) == 1 {
			return s.options[0].run(v, iss)
		}
		results := make([][]*godeZIss, len(s.options))
		values := make([]any, len(s.options))
		for i, o := range s.options {
			var sub []*godeZIss
			out := o.run(v, &sub)
			if len(sub) == 0 {
				return out
			}
			results[i], values[i] = sub, out
		}
		var live []int
		for i, r := range results {
			if !godeZAborted(r, 0) {
				live = append(live, i)
			}
		}
		if len(live) == 1 || s.v3 && len(live) > 1 {
			// zod 3 reports the first option that read the type.
			*iss = append(*iss, results[live[0]]...)
			return values[live[0]]
		}
		errs := make([][]GodeZodIssue, len(results))
		for i, r := range results {
			errs[i] = godeZFinish(r)
		}
		*iss = append(*iss, &godeZIss{code: "invalid_union", props: godeZProps("code", "invalid_union", "errors", errs), own: s.msg, def: "Invalid input"})
	case "optional":
		if v == godeZUndef {
			if s.inner.optin() != "defaulted" {
				return v
			}
			var sub []*godeZIss
			out := s.inner.run(v, &sub)
			if len(sub) > 0 {
				return godeZUndef
			}
			return out
		}
		return s.inner.run(v, iss)
	case "nullable":
		if v == nil {
			return v
		}
		return s.inner.run(v, iss)
	case "default":
		if v == godeZUndef {
			return godeZIn(s.def())
		}
		out := s.inner.run(v, iss)
		if out == godeZUndef {
			return godeZIn(s.def())
		}
		return out
	case "pipe":
		start := len(*iss)
		left := s.inner.run(v, iss)
		for _, i := range (*iss)[start:] {
			if i.code != "unrecognized_keys" {
				return left
			}
		}
		return s.out.run(left, iss)
	case "transform":
		if s.txc != nil {
			ctx := &godeZCtx{}
			out := s.txc(godeZOut(v), ctx)
			*iss = append(*iss, ctx.iss...)
			return godeZIn(out)
		}
		return godeZIn(s.tx(godeZOut(v)))
	}
	return v
}

// record reads an object of any keys: each key read by the key schema,
// out, and each value by the value schema, inner.
func (s *godeZod) record(v any, iss *[]*godeZIss) any {
	in, ok := v.(godeZKeyed)
	if !ok {
		expected := "record"
		if s.v3 {
			expected = "object"
		}
		s.typeIssue(iss, expected, v)
		return v
	}
	out := godeZNewObj()
	for _, k := range in.Keys() {
		var keyIss []*godeZIss
		key := s.out.run(k, &keyIss)
		if len(keyIss) > 0 {
			if s.v3 {
				// zod 3 reports the key's issues at the key.
				*iss = append(*iss, godeZPrefix(k, keyIss)...)
			} else {
				*iss = append(*iss, &godeZIss{code: "invalid_key", props: godeZProps("code", "invalid_key", "origin", "record", "issues", godeZFinish(keyIss)),
					path: []any{k}, def: "Invalid key in record"})
			}
			continue
		}
		var sub []*godeZIss
		r := godeZOut(s.inner.run(godeZPlain(in.GetAny(k)), &sub))
		*iss = append(*iss, godeZPrefix(k, sub)...)
		if ks, ok := key.(string); ok {
			out.set(ks, r)
		}
	}
	return out
}

func (s *godeZod) object(v any, iss *[]*godeZIss) any {
	in, ok := v.(godeZKeyed)
	if !ok {
		s.typeIssue(iss, "object", v)
		return v
	}
	keys := in.Keys()
	has := make(map[string]bool, len(keys))
	for _, k := range keys {
		has[k] = true
	}
	if u, ok := in.(interface{ GodeUndef(string) bool }); ok {
		for _, k := range keys {
			if u.GodeUndef(k) {
				has[k] = true
			}
		}
	}
	out := godeZNewObj()
	for _, f := range s.shape {
		if f.key == "__proto__" {
			continue
		}
		var x any = godeZUndef
		present := has[f.key]
		if present {
			x = godeZPlain(in.GetAny(f.key))
		}
		var sub []*godeZIss
		r := f.s.run(x, &sub)
		optin, optout := f.s.optin(), f.s.optout()
		if !present && optout && optin == "optional" {
			continue
		}
		if len(sub) > 0 {
			if optin != "" && optout && !present {
				continue
			}
			*iss = append(*iss, godeZPrefix(f.key, sub)...)
		}
		if !present && optin == "" && !s.v3 {
			// zod 4 wants the key; zod 3 reads it as undefined, as the
			// schema does.
			if len(sub) == 0 {
				*iss = append(*iss, &godeZIss{code: "invalid_type", props: godeZProps("code", "invalid_type", "expected", "nonoptional"),
					path: []any{f.key}, def: "Invalid input: expected nonoptional, received undefined"})
			}
			continue
		}
		if r == godeZUndef {
			if present || (optin == "defaulted" && !optout) {
				out.set(f.key, nil)
			}
		} else {
			out.set(f.key, godeZOut(r))
		}
	}
	if s.catch == "" {
		return out
	}
	var unknown []string
	for _, k := range keys {
		if slices.ContainsFunc(s.shape, func(f godeZField) bool { return f.key == k }) {
			continue
		}
		if s.catch == "never" {
			unknown = append(unknown, k)
			continue
		}
		out.set(k, in.GetAny(k))
	}
	if len(unknown) > 0 {
		parts := make([]string, len(unknown))
		for i, k := range unknown {
			parts[i] = godeZPrimitive(k)
		}
		def := "Unrecognized key: " + strings.Join(parts, ", ")
		if len(unknown) > 1 {
			def = "Unrecognized keys: " + strings.Join(parts, ", ")
		}
		if s.v3 {
			quoted := make([]string, len(unknown))
			for i, k := range unknown {
				quoted[i] = "'" + k + "'"
			}
			def = "Unrecognized key(s) in object: " + strings.Join(quoted, ", ")
		}
		*iss = append(*iss, &godeZIss{code: "unrecognized_keys", props: godeZProps("code", "unrecognized_keys", "keys", unknown), cont: 1, own: s.msg, def: def})
	}
	return out
}

func godeZPrefix(key any, sub []*godeZIss) []*godeZIss {
	for _, i := range sub {
		i.path = append([]any{key}, i.path...)
	}
	return sub
}

func (ch *godeZCheck) issue(code string, props []godeZKV, def string) *godeZIss {
	cont := int8(1)
	if ch.abort {
		cont = -1
	}
	return &godeZIss{code: code, props: props, cont: cont, own: ch.msg, def: def}
}

var godeZSizing = map[string]string{"string": "characters", "array": "items"}

func (ch *godeZCheck) bound(code, origin string, n float64, inclusive, exact bool) string {
	if ch.v3 {
		return godeZBound3(code, origin, n, inclusive, exact)
	}
	adj := ">"
	word := "small"
	if code == "too_big" {
		adj, word = "<", "big"
	}
	switch {
	case exact:
		adj = "exactly "
	case inclusive:
		adj += "="
	}
	head := "Too " + word + ": expected " + origin
	if unit, ok := godeZSizing[origin]; ok {
		return head + " to have " + adj + godeZNum(n) + " " + unit
	}
	return head + " to be " + adj + godeZNum(n)
}

// godeZBound3 is zod 3's message of a bound.
func godeZBound3(code, origin string, n float64, inclusive, exact bool) string {
	small := code == "too_small"
	switch origin {
	case "string", "array":
		unit := " character(s)"
		head := "String must contain "
		if origin == "array" {
			unit, head = " element(s)", "Array must contain "
		}
		switch {
		case exact:
			return head + "exactly " + godeZNum(n) + unit
		case small && inclusive:
			return head + "at least " + godeZNum(n) + unit
		case small:
			return head + "over " + godeZNum(n) + unit
		case inclusive:
			return head + "at most " + godeZNum(n) + unit
		}
		return head + "under " + godeZNum(n) + unit
	}
	head := "Number must be "
	switch {
	case exact:
		return head + "exactly equal to " + godeZNum(n)
	case small && inclusive:
		return head + "greater than or equal to " + godeZNum(n)
	case small:
		return head + "greater than " + godeZNum(n)
	case inclusive:
		return head + "less than or equal to " + godeZNum(n)
	}
	return head + "less than " + godeZNum(n)
}

func (ch *godeZCheck) run(v any, iss *[]*godeZIss) any {
	switch ch.kind {
	case "min_length", "max_length", "length":
		n := float64(godeZLen(v))
		origin := "unknown"
		switch v.(type) {
		case string:
			origin = "string"
		case []any:
			origin = "array"
		}
		switch {
		case ch.kind == "min_length" && n < ch.n:
			*iss = append(*iss, ch.issue("too_small", godeZProps("origin", origin, "code", "too_small", "minimum", ch.n, "inclusive", true), ch.bound("too_small", origin, ch.n, true, false)))
		case ch.kind == "max_length" && n > ch.n:
			*iss = append(*iss, ch.issue("too_big", godeZProps("origin", origin, "code", "too_big", "maximum", ch.n, "inclusive", true), ch.bound("too_big", origin, ch.n, true, false)))
		case ch.kind == "length" && n != ch.n:
			if n > ch.n {
				*iss = append(*iss, ch.issue("too_big", godeZProps("origin", origin, "code", "too_big", "maximum", ch.n, "inclusive", true, "exact", true), ch.bound("too_big", origin, ch.n, true, true)))
			} else {
				*iss = append(*iss, ch.issue("too_small", godeZProps("origin", origin, "code", "too_small", "minimum", ch.n, "inclusive", true, "exact", true), ch.bound("too_small", origin, ch.n, true, true)))
			}
		}
	case "gt":
		f := v.(float64)
		if ch.inclusive && f >= ch.n || !ch.inclusive && f > ch.n {
			break
		}
		*iss = append(*iss, ch.issue("too_small", godeZProps("origin", "number", "code", "too_small", "minimum", ch.n, "inclusive", ch.inclusive), ch.bound("too_small", "number", ch.n, ch.inclusive, false)))
	case "lt":
		f := v.(float64)
		if ch.inclusive && f <= ch.n || !ch.inclusive && f < ch.n {
			break
		}
		*iss = append(*iss, ch.issue("too_big", godeZProps("origin", "number", "code", "too_big", "maximum", ch.n, "inclusive", ch.inclusive), ch.bound("too_big", "number", ch.n, ch.inclusive, false)))
	case "int":
		f := v.(float64)
		if f != math.Trunc(f) {
			def := "Invalid input: expected int, received number"
			if ch.v3 {
				def = "Expected integer, received float"
			}
			i := ch.issue("invalid_type", godeZProps("expected", "int", "format", "safeint", "code", "invalid_type"), def)
			i.cont = -1
			*iss = append(*iss, i)
			break
		}
		const safe = 9007199254740991
		if f > safe {
			*iss = append(*iss, ch.issue("too_big", godeZProps("code", "too_big", "maximum", float64(safe), "note", "Integers must be within the safe integer range.", "origin", "int", "inclusive", true), ch.bound("too_big", "int", safe, true, false)))
		} else if f < -safe {
			*iss = append(*iss, ch.issue("too_small", godeZProps("code", "too_small", "minimum", float64(-safe), "note", "Integers must be within the safe integer range.", "origin", "int", "inclusive", true), ch.bound("too_small", "int", -safe, true, false)))
		}
	case "multiple_of":
		f := v.(float64)
		if godeZRemainder(f, ch.n) == 0 {
			break
		}
		def := "Invalid number: must be a multiple of " + godeZNum(ch.n)
		if ch.v3 {
			def = "Number must be a multiple of " + godeZNum(ch.n)
		}
		*iss = append(*iss, ch.issue("not_multiple_of", godeZProps("origin", "number", "code", "not_multiple_of", "divisor", ch.n), def))
	case "format":
		s := v.(string)
		if ch.format == "url" {
			trimmed := strings.TrimFunc(s, godeZSpace)
			if !godeZURL(trimmed) {
				*iss = append(*iss, ch.issue(ch.formatCode(), godeZProps("code", ch.formatCode(), "format", "url"), ch.formatMsg("url")))
				break
			}
			return strings.NewReplacer("\t", "", "\n", "", "\r", "").Replace(trimmed)
		}
		if ch.test(s) {
			break
		}
		*iss = append(*iss, ch.issue(ch.formatCode(), godeZProps("origin", "string", "code", ch.formatCode(), "format", ch.format, "pattern", ch.pattern), ch.formatMsg(ch.format)))
	case "regex":
		if ch.test(v.(string)) {
			break
		}
		def := "Invalid string: must match pattern " + ch.pattern
		if ch.v3 {
			def = "Invalid"
		}
		*iss = append(*iss, ch.issue(ch.formatCode(), godeZProps("origin", "string", "code", ch.formatCode(), "format", "regex", "pattern", ch.pattern), def))
	case "includes":
		if strings.Contains(v.(string), ch.s) {
			break
		}
		*iss = append(*iss, ch.issue(ch.formatCode(), godeZProps("origin", "string", "code", ch.formatCode(), "format", "includes", "includes", ch.s), ch.strMsg("include", ch.s)))
	case "starts_with":
		if strings.HasPrefix(v.(string), ch.s) {
			break
		}
		*iss = append(*iss, ch.issue(ch.formatCode(), godeZProps("origin", "string", "code", ch.formatCode(), "format", "starts_with", "prefix", ch.s), ch.strMsg("start with", ch.s)))
	case "ends_with":
		if strings.HasSuffix(v.(string), ch.s) {
			break
		}
		*iss = append(*iss, ch.issue(ch.formatCode(), godeZProps("origin", "string", "code", ch.formatCode(), "format", "ends_with", "suffix", ch.s), ch.strMsg("end with", ch.s)))
	case "overwrite":
		return ch.tx(v)
	case "refine":
		if ch.refine(godeZOut(v)) {
			break
		}
		i := ch.issue("custom", godeZProps("code", "custom"), "Invalid input")
		i.path = slices.Clone(ch.path)
		*iss = append(*iss, i)
	case "super_refine":
		ctx := &godeZCtx{}
		ch.sref(godeZOut(v), ctx)
		*iss = append(*iss, ctx.iss...)
	}
	return v
}

var godeZFormatNames = map[string]string{"email": "email address", "url": "URL", "uuid": "UUID", "guid": "GUID", "ipv4": "IPv4 address",
	"date": "ISO date", "datetime": "ISO datetime", "datetime_offset": "ISO datetime"}

// godeZFormatCode is the code of an issue of a string's format.
func (ch *godeZCheck) formatCode() string {
	if ch.v3 {
		return "invalid_string"
	}
	return "invalid_format"
}

// godeZStrMsg is the message of includes, startsWith and endsWith.
func (ch *godeZCheck) strMsg(verb, s string) string {
	if ch.v3 {
		return `Invalid input: must ` + verb + ` "` + s + `"`
	}
	return `Invalid string: must ` + verb + ` "` + s + `"`
}

func (ch *godeZCheck) formatMsg(format string) string {
	if ch.v3 {
		return "Invalid " + strings.TrimSuffix(format, "_offset")
	}
	if n, ok := godeZFormatNames[format]; ok {
		return "Invalid " + n
	}
	return "Invalid " + format
}

// godeZURL reports whether a URL parser takes s: a scheme, and a host
// for the schemes that need one.
func godeZURL(s string) bool {
	colon := strings.IndexByte(s, ':')
	if colon <= 0 {
		return false
	}
	scheme := strings.ToLower(s[:colon])
	for i, r := range scheme {
		if !(r >= 'a' && r <= 'z' || i > 0 && (r >= '0' && r <= '9' || r == '+' || r == '-' || r == '.')) {
			return false
		}
	}
	rest := strings.TrimLeft(s[colon+1:], "/\\")
	switch scheme {
	case "http", "https", "ws", "wss", "ftp":
		host := rest
		if i := strings.IndexAny(host, "/\\?#"); i >= 0 {
			host = host[:i]
		}
		if i := strings.LastIndexByte(host, '@'); i >= 0 {
			host = host[i+1:]
		}
		if i := strings.LastIndexByte(host, ':'); i >= 0 && !strings.HasSuffix(host, "]") {
			port := host[i+1:]
			host = host[:i]
			if _, err := strconv.ParseUint(port, 10, 16); port != "" && err != nil {
				return false
			}
		}
		return host != "" && !strings.ContainsAny(host, " <>^|%")
	}
	return true
}

// godeZRemainder is zod's floatSafeRemainder.
func godeZRemainder(val, step float64) float64 {
	dec := func(f float64) int {
		s := strconv.FormatFloat(f, 'g', -1, 64)
		if i := strings.Index(s, "e-"); i >= 0 {
			n, _ := strconv.Atoi(s[i+2:])
			if j := strings.IndexByte(s[:i], '.'); j >= 0 {
				n += i - j - 1
			}
			return n
		}
		if j := strings.IndexByte(s, '.'); j >= 0 {
			return len(s) - j - 1
		}
		return 0
	}
	d := max(dec(val), dec(step))
	p := math.Pow(10, float64(d))
	v := math.Round(val * p)
	st := math.Round(step * p)
	return math.Mod(v, st) / p
}

// godeZLen is the length of a string, in code points as zod counts them,
// or of an array; -1 for other values.
func godeZLen(v any) int {
	switch x := v.(type) {
	case string:
		return utf8.RuneCountInString(x)
	case []any:
		return len(x)
	}
	return -1
}

func godeZSame(a, b any) bool {
	switch x := a.(type) {
	case float64:
		y, ok := b.(float64)
		return ok && x == y
	case string:
		y, ok := b.(string)
		return ok && x == y
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	case nil:
		return b == nil
	}
	return false
}

// godeZParsedType is zod's name of the type of a value.
func godeZParsedType(v any) string {
	switch x := v.(type) {
	case float64:
		if math.IsNaN(x) {
			return "nan"
		}
		return "number"
	case string:
		return "string"
	case bool:
		return "boolean"
	case nil:
		return "null"
	case godeZUndefined:
		return "undefined"
	case []any:
		return "array"
	}
	if _, ok := godeZDateMS(v); ok {
		return "date"
	}
	if reflect.ValueOf(v).Kind() == reflect.Func {
		return "function"
	}
	return "object"
}

func godeZTypeName(t string, input any) string {
	if f, ok := input.(float64); ok && t == "number" && (math.IsNaN(f) || math.IsInf(f, 0)) {
		return godeZNum(f)
	}
	if t == "nan" {
		return "NaN"
	}
	return t
}

func godeZPrimitive(v any) string {
	if s, ok := v.(string); ok {
		return `"` + s + `"`
	}
	return godeZString(v).(string)
}

// godeZNum writes a number as JavaScript does.
func godeZNum(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	case f == 0:
		return "0"
	}
	if a := math.Abs(f); a >= 1e-6 && a < 1e21 {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	s := strconv.FormatFloat(f, 'e', -1, 64)
	mant, exp, _ := strings.Cut(s, "e")
	if exp[0] == '+' {
		exp = exp[1:]
	} else {
		exp = "-" + strings.TrimLeft(exp[1:], "0")
	}
	exp = strings.TrimLeft(exp, "0")
	if exp == "" {
		exp = "0"
	}
	sign := "+"
	if strings.HasPrefix(exp, "-") {
		sign, exp = "-", exp[1:]
	}
	return mant + "e" + sign + exp
}

// godeZString is String(v).
func godeZString(v any) any {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return godeZNum(x)
	case bool:
		if x {
			return "true"
		}
		return "false"
	case nil:
		return "null"
	case godeZUndefined:
		return "undefined"
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			if e != nil && e != godeZUndef {
				parts[i] = godeZString(e).(string)
			}
		}
		return strings.Join(parts, ",")
	}
	return "[object Object]"
}

// godeZNumber is Number(v).
func godeZNumber(v any) any {
	switch x := v.(type) {
	case float64:
		return x
	case bool:
		if x {
			return 1.0
		}
		return 0.0
	case nil:
		return 0.0
	case string:
		s := strings.TrimFunc(x, godeZSpace)
		if s == "" {
			return 0.0
		}
		switch s {
		case "Infinity", "+Infinity":
			return math.Inf(1)
		case "-Infinity":
			return math.Inf(-1)
		}
		if len(s) > 2 && s[0] == '0' && strings.ContainsRune("xXoObB", rune(s[1])) {
			base := map[byte]int{'x': 16, 'X': 16, 'o': 8, 'O': 8, 'b': 2, 'B': 2}[s[1]]
			if n, err := strconv.ParseUint(s[2:], base, 64); err == nil {
				return float64(n)
			}
			return math.NaN()
		}
		for _, r := range s {
			if !(r >= '0' && r <= '9' || r == '.' || r == 'e' || r == 'E' || r == '+' || r == '-') {
				return math.NaN()
			}
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil || strings.Contains(err.Error(), "range") {
			return f
		}
		return math.NaN()
	case []any:
		switch len(x) {
		case 0:
			return 0.0
		case 1:
			return godeZNumber(godeZString(x))
		}
	}
	return math.NaN()
}

// godeZTruthy is Boolean(v).
func godeZTruthy(v any) any {
	switch x := v.(type) {
	case bool:
		return x
	case float64:
		return x != 0 && !math.IsNaN(x)
	case string:
		return x != ""
	case nil, godeZUndefined:
		return false
	}
	return true
}

// godeZFlatten is z.flattenError(err): the messages of the form, and of
// each property.
func godeZFlatten(err *GodeZodError) *godeZObj {
	fields := godeZNewObj()
	form := []any{}
	for _, i := range err.Issues {
		if len(i.Path) == 0 {
			form = append(form, i.Message)
			continue
		}
		k := godeZKey(i.Path[0])
		prev, _ := fields.vals[k].([]any)
		fields.set(k, append(prev, i.Message))
	}
	out := godeZNewObj()
	out.set("formErrors", form)
	out.set("fieldErrors", fields)
	return out
}

func godeZKey(seg any) string {
	if f, ok := seg.(float64); ok {
		return godeZNum(f)
	}
	return seg.(string)
}

// godeZPrettify is z.prettifyError(err).
func godeZPrettify(err *GodeZodError) string {
	issues := slices.Clone(err.Issues)
	slices.SortStableFunc(issues, func(a, b GodeZodIssue) int { return len(a.Path) - len(b.Path) })
	var lines []string
	for _, i := range issues {
		lines = append(lines, "✖ "+i.Message)
		if len(i.Path) > 0 {
			lines = append(lines, "  → at "+godeZDotPath(i.Path))
		}
	}
	return strings.Join(lines, "\n")
}

var godeZWord = regexp.MustCompile(`^[\w$]*$`)

func godeZDotPath(path []any) string {
	var b strings.Builder
	for _, seg := range path {
		switch x := seg.(type) {
		case float64:
			b.WriteString("[" + godeZNum(x) + "]")
		case string:
			if !godeZWord.MatchString(x) {
				b.WriteString("[" + godeZQuote(x) + "]")
				continue
			}
			if b.Len() > 0 {
				b.WriteByte('.')
			}
			b.WriteString(x)
		}
	}
	return b.String()
}

// godeZQuote is JSON.stringify of a string.
func godeZQuote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		default:
			if r < 0x20 || r >= 0xd800 && r <= 0xdfff {
				b.WriteString(`\u` + strconv.FormatInt(int64(r)+0x10000, 16)[1:])
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

// godeZPretty is JSON.stringify(v, null, 2) of the values of issues.
func godeZPretty(v any, indent string) string {
	inner := indent + "  "
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		return godeZQuote(x)
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return "null"
		}
		return godeZNum(x)
	case bool:
		return strconv.FormatBool(x)
	case godeZKeyed:
		keys := x.Keys()
		if len(keys) == 0 {
			return "{}"
		}
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = inner + godeZQuote(k) + ": " + godeZPretty(x.GetAny(k), inner)
		}
		return "{\n" + strings.Join(parts, ",\n") + "\n" + indent + "}"
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Slice {
		if rv.Len() == 0 {
			return "[]"
		}
		parts := make([]string, rv.Len())
		for i := range parts {
			parts[i] = inner + godeZPretty(rv.Index(i).Interface(), inner)
		}
		return "[\n" + strings.Join(parts, ",\n") + "\n" + indent + "]"
	}
	return "null"
}

// godeZUTF16 is the length JavaScript gives a string.
func godeZUTF16(s string) int { return len(utf16.Encode([]rune(s))) }
