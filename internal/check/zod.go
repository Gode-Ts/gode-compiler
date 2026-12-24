package check

import (
	"slices"
	"strconv"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/names"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// Zod types the zod package, import { z } from "zod": a schema is a value
// of the library whose type carries the type of what it reads, so that
// parse gives it and z.infer<typeof Schema> names it. Go validates with
// a runtime of its own, which reports zod's issues.
type Zod struct{}

// The library types of zod.
const (
	LibZod          = "zod"
	LibZodCoerce    = "zod.coerce"
	LibZodSchema    = "zod.schema"
	LibZodError     = "zod.error"
	LibZodErrorID   = "zod.ZodError" // z.ZodError, on the right of instanceof
	LibZodCtx       = "zod.ctx"      // the ctx of transform((v, ctx) => ...)
	LibZodIssueCode = "zod.ZodIssueCode"
	LibZodShape     = "zod.shape" // schema.shape, of an object schema
)

// ZodInfo is what a schema reads.
type ZodInfo struct {
	// Kind is string, number, boolean, literal, enum, array, object,
	// union, optional, nullable, default, pipe, unknown, any, null or
	// undefined.
	Kind string
	// Out is the type of the values parse gives; In that of the values
	// it takes, which differ by defaults and transforms.
	Out, In *Type
	Shape   []ZodField // of an object
	OptIn   string     // "", "optional" or "defaulted": how a missing property reads
	OptOut  bool       // the value may be undefined
	// AnyOut marks z.ZodTypeAny, ZodType<any>: it passes as a schema of
	// any type, as TypeScript's any does.
	AnyOut bool
	// Dynamic marks an object schema whose keys the program knows only
	// as it runs: z.ZodObject<z.ZodRawShape>, and z.object({ [key]: s,
	// ...other.shape }) of one. Its values are Record<string, unknown>.
	Dynamic bool
	// Spreads are, of a Dynamic z.object, the schemas whose shapes it
	// spreads (other in ...other.shape), and Computed its [key]: schema
	// properties, by their place among Shape's.
	Parts []ZodPart
}

// ZodPart is a property of a Dynamic z.object({ ... }) as written: a
// name: schema one (Field), [key]: schema (Key, Field.Schema) or
// ...other.shape (Spread).
type ZodPart struct {
	Field  *ZodField
	Key    syntax.Expr
	Spread syntax.Expr
}

// dynamicObject is the schema of an object of keys the program knows as
// it runs.
func dynamicObject(parts []ZodPart) *Type {
	return zodSchema(&ZodInfo{Kind: "object", Dynamic: true, Parts: parts, Out: RecordOf(Unknown), In: RecordOf(Unknown)})
}

// ZodField is a property of an object schema.
type ZodField struct {
	Name   string
	Schema *Type
}

// zodState is what the checker keeps of zod: the schema of each call,
// made once, so that its struct is one type wherever it is read.
type zodState struct {
	calls   map[*syntax.CallExpr]*Type
	results map[*Type]*Type
	issue   *Type
}

var zodParse = &FuncInfo{Name: "parse", GoName: "parse", Type: &Func{Result: Unknown, Throws: true}}

func (c *Checker) zod() *zodState {
	if c.zodS == nil {
		c.zodS = &zodState{calls: map[*syntax.CallExpr]*Type{}, results: map[*Type]*Type{}}
	}
	return c.zodS
}

func zodSchema(info *ZodInfo) *Type {
	if info.In == nil {
		info.In = info.Out
	}
	return &Type{Kind: KLib, Lib: LibZodSchema, Zod: info}
}

// IsZodSchema reports whether t is a zod schema.
func IsZodSchema(t *Type) bool { return t != nil && t.Kind == KLib && t.Lib == LibZodSchema }

func (Zod) Bind(c *Checker, imp *syntax.Import) bool {
	if imp.Source != "zod" && imp.Source != "zod/v3" {
		return false
	}
	// zod 3 (zod/v3) validates as zod 4 does, with zod 3's issues and
	// messages: its z is godeZ3, whose schemas are marked so. A program
	// may use both, as a package of zod 3 does in a program of zod 4.
	v3 := imp.Source == "zod/v3"
	goName := "godeZ"
	if v3 {
		goName = "godeZ3"
	}
	if c.zodTypes == nil {
		c.zodTypes = map[string]string{}
	}
	declare := func(name string) {
		c.Declare(&Symbol{Name: name, GoName: goName, Kind: SymLib, Type: LibType(LibZod), Const: true})
	}
	if imp.Namespace != "" {
		declare(imp.Namespace)
	}
	if imp.Default != "" {
		declare(imp.Default)
	}
	for i, name := range imp.Names {
		switch name {
		case "z":
			declare(imp.Locals[i])
		case "ZodError", "ZodIssue", "ZodType", "ZodTypeAny", "ZodSchema", "output", "input", "infer", "RefinementCtx", "ParseParams", "ZodObject", "AnyZodObject", "SomeZodObject", "ZodRawShape":
			// types
			local := name
			if i < len(imp.Locals) {
				local = imp.Locals[i]
			}
			c.zodTypes[local] = name
		default:
			c.errorf(imp.Pos, "GODE_BIND_003", "gode supports zod through z, as import { z } from \"zod\"; %q is not supported", name)
		}
	}
	return true
}

func (Zod) TypeNamed(name string) (*Type, bool) {
	switch name {
	case "ZodError":
		return LibType(LibZodError), true
	}
	return nil, false
}

// zodImported resolves a type imported from zod by its own name, as
// ZodType<string> of import { ZodType } from "zod/v3".
func (c *Checker) zodImported(te *syntax.TypeExpr) (*Type, bool) {
	name, ok := c.zodTypes[te.Name]
	if !ok || c.typeModule != "" {
		return nil, false
	}
	return c.zodTypeRef(te, name), true
}

// zodTypeRef resolves z.infer<typeof S> and the other types of z.
func (c *Checker) zodTypeRef(te *syntax.TypeExpr, name string) *Type {
	switch name {
	case "infer", "output", "input":
		if len(te.Args) != 1 {
			c.errorf(te.Pos, "GODE_TYPE_001", "z.%s needs the type of a schema, as z.%s<typeof User>", name, name)
			return Invalid
		}
		s := c.resolveType(te.Args[0])
		if s == nil {
			c.errorf(te.Pos, "GODE_TYPE_001", "z.%s of %s, whose type is not known here", name, te.Args[0].Name)
			return Invalid
		}
		if !IsZodSchema(s) {
			if s.Kind != KInvalid {
				c.errorf(te.Pos, "GODE_TYPE_001", "z.%s needs the type of a schema, as z.%s<typeof User>, not %s", name, name, s)
			}
			return Invalid
		}
		if s.Zod == nil || name == "input" && s.Zod.In == nil || name != "input" && s.Zod.Out == nil {
			// A schema whose type is not known yet, as one read by a type
			// of a class before its module's variables are.
			c.errorf(te.Pos, "GODE_TYPE_001", "z.%s of a schema whose type is not known here; give the schema a type, or write the type", name)
			return Invalid
		}
		if name == "input" {
			return s.Zod.In
		}
		return s.Zod.Out
	case "ZodError":
		return LibType(LibZodError)
	case "ZodIssue":
		return c.zodIssue()
	case "ZodObject", "AnyZodObject", "SomeZodObject":
		// z.ZodObject<z.ZodRawShape>: an object schema of any keys.
		if name == "ZodObject" {
			if len(te.Args) == 0 || len(te.Args) > 1 || !c.zodRawShape(te.Args[0]) {
				c.errorf(te.Pos, "GODE_TYPE_001", "z.ZodObject is supported as z.ZodObject<z.ZodRawShape>, an object schema of any keys; type schemas with z.infer<typeof Schema>")
				return Invalid
			}
		}
		return dynamicObject(nil)
	case "ZodType", "ZodSchema", "ZodTypeAny":
		// A schema of what it reads, ZodType<User>: any schema whose
		// values are Users passes as one.
		out := Unknown
		if name != "ZodTypeAny" && len(te.Args) > 0 {
			out = c.resolveType(te.Args[0])
		}
		return zodSchema(&ZodInfo{Kind: "any", Out: out, In: Unknown, AnyOut: name == "ZodTypeAny"})
	case "RefinementCtx":
		return LibType(LibZodCtx)
	case "ParseParams":
		return Unknown
	}
	c.errorf(te.Pos, "GODE_TYPE_001", "z.%s is not supported; type schemas with z.infer<typeof Schema>", name)
	return Invalid
}

// zodIssue is the type of an issue: its code, path and message, and what
// some codes tell.
func (c *Checker) zodIssue() *Type {
	z := c.zod()
	if z.issue == nil {
		key := primUnion([]*Type{String, Number}, false)
		field := func(name, goName string, t *Type) *Field { return &Field{Name: name, GoName: goName, Type: t} }
		st := &Struct{Name: "ZodIssue", GoName: "GodeZodIssue", External: true, Dynamic: true, Fields: []*Field{
			field("code", "Code", String),
			field("path", "Path", ArrayOf(key)),
			field("message", "Message", String),
			field("expected", "Expected", UndefOf(String)),
			field("origin", "Origin", UndefOf(String)),
			field("format", "Format", UndefOf(String)),
			field("minimum", "Minimum", UndefOf(Number)),
			field("maximum", "Maximum", UndefOf(Number)),
			field("keys", "Keys_", UndefOf(ArrayOf(String))),
		}}
		z.issue = &Type{Kind: KStruct, Struct: st}
	}
	return z.issue
}

func (Zod) Member(c *Checker, e *syntax.MemberExpr, recv *Type) (*Type, bool) {
	info := func(t *Type) (*Type, bool) {
		c.Info.Members[e] = &MemberInfo{Lib: "zod." + e.Name}
		return t, true
	}
	switch recv.Lib {
	case LibZod:
		switch e.Name {
		case "coerce":
			return info(LibType(LibZodCoerce))
		case "ZodError":
			return info(LibType(LibZodErrorID))
		case "ZodIssueCode":
			return info(LibType(LibZodIssueCode))
		case "NEVER":
			// return z.NEVER, after ctx.addIssue: no value.
			return info(Never)
		}
	case LibZodSchema:
		if e.Name == "shape" && recv.Zod != nil && recv.Zod.Kind == "object" && !recv.Zod.Dynamic {
			// schema.shape.assignmentId.nullable(): the schemas of its
			// properties, by name.
			c.Info.Members[e] = &MemberInfo{Lib: "zod.shape"}
			return &Type{Kind: KLib, Lib: LibZodShape, Zod: recv.Zod}, true
		}
	case LibZodShape:
		for _, f := range recv.Zod.Shape {
			if f.Name == e.Name {
				c.Info.Members[e] = &MemberInfo{Lib: "zod.field." + e.Name}
				return f.Schema, true
			}
		}
		c.errorf(e.Pos, "GODE_TYPE_002", "the zod object has no property %q", e.Name)
		return Invalid, true
	case LibZodIssueCode:
		// z.ZodIssueCode.custom: the code, "custom".
		c.Info.Members[e] = &MemberInfo{Lib: "zod.code." + e.Name}
		return KeysOf(e.Name), true
	case LibZodError:
		switch e.Name {
		case "issues":
			return info(ArrayOf(c.zodIssue()))
		case "message", "name":
			return info(String)
		}
	}
	return nil, false
}

func (Zod) Index(c *Checker, e *syntax.IndexExpr, recv *Type) (*Type, bool) { return nil, false }

func (Zod) TopLevel(c *Checker, stmt syntax.Stmt) bool { return false }

func (Zod) Finish(c *Checker) {}

func (Zod) Call(c *Checker, e *syntax.CallExpr, recv *Type, method string) (*Type, bool) {
	switch recv.Lib {
	case LibZod, LibZodCoerce, LibZodSchema, LibZodError, LibZodCtx:
	default:
		return nil, false
	}
	z := c.zod()
	if t, ok := z.calls[e]; ok {
		return t, true
	}
	prefix := map[string]string{LibZod: "zod.z.", LibZodCoerce: "zod.coerce.", LibZodSchema: "zod.s.", LibZodError: "zod.e.", LibZodCtx: "zod.ctx."}[recv.Lib]
	c.Info.Calls[e] = &CallInfo{Kind: CallLib, Builtin: prefix + method, Recv: recv}
	var t *Type
	switch recv.Lib {
	case LibZod:
		t = c.zodFactory(e, method)
	case LibZodCoerce:
		switch method {
		case "string", "number", "boolean", "date":
			c.zodArgs(e, method, 0)
			t = zodSchema(&ZodInfo{Kind: method, Out: map[string]*Type{"string": String, "number": Number, "boolean": Bool, "date": DateT}[method], In: Unknown})
		default:
			c.errorf(e.Pos, "GODE_SUBSET_001", "z.coerce.%s is not supported; gode coerces string, number, boolean and date", method)
			t = Invalid
		}
	case LibZodError:
		switch method {
		case "flatten":
			c.zodArgs(e, method, 0)
			t = c.zodFlat(recv)
		default:
			c.errorf(e.Pos, "GODE_SUBSET_001", "ZodError.%s() is not supported", method)
			t = Invalid
		}
	case LibZodSchema:
		t = c.zodMethod(e, recv, method)
	case LibZodCtx:
		t = c.zodCtxCall(e, method)
	}
	if t == nil {
		t = Invalid
	}
	z.calls[e] = t
	return t, true
}

// zodArgs checks the arguments of a call that takes plain ones before an
// optional message: string, number or a schema, as kinds says.
func (c *Checker) zodArgs(e *syntax.CallExpr, method string, n int, kinds ...*Type) bool {
	if len(e.Args) < n || len(e.Args) > n+1 {
		if n == 0 {
			c.errorf(e.Pos, "GODE_TYPE_002", "%s takes a message at most, got %d argument(s)", method, len(e.Args))
		} else {
			c.errorf(e.Pos, "GODE_TYPE_002", "%s takes %d argument(s) and a message, got %d", method, n, len(e.Args))
		}
		c.args(e.Args)
		return false
	}
	for i := 0; i < n; i++ {
		want := Number
		if i < len(kinds) {
			want = kinds[i]
		}
		c.want(e.Args[i], c.expr(e.Args[i], want), want)
	}
	if len(e.Args) > n {
		c.zodMessage(e.Args[n], false)
	}
	return true
}

// zodMessage checks a message: a string, or { message } ({ error }), and
// for refine { path, abort }.
func (c *Checker) zodMessage(arg syntax.Expr, refine bool) {
	lit, ok := arg.(*syntax.ObjectLit)
	if !ok {
		c.want(arg, c.expr(arg, String), String)
		return
	}
	for _, p := range lit.Props {
		switch {
		case p.Spread || p.KeyExpr != nil:
			c.errorf(p.Pos, "GODE_SUBSET_001", "write the options of a zod check as { message: \"...\" }")
		case p.Key == "message" || p.Key == "error":
			c.want(p.Value, c.expr(p.Value, String), String)
		case refine && p.Key == "path":
			want := ArrayOf(primUnion([]*Type{String, Number}, false))
			if _, ok := p.Value.(*syntax.ArrayLit); !ok {
				c.errorf(p.Value.ExprPos(), "GODE_SUBSET_001", "write the path of a refinement as an array, as path: [\"confirm\"]")
				continue
			}
			c.expr(p.Value, want)
		case refine && p.Key == "abort":
			c.want(p.Value, c.expr(p.Value, Bool), Bool)
		default:
			c.errorf(p.Pos, "GODE_SUBSET_001", "zod option %q is not supported; gode reads message", p.Key)
		}
	}
}

// zodSchemaArg checks an argument that is a schema.
func (c *Checker) zodSchemaArg(a syntax.Expr) *Type {
	t := c.expr(a, nil)
	if !IsZodSchema(t) {
		if t.Kind != KInvalid {
			c.errorf(a.ExprPos(), "GODE_TYPE_002", "expected a zod schema, got %s", t)
		}
		return nil
	}
	return t
}

func (c *Checker) zodFactory(e *syntax.CallExpr, method string) *Type {
	prim := map[string]*Type{"string": String, "number": Number, "boolean": Bool, "unknown": Unknown, "any": Unknown, "null": Null, "undefined": Null, "int": Number,
		"email": String, "url": String, "uuid": String, "guid": String, "ipv4": String}
	if method == "lazy" {
		// z.lazy(() => schema): the schema's type, which may name the
		// schema itself (a JSON value of arrays and records of values).
		if len(e.Args) != 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "z.lazy takes a function returning a schema")
			c.args(e.Args)
			return Invalid
		}
		a, ok := e.Args[0].(*syntax.ArrowFunc)
		if !ok || len(a.Params) != 0 {
			c.errorf(e.Args[0].ExprPos(), "GODE_SUBSET_001", "z.lazy needs its function written in place, as z.lazy(() => schema)")
			c.args(e.Args)
			return Invalid
		}
		ft := c.expr(a, nil)
		if ft.Kind != KFunc || ft.Func.Result == nil || !IsZodSchema(ft.Func.Result) {
			if ft.Kind != KInvalid {
				c.errorf(a.Pos, "GODE_TYPE_002", "z.lazy needs a function returning a schema, got %s", ft)
			}
			return Invalid
		}
		return ft.Func.Result
	}
	if out, ok := prim[method]; ok {
		c.zodArgs(e, method, 0)
		kind := method
		switch method {
		case "int":
			kind = "number"
		case "email", "url", "uuid", "guid", "ipv4":
			kind = "string"
		}
		return zodSchema(&ZodInfo{Kind: kind, Out: out})
	}
	switch method {
	case "date":
		c.zodArgs(e, method, 0)
		return zodSchema(&ZodInfo{Kind: "date", Out: DateT})
	case "preprocess":
		// z.preprocess(f, schema): schema reads what f gives.
		if len(e.Args) != 2 {
			c.errorf(e.Pos, "GODE_TYPE_002", "z.preprocess takes a function and a schema")
			c.args(e.Args)
			return Invalid
		}
		fn := &Type{Kind: KFunc, Func: &Func{Params: []*Type{Unknown}, Names: []string{"v"}}}
		ft := c.expr(e.Args[0], fn)
		if ft.Kind != KFunc || ft.Func.Result == nil || ft.Func.Result.Kind == KVoid || ft.Func.Async {
			if ft.Kind != KInvalid {
				c.errorf(e.Args[0].ExprPos(), "GODE_TYPE_002", "z.preprocess needs a function that returns the value to read")
			}
			return Invalid
		}
		s := c.zodSchemaArg(e.Args[1])
		if s == nil {
			return Invalid
		}
		return zodSchema(&ZodInfo{Kind: "pipe", Out: s.Zod.Out, In: Unknown, OptIn: s.Zod.OptIn, OptOut: s.Zod.OptOut})
	case "literal":
		if !c.zodArgs(e, method, 1, Unknown) {
			return Invalid
		}
		lit := c.literalConst(e.Args[0])
		if lit != e.Args[0] {
			// z.literal(TOKEN_TYPE): the literal the const holds.
			c.Info.ZodLiterals[e] = lit
		}
		switch a := lit.(type) {
		case *syntax.StringLit:
			return zodSchema(&ZodInfo{Kind: "literal", Out: KeysOf(a.Value)})
		case *syntax.NumberLit:
			return zodSchema(&ZodInfo{Kind: "literal", Out: NumLitOf(a.Text)})
		case *syntax.BoolLit:
			return zodSchema(&ZodInfo{Kind: "literal", Out: Bool})
		}
		c.errorf(e.Args[0].ExprPos(), "GODE_SUBSET_001", "z.literal needs a string, number or boolean written in place")
		return Invalid
	case "enum":
		if len(e.Args) < 1 || len(e.Args) > 2 {
			c.errorf(e.Pos, "GODE_TYPE_002", "z.enum takes its values and a message")
			return Invalid
		}
		lit, ok := e.Args[0].(*syntax.ArrayLit)
		if !ok {
			// z.enum(allowed), of strings the program has: a string
			// among them.
			t := c.expr(e.Args[0], nil)
			if u := NonNull(t); t.Kind != KInvalid && (u.Kind != KArray || u.Elem.Kind != KString || t.Kind == KNullable) {
				c.errorf(e.Args[0].ExprPos(), "GODE_TYPE_002", "z.enum needs an array of strings, got %s", t)
			}
			if len(e.Args) == 2 {
				c.zodMessage(e.Args[1], false)
			}
			if u := NonNull(t); u.Kind == KArray && u.Elem.Keys != nil {
				return zodSchema(&ZodInfo{Kind: "enum", Out: u.Elem})
			}
			return zodSchema(&ZodInfo{Kind: "enum", Out: String})
		}
		var keys []string
		for _, el := range lit.Elems {
			if s, ok := el.(*syntax.StringLit); ok {
				keys = append(keys, s.Value)
			} else {
				ok = false
			}
		}
		if !ok || len(keys) == 0 {
			c.errorf(e.Args[0].ExprPos(), "GODE_SUBSET_001", "z.enum needs its strings written in place, as z.enum([\"a\", \"b\"])")
			return Invalid
		}
		c.expr(e.Args[0], ArrayOf(String))
		if len(e.Args) == 2 {
			c.zodMessage(e.Args[1], false)
		}
		out := KeysOf(keys...)
		out.Enum = true
		return zodSchema(&ZodInfo{Kind: "enum", Out: out})
	case "array":
		if len(e.Args) < 1 || len(e.Args) > 2 {
			c.errorf(e.Pos, "GODE_TYPE_002", "z.array takes a schema and a message")
			return Invalid
		}
		el := c.zodSchemaArg(e.Args[0])
		if len(e.Args) == 2 {
			c.zodMessage(e.Args[1], false)
		}
		if el == nil {
			return Invalid
		}
		return zodSchema(&ZodInfo{Kind: "array", Out: ArrayOf(el.Zod.Out), In: ArrayOf(el.Zod.In)})
	case "record":
		// z.record(z.string(), value), or z.record(value) of zod 3: an
		// object of string keys.
		if len(e.Args) < 1 || len(e.Args) > 3 {
			c.errorf(e.Pos, "GODE_TYPE_002", "z.record takes a key schema, a value schema and a message")
			c.args(e.Args)
			return Invalid
		}
		first := c.zodSchemaArg(e.Args[0])
		value, rest := first, e.Args[1:]
		if len(e.Args) >= 2 {
			if t := c.expr(e.Args[1], nil); IsZodSchema(t) {
				value, rest = t, e.Args[2:]
				if first != nil && (first.Zod.Kind != "string" || first.Zod.Out.Keys != nil) {
					c.errorf(e.Args[0].ExprPos(), "GODE_SUBSET_001", "z.record needs string keys, as z.record(z.string(), value)")
					return Invalid
				}
			} else if t.Kind != KInvalid {
				c.zodMessage(e.Args[1], false)
			}
		}
		for _, a := range rest {
			c.zodMessage(a, false)
		}
		if first == nil || value == nil {
			return Invalid
		}
		in := value.Zod.In
		if in == nil {
			in = value.Zod.Out
		}
		return zodSchema(&ZodInfo{Kind: "record", Out: RecordOf(value.Zod.Out), In: RecordOf(in)})
	case "object", "strictObject", "looseObject":
		if len(e.Args) < 1 || len(e.Args) > 2 {
			c.errorf(e.Pos, "GODE_TYPE_002", "z.%s takes the properties and a message", method)
			return Invalid
		}
		if parts, dynamic, good := c.zodDynamicShape(e.Args[0]); dynamic {
			if len(e.Args) == 2 {
				c.zodMessage(e.Args[1], false)
			}
			if !good {
				return Invalid
			}
			if method != "object" {
				c.errorf(e.Pos, "GODE_SUBSET_001", "z.%s of keys known only as the program runs is not supported; use z.object", method)
				return Invalid
			}
			return dynamicObject(parts)
		}
		shape, ok := c.zodShape(e.Args[0])
		if len(e.Args) == 2 {
			c.zodMessage(e.Args[1], false)
		}
		if !ok {
			return Invalid
		}
		return zodObject(shape)
	case "union":
		if len(e.Args) < 1 || len(e.Args) > 2 {
			c.errorf(e.Pos, "GODE_TYPE_002", "z.union takes its schemas and a message")
			return Invalid
		}
		lit, ok := e.Args[0].(*syntax.ArrayLit)
		if !ok {
			c.errorf(e.Args[0].ExprPos(), "GODE_SUBSET_001", "z.union needs its schemas written in place, as z.union([a, b])")
			return Invalid
		}
		var opts []*Type
		for _, el := range lit.Elems {
			if s := c.zodSchemaArg(el); s != nil {
				opts = append(opts, s)
			}
		}
		if len(e.Args) == 2 {
			c.zodMessage(e.Args[1], false)
		}
		if len(opts) != len(lit.Elems) || len(opts) == 0 {
			return Invalid
		}
		return c.zodUnion(e.Pos, opts)
	case "discriminatedUnion":
		// z.discriminatedUnion("kind", [a, b]): a union of objects the
		// property kind, a literal in each, tells apart.
		if len(e.Args) < 2 || len(e.Args) > 3 {
			c.errorf(e.Pos, "GODE_TYPE_002", "z.discriminatedUnion takes the key, its schemas and a message")
			c.args(e.Args)
			return Invalid
		}
		key, ok := e.Args[0].(*syntax.StringLit)
		lit, isLit := e.Args[1].(*syntax.ArrayLit)
		if !ok || !isLit {
			c.errorf(e.Pos, "GODE_SUBSET_001", "z.discriminatedUnion needs its key and schemas written in place, as z.discriminatedUnion(\"kind\", [a, b])")
			c.args(e.Args)
			return Invalid
		}
		c.expr(e.Args[0], String)
		var opts []*Type
		for _, el := range lit.Elems {
			s := c.zodSchemaArg(el)
			if s == nil {
				continue
			}
			if !zodDiscriminated(s, key.Value) {
				c.errorf(el.ExprPos(), "GODE_TYPE_002", "each schema of z.discriminatedUnion is a z.object whose %q is a literal", key.Value)
				continue
			}
			opts = append(opts, s)
		}
		if len(e.Args) == 3 {
			c.zodMessage(e.Args[2], false)
		}
		if len(opts) != len(lit.Elems) || len(opts) == 0 {
			return Invalid
		}
		return c.zodUnion(e.Pos, opts)
	case "optional", "nullable", "nullish":
		if len(e.Args) != 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "z.%s takes a schema", method)
			return Invalid
		}
		s := c.zodSchemaArg(e.Args[0])
		if s == nil {
			return Invalid
		}
		return zodWrap(s, method)
	case "flattenError", "prettifyError":
		if len(e.Args) != 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "z.%s takes an error", method)
			return Invalid
		}
		t := c.expr(e.Args[0], nil)
		if t.Kind != KLib || t.Lib != LibZodError {
			if t.Kind != KInvalid {
				c.errorf(e.Args[0].ExprPos(), "GODE_TYPE_002", "z.%s needs a ZodError, got %s", method, t)
			}
			return Invalid
		}
		if method == "prettifyError" {
			return String
		}
		return c.zodFlat(t)
	}
	c.errorf(e.Pos, "GODE_SUBSET_001", "z.%s is not supported yet", method)
	c.args(e.Args)
	return Invalid
}

