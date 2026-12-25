package gen

import (
	_ "embed"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// The runtime of Prisma clients, copied into the program without its
// package clause and imports: its names start with godeP.
//
//go:embed prismart/prismart.go
var prismaRuntime string

// PrismaGoModule is the PostgreSQL driver of the runtime.
const (
	PrismaGoModule  = "github.com/lib/pq"
	PrismaGoVersion = "v1.10.9"
)

func init() {
	src := prismaRuntime
	var imports []string
	if i := strings.Index(src, "import ("); i >= 0 {
		j := strings.Index(src[i:], ")")
		for _, l := range strings.Split(src[i+len("import ("):i+j], "\n") {
			if l = strings.TrimSpace(l); l != "" {
				imports = append(imports, strings.Trim(l, `"`))
			}
		}
		src = src[i+j+1:]
	}
	// A query's JSON is read as JSON.parse reads it into T: Dates from
	// their text, classes (Decimal) from their fields.
	const decode = "func godePDecode[T any](data []byte) (T, error) {\n\tvar v T\n\terr := json.Unmarshal(data, &v)\n\treturn v, err\n}"
	if !strings.Contains(src, decode) {
		panic("gode: the Prisma runtime's godePDecode changed")
	}
	src = strings.Replace(src, decode, "func godePDecode[T any](data []byte) (T, error) {\n\treturn godeJSONParse[T](string(data))\n}", 1)
	// A query lets go of the program's lock while it waits on the
	// database, as an await does.
	const yield = "func godePYield(ctx context.Context) func() {\n\treturn func() {}\n}"
	if !strings.Contains(src, yield) {
		panic("gode: the Prisma runtime's godePYield changed")
	}
	src = strings.Replace(src, yield, "func godePYield(ctx context.Context) func() {\n\treturn godeYield(ctx)\n}", 1)
	helperDefs["godePrisma"] = helperDef{imports: imports, deps: []string{"godeJSONParse", "godeJSON", "godeYield"}, code: src}
	helperDefs["godePrismaHook"] = helperDef{imports: []string{"reflect", "strings"}, deps: []string{"godeGetProp", "godeJSONParse", "godeRecord"}, code: `
// godePHook is the query extension of $extends(ext), ext.query.$allModels.
// $allOperations, as a function of type F, nil when ext has none: it is
// called with F's params, read as the extension's, property by property.
func godePHook[F any](ext any) F {
	var zero F
	fv := reflect.ValueOf(godeGetProp(godeGetProp(godeGetProp(ext, "query"), "$allModels"), "$allOperations"))
	ft := reflect.TypeOf(zero)
	if !fv.IsValid() || fv.Kind() != reflect.Func || fv.IsNil() || ft == nil || fv.Type().NumIn() != 1 || ft.NumIn() != 1 {
		return zero
	}
	in := fv.Type().In(0)
	return reflect.MakeFunc(ft, func(args []reflect.Value) []reflect.Value {
		arg := godePAs(args[0], in)
		res := fv.Call([]reflect.Value{arg})
		out := make([]reflect.Value, ft.NumOut())
		for j := range out {
			out[j] = reflect.New(ft.Out(j)).Elem()
			if j < len(res) && res[j].IsValid() && res[j].Type().AssignableTo(ft.Out(j)) {
				out[j].Set(res[j])
			}
		}
		return out
	}).Interface().(F)
}

// godePAs is the object v as the object type t, the properties t names
// that v has, by their keys.
func godePAs(v reflect.Value, t reflect.Type) reflect.Value {
	if v.Type().AssignableTo(t) {
		return v
	}
	if v.Kind() != reflect.Pointer || t.Kind() != reflect.Pointer || v.Elem().Kind() != reflect.Struct || t.Elem().Kind() != reflect.Struct {
		return reflect.Zero(t)
	}
	src, out := v.Elem(), reflect.New(t.Elem())
	keys := map[string]reflect.Value{}
	for i := 0; i < src.NumField(); i++ {
		if f := src.Type().Field(i); f.IsExported() {
			keys[godePFieldKey(f)] = src.Field(i)
		}
	}
	dst := out.Elem()
	for i := 0; i < dst.NumField(); i++ {
		f := dst.Type().Field(i)
		if sv, ok := keys[godePFieldKey(f)]; ok && f.IsExported() && sv.Type().AssignableTo(f.Type) {
			dst.Field(i).Set(sv)
		}
	}
	return out
}

func godePFieldKey(f reflect.StructField) string {
	if key := f.Tag.Get("godekey"); key != "" {
		return key
	}
	if key, _, _ := strings.Cut(f.Tag.Get("json"), ","); key != "" && key != "-" {
		return key
	}
	return f.Name
}

// godePArgs is the JSON of a query's arguments as a Record, as an
// extension reads and changes them.
func godePArgs(args string) *godeRecord[any] {
	if r, err := godeJSONParse[*godeRecord[any]](args); err == nil && r != nil {
		return r
	}
	return godeRecordFrom[any](nil, nil)
}
`}
}

// prismaCall is the Go of a call of a runtime function of a Prisma client.
func (g *gen) prismaCall(e *syntax.CallExpr, name string) string {
	g.helper("godePrisma")
	arg := func(i int) string { return g.expr(e.Args[i]) }
	json := func(i int) string { return "godeJSON(" + g.convert(arg(i), g.typeOf(e.Args[i]), check.Unknown) + ")" }
	throws := func(call string, result *check.Type) string {
		return g.checkErr(call, &check.Func{Result: result, Throws: true})
	}
	switch name {
	case "__godePrismaOpen":
		return "godePrismaOpen(" + arg(0) + ", " + arg(1) + ")"
	case "__godePrismaQuery":
		t := g.typeOf(e)
		return throws("godePrismaQuery["+g.goType(t)+"](ctx, "+arg(0)+", "+arg(1)+", "+arg(2)+", "+json(3)+")", t)
	case "__godePrismaRaw":
		t := g.typeOf(e)
		return throws("godePrismaRaw["+g.goType(t)+"](ctx, "+arg(0)+", "+arg(1)+", "+json(2)+", "+arg(3)+")", t)
	case "__godePrismaBegin":
		return throws("godePrismaBegin(ctx, "+arg(0)+", "+json(1)+")", check.Number)
	case "__godePrismaEnd":
		return throws("godePrismaEnd(ctx, "+arg(0)+", "+arg(1)+")", check.Void)
	case "__godePrismaHook":
		g.helper("godePrismaHook")
		return "godePHook[" + g.goType(check.NonNull(g.typeOf(e))) + "](" + g.convert(arg(0), g.typeOf(e.Args[0]), check.Unknown) + ")"
	case "__godePrismaAs":
		t := g.typeOf(e)
		return throws("godePDecode["+g.goType(t)+"]([]byte("+json(0)+"))", t)
	case "__godePrismaArgs":
		g.helper("godePrismaHook")
		return "godePArgs(" + json(0) + ")"
	}
	return "nil"
}
