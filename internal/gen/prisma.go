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
	helperDefs["godePrisma"] = helperDef{imports: imports, deps: []string{"godeJSONParse", "godeJSON"}, code: src}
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
		return throws("godePrismaEnd("+arg(0)+", "+arg(1)+")", check.Void)
	}
	return "nil"
}