// zodRawShape reports z.ZodRawShape.
func (c *Checker) zodRawShape(te *syntax.TypeExpr) bool {
	if te == nil || te.Kind != syntax.TypeName || len(te.Args) > 0 {
		return false
	}
	if c.zodTypes[te.Name] == "ZodRawShape" {
		return true
	}
	root, ok := c.zodRoot(te.Name)
	return ok && root == "ZodRawShape"
}

// zodDynamicShape reads z.object({ ... }) of a [key]: schema property or
// a ...other.shape spread: nil, false when it has none.
func (c *Checker) zodDynamicShape(arg syntax.Expr) ([]ZodPart, bool, bool) {
	lit, ok := arg.(*syntax.ObjectLit)
	if !ok {
		return nil, false, false
	}
	dynamic := false
	for _, p := range lit.Props {
		if p.KeyExpr != nil || p.Spread && zodShapeRef(p.Value) != nil {
			dynamic = true
		}
	}
	if !dynamic {
		return nil, false, false
	}
	var parts []ZodPart
	good := true
	for _, p := range lit.Props {
		switch {
		case p.Spread:
			x := zodShapeRef(p.Value)
			if x == nil {
				c.errorf(p.Pos, "GODE_SUBSET_001", "a zod object spreads the shape of an object schema, as ...other.shape")
				c.expr(p.Value, nil)
				good = false
				continue
			}
			t := c.expr(x, nil)
			if !IsZodSchema(t) || t.Zod.Kind != "object" {
				if t.Kind != KInvalid {
					c.errorf(p.Pos, "GODE_TYPE_002", "...%s.shape spreads an object schema, not %s", describe(x), t)
				}
				good = false
				continue
			}
			c.Info.Types[p.Value] = t
			parts = append(parts, ZodPart{Spread: x})
		case p.KeyExpr != nil:
			c.want(p.KeyExpr, c.expr(p.KeyExpr, String), String)
			s := c.zodSchemaArg(p.Value)
			if s == nil {
				good = false
				continue
			}
			parts = append(parts, ZodPart{Key: p.KeyExpr, Field: &ZodField{Schema: s}})
		default:
			s := c.zodSchemaArg(p.Value)
			if s == nil {
				good = false
				continue
			}
			parts = append(parts, ZodPart{Field: &ZodField{Name: p.Key, Schema: s}})
		}
	}
	return parts, true, good
}

