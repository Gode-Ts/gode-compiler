package syntax

import (
	"os"
	"strings"
	"testing"
)

func TestParseCoversTheSubset(t *testing.T) {
	src, err := os.ReadFile(os.Getenv("SYNTAX_SAMPLE"))
	if err != nil {
		t.Skip("set SYNTAX_SAMPLE to a file to parse")
	}
	file, diags := Parse("sample.ts", src)
	for _, d := range diags {
		t.Log(d.Start.Line, d.Start.Column, d.Code, d.Message)
	}
	if file == nil {
		t.Fatal("no file")
	}
	t.Logf("imports=%d types=%d funcs=%d stmts=%d default=%s", len(file.Imports), len(file.Types), len(file.Funcs), len(file.Stmts), file.DefaultExport)
}

func TestParseReportsUnsupportedAtPosition(t *testing.T) {
	src := "// header\nexport class User extends mix() {}\nconst x = `a${1}b`\n"
	file, diags := Parse("in.ts", []byte(src))
	if file == nil || len(diags) != 1 {
		t.Fatalf("expected one diagnostic, got %v", diags)
	}
	if d := diags[0]; d.Start.Line != 2 || d.Start.Column != 27 || !strings.Contains(d.Message, "unsupported base class") {
		t.Fatalf("unexpected diagnostic: %+v", d)
	}
	tpl := file.Stmts[0].(*VarStmt).Value.(*TemplateLit)
	if len(tpl.Parts) != 2 || tpl.Parts[0] != "a" || tpl.Parts[1] != "b" || len(tpl.Exprs) != 1 {
		t.Fatalf("unexpected template: %+v", tpl)
	}
}

func TestParseCooksEscapes(t *testing.T) {
	file, diags := Parse("in.ts", []byte(`const s = "a\né\x41\\"`))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	if got := file.Stmts[0].(*VarStmt).Value.(*StringLit).Value; got != "a\né"+"A\\" {
		t.Fatalf("got %q", got)
	}
}

func TestParseSyntaxErrorHasPosition(t *testing.T) {
	_, diags := Parse("in.ts", []byte("const a = 1\nconst b = (\n"))
	if len(diags) != 1 || diags[0].Code != "GODE_PARSE_001" || diags[0].Start.Line < 2 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
}

// TestParseNonEmptyTuples: [string, ...string[]] is an array of strings;
// [unknown, ...unknown[]] stays a tuple, which libraries write for the
// overload that takes tuples (lodash's map), so an array does not pick it.
func TestParseNonEmptyTuples(t *testing.T) {
	file, diags := Parse("in.ts", []byte("type Words = [string, ...string[]]\ntype Some = [unknown, ...unknown[]]\ntype Pair = [string, number]\n"))
	if file == nil {
		t.Fatal(diags)
	}
	want := map[string]TypeKind{"Words": TypeArray, "Some": TypeTuple, "Pair": TypeTuple}
	for _, td := range file.Types {
		if got := td.Type.Kind; got != want[td.Name] {
			t.Errorf("%s: kind %v, want %v", td.Name, got, want[td.Name])
		}
	}
	if len(file.Types) != 3 {
		t.Fatalf("got %d types", len(file.Types))
	}
}

func TestParseDecorators(t *testing.T) {
	file, diags := Parse("in.ts", []byte("@A({ id: \"x\" })\n@B\nexport class C {}\n@D class E {}\ntype P = new (...args: unknown[]) => C\ntype Q = abstract new () => object\n"))
	if diags.HasErrors() {
		t.Fatal(diags.String())
	}
	if n := len(file.Classes[0].Decorators); n != 2 {
		t.Fatalf("export class C: %d decorators, want 2", n)
	}
	if call, ok := file.Classes[0].Decorators[0].(*CallExpr); !ok || call.Fn.(*Ident).Name != "A" {
		t.Fatalf("first decorator: %#v", file.Classes[0].Decorators[0])
	}
	if n := len(file.Classes[1].Decorators); n != 1 {
		t.Fatalf("class E: %d decorators, want 1", n)
	}
	if p, q := file.Types[0].Type, file.Types[1].Type; p.Kind != TypeCtor || p.Name != "" || q.Kind != TypeCtor || q.Name != "abstract" {
		t.Fatalf("constructor types: %#v %#v", p, q)
	}
	for src, want := range map[string]string{
		"class C {\n  constructor(@F x: number) {}\n}\n": "in.ts:2:15 GODE_SUBSET_001 error: unsupported decorator of a parameter",
	} {
		_, diags := Parse("in.ts", []byte(src))
		if !strings.Contains(diags.String(), want) {
			t.Errorf("%s: got\n%s\nwant %s", src, diags.String(), want)
		}
	}
}

// TestParseImportType: import("./types").X is X, as a program's files
// share their names; one of a package, import("pkg").X<T>, is X, which an
// import of the file names.
func TestParseImportType(t *testing.T) {
	f, diags := Parse("in.ts", []byte("export function isX(v: unknown): v is import(\"./types\").X {\n  return v !== null\n}\n"))
	if diags.HasErrors() {
		t.Fatal(diags.String())
	}
	if got := f.Funcs[0].Result; got == nil || got.Name != "X" && (got.Elem == nil || got.Elem.Name != "X") {
		t.Errorf("result type = %+v, want X", got)
	}
	f, diags = Parse("in.ts", []byte("let v: import(\"pkg\").Box<\n  string\n>\n"))
	if diags.HasErrors() {
		t.Fatal(diags.String())
	}
	found := false
	for _, imp := range f.Imports {
		found = found || imp.Source == "pkg" && len(imp.Names) == 1 && imp.Names[0] == "Box"
	}
	if !found {
		t.Errorf("imports = %+v, want Box of pkg", f.Imports)
	}
	if v, ok := f.Stmts[0].(*VarStmt); !ok || v.Type == nil || v.Type.Name != "Box" || len(v.Type.Args) != 1 || v.Pos.Line != 1 {
		t.Errorf("v = %+v, want Box<string> at line 1", f.Stmts[0])
	}
}