// zodShapeRef is other of other.shape.
func zodShapeRef(e syntax.Expr) syntax.Expr {
	if m, ok := e.(*syntax.MemberExpr); ok && m.Name == "shape" && !m.Optional {
		return m.X
	}
	return nil
}

// zodShape reads the properties of z.object({ ... }).
func (c *Checker) zodShape(arg syntax.Expr) ([]ZodField, bool) {
	lit, ok := arg.(*syntax.ObjectLit)
	if !ok {
		c.errorf(arg.ExprPos(), "GODE_SUBSET_001", "write the properties of a zod object in place, as z.object({ name: z.string() })")
		c.expr(arg, nil)
		return nil, false
	}
	var shape []ZodField
	ok = true
	for _, p := range lit.Props {
		if p.Spread || p.KeyExpr != nil {
			c.errorf(p.Pos, "GODE_SUBSET_001", "the properties of a zod object are written name: schema")
			ok = false
			continue
		}
		s := c.zodSchemaArg(p.Value)
		if s == nil {
			ok = false
			continue
		}
		shape = append(shape, ZodField{Name: p.Key, Schema: s})
	}
	return shape, ok
}

// zodObject is the schema of an object of those properties: its struct
// has the properties whose values may be left out as optional ones.
func zodObject(shape []ZodField) *Type {
	field := func(f ZodField, in bool) *Field {
		t, opt := f.Schema.Zod.Out, f.Schema.Zod.OptOut
		if in {
			t, opt = f.Schema.Zod.In, f.Schema.Zod.OptIn != ""
		}
		if opt && t.Kind == KNullable && t.Undef {
			t = t.Elem
		}
		return &Field{Name: f.Name, GoName: names.Exported(f.Name), Type: t, Optional: opt}
	}
	var out, in []*Field
	same := true
	for _, f := range shape {
		out = append(out, field(f, false))
		in = append(in, field(f, true))
		if f.Schema.Zod.In != f.Schema.Zod.Out || (f.Schema.Zod.OptIn != "") != f.Schema.Zod.OptOut {
			same = false
		}
	}
	info := &ZodInfo{Kind: "object", Shape: shape, Out: &Type{Kind: KStruct, Struct: &Struct{Fields: out}}}
	if !same {
		info.In = &Type{Kind: KStruct, Struct: &Struct{Fields: in}}
	}
	return zodSchema(info)
}

func zodWrap(s *Type, how string) *Type {
	z := s.Zod
	switch how {
	case "optional":
		optin := "optional"
		if z.OptIn == "defaulted" {
			optin = "defaulted"
		}
		return zodSchema(&ZodInfo{Kind: "optional", Out: UndefOf(z.Out), In: UndefOf(z.In), OptIn: optin, OptOut: true})
	case "nullable":
		return zodSchema(&ZodInfo{Kind: "nullable", Out: NullableOf(z.Out), In: NullableOf(z.In), OptIn: z.OptIn, OptOut: z.OptOut})
	}
	return zodWrap(zodWrap(s, "nullable"), "optional")
}

// zodUnion is the schema of one of opts.
// zodDiscriminated reports whether s is an object schema whose property
// key is a literal or an enum.
func zodDiscriminated(s *Type, key string) bool {
	if s.Zod.Kind != "object" {
		return false
	}
	for _, f := range s.Zod.Shape {
		if f.Name == key {
			out := f.Schema.Zod.Out
			return f.Schema.Zod.Kind == "literal" || f.Schema.Zod.Kind == "enum" || out.Kind == KString && out.Keys != nil
		}
	}
	return false
}

func (c *Checker) zodUnion(pos syntax.Pos, opts []*Type) *Type {
	outs := make([]*Type, len(opts))
	optin, optout := "", false
	for i, o := range opts {
		outs[i] = o.Zod.Out
		switch o.Zod.OptIn {
		case "defaulted":
			optin = "defaulted"
		case "optional":
			if optin == "" {
				optin = "optional"
			}
		}
		optout = optout || o.Zod.OptOut
	}
	out := c.zodUnionType(pos, outs)
	if out == nil {
		c.errorf(pos, "GODE_TYPE_001", "gode supports a zod union of strings, of primitives or of objects (and unions of them), not of %s", outs)
		return Invalid
	}
	return zodSchema(&ZodInfo{Kind: "union", Out: out, OptIn: optin, OptOut: optout})
}

func (c *Checker) zodUnionType(pos syntax.Pos, ts []*Type) *Type {
	if rest := slices.DeleteFunc(slices.Clone(ts), func(t *Type) bool { return t.Kind == KNull }); len(rest) < len(ts) && len(rest) > 0 {
		// z.union([z.string(), z.null(), z.undefined()]): string | null,
		// of the others.
		t := c.zodUnionType(pos, rest)
		if t == nil {
			return nil
		}
		return NullableOf(t)
	}
	same := true
	var keys []string
	allKeys := true
	structs := true
	for _, t := range ts {
		if !Identical(t, ts[0]) {
			same = false
		}
		if t.Kind == KString && t.Keys != nil {
			keys = append(keys, t.Keys...)
		} else {
			allKeys = false
		}
		if t.Kind != KStruct {
			structs = false
		}
	}
	switch {
	case same:
		return ts[0]
	case allKeys:
		return KeysOf(keys...)
	case structs:
		saved := c.unionName
		c.unionName = "ZodUnion"
		defer func() { c.unionName = saved }()
		return c.newUnion(pos, ts)
	}
	if flat := flatObjects(ts); flat != nil {
		// z.union([fixedApi, driverApi, localApi]) of object schemas and
		// unions of them: one union of their members, in order.
		saved := c.unionName
		c.unionName = "ZodUnion"
		defer func() { c.unionName = saved }()
		return c.newUnion(pos, flat)
	}
	if slices.ContainsFunc(ts, func(t *Type) bool { return t.Kind == KDate || t.Kind == KArray }) {
		// z.union([z.string(), z.date()]): string | Date;
		// z.union([z.literal("*"), z.array(z.string())]): string |
		// string[].
		if u := c.mixedUnion(pos, ts); u != nil {
			return u
		}
	}
	return primUnion(ts, false)
}

// flatObjects is the members of ts, object types and unions of them, in
// order and each once; nil when one is another type.
func flatObjects(ts []*Type) []*Type {
	var out []*Type
	add := func(m *Type) {
		if !slices.ContainsFunc(out, func(o *Type) bool { return o == m || o.Kind == KStruct && m.Kind == KStruct && o.Struct == m.Struct }) {
			out = append(out, m)
		}
	}
	for _, t := range ts {
		switch {
		case t.Kind == KStruct && t.Struct.Class == nil:
			add(t)
		case IsObjectUnion(t):
			for _, m := range t.Members {
				add(m)
			}
		default:
			return nil
		}
	}
	if len(out) < 2 {
		return nil
	}
	return out
}

// zodResult is the type safeParse gives: { success: true, data } or
// { success: false, error }.
func (c *Checker) zodResult(pos syntax.Pos, s *Type) *Type {
	z := c.zod()
	if t, ok := z.results[s]; ok {
		return t
	}
	errT := &Type{Kind: KLib, Lib: LibZodError, Zod: s.Zod}
	ok := &Type{Kind: KStruct, Struct: &Struct{Fields: []*Field{
		{Name: "success", GoName: "Success", Type: Bool, Literal: "true"},
		{Name: "data", GoName: "Data", Type: s.Zod.Out},
	}}}
	bad := &Type{Kind: KStruct, Struct: &Struct{Fields: []*Field{
		{Name: "success", GoName: "Success", Type: Bool, Literal: "false"},
		{Name: "error", GoName: "Error", Type: errT},
	}}}
	saved := c.unionName
	c.unionName = "SafeParse"
	t := c.newUnion(pos, []*Type{ok, bad})
	c.unionName = saved
	z.results[s] = t
	return t
}

// zodFlat is the type of flatten(): the messages of the form, and of each
// property, of an object schema's properties when the error is of one.
func (c *Checker) zodFlat(errT *Type) *Type {
	fields := &Type{Kind: KRecord, Elem: ArrayOf(String)}
	if errT.Zod != nil && errT.Zod.Kind == "object" {
		var fs []*Field
		for _, f := range errT.Zod.Shape {
			fs = append(fs, &Field{Name: f.Name, GoName: names.Exported(f.Name), Type: ArrayOf(String), Optional: true})
		}
		fields = &Type{Kind: KStruct, Struct: &Struct{Fields: fs}}
	}
	return &Type{Kind: KStruct, Struct: &Struct{Fields: []*Field{
		{Name: "formErrors", GoName: "FormErrors", Type: ArrayOf(String)},
		{Name: "fieldErrors", GoName: "FieldErrors", Type: fields},
	}}}
}

var zodChecks = map[string]map[string]int{
	// the methods of each kind, and the plain arguments before a message;
	// -1 takes none and no message.
	"string": {"min": 1, "max": 1, "length": 1, "nonempty": 0, "email": 0, "url": 0, "uuid": 0, "guid": 0, "ipv4": 0,
		"lowercase": 0, "uppercase": 0, "date": 0, "regex": 1, "includes": 1, "startsWith": 1, "endsWith": 1,
		"trim": -1, "toLowerCase": -1, "toUpperCase": -1},
	"number": {"min": 1, "max": 1, "gte": 1, "lte": 1, "gt": 1, "lt": 1, "int": 0, "positive": 0, "negative": 0,
		"nonnegative": 0, "nonpositive": 0, "finite": 0, "safe": 0, "multipleOf": 1, "step": 1},
	"array":  {"min": 1, "max": 1, "length": 1, "nonempty": 0},
	"object": {"strict": -1, "passthrough": -1, "strip": -1, "loose": -1},
}

// zodCtxCall checks ctx.addIssue({ code, message, path }) in a transform.
func (c *Checker) zodCtxCall(e *syntax.CallExpr, method string) *Type {
	if method != "addIssue" {
		c.errorf(e.Pos, "GODE_SUBSET_001", "ctx.%s is not supported; gode supports ctx.addIssue", method)
		c.args(e.Args)
		return Invalid
	}
	lit, ok := singleObjectArg(e)
	if !ok {
		c.errorf(e.Pos, "GODE_SUBSET_001", "write the issue in place, as ctx.addIssue({ code: z.ZodIssueCode.custom, message: \"...\" })")
		c.args(e.Args)
		return Invalid
	}
	for _, p := range lit.Props {
		switch {
		case p.Spread || p.KeyExpr != nil:
			c.errorf(p.Pos, "GODE_SUBSET_001", "write the issue's properties in place")
		case p.Key == "code" || p.Key == "message":
			c.want(p.Value, c.expr(p.Value, String), String)
		case p.Key == "path":
			want := ArrayOf(primUnion([]*Type{String, Number}, false))
			c.want(p.Value, c.expr(p.Value, want), want)
		case p.Key == "fatal":
			c.want(p.Value, c.expr(p.Value, Bool), Bool)
		default:
			c.errorf(p.Pos, "GODE_SUBSET_001", "issue property %q is not supported; gode reads code, message, path and fatal", p.Key)
		}
	}
	return Void
}

func singleObjectArg(e *syntax.CallExpr) (*syntax.ObjectLit, bool) {
	if len(e.Args) != 1 {
		return nil, false
	}
	lit, ok := e.Args[0].(*syntax.ObjectLit)
	return lit, ok
}

func (c *Checker) zodMethod(e *syntax.CallExpr, s *Type, method string) *Type {
	z := s.Zod
	if method == "datetime" && z.Kind == "string" {
		// datetime(), datetime({ offset: true, message }).
		if len(e.Args) > 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "datetime takes its options")
			c.args(e.Args)
			return s
		}
		if len(e.Args) == 1 {
			if lit, ok := e.Args[0].(*syntax.ObjectLit); ok {
				for _, p := range lit.Props {
					switch {
					case p.Key == "offset" && !p.Spread:
						if _, ok := p.Value.(*syntax.BoolLit); !ok {
							c.errorf(p.Value.ExprPos(), "GODE_SUBSET_001", "write offset as true or false")
						}
					case p.Key == "message" && !p.Spread:
						c.want(p.Value, c.expr(p.Value, String), String)
					default:
						c.errorf(p.Pos, "GODE_SUBSET_001", "datetime option %q is not supported; gode reads offset and message", p.Key)
					}
				}
			} else {
				c.want(e.Args[0], c.expr(e.Args[0], String), String)
			}
		}
		return s
	}
	if n, ok := zodChecks[z.Kind][method]; ok {
		if n < 0 {
			if len(e.Args) > 0 {
				c.errorf(e.Pos, "GODE_TYPE_002", "%s takes no arguments", method)
			}
			return s
		}
		kinds := []*Type{Number}
		switch method {
		case "regex":
			kinds = []*Type{RegExpT}
		case "includes", "startsWith", "endsWith":
			kinds = []*Type{String}
		}
		c.zodArgs(e, method, n, kinds...)
		return s
	}
	switch method {
	case "parse", "safeParse":
		if len(e.Args) != 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "%s takes the value to read", method)
			c.args(e.Args)
		} else {
			c.expr(e.Args[0], Unknown)
		}
		if method == "parse" {
			c.noteCall(e.Pos, zodParse)
			return z.Out
		}
		return c.zodResult(e.Pos, s)
	case "optional", "nullable", "nullish":
		if len(e.Args) > 0 {
			c.errorf(e.Pos, "GODE_TYPE_002", "%s takes no arguments", method)
		}
		return zodWrap(s, method)
	case "array":
		return zodSchema(&ZodInfo{Kind: "array", Out: ArrayOf(z.Out), In: ArrayOf(z.In)})
	case "or":
		if len(e.Args) != 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "or takes a schema")
			return Invalid
		}
		o := c.zodSchemaArg(e.Args[0])
		if o == nil {
			return Invalid
		}
		return c.zodUnion(e.Pos, []*Type{s, o})
	case "default":
		if len(e.Args) != 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "default takes the value")
			return Invalid
		}
		out := z.Out
		if out.Kind == KNullable && out.Undef {
			out = out.Elem
		}
		c.want(e.Args[0], c.expr(e.Args[0], out), out)
		return zodSchema(&ZodInfo{Kind: "default", Out: out, In: UndefOf(z.In), OptIn: "defaulted"})
	case "refine":
		if len(e.Args) < 1 || len(e.Args) > 2 {
			c.errorf(e.Pos, "GODE_TYPE_002", "refine takes a function and a message")
			c.args(e.Args)
			return s
		}
		fn := &Type{Kind: KFunc, Func: &Func{Params: []*Type{z.Out}, Names: []string{"v"}, Result: Bool}}
		c.want(e.Args[0], c.expr(e.Args[0], fn), fn)
		if len(e.Args) == 2 {
			c.zodMessage(e.Args[1], true)
		}
		cp := *z
		return zodSchema(&cp)
	case "superRefine":
		if len(e.Args) != 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "superRefine takes a function")
			c.args(e.Args)
			return s
		}
		fn := &Type{Kind: KFunc, Func: &Func{Params: []*Type{z.Out, LibType(LibZodCtx)}, Names: []string{"v", "ctx"}, Result: Void}}
		c.want(e.Args[0], c.expr(e.Args[0], fn), fn)
		cp := *z
		return zodSchema(&cp)
	case "transform":
		if len(e.Args) != 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "transform takes a function")
			c.args(e.Args)
			return Invalid
		}
		want := &Type{Kind: KFunc, Func: &Func{Params: []*Type{z.Out, LibType(LibZodCtx)}, Names: []string{"v", "ctx"}}}
		ft := c.expr(e.Args[0], want)
		if ft.Kind != KFunc || ft.Func.Result == nil || ft.Func.Result.Kind == KVoid {
			if ft.Kind != KInvalid {
				c.errorf(e.Args[0].ExprPos(), "GODE_TYPE_002", "transform needs a function that returns the new value")
			}
			return Invalid
		}
		if ft.Func.Async {
			c.errorf(e.Args[0].ExprPos(), "GODE_SUBSET_001", "async transforms are not supported")
		}
		return zodSchema(&ZodInfo{Kind: "pipe", Out: ft.Func.Result, In: z.In, OptIn: z.OptIn})
	case "pipe":
		if len(e.Args) != 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "pipe takes a schema")
			return Invalid
		}
		o := c.zodSchemaArg(e.Args[0])
		if o == nil {
			return Invalid
		}
		return zodSchema(&ZodInfo{Kind: "pipe", Out: o.Zod.Out, In: z.In, OptIn: z.OptIn, OptOut: o.Zod.OptOut})
	}
	if z.Kind == "object" {
		switch method {
		case "extend":
			if len(e.Args) != 1 {
				c.errorf(e.Pos, "GODE_TYPE_002", "extend takes the properties")
				return Invalid
			}
			add, ok := c.zodShape(e.Args[0])
			if !ok {
				return Invalid
			}
			shape := append([]ZodField(nil), z.Shape...)
			for _, f := range add {
				replaced := false
				for i := range shape {
					if shape[i].Name == f.Name {
						shape[i], replaced = f, true
					}
				}
				if !replaced {
					shape = append(shape, f)
				}
			}
			return zodObject(shape)
		case "pick", "omit", "partial":
			var keys []string
			if len(e.Args) > 1 || method != "partial" && len(e.Args) != 1 {
				c.errorf(e.Pos, "GODE_TYPE_002", "%s takes the properties, as { name: true }", method)
				return Invalid
			}
			if len(e.Args) == 1 {
				lit, ok := e.Args[0].(*syntax.ObjectLit)
				if !ok {
					c.errorf(e.Args[0].ExprPos(), "GODE_SUBSET_001", "write the properties in place, as { name: true }")
					return Invalid
				}
				for _, p := range lit.Props {
					if b, ok := p.Value.(*syntax.BoolLit); !ok || !b.Value || p.Key == "" {
						c.errorf(p.Pos, "GODE_SUBSET_001", "write the properties as name: true")
						return Invalid
					}
					if !zodHas(z.Shape, p.Key) {
						c.errorf(p.Pos, "GODE_TYPE_002", "the schema has no property %q", p.Key)
					}
					keys = append(keys, p.Key)
				}
			}
			var shape []ZodField
			for _, f := range z.Shape {
				in := len(keys) == 0 || zodContains(keys, f.Name)
				switch {
				case method == "pick" && in, method == "omit" && !in:
					shape = append(shape, f)
				case method == "partial":
					if in {
						f.Schema = zodWrap(f.Schema, "optional")
					}
					shape = append(shape, f)
				}
			}
			return zodObject(shape)
		}
	}
	c.errorf(e.Pos, "GODE_SUBSET_001", "%s() is not supported on a zod %s schema", method, z.Kind)
	c.args(e.Args)
	return Invalid
}

func zodHas(shape []ZodField, name string) bool {
	for _, f := range shape {
		if f.Name == name {
			return true
		}
	}
	return false
}

func zodContains(keys []string, k string) bool {
	for _, x := range keys {
		if x == k {
			return true
		}
	}
	return false
}

// typeQuery is typeof x in a type: the type of the variable. A module
// variable whose type is not known yet, as a schema read by a type
// declared before it, is typed then.
func (c *Checker) typeQuery(te *syntax.TypeExpr) *Type {
	if parts := strings.Split(te.Name, "."); len(parts) == 2 && len(te.Args) == 0 && c.classes[parts[0]] != nil && c.classes[parts[0]].Decl != nil {
		// typeof ZentraGcpPubSub.publishJsonMessage: the type of the
		// class's static member, as declared.
		if t := c.staticMemberType(te, c.classes[parts[0]].Decl, parts[1]); t != nil {
			return t
		}
	}
	if parts := strings.Split(te.Name, "."); len(parts) > 1 && len(te.Args) == 0 {
		// typeof session.user: the type of the property, of the
		// variable's type, as the program reads it (with undefined, of an
		// optional one).
		if sym := c.scope.lookup(parts[0]); sym != nil && sym.Type != nil && (sym.Kind == SymLocal || sym.Kind == SymModuleVar || sym.Kind == SymParam) {
			t := sym.Type
			for _, p := range parts[1:] {
				st := NonNull(t)
				if st.Kind != KStruct {
					t = nil
					break
				}
				f := ClassFieldOf(st.Struct, p)
				if f == nil {
					t = nil
					break
				}
				t = f.Type
				if f.Optional {
					t = NullableOf(t)
				}
			}
			if t != nil {
				return t
			}
		}
	}
	if strings.Contains(te.Name, ".") {
		c.errorf(te.Pos, "GODE_TYPE_001", "typeof is supported of a variable, not of %s", te.Name)
		return Invalid
	}
	if len(te.Args) > 0 {
		// typeof f<string>: the type of that instance of f.
		c.declareEarly(te.Name)
		tmpl := c.funcs[te.Name]
		if tmpl == nil || tmpl.progGeneric == nil {
			c.errorf(te.Pos, "GODE_TYPE_001", "typeof %s<...> needs a generic function of the program", te.Name)
			return Invalid
		}
		fd := tmpl.progGeneric.decl
		if len(te.Args) > len(fd.TypeParams) {
			c.errorf(te.Pos, "GODE_TYPE_002", "%s takes %d type argument(s)", fd.Name, len(fd.TypeParams))
			return Invalid
		}
		if c.inTemplate > 0 {
			// The signature of a generic function's template, which only
			// guides inference: no instance.
			return &Type{Kind: KFunc, Func: &Func{Result: Unknown}}
		}
		bind := map[string]*Type{}
		for name, t := range tmpl.progGeneric.outer {
			bind[name] = t
		}
		for i, a := range te.Args {
			bind[fd.TypeParams[i].Name] = c.resolveType(a)
		}
		for _, tp := range fd.TypeParams[len(te.Args):] {
			if tp.Default == nil {
				c.errorf(te.Pos, "GODE_TYPE_001", "typeof %s needs %d type argument(s)", fd.Name, len(fd.TypeParams))
				return Invalid
			}
			c.withTypeArgs(bind, func() { bind[tp.Name] = c.resolveType(tp.Default) })
		}
		inst := c.progInstance(te.Pos, tmpl, bind)
		if inst == nil {
			return Invalid
		}
		fn := *inst.Type
		fn.Result = c.funcResult(inst)
		return &Type{Kind: KFunc, Func: &fn}
	}
	if sym := c.scope.lookup(te.Name); sym != nil && sym.Type != nil {
		return sym.Type
	}
	if c.declareEarly(te.Name) {
		// typeof f, of a function declared further on.
		if sym := c.module.syms[te.Name]; sym != nil && sym.Type != nil {
			return sym.Type
		}
	}
	top := c.topVars[te.Name]
	if top == nil && te.Name == "globalThis" {
		// typeof globalThis & { [KEY]?: Registry }: the process's object,
		// of no properties the program reads but those it adds.
		return &Type{Kind: KStruct, Struct: &Struct{}}
	}
	if top == nil || top.stmt.Value == nil {
		c.errorf(te.Pos, "GODE_BIND_002", "typeof %s: no variable %s", te.Name, te.Name)
		return Invalid
	}
	if a, ok := top.stmt.Value.(*syntax.AssertExpr); ok && a.Op == "const" {
		// typeof kinds, of const kinds = ["page", "widget"] as const: an
		// array of those strings.
		if arr, ok := a.X.(*syntax.ArrayLit); ok && len(arr.Elems) > 0 {
			var keys []string
			for _, x := range arr.Elems {
				lit, ok := x.(*syntax.StringLit)
				if !ok {
					keys = nil
					break
				}
				keys = append(keys, lit.Value)
			}
			if keys != nil {
				// The program's own values: a string passes as one, as
				// the array's elements are typed (assert.go).
				k := KeysOf(keys...)
				k.Enum = true
				return ArrayOf(k)
			}
		}
	}
	if !c.isZodExpr(top.stmt.Value) {
		if sym := c.module.syms[te.Name]; sym != nil && sym.Type != nil {
			return sym.Type
		}
		if top.stmt.Type != nil {
			// typeof VERSION, of const VERSION: number = 3: its type.
			saved := c.path
			c.path = top.path
			t := c.resolveType(top.stmt.Type)
			c.path = saved
			return t
		}
		if t := c.literalType(top.stmt.Value); t != nil {
			return t
		}
		if top.stmt.Const && !top.done && !top.busy && pureLiteral(top.stmt.Value, 0) {
			// typeof subjectTypes, of const subjectTypes = { employee:
			// "employee" } as const: declared now, as it reads nothing.
			top.busy = true
			savedPath, savedScope, savedFn := c.path, c.scope, c.fn
			c.path, c.scope, c.fn = top.path, c.module, nil
			c.moduleVar(top.stmt)
			c.path, c.scope, c.fn = savedPath, savedScope, savedFn
			top.busy, top.done = false, true
			if sym := c.module.syms[te.Name]; sym != nil && sym.Type != nil {
				return sym.Type
			}
		}
		if top.stmt.Const && !top.done && !top.busy && c.fn == nil {
			// type R = Parameters<typeof originalPost>[0], of const
			// originalPost = auth.handlers.POST: its file's variables up
			// to it declared now, in order, as a function that reads them
			// early does.
			c.varsFirst(&syntax.Ident{Pos: te.Pos, Name: te.Name}, map[*syntax.VarStmt]bool{}, true)
			if sym := c.module.syms[te.Name]; sym != nil && sym.Type != nil {
				return sym.Type
			}
		}
		c.errorf(te.Pos, "GODE_TYPE_001", "typeof is supported of a zod schema declared at the top level, or of a variable in scope; give %s a type", te.Name)
		return Invalid
	}
	if !c.declareSchema(top, te.Pos) {
		return Invalid
	}
	if sym := c.module.syms[te.Name]; sym != nil && sym.Type != nil {
		return sym.Type
	}
	return Invalid
}

// declarePureConst declares now the module's const name of literals
// only, as const TOKEN_TYPE = "mobile" as const, which a schema or a
// function read before the module's variables are reads: it reads
// nothing, so its place among them changes nothing. False if name is
// not one.
func (c *Checker) declarePureConst(name string) bool {
	top := c.topVars[name]
	if top == nil || c.module.syms[name] != nil || !top.stmt.Const || top.done || top.busy || top.stmt.Value == nil || !pureLiteral(top.stmt.Value, 0) {
		return false
	}
	for s := c.scope; s != nil && s != c.module; s = s.parent {
		if s.later[name] {
			return false // a local of the same name, declared later
		}
	}
	top.busy = true
	savedPath, savedScope, savedFn := c.path, c.scope, c.fn
	c.path, c.scope, c.fn = top.path, c.module, nil
	c.moduleVar(top.stmt)
	c.path, c.scope, c.fn = savedPath, savedScope, savedFn
	top.busy, top.done = false, true
	return c.module.syms[name] != nil
}

// declareOnDemand declares now the module's function or variable name,
// read by a function body checked before the module's declarations, as
// ReturnType<typeof createInbox<Sql>> in a class's field infers
// createInbox's result from its body, which reads const SETTLED = new
// Set([...]) and passes toError. False if it is neither, or the module's
// variables are being declared in order already.
func (c *Checker) declareOnDemand(name string) bool {
	if c.declsOrdered {
		return false
	}
	for s := c.scope; s != nil && s != c.module; s = s.parent {
		if s.later[name] {
			return false // a local of the same name, declared later
		}
	}
	if _, ok := c.topFuncs[name]; ok {
		return c.declareEarly(name) && c.module.syms[name] != nil
	}
	top := c.topVars[name]
	if top == nil || c.module.syms[name] != nil || top.done || top.busy || top.stmt.Value == nil {
		return false
	}
	top.busy = true
	savedPath, savedScope, savedFn := c.path, c.scope, c.fn
	c.path, c.scope, c.fn = top.path, c.module, nil
	c.moduleVar(top.stmt)
	c.path, c.scope, c.fn = savedPath, savedScope, savedFn
	top.busy, top.done = false, true
	return c.module.syms[name] != nil
}

// lookupDeclaring is the symbol name names here, declared on demand if it
// is a module's function or variable not declared yet.
func (c *Checker) lookupDeclaring(name string) *Symbol {
	if sym := c.scope.lookup(name); sym != nil {
		return sym
	}
	if c.declareOnDemand(name) {
		return c.scope.lookup(name)
	}
	return nil
}

// literalConst is the literal a module const of one holds, as
// z.literal(TOKEN_TYPE) of const TOKEN_TYPE = "mobile" as const reads it;
// e itself if it is not one.
func (c *Checker) literalConst(e syntax.Expr) syntax.Expr {
	id, ok := e.(*syntax.Ident)
	if !ok || c.scope.lookup(id.Name) != c.module.syms[id.Name] {
		return e
	}
	top := c.topVars[id.Name]
	if top == nil || !top.stmt.Const || top.stmt.Value == nil {
		return e
	}
	v := top.stmt.Value
	if a, ok := v.(*syntax.AssertExpr); ok && a.Op == "const" {
		v = a.X
	}
	switch v.(type) {
	case *syntax.StringLit, *syntax.NumberLit, *syntax.BoolLit:
		return v
	}
	return e
}

// pureLiteral reports whether e is made of literals only: strings,
// numbers, booleans, null, and arrays and objects of them, as const or
// not.
func pureLiteral(e syntax.Expr, depth int) bool {
	if depth > 8 {
		return false
	}
	switch x := e.(type) {
	case *syntax.StringLit, *syntax.NumberLit, *syntax.BoolLit, *syntax.NullLit:
		return true
	case *syntax.UnaryExpr:
		_, num := x.X.(*syntax.NumberLit)
		return x.Op == "-" && num
	case *syntax.AssertExpr:
		return x.Op == "const" && pureLiteral(x.X, depth+1)
	case *syntax.ArrayLit:
		for _, el := range x.Elems {
			if !pureLiteral(el, depth+1) {
				return false
			}
		}
		return true
	case *syntax.ObjectLit:
		for _, p := range x.Props {
			if p.Spread || p.KeyExpr != nil || !pureLiteral(p.Value, depth+1) {
				return false
			}
		}
		return true
	}
	return false
}

// declareSchema declares a top-level schema before the other module
// variables, and first the schemas it reads.
func (c *Checker) declareSchema(top *topVar, pos syntax.Pos) bool {
	if top.done {
		return true
	}
	if top.busy {
		c.errorf(pos, "GODE_TYPE_001", "the schema %s refers to itself", top.stmt.Name)
		return false
	}
	top.busy = true
	defer func() { top.busy = false }()
	ok := true
	zodIdents(top.stmt.Value, func(name string) {
		dep := c.topVars[name]
		if dep == nil {
			// function optionalText(max: number) { return z.string()... }
			c.declareEarly(name)
			return
		}
		if dep == top || dep.stmt.Value == nil {
			return
		}
		if c.isZodExpr(dep.stmt.Value) {
			ok = c.declareSchema(dep, pos) && ok
			return
		}
		if a, isArrow := dep.stmt.Value.(*syntax.ArrowFunc); isArrow && dep.stmt.Const && a.Expr != nil && c.isZodExpr(a.Expr) {
			// const requiredText = (max: number) => z.string().max(max):
			// a function of a schema, declared with what it reads.
			ok = c.declareSchema(dep, pos) && ok
			return
		}
		ok = c.declareSchemaObject(dep, pos) && ok
	})
	savedPath, savedScope, savedFn := c.path, c.scope, c.fn
	c.path, c.scope, c.fn = top.path, c.module, nil
	c.moduleVar(top.stmt)
	c.path, c.scope, c.fn = savedPath, savedScope, savedFn
	top.done = true
	return ok
}

// declareSchemaObject declares a const of an object of names a schema
// reads, as zp of zp.requiredText, export const zp = { requiredText, id }
// as const: first the schemas it holds. A const of anything else is left
// for the module's variables.
func (c *Checker) declareSchemaObject(dep *topVar, pos syntax.Pos) bool {
	if dep.done || dep.busy || !dep.stmt.Const {
		return true
	}
	value := dep.stmt.Value
	if a, ok := value.(*syntax.AssertExpr); ok && a.Op == "const" {
		value = a.X
	}
	obj, isObj := value.(*syntax.ObjectLit)
	if !isObj {
		return true
	}
	// Of schemas and functions only: anything else is the module's
	// variables', read in their order.
	for _, p := range obj.Props {
		id, isIdent := p.Value.(*syntax.Ident)
		if !isIdent || p.Spread {
			return true
		}
		if c.module.syms[id.Name] != nil {
			continue
		}
		if _, fn := c.topFuncs[id.Name]; fn {
			continue
		}
		if d := c.topVars[id.Name]; d == nil || d.stmt.Value == nil || !c.isZodExpr(d.stmt.Value) {
			return true
		}
	}
	ok := true
	dep.busy = true
	for _, p := range obj.Props {
		name := p.Value.(*syntax.Ident).Name
		if d := c.topVars[name]; d != nil && d != dep && d.stmt.Value != nil && c.isZodExpr(d.stmt.Value) {
			ok = c.declareSchema(d, pos) && ok
		} else {
			c.declareEarly(name)
		}
	}
	dep.busy = false
	savedPath, savedScope, savedFn := c.path, c.scope, c.fn
	c.path, c.scope, c.fn = dep.path, c.module, nil
	c.moduleVar(dep.stmt)
	c.path, c.scope, c.fn = savedPath, savedScope, savedFn
	dep.done = true
	return ok
}

// objectProp is the value of property name of an object literal (also
// as const), or nil.
func objectProp(e syntax.Expr, name string) syntax.Expr {
	if a, ok := e.(*syntax.AssertExpr); ok && a.Op == "const" {
		e = a.X
	}
	obj, ok := e.(*syntax.ObjectLit)
	if !ok {
		return nil
	}
	for _, p := range obj.Props {
		if !p.Spread && p.Key == name {
			return p.Value
		}
	}
	return nil
}

// zodIdents calls f with the names a schema's expression reads, those
// of the callbacks it takes included: refine((v) => { ... isPrivate(v)
// ... }) reads isPrivate, declared before the schema is.
func zodIdents(e syntax.Expr, f func(string)) {
	syntax.Walk(e, func(n any) bool {
		if id, ok := n.(*syntax.Ident); ok {
			f(id.Name)
		}
		return true
	})
}

// isZodExpr reports whether e is a chain of calls on z, also on another
// schema of the module (const name = zp.requiredText, of an object of
// schemas, or const name = other).
func (c *Checker) isZodExpr(e syntax.Expr) bool {
	return c.isZodExprDepth(e, 0)
}

func (c *Checker) isZodExprDepth(e syntax.Expr, depth int) bool {
	if depth > 8 {
		return false
	}
	for {
		switch f := e.(type) {
		case *syntax.Ident:
			sym := c.module.syms[f.Name]
			if sym == nil {
				if top := c.topVars[f.Name]; top != nil && top.stmt.Const && top.stmt.Value != nil {
					return c.isZodExprDepth(top.stmt.Value, depth+1)
				}
			}
			if sym != nil && IsZodSchema(sym.Type) {
				// A schema declared already, as an alias of another.
				return true
			}
			return sym != nil && sym.Kind == SymLib && sym.Type.Lib == LibZod
		case *syntax.MemberExpr:
			if id, ok := f.X.(*syntax.Ident); ok && c.module.syms[id.Name] != nil {
				// zp.requiredText, of zp declared already: its property's
				// type.
				if t := NonNull(c.module.syms[id.Name].Type); t != nil && t.Kind == KStruct {
					for _, fld := range t.Struct.Fields {
						if fld.Name == f.Name {
							return IsZodSchema(fld.Type)
						}
					}
				}
			}
			if id, ok := f.X.(*syntax.Ident); ok && c.module.syms[id.Name] == nil {
				// zp.requiredText, of a const object of schemas.
				if top := c.topVars[id.Name]; top != nil && top.stmt.Const {
					if prop := objectProp(top.stmt.Value, f.Name); prop != nil {
						return c.isZodExprDepth(prop, depth+1)
					}
				}
			}
			e = f.X
		case *syntax.CallExpr:
			e = f.Fn
		case *syntax.AssertExpr:
			// z.union(...).refine(...) as unknown as ZodType<string>.
			e = f.X
		default:
			return false
		}
	}
}

// zodRoot reports whether a type name is one of z, as z.infer.
func (c *Checker) zodRoot(name string) (string, bool) {
	i := strings.IndexByte(name, '.')
	if i <= 0 {
		return "", false
	}
	sym := c.scope.lookup(name[:i])
	if sym == nil || sym.Kind != SymLib || sym.Type.Lib != LibZod {
		return "", false
	}
	return name[i+1:], true
}

// zodQualified reports whether name is z.Name of zod's z, Name one of
// names.
func (c *Checker) zodQualified(name string, names ...string) bool {
	root, ok := c.zodRoot(name)
	return ok && slices.Contains(names, root)
}

// ZodLiteral is the value of z.literal(x) as Go writes it.
func ZodLiteral(e syntax.Expr) string {
	switch a := e.(type) {
	case *syntax.StringLit:
		return strconv.Quote(a.Value)
	case *syntax.NumberLit:
		return "float64(" + strconv.FormatFloat(a.Value, 'g', -1, 64) + ")"
	case *syntax.BoolLit:
		return strconv.FormatBool(a.Value)
	}
	return "nil"
}

// staticMemberType is the declared type of the static member name of the
// class cd, as typeof Class.member reads it: a method's signature, or a
// field's annotation; nil if it has none.
func (c *Checker) staticMemberType(te *syntax.TypeExpr, cd *syntax.ClassDecl, name string) *Type {
	for _, m := range cd.Methods {
		if !m.Static || m.Name != name || m.Kind != "method" || len(m.TypeParams) > 0 {
			continue
		}
		if m.Result == nil {
			c.errorf(te.Pos, "GODE_TYPE_001", "typeof %s needs the method's return type annotation", te.Name)
			return Invalid
		}
		return c.resolveType(&syntax.TypeExpr{Pos: te.Pos, Kind: syntax.TypeFunc, Params: m.Params, Result: m.Result})
	}
	for _, f := range cd.Fields {
		if f.Static && f.Name == name && f.Type != nil {
			return c.resolveType(f.Type)
		}
	}
	return nil
}
