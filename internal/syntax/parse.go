package syntax

import (
	"fmt"
	"math/big"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_typescript "github.com/tree-sitter/tree-sitter-typescript/bindings/go"

	"github.com/Gode-Ts/gode-compiler/internal/diagnostics"
)

var (
	tsLanguage  = tree_sitter.NewLanguage(tree_sitter_typescript.LanguageTypescript())
	tsxLanguage = tree_sitter.NewLanguage(tree_sitter_typescript.LanguageTSX())
)

// Parse parses one TypeScript file. Constructs outside the supported subset
// are reported as diagnostics at their position; parsing continues so one run
// reports every problem in the file.
func Parse(path string, src []byte) (*File, diagnostics.List) {
	src = rewriteImportTypes(src)
	p := tree_sitter.NewParser()
	defer p.Close()
	lang := tsLanguage
	if strings.HasSuffix(path, ".tsx") {
		lang = tsxLanguage
	}
	if err := p.SetLanguage(lang); err != nil {
		return nil, diagnostics.List{diagnostics.Errorf(path, diagnostics.Position{Line: 1, Column: 1}, "GODE_PARSE_001", "failed to load TypeScript grammar: %v", err)}
	}
	tree := p.Parse(src, nil)
	if tree == nil {
		return nil, diagnostics.List{diagnostics.Errorf(path, diagnostics.Position{Line: 1, Column: 1}, "GODE_PARSE_001", "invalid TypeScript syntax")}
	}
	c := &converter{path: path, src: src}
	if tree.RootNode().HasError() || misreadTags(tree.RootNode(), src) {
		// tree-sitter does not read the type arguments of a tagged
		// template, as sql<Row[]>`...`: read without them, and give them
		// to the template.
		if clean, args := tagTypeArgs(src); len(args) > 0 {
			if t := p.Parse(clean, nil); t != nil && !t.RootNode().HasError() {
				tree.Close()
				tree, c.src, c.tagTypes = t, clean, args
			} else if t != nil {
				t.Close()
			}
		}
	}
	defer tree.Close()
	root := tree.RootNode()
	if root.HasError() {
		bad := firstErrorNode(root)
		c.errorf(bad, "GODE_PARSE_001", "invalid TypeScript syntax near %q", snippet(bad.Utf8Text(src)))
		return nil, c.diags
	}
	file := &File{Path: path}
	for _, n := range namedChildren(root) {
		c.topLevel(file, n, false)
	}
	patternParams(file)
	directives(file)
	file.Types = append(file.Types, c.local...)
	typeReExports(file)
	c.dynamicImports(file)
	c.globalVars(file)
	ResolveNamespaceImports(file)
	file.ImportMeta = c.importMeta
	return file, c.diags
}

// dynamicImports makes static the modules a file imports as it runs:
// const { f } = await import("x"), or const m = await import("x") and
// m.f, reads f of an import { f as gode_dyn1 } from "x" of the file. The
// module loads with the program, as gode compiles it with the program;
// a module's effects then run at start, not at the import.
func (c *converter) dynamicImports(file *File) {
	if len(c.imports) == 0 {
		return
	}
	// const [{ a }, { b }] = await Promise.all([import("x"), import("y")]):
	// an await import(...) for each.
	split := func(stmts []Stmt) []Stmt {
		for i := 0; i+1 < len(stmts); i++ {
			all, ok := stmts[i].(*VarStmt)
			if !ok || all.Name == "" {
				continue
			}
			aw, ok := all.Value.(*AwaitExpr)
			if !ok {
				continue
			}
			call, ok := aw.X.(*CallExpr)
			if !ok || len(call.Args) != 1 {
				continue
			}
			if m, ok := call.Fn.(*MemberExpr); !ok || m.Name != "all" || !isIdent(m.X, "Promise") {
				continue
			}
			arr, ok := call.Args[0].(*ArrayLit)
			if !ok || len(arr.Elems) == 0 {
				continue
			}
			each, ok := stmts[i+1].(*VarStmt)
			if !ok || len(each.Names) != len(arr.Elems) || !isIdent(each.Value, all.Name) {
				continue
			}
			imports := true
			for _, x := range arr.Elems {
				id, ok := x.(*Ident)
				imports = imports && ok && c.imports[id.Name] != ""
			}
			if !imports {
				continue
			}
			var repl []Stmt
			for k, n := range each.Names {
				if n != "" {
					repl = append(repl, &VarStmt{Pos: each.Pos, Const: each.Const, Name: n, Value: &AwaitExpr{Pos: aw.Pos, X: arr.Elems[k]}})
				}
			}
			stmts = append(stmts[:i], append(repl, stmts[i+2:]...)...)
			i += len(repl) - 1
		}
		return stmts
	}
	file.Stmts = split(file.Stmts)
	Walk(file, func(x any) bool {
		if b, ok := x.(*Block); ok {
			b.Stmts = split(b.Stmts)
		}
		return true
	})
	// The const each import is set to.
	modules := map[string]string{}
	drop := map[Stmt]bool{}
	of := func(e Expr) string {
		if a, ok := e.(*AwaitExpr); ok {
			e = a.X
		}
		if id, ok := e.(*Ident); ok {
			return c.imports[id.Name]
		}
		return ""
	}
	Walk(file, func(x any) bool {
		if v, ok := x.(*VarStmt); ok && v.Name != "" && v.Value != nil {
			if src := of(v.Value); src != "" {
				modules[v.Name] = src
				drop[v] = true
			}
		}
		return true
	})
	aliases := map[[2]string]string{}
	imports := map[string]*Import{}
	var order []string
	Rewrite(file, func(e Expr) Expr {
		m, ok := e.(*MemberExpr)
		if !ok {
			return e
		}
		id, ok := m.X.(*Ident)
		if !ok || modules[id.Name] == "" {
			return e
		}
		src := modules[id.Name]
		key := [2]string{src, m.Name}
		alias := aliases[key]
		if alias == "" {
			alias = fmt.Sprintf("gode_dyn%d", len(aliases)+1)
			if relativeImport(src) || strings.HasPrefix(src, "@/") || src == "next" || strings.HasPrefix(src, "next/") {
				// A file of the program, which shares its names: the
				// name itself (gode's next modules are such files too).
				alias = m.Name
			}
			aliases[key] = alias
			imp := imports[src]
			if imp == nil {
				imp = &Import{Pos: m.Pos, Source: src}
				imports[src] = imp
				order = append(order, src)
			}
			imp.Names = append(imp.Names, m.Name)
			imp.Locals = append(imp.Locals, alias)
		}
		return &Ident{Pos: m.Pos, Name: alias}
	})
	var dropIn func(stmts []Stmt) []Stmt
	dropIn = func(stmts []Stmt) []Stmt {
		out := stmts[:0]
		for _, s := range stmts {
			if !drop[s] {
				out = append(out, s)
			}
		}
		return out
	}
	// const ok = gode_dyn1, of const { ok } = await import(...): the
	// block reads the import itself, which may be generic.
	isAlias := map[string]bool{}
	for _, a := range aliases {
		isAlias[a] = true
	}
	inline := func(stmts []Stmt) []Stmt {
		stmts = dropIn(stmts)
		for i := 0; i < len(stmts); i++ {
			v, ok := stmts[i].(*VarStmt)
			if !ok || !v.Const || v.Name == "" || v.Type != nil {
				continue
			}
			id, ok := v.Value.(*Ident)
			if !ok || !isAlias[id.Name] {
				continue
			}
			name, alias := v.Name, id.Name
			stmts = append(stmts[:i], stmts[i+1:]...)
			i--
			for _, rest := range stmts[i+1:] {
				Rewrite(rest, func(e Expr) Expr {
					if x, ok := e.(*Ident); ok && x.Name == name {
						return &Ident{Pos: x.Pos, Name: alias}
					}
					return e
				})
			}
		}
		return stmts
	}
	file.Stmts = inline(file.Stmts)
	Walk(file, func(x any) bool {
		if b, ok := x.(*Block); ok {
			b.Stmts = inline(b.Stmts)
		}
		return true
	})
	// What reads an import other than by its properties: the module's
	// object, which the compiler makes of its exports.
	Rewrite(file, func(e Expr) Expr {
		if id, ok := e.(*Ident); ok && c.imports[id.Name] != "" {
			mod := &ModuleExpr{Pos: id.Pos, Source: c.imports[id.Name]}
			return &CallExpr{Pos: id.Pos, Fn: &MemberExpr{Pos: id.Pos, X: &Ident{Pos: id.Pos, Name: "Promise"}, Name: "resolve"}, Args: []Expr{mod}}
		}
		return e
	})
	Walk(file, func(x any) bool {
		if id, ok := x.(*Ident); ok && modules[id.Name] != "" {
			c.diags = append(c.diags, diagnostics.Errorf(c.path, diagnostics.Position{Line: id.Pos.Line, Column: id.Pos.Col}, "GODE_SUBSET_001",
				"the module %s imports is read by its properties only, as %s.f", id.Name, id.Name))
		}
		return true
	})
	for _, src := range order {
		file.Imports = append(file.Imports, imports[src])
	}
}

// directives reads and drops the "use server" and "use client"
// directives of Next.js: of the file, and of a function's body.
func directives(file *File) {
	if len(file.Stmts) > 0 {
		switch directive(file.Stmts[0]) {
		case "use server":
			file.Stmts = file.Stmts[1:]
			for _, fd := range file.Funcs {
				if fd.Exported && fd.Async {
					fd.ServerAction = true
				}
			}
			for _, s := range file.Stmts {
				if v, ok := s.(*VarStmt); ok && v.Exported && v.Name != "" && v.Value != nil {
					v.ServerAction = true
				}
			}
		case "use client":
			file.Stmts = file.Stmts[1:]
			file.Client = true
		}
	}
	for _, fd := range file.Funcs {
		if fd.Body != nil && len(fd.Body.Stmts) > 0 && directive(fd.Body.Stmts[0]) == "use server" {
			fd.Body.Stmts = fd.Body.Stmts[1:]
			fd.ServerAction = true
		}
	}
}

func directive(s Stmt) string {
	if es, ok := s.(*ExprStmt); ok {
		if lit, ok := es.X.(*StringLit); ok && (lit.Value == "use server" || lit.Value == "use client") {
			return lit.Value
		}
	}
	return ""
}

type converter struct {
	// local are the types declared in functions' bodies, moved to the
	// file's top level under names of their own; blockLocals, those of
	// the block being read, by the names written.
	local       []*TypeDecl
	blockLocals map[string]string
	path        string
	src         []byte
	diags       diagnostics.List
	// importMeta is set when the file reads import.meta.
	importMeta bool
	// decl is set when reading an npm package's declaration files, which
	// use more of TypeScript than programs may.
	decl bool
	// temps numbers the names destructuring makes.
	temps int
	// imports are the sources of import("x") by the name the call is
	// read as, which dynamicImports makes static.
	imports map[string]string
	// tagTypes are the type arguments of tagged templates, by where the
	// template starts, which tagTypeArgs took out of the source.
	tagTypes map[uint]string
	// globals are the vars of the file's declare global { var x: T },
	// which globalVars makes the file's.
	globals []*VarStmt
	// tails holds, for a - b! as tree-sitter reads it, (a - b)!, where
	// its right operand is: the ! and what follows it, as .c in
	// a - b!.c, belong there.
	tails map[Expr]*Expr
	// loose marks such expressions, and those made of them by the binary
	// operators that follow: a - b! * c is a - (b! * c), but tree-sitter
	// reads ((a - b)!) * c.
	loose map[Expr]bool
	// parens marks the expressions written in parentheses.
	parens map[Expr]bool
}

// binaryPrec is the precedence of JavaScript's binary operators.
var binaryPrec = map[string]int{
	"??": 1, "||": 2, "&&": 3, "|": 4, "^": 5, "&": 6,
	"==": 7, "!=": 7, "===": 7, "!==": 7,
	"<": 8, ">": 8, "<=": 8, ">=": 8, "instanceof": 8, "in": 8,
	"<<": 9, ">>": 9, ">>>": 9, "+": 10, "-": 10, "*": 11, "/": 11, "%": 11, "**": 12,
}

// binary is x op y, x a loose expression: op takes, of the operands down
// its right side, the last one it binds tighter than.
func (c *converter) binary(pos Pos, op string, x, y Expr) Expr {
	if !c.loose[x] {
		return &BinaryExpr{Pos: pos, Op: op, X: x, Y: y}
	}
	cur := &x
	for {
		b, ok := (*cur).(*BinaryExpr)
		if !ok || c.parens[b] || !(binaryPrec[op] > binaryPrec[b.Op] || op == "**" && b.Op == "**") {
			break
		}
		cur = &b.Y
	}
	*cur = &BinaryExpr{Pos: (*cur).ExprPos(), Op: op, X: *cur, Y: y}
	delete(c.tails, x)
	return x
}

// rightmost is where the last operand of x is: down the right operands
// of binary expressions and the arguments of unary ones not written in
// parentheses; nil when x is neither.
func (c *converter) rightmost(x Expr) *Expr {
	var slot *Expr
	for !c.parens[x] {
		switch b := x.(type) {
		case *BinaryExpr:
			slot, x = &b.Y, b.Y
		case *UnaryExpr:
			slot, x = &b.X, b.X
		default:
			return slot
		}
	}
	return slot
}

// postfix applies a postfix part (x!, x.name, x[i], x(...)) to x: to
// its last operand when x is a misread a - b!.
func (c *converter) postfix(x Expr, build func(Expr) Expr) Expr {
	if slot := c.tails[x]; slot != nil {
		*slot = build(*slot)
		return x
	}
	return build(x)
}

func (c *converter) pos(n *tree_sitter.Node) Pos {
	p := n.StartPosition()
	return Pos{Line: int(p.Row) + 1, Col: int(p.Column) + 1}
}

func (c *converter) text(n *tree_sitter.Node) string { return n.Utf8Text(c.src) }

func (c *converter) errorf(n *tree_sitter.Node, code, format string, args ...any) {
	p := c.pos(n)
	c.diags = append(c.diags, diagnostics.Errorf(c.path, diagnostics.Position{Line: p.Line, Column: p.Col}, code, format, args...))
}

// unsupportedStmt is a statement gode does not compile, reported where
// the code around it is checked.
func (c *converter) unsupportedStmt(n *tree_sitter.Node, what string) Stmt {
	return &UnsupportedStmt{Pos: c.pos(n), Code: "GODE_SUBSET_001", Msg: fmt.Sprintf("unsupported %s: %s", what, snippet(c.text(n)))}
}

func (c *converter) unsupported(n *tree_sitter.Node, what string) {
	c.errorf(n, "GODE_SUBSET_001", "unsupported %s: %s", what, snippet(c.text(n)))
}

func (c *converter) topLevel(file *File, n *tree_sitter.Node, exported bool) {
	switch n.Kind() {
	case "comment", "empty_statement":
	case "import_statement":
		file.Imports = append(file.Imports, c.importStmt(n))
	case "export_statement":
		if decl := n.ChildByFieldName("declaration"); decl != nil {
			c.topLevel(file, decl, true)
			if hasToken(n, "default") {
				// export default function Page() {...}
				switch decl.Kind() {
				case "function_declaration", "generator_function_declaration", "class_declaration", "abstract_class_declaration":
					file.DefaultExport = c.text(decl.ChildByFieldName("name"))
				}
			}
			return
		}
		if value := n.ChildByFieldName("value"); value != nil && value.Kind() == "identifier" {
			file.DefaultExport = c.text(value)
			return
		}
		if value := n.ChildByFieldName("value"); value != nil && value.Kind() == "function_expression" && hasToken(n, "default") {
			// export default async function () {...}: a function named
			// Default.
			fd := c.funcDecl(value, true, false)
			if fd.Name == "" {
				fd.Name = "Default"
			}
			file.Funcs = append(file.Funcs, fd)
			file.DefaultExport = fd.Name
			return
		}
		if re := c.reExport(n); re != nil {
			file.ReExports = append(file.ReExports, re)
			return
		}
		c.unsupported(n, "export form")
	case "type_alias_declaration":
		td := &TypeDecl{Pos: c.pos(n), Name: c.text(n.ChildByFieldName("name")), Exported: exported, Type: c.typeExpr(n.ChildByFieldName("value"))}
		if tp := n.ChildByFieldName("type_parameters"); tp != nil {
			td.TypeParams = c.typeParams(tp)
		}
		file.Types = append(file.Types, td)
	case "interface_declaration":
		body := n.ChildByFieldName("body")
		td := &TypeDecl{Pos: c.pos(n), Name: c.text(n.ChildByFieldName("name")), Exported: exported, Type: c.objectType(body)}
		if tp := n.ChildByFieldName("type_parameters"); tp != nil {
			td.TypeParams = c.typeParams(tp)
		}
		for _, child := range namedChildren(n) {
			if child.Kind() == "extends_type_clause" {
				for _, t := range namedChildren(child) {
					td.Extends = append(td.Extends, c.typeExpr(t))
				}
			}
		}
		file.Types = append(file.Types, td)
	case "function_declaration":
		before := len(c.diags)
		fd := c.funcDecl(n, exported, false)
		if len(c.diags) > before {
			// What it holds that gode does not compile: a package of
			// another checkout may leave the function out.
			only := true
			for _, d := range c.diags[before:] {
				only = only && d.Code == "GODE_SUBSET_001"
			}
			if only {
				for _, d := range c.diags[before:] {
					fd.Unsupported = append(fd.Unsupported, Unsupported{Pos: Pos{Line: d.Start.Line, Col: d.Start.Column}, Message: d.Message})
				}
			}
		}
		file.Funcs = append(file.Funcs, fd)
	case "function_signature":
		// An overload, function f(x: number): number, before the
		// implementation: TypeScript has checked that the implementation
		// takes its calls, which gode types by the implementation.
	case "generator_function_declaration":
		fd := c.funcDecl(n, exported, false)
		fd.Generator = true
		file.Funcs = append(file.Funcs, fd)
	case "enum_declaration":
		file.Enums = append(file.Enums, c.enumDecl(n, exported))
	case "class_declaration", "abstract_class_declaration":
		file.Classes = append(file.Classes, c.programClass(n, exported))
	case "ambient_declaration":
		for _, inner := range namedChildren(n) {
			switch inner.Kind() {
			case "module":
				file.Modules = append(file.Modules, c.moduleDecl(inner))
			case "function_signature":
				file.Funcs = append(file.Funcs, c.funcDecl(inner, exported, true))
			case "type_alias_declaration", "interface_declaration":
				before := len(file.Types)
				c.topLevel(file, inner, exported)
				for _, t := range file.Types[before:] {
					t.Declare = true
				}
			case "statement_block":
				if strings.HasPrefix(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(c.text(n)), "declare")), "global") {
					c.declareGlobal(file, inner)
					continue
				}
				c.unsupported(inner, "declare form")
			default:
				c.unsupported(inner, "declare form")
			}
		}
	default:
		stmt := c.stmt(n)
		if stmt == nil {
			break
		}
		for _, s := range appendStmt(nil, stmt) {
			if v, ok := s.(*VarStmt); ok && !isTemp(v.Name) {
				v.Exported = exported
			}
			file.Stmts = append(file.Stmts, s)
		}
	}
}

// typeParams reads <T extends C = D, ...>.
func (c *converter) typeParams(tp *tree_sitter.Node) []*TypeParam {
	var out []*TypeParam
	for _, p := range namedChildren(tp) {
		if p.Kind() != "type_parameter" {
			continue
		}
		param := &TypeParam{Name: c.text(p.ChildByFieldName("name"))}
		if con := p.ChildByFieldName("constraint"); con != nil {
			if inner := namedChildren(con); len(inner) > 0 {
				param.Constraint = c.typeExpr(inner[0])
			}
		}
		if def := p.ChildByFieldName("value"); def != nil {
			if inner := namedChildren(def); len(inner) > 0 {
				param.Default = c.typeExpr(inner[0])
			}
		}
		out = append(out, param)
	}
	return out
}

// classDecl reads the public instance members of a declared class.
// Static and private members are left out.
func (c *converter) classDecl(n *tree_sitter.Node, exported bool) *TypeDecl {
	td := &TypeDecl{Pos: c.pos(n), Exported: exported, Declare: true, Class: true, Type: &TypeExpr{Pos: c.pos(n), Kind: TypeObject}}
	if name := n.ChildByFieldName("name"); name != nil {
		td.Name = c.text(name)
	}
	if tp := n.ChildByFieldName("type_parameters"); tp != nil {
		td.TypeParams = c.typeParams(tp)
	}
	for _, child := range namedChildren(n) {
		if child.Kind() != "class_heritage" {
			continue
		}
		for _, clause := range namedChildren(child) {
			if clause.Kind() != "extends_clause" {
				continue
			}
			if v := clause.ChildByFieldName("value"); v != nil {
				ext := &TypeExpr{Pos: c.pos(v), Kind: TypeName, Name: c.text(v)}
				for _, a := range namedChildren(clause.ChildByFieldName("type_arguments")) {
					ext.Args = append(ext.Args, c.typeExpr(a))
				}
				td.Extends = append(td.Extends, ext)
			}
		}
	}
	body := n.ChildByFieldName("body")
	if body == nil {
		return td
	}
	hidden := func(m *tree_sitter.Node) bool {
		if hasToken(m, "static") {
			return true
		}
		for _, x := range namedChildren(m) {
			if x.Kind() == "accessibility_modifier" && c.text(x) != "public" {
				return true
			}
		}
		return false
	}
	for _, m := range namedChildren(body) {
		if hasToken(m, "static") {
			// A public static method, as RequiredText.create: the program
			// calls it on the class.
			public := true
			for _, x := range namedChildren(m) {
				public = public && !(x.Kind() == "accessibility_modifier" && c.text(x) != "public")
			}
			if name := m.ChildByFieldName("name"); public && name != nil && name.Kind() != "private_property_identifier" {
				switch m.Kind() {
				case "method_signature", "abstract_method_signature", "method_definition":
					if hasToken(m, "get") || hasToken(m, "set") {
						break
					}
					statics := &TypeDecl{Type: &TypeExpr{Kind: TypeObject}}
					if c.lenient(func() { c.classMember(statics, m) }) {
						td.Statics = append(td.Statics, statics.Type.Fields...)
					}
				}
			}
			continue
		}
		if name := m.ChildByFieldName("name"); name != nil && c.text(name) == "constructor" {
			// constructor(public readonly value: string): the public
			// properties its parameters declare, also of a private
			// constructor (a value object made by a static factory).
			c.lenient(func() { c.paramProperties(td, m.ChildByFieldName("parameters")) })
		}
		if hidden(m) {
			continue
		}
		before, ctors := len(td.Type.Fields), len(td.Ctors)
		if !c.lenient(func() { c.classMember(td, m) }) {
			td.Type.Fields, td.Ctors = td.Type.Fields[:before], td.Ctors[:ctors]
		}
	}
	return td
}

// paramProperties adds to td the public properties a constructor's
// parameters declare: public x: T, readonly x: T.
func (c *converter) paramProperties(td *TypeDecl, params *tree_sitter.Node) {
	for _, p := range namedChildren(params) {
		if p.Kind() != "required_parameter" && p.Kind() != "optional_parameter" {
			continue
		}
		property, public := false, true
		for _, x := range namedChildren(p) {
			switch x.Kind() {
			case "accessibility_modifier":
				property, public = true, c.text(x) == "public"
			case "readonly":
				property = true
			}
		}
		property = property || hasToken(p, "readonly")
		pattern, t := p.ChildByFieldName("pattern"), p.ChildByFieldName("type")
		if !property || !public || pattern == nil || pattern.Kind() != "identifier" || t == nil {
			continue
		}
		td.Type.Fields = append(td.Type.Fields, &Field{Pos: c.pos(p), Name: c.text(pattern), Optional: p.Kind() == "optional_parameter", Type: c.typeAnnotation(t)})
	}
}

func (c *converter) classMember(td *TypeDecl, m *tree_sitter.Node) {
	{
		nameNode := m.ChildByFieldName("name")
		if nameNode == nil {
			return
		}
		name := c.propertyName(nameNode)
		switch m.Kind() {
		case "method_signature", "abstract_method_signature", "method_definition":
			fn := &TypeExpr{Pos: c.pos(m), Kind: TypeFunc, Params: c.params(m.ChildByFieldName("parameters"))}
			if tp := m.ChildByFieldName("type_parameters"); tp != nil {
				fn.TypeParams = c.typeParams(tp)
			}
			if ret := m.ChildByFieldName("return_type"); ret != nil {
				fn.Result = c.typeAnnotation(ret)
			}
			switch {
			case name == "constructor":
				td.Ctors = append(td.Ctors, fn)
			case hasToken(m, "get"):
				if fn.Result != nil {
					td.Type.Fields = append(td.Type.Fields, &Field{Pos: c.pos(m), Name: name, Type: fn.Result})
				}
			case hasToken(m, "set"):
			case fn.Result != nil:
				td.Type.Fields = append(td.Type.Fields, &Field{Pos: c.pos(m), Name: name, Optional: hasToken(m, "?"), Type: fn})
			}
		case "public_field_definition", "property_signature":
			if typ := m.ChildByFieldName("type"); typ != nil {
				td.Type.Fields = append(td.Type.Fields, &Field{Pos: c.pos(m), Name: name, Optional: hasToken(m, "?"), Type: c.typeAnnotation(typ)})
			}
		}
	}
}

// replaceThis returns t with the type this replaced by self.
func replaceThis(t, self *TypeExpr) *TypeExpr {
	if t == nil {
		return nil
	}
	if t.Kind == TypeName && t.Name == "this" {
		return self
	}
	out := *t
	out.Elem = replaceThis(t.Elem, self)
	out.Result = replaceThis(t.Result, self)
	out.Params = replaceThisParams(t.Params, self)
	if t.Args != nil {
		out.Args = make([]*TypeExpr, len(t.Args))
		for i, a := range t.Args {
			out.Args[i] = replaceThis(a, self)
		}
	}
	if t.Members != nil {
		out.Members = make([]*TypeExpr, len(t.Members))
		for i, a := range t.Members {
			out.Members[i] = replaceThis(a, self)
		}
	}
	if t.Fields != nil {
		out.Fields = make([]*Field, len(t.Fields))
		for i, f := range t.Fields {
			nf := *f
			nf.Type = replaceThis(f.Type, self)
			out.Fields[i] = &nf
		}
	}
	return &out
}

func replaceThisParams(ps []*Param, self *TypeExpr) []*Param {
	if ps == nil {
		return nil
	}
	out := make([]*Param, len(ps))
	for i, p := range ps {
		np := *p
		np.Type = replaceThis(p.Type, self)
		out[i] = &np
	}
	return out
}

// moduleDecl converts the body of `declare module "name" { ... }`.
func (c *converter) moduleDecl(n *tree_sitter.Node) *ModuleDecl {
	m := &ModuleDecl{Pos: c.pos(n), ExportedConsts: map[string]bool{}, Classes: map[string]string{}}
	name := n.ChildByFieldName("name")
	if name == nil || name.Kind() != "string" {
		c.unsupported(n, "module declaration (only declare module \"package\" { ... })")
		return m
	}
	m.Name = c.stringValue(name)
	body := n.ChildByFieldName("body")
	if body == nil {
		return m
	}
	var member func(n *tree_sitter.Node, exported, isDefault bool)
	member = func(n *tree_sitter.Node, exported, isDefault bool) {
		switch n.Kind() {
		case "comment", "empty_statement":
		case "export_statement":
			isDefault := hasToken(n, "default")
			if decl := n.ChildByFieldName("declaration"); decl != nil {
				member(decl, true, isDefault)
				return
			}
			if value := n.ChildByFieldName("value"); value != nil && value.Kind() == "identifier" && isDefault {
				m.Default = c.text(value)
				return
			}
			c.unsupported(n, "export form in a module declaration")
		case "type_alias_declaration", "interface_declaration":
			f := &File{}
			c.topLevel(f, n, exported)
			m.Types = append(m.Types, f.Types...)
		case "class_declaration", "abstract_class_declaration":
			saved := c.decl
			c.decl = true
			td := c.classDecl(n, exported)
			c.decl = saved
			// Its values are JavaScript objects used through their methods;
			// this is the class itself.
			td.Handle = true
			self := &TypeExpr{Pos: td.Pos, Kind: TypeName, Name: td.Name}
			for _, f := range td.Type.Fields {
				f.Type = replaceThis(f.Type, self)
			}
			for _, ctor := range td.Ctors {
				ctor.Params = replaceThisParams(ctor.Params, self)
				ctor.Result = self
			}
			if len(td.Ctors) == 0 {
				td.Ctors = []*TypeExpr{{Pos: td.Pos, Kind: TypeFunc, Result: self}}
			}
			m.Types = append(m.Types, td)
			if exported {
				m.Classes[td.Name] = td.Name
			}
			if isDefault {
				m.Classes["default"] = td.Name
				m.Default = "default"
			}
		case "function_signature", "function_declaration":
			if n.ChildByFieldName("body") != nil {
				c.unsupported(n, "function body in a module declaration")
				return
			}
			fd := c.funcDecl(n, exported, true)
			m.Funcs = append(m.Funcs, fd)
			if isDefault {
				m.Default = fd.Name
			}
		case "lexical_declaration", "variable_declaration":
			for _, d := range namedChildren(n) {
				if d.Kind() != "variable_declarator" {
					continue
				}
				id := d.ChildByFieldName("name")
				typ := d.ChildByFieldName("type")
				if id == nil || id.Kind() != "identifier" || typ == nil || d.ChildByFieldName("value") != nil {
					c.unsupported(d, "declaration in a module (write const name: Type)")
					continue
				}
				v := &VarStmt{Pos: c.pos(d), Const: true, Exported: exported, Name: c.text(id), Type: c.typeAnnotation(typ)}
				m.Consts = append(m.Consts, v)
				if exported {
					m.ExportedConsts[v.Name] = true
				}
			}
		default:
			c.unsupported(n, "declaration in a module")
		}
	}
	for _, child := range namedChildren(body) {
		member(child, false, false)
	}
	return m
}

func (c *converter) importStmt(n *tree_sitter.Node) *Import {
	imp := &Import{Pos: c.pos(n), TypeOnly: hasToken(n, "type")}
	if source := n.ChildByFieldName("source"); source != nil {
		imp.Source = moduleName(c.stringValue(source))
	}
	for _, child := range namedChildren(n) {
		if child.Kind() != "import_clause" {
			continue
		}
		for _, part := range namedChildren(child) {
			switch part.Kind() {
			case "identifier":
				imp.Default = c.text(part)
			case "namespace_import":
				for _, id := range namedChildren(part) {
					if id.Kind() == "identifier" {
						imp.Namespace = c.text(id)
					}
				}
			case "named_imports":
				for _, spec := range namedChildren(part) {
					if spec.Kind() == "import_specifier" {
						name := c.text(spec.ChildByFieldName("name"))
						local := name
						if alias := spec.ChildByFieldName("alias"); alias != nil {
							local = c.text(alias)
						}
						imp.Names = append(imp.Names, name)
						imp.Locals = append(imp.Locals, local)
					}
				}
			default:
				c.unsupported(part, "import form")
			}
		}
	}
	return imp
}

// reExport reads export { a, b as c } from "x", export * from "x" and
// export { a, b }; nil for other forms (export * as ns from "x").
func (c *converter) reExport(n *tree_sitter.Node) *ReExport {
	re := &ReExport{Pos: c.pos(n), TypeOnly: hasToken(n, "type")}
	if source := n.ChildByFieldName("source"); source != nil {
		re.Source = moduleName(c.stringValue(source))
	}
	clause := false
	for _, child := range namedChildren(n) {
		switch child.Kind() {
		case "export_clause":
			clause = true
			for _, spec := range namedChildren(child) {
				if spec.Kind() != "export_specifier" {
					continue
				}
				name := c.text(spec.ChildByFieldName("name"))
				as := name
				if alias := spec.ChildByFieldName("alias"); alias != nil {
					as = c.text(alias)
				}
				re.Names = append(re.Names, name)
				re.As = append(re.As, as)
			}
		case "namespace_export":
			return nil
		}
	}
	switch {
	case clause:
		return re
	case hasToken(n, "*") && re.Source != "":
		re.All = true
		return re
	}
	return nil
}

func (c *converter) funcDecl(n *tree_sitter.Node, exported, declare bool) *FuncDecl {
	fn := &FuncDecl{Pos: c.pos(n), Name: c.text(n.ChildByFieldName("name")), Exported: exported, Declare: declare, Async: hasToken(n, "async")}
	if tp := n.ChildByFieldName("type_parameters"); tp != nil {
		fn.TypeParams = c.typeParams(tp)
	}
	fn.Params = c.params(n.ChildByFieldName("parameters"))
	if ret := n.ChildByFieldName("return_type"); ret != nil {
		fn.Result = c.typeAnnotation(ret)
	}
	if body := n.ChildByFieldName("body"); body != nil {
		fn.Body = c.block(body)
	}
	return fn
}

// thisParamType is the type of the this parameter of the parameters n,
// or nil.
func (c *converter) thisParamType(n *tree_sitter.Node) *TypeExpr {
	if n == nil {
		return nil
	}
	for _, p := range namedChildren(n) {
		if p.Kind() != "required_parameter" {
			continue
		}
		if pattern := p.ChildByFieldName("pattern"); pattern != nil && pattern.Kind() == "this" {
			if t := p.ChildByFieldName("type"); t != nil {
				return c.typeAnnotation(t)
			}
		}
	}
	return nil
}

func (c *converter) params(n *tree_sitter.Node) []*Param {
	if n == nil {
		return nil
	}
	var out []*Param
	for _, p := range namedChildren(n) {
		switch p.Kind() {
		case "required_parameter", "optional_parameter":
			if ds := c.decorators(p); len(ds) > 0 {
				c.unsupported(p, "decorator of a parameter")
			}
			pattern := p.ChildByFieldName("pattern")
			if pattern != nil && pattern.Kind() == "rest_pattern" {
				if inner := namedChildren(pattern); len(inner) == 1 && inner[0].Kind() == "identifier" {
					param := &Param{Pos: c.pos(p), Name: c.text(inner[0]), Optional: c.decl, Rest: true}
					if t := p.ChildByFieldName("type"); t != nil {
						param.Type = c.typeAnnotation(t)
					}
					out = append(out, param)
					continue
				}
			}
			if c.decl && pattern != nil && pattern.Kind() == "this" {
				// this: T types this; the declaration reader drops it.
				param := &Param{Pos: c.pos(p), Name: "this"}
				if t := p.ChildByFieldName("type"); t != nil {
					param.Type = c.typeAnnotation(t)
				}
				out = append(out, param)
				continue
			}
			if pattern != nil && pattern.Kind() == "this" {
				// static create<C>(this: C, ...): TypeScript's type of
				// this, not a parameter.
				continue
			}
			name := ""
			var destructure []Stmt
			switch {
			case pattern != nil && pattern.Kind() == "identifier":
				name = c.text(pattern)
			case c.decl && pattern != nil && (pattern.Kind() == "object_pattern" || pattern.Kind() == "array_pattern"):
				// A destructured parameter only names its parts; its type
				// is what matters in a declaration.
				name = fmt.Sprintf("arg%d", len(out))
			case pattern != nil && (pattern.Kind() == "object_pattern" || pattern.Kind() == "array_pattern"):
				// ({ a, b }: T): a parameter, destructured where the body
				// starts.
				name = c.temp("p")
				destructure = c.destructure(pattern, &Ident{Pos: c.pos(pattern), Name: name}, false)
			default:
				c.unsupported(p, "parameter pattern")
				continue
			}
			param := &Param{Pos: c.pos(p), Name: name, Optional: p.Kind() == "optional_parameter", Destructure: destructure}
			for _, x := range namedChildren(p) {
				switch x.Kind() {
				case "accessibility_modifier":
					param.Property = true
				case "readonly", "override_modifier":
					param.Property = true
					param.Readonly = param.Readonly || x.Kind() == "readonly"
				}
			}
			if hasToken(p, "readonly") {
				param.Property, param.Readonly = true, true
			}
			if t := p.ChildByFieldName("type"); t != nil {
				param.Type = c.typeAnnotation(t)
			}
			if v := p.ChildByFieldName("value"); v != nil {
				param.Default = c.expr(v)
				// In the declarations read from a package's TypeScript
				// sources, warnings: string[] = [] may be left out.
				param.Optional = param.Optional || c.decl
				if c.decl && param.Type == nil {
					// label = "Valor": the literal's type, as TypeScript
					// infers it.
					switch param.Default.(type) {
					case *StringLit:
						param.Type = &TypeExpr{Pos: param.Pos, Kind: TypeName, Name: "string"}
					case *NumberLit:
						param.Type = &TypeExpr{Pos: param.Pos, Kind: TypeName, Name: "number"}
					case *BoolLit:
						param.Type = &TypeExpr{Pos: param.Pos, Kind: TypeName, Name: "boolean"}
					}
				}
			}
			out = append(out, param)
		case "comment":
		default:
			c.unsupported(p, "parameter")
		}
	}
	return out
}

// ---- types ----

func (c *converter) typeAnnotation(n *tree_sitter.Node) *TypeExpr {
	if n.Kind() == "type_predicate_annotation" || n.Kind() == "asserts_annotation" {
		if inner := namedChildren(n); len(inner) == 1 {
			return c.typeExpr(inner[0])
		}
	}
	if n.Kind() == "type_annotation" {
		inner := namedChildren(n)
		if len(inner) == 0 {
			return nil
		}
		return c.typeExpr(inner[0])
	}
	return c.typeExpr(n)
}

func (c *converter) typeExpr(n *tree_sitter.Node) *TypeExpr {
	if n == nil {
		return nil
	}
	pos := c.pos(n)
	switch n.Kind() {
	case "predefined_type", "type_identifier":
		return &TypeExpr{Pos: pos, Kind: TypeName, Name: c.text(n)}
	case "intersection_type":
		// string & {} is how declaration files spell "any string, with
		// these literals suggested": it is the other side.
		{
			parts := namedChildren(n)
			if len(parts) == 2 {
				for i, p := range parts {
					if p.Kind() == "object_type" && len(namedChildren(p)) == 0 {
						return c.typeExpr(parts[1-i])
					}
				}
			}
			out := &TypeExpr{Pos: pos, Kind: TypeIntersection}
			for _, p := range parts {
				part := c.typeExpr(p)
				if part.Kind == TypeIntersection {
					out.Members = append(out.Members, part.Members...)
				} else {
					out.Members = append(out.Members, part)
				}
			}
			return out
		}
	case "tuple_type":
		{
			t := &TypeExpr{Pos: pos, Kind: TypeTuple}
			// [string, ...string[]], a nonempty array: an array, when
			// the elements before the rest are of its element type.
			// [unknown, ...unknown[]] stays a tuple: libraries write it
			// for the overload that takes tuples, which an array is not.
			if els := namedChildren(n); len(els) > 1 && els[len(els)-1].Kind() == "rest_type" {
				rest := namedChildren(els[len(els)-1])
				if len(rest) == 1 && rest[0].Kind() == "array_type" {
					elem := namedChildren(rest[0])
					same := len(elem) == 1 && c.text(elem[0]) != "unknown" && c.text(elem[0]) != "any"
					for _, el := range els[:len(els)-1] {
						same = same && el.Kind() != "optional_type" && el.Kind() != "required_parameter" && el.Kind() != "optional_parameter" && c.text(el) == c.text(elem[0])
					}
					if same {
						return &TypeExpr{Pos: pos, Kind: TypeArray, Elem: c.typeExpr(elem[0])}
					}
				}
			}
			for _, el := range namedChildren(n) {
				switch el.Kind() {
				case "required_parameter", "optional_parameter":
					p := &Param{Pos: c.pos(el), Optional: el.Kind() == "optional_parameter"}
					if name := el.ChildByFieldName("name"); name != nil {
						p.Name = c.text(name)
					}
					if ty := el.ChildByFieldName("type"); ty != nil {
						p.Type = c.typeAnnotation(ty)
					}
					t.Params = append(t.Params, p)
				case "optional_type":
					if inner := namedChildren(el); len(inner) == 1 {
						t.Params = append(t.Params, &Param{Pos: c.pos(el), Optional: true, Type: c.typeExpr(inner[0])})
					}
				case "rest_type", "comment":
					if el.Kind() == "rest_type" {
						if inner := namedChildren(el); len(inner) == 1 && (c.text(inner[0]) == "unknown[]" || c.text(inner[0]) == "any[]") {
							// [files: File[], ...unknown[]], of a library's
							// result: what is after the elements named is
							// not read.
							continue
						}
						c.unsupported(el, "rest element in a tuple")
					}
				default:
					t.Params = append(t.Params, &Param{Pos: c.pos(el), Type: c.typeExpr(el)})
				}
			}
			return t
		}
	case "conditional_type":
		{
			return &TypeExpr{Pos: pos, Kind: TypeConditional,
				Elem:    c.typeExpr(n.ChildByFieldName("left")),
				Args:    []*TypeExpr{c.typeExpr(n.ChildByFieldName("right"))},
				Members: []*TypeExpr{c.typeExpr(n.ChildByFieldName("consequence")), c.typeExpr(n.ChildByFieldName("alternative"))},
			}
		}
	case "infer_type":
		{
			// infer X, read inside a conditional type: Args holds X.
			t := &TypeExpr{Pos: pos, Kind: TypeName, Name: "infer"}
			if inner := namedChildren(n); len(inner) > 0 {
				t.Args = []*TypeExpr{{Pos: c.pos(inner[0]), Kind: TypeName, Name: c.text(inner[0])}}
			}
			return t
		}
	case "type_predicate":
		// x is T, the result of a type guard.
		name, typ := n.ChildByFieldName("name"), n.ChildByFieldName("type")
		if name != nil && typ != nil {
			return &TypeExpr{Pos: pos, Kind: TypePredicate, Name: c.text(name), Elem: c.typeExpr(typ)}
		}
	case "asserts":
		// asserts x is T: an assertion function, which returns nothing.
		if c.decl {
			return &TypeExpr{Pos: pos, Kind: TypeName, Name: "void"}
		}
	case "readonly_type":
		// readonly T[] reads like T[], which TypeScript has already kept
		// from being changed.
		if parts := namedChildren(n); len(parts) == 1 {
			return c.typeExpr(parts[0])
		}
	case "this_type":
		return &TypeExpr{Pos: pos, Kind: TypeName, Name: "this"}
	case "lookup_type":
		if parts := namedChildren(n); len(parts) == 2 {
			return &TypeExpr{Pos: pos, Kind: TypeIndex, Elem: c.typeExpr(parts[0]), Args: []*TypeExpr{c.typeExpr(parts[1])}}
		}
	case "index_type_query":
		if parts := namedChildren(n); len(parts) == 1 {
			return &TypeExpr{Pos: pos, Kind: TypeName, Name: "keyof", Args: []*TypeExpr{c.typeExpr(parts[0])}}
		}
	case "member_expression":
		// import("./types").X: X, as the files of a program, and of a
		// package, share their names.
		obj, prop := n.ChildByFieldName("object"), n.ChildByFieldName("property")
		if obj != nil && prop != nil && obj.Kind() == "call_expression" {
			if fn := obj.ChildByFieldName("function"); fn != nil && fn.Kind() == "import" {
				if args := namedChildren(obj.ChildByFieldName("arguments")); len(args) == 1 && args[0].Kind() == "string" {
					if src := strings.Trim(c.text(args[0]), "\"'"); strings.HasPrefix(src, "./") || strings.HasPrefix(src, "../") {
						return &TypeExpr{Pos: pos, Kind: TypeName, Name: c.text(prop)}
					}
				}
			}
		}
	case "nested_type_identifier":
		// Intl.NumberFormat, React.ReactNode: the checker knows the ones
		// it supports.
		return &TypeExpr{Pos: pos, Kind: TypeName, Name: c.text(n)}
	case "type_query":
		{
			if inner := namedChildren(n); len(inner) == 1 && inner[0].Kind() == "call_expression" {
				// typeof import("./x"): the module's object.
				call := inner[0]
				if fn := call.ChildByFieldName("function"); fn != nil && fn.Kind() == "import" {
					if args := namedChildren(call.ChildByFieldName("arguments")); len(args) == 1 && args[0].Kind() == "string" {
						return &TypeExpr{Pos: pos, Kind: TypeModule, Name: strings.Trim(c.text(args[0]), "\"'")}
					}
				}
			}
			if inner := namedChildren(n); len(inner) == 1 && (inner[0].Kind() == "identifier" || inner[0].Kind() == "member_expression") {
				return &TypeExpr{Pos: pos, Kind: TypeQuery, Name: c.text(inner[0])}
			}
			if inner := namedChildren(n); len(inner) == 1 && inner[0].Kind() == "instantiation_expression" {
				// typeof f<T>: the instance of a generic function.
				fn, args := inner[0].ChildByFieldName("function"), inner[0].ChildByFieldName("type_arguments")
				if fn != nil && fn.Kind() == "identifier" && args != nil {
					t := &TypeExpr{Pos: pos, Kind: TypeQuery, Name: c.text(fn)}
					for _, a := range namedChildren(args) {
						t.Args = append(t.Args, c.typeExpr(a))
					}
					return t
				}
			}
		}
	case "generic_type":
		t := &TypeExpr{Pos: pos, Kind: TypeName, Name: c.text(n.ChildByFieldName("name"))}
		for _, arg := range namedChildren(n.ChildByFieldName("type_arguments")) {
			t.Args = append(t.Args, c.typeExpr(arg))
		}
		if t.Name == "ReadonlyArray" && len(t.Args) == 1 && !c.decl {
			// ReadonlyArray<T> is readonly T[], which gode reads as T[].
			return &TypeExpr{Pos: pos, Kind: TypeArray, Elem: t.Args[0]}
		}
		return t
	case "array_type":
		return &TypeExpr{Pos: pos, Kind: TypeArray, Elem: c.typeExpr(namedChildren(n)[0])}
	case "object_type":
		return c.objectType(n)
	case "union_type":
		t := &TypeExpr{Pos: pos, Kind: TypeUnion}
		for _, member := range namedChildren(n) {
			sub := c.typeExpr(member)
			if sub != nil && sub.Kind == TypeUnion {
				t.Members = append(t.Members, sub.Members...)
			} else if sub != nil {
				t.Members = append(t.Members, sub)
			}
		}
		return t
	case "template_literal_type":
		// `${Namespace}.list`: a string.
		return &TypeExpr{Pos: pos, Kind: TypeName, Name: "string"}
	case "literal_type":
		inner := namedChildren(n)
		if len(inner) == 1 {
			switch inner[0].Kind() {
			case "null", "undefined":
				return &TypeExpr{Pos: pos, Kind: TypeName, Name: inner[0].Kind()}
			case "string":
				return &TypeExpr{Pos: pos, Kind: TypeLiteral, Name: strconv.Quote(c.stringValue(inner[0]))}
			case "number", "true", "false":
				return &TypeExpr{Pos: pos, Kind: TypeLiteral, Name: c.text(inner[0])}
			case "unary_expression":
				// -1, as compare's -1 | 0 | 1.
				if arg := inner[0].ChildByFieldName("argument"); arg != nil && arg.Kind() == "number" && strings.HasPrefix(strings.TrimSpace(c.text(inner[0])), "-") {
					return &TypeExpr{Pos: pos, Kind: TypeLiteral, Name: "-" + c.text(arg)}
				}
			}
		}
	case "parenthesized_type":
		return c.typeExpr(namedChildren(n)[0])
	case "constructor_type":
		if c.decl {
			break // a declaration file's leaves it out, as before
		}
		// new (...args: A) => T, abstract new (...) => T: a class.
		t := &TypeExpr{Pos: pos, Kind: TypeCtor, Params: c.params(n.ChildByFieldName("parameters")), Result: c.typeExpr(n.ChildByFieldName("type"))}
		if hasToken(n, "abstract") {
			t.Name = "abstract"
		}
		if tp := n.ChildByFieldName("type_parameters"); tp != nil {
			c.unsupported(tp, "generic constructor type")
		}
		return t
	case "function_type":
		t := &TypeExpr{Pos: pos, Kind: TypeFunc, Params: c.params(n.ChildByFieldName("parameters"))}
		t.Result = c.typeExpr(n.ChildByFieldName("return_type"))
		if tp := n.ChildByFieldName("type_parameters"); tp != nil {
			// <T>(work: () => ResultAsync<T, E>) => ResultAsync<T, E>, as
			// a method signature's.
			t.TypeParams = c.typeParams(tp)
		}
		return t
	}
	c.unsupported(n, "type")
	return &TypeExpr{Pos: pos, Kind: TypeName, Name: "any"}
}

func hasMappedClause(sig *tree_sitter.Node) bool {
	for _, part := range namedChildren(sig) {
		if part.Kind() == "mapped_type_clause" {
			return true
		}
	}
	return false
}

func (c *converter) objectType(n *tree_sitter.Node) *TypeExpr {
	// { [key: string]: T } is Record<string, T>.
	members := namedChildren(n)
	if len(members) == 1 && members[0].Kind() == "index_signature" && hasMappedClause(members[0]) {
		// { [K in keyof X]?: T } is a mapped type.
		sig := members[0]
		for _, part := range namedChildren(sig) {
			if part.Kind() != "mapped_type_clause" {
				continue
			}
			t := &TypeExpr{Pos: c.pos(n), Kind: TypeMapped}
			if name := part.ChildByFieldName("name"); name != nil {
				t.Name = c.text(name)
			}
			t.Elem = c.typeExpr(part.ChildByFieldName("type"))
			if value := sig.ChildByFieldName("type"); value != nil {
				switch value.Kind() {
				case "opting_type_annotation":
					t.MapOptional = 1
				case "omitting_type_annotation":
					t.MapOptional = -1
				}
				if inner := namedChildren(value); len(inner) > 0 {
					t.Result = c.typeExpr(inner[0])
				}
			}
			if t.Elem == nil || t.Result == nil || t.Name == "" {
				c.unsupported(n, "mapped type")
			}
			return t
		}
	}
	openIndex := false
	if len(members) > 1 && !c.decl {
		// { name: string; [key: string]: string | number }: each property
		// is one of the index's, as TypeScript requires, so the object is
		// a Record of them. Of an index of unknowns, { [key: string]:
		// unknown; audience: Audience }, the properties keep their types:
		// the object of them.
		for _, m := range members {
			if m.Kind() != "index_signature" || hasMappedClause(m) {
				continue
			}
			key := m.ChildByFieldName("index_type")
			if key == nil || c.text(key) != "string" {
				continue
			}
			if value := m.ChildByFieldName("type"); value != nil && strings.TrimSpace(strings.TrimPrefix(c.text(value), ":")) == "unknown" {
				openIndex = true
				break
			}
			members = []*tree_sitter.Node{m}
			break
		}
	}
	if len(members) == 1 && members[0].Kind() == "index_signature" {
		sig := members[0]
		key := sig.ChildByFieldName("index_type")
		value := sig.ChildByFieldName("type")
		if key != nil && c.text(key) == "string" && value != nil {
			return &TypeExpr{Pos: c.pos(n), Kind: TypeName, Name: "Record", Args: []*TypeExpr{
				{Pos: c.pos(key), Kind: TypeName, Name: "string"},
				c.typeAnnotation(value),
			}}
		}
		if key != nil && c.text(key) == "number" && value != nil && c.decl {
			// { [index: number]: T }, as lodash's NumericDictionary<T>, is
			// what arrays are.
			return &TypeExpr{Pos: c.pos(n), Kind: TypeName, Name: "ArrayLike", Args: []*TypeExpr{c.typeAnnotation(value)}}
		}
	}
	t := &TypeExpr{Pos: c.pos(n), Kind: TypeObject}
	for _, member := range namedChildren(n) {
		if openIndex && member.Kind() == "index_signature" {
			continue
		}
		if c.decl {
			// In declaration files a member gode cannot read is left out
			// rather than failing the whole type.
			if !c.lenient(func() { c.objectMember(t, member) }) {
				continue
			}
			continue
		}
		c.objectMember(t, member)
	}
	return t
}

// lenient runs f and drops the diagnostics it raised, reporting whether
// there were none.
func (c *converter) lenient(f func()) bool {
	saved := c.diags
	c.diags = nil
	f()
	ok := len(c.diags) == 0
	c.diags = saved
	return ok
}

func (c *converter) objectMember(t *TypeExpr, member *tree_sitter.Node) {
	before := len(t.Fields)
	defer func() {
		if c.decl && len(c.diags) > 0 {
			t.Fields = t.Fields[:before]
		}
	}()
	{
		switch member.Kind() {
		case "property_signature":
			f := &Field{Pos: c.pos(member), Name: c.propertyName(member.ChildByFieldName("name")), Optional: hasToken(member, "?"), Readonly: hasToken(member, "readonly")}
			if name := member.ChildByFieldName("name"); name != nil && name.Kind() == "computed_property_name" {
				// [key]: T, key a symbol of the program.
				if inner := namedChildren(name); len(inner) == 1 && inner[0].Kind() == "identifier" {
					f.Name, f.Computed = c.text(inner[0]), true
				} else if !c.decl {
					c.unsupported(name, "computed property name (name a const symbol)")
				}
			}
			if typ := member.ChildByFieldName("type"); typ != nil {
				f.Type = c.typeAnnotation(typ)
			}
			t.Fields = append(t.Fields, f)
		case "method_signature":
			// m(x: T): R is the property m: (x: T) => R.
			tp := member.ChildByFieldName("type_parameters")
			fn := &TypeExpr{Pos: c.pos(member), Kind: TypeFunc, Params: c.params(member.ChildByFieldName("parameters"))}
			if tp != nil {
				fn.TypeParams = c.typeParams(tp)
			}
			if ret := member.ChildByFieldName("return_type"); ret != nil {
				fn.Result = c.typeAnnotation(ret)
			} else {
				c.errorf(member, "GODE_TYPE_001", "method %s needs a return type annotation", c.propertyName(member.ChildByFieldName("name")))
				fn.Result = &TypeExpr{Pos: c.pos(member), Kind: TypeName, Name: "void"}
			}
			t.Fields = append(t.Fields, &Field{Pos: c.pos(member), Name: c.propertyName(member.ChildByFieldName("name")), Optional: hasToken(member, "?"), Readonly: true, Type: fn})
		case "call_signature", "construct_signature":
			if !c.decl {
				// An error where the type is used.
				t.Fields = append(t.Fields, &Field{Pos: c.pos(member), Name: "new()", Type: &TypeExpr{Pos: c.pos(member), Kind: TypeUnsupported,
					Name: "unsupported object type member: " + snippet(c.text(member))}})
				return
			}
			// In declaration files, (x: T): R is kept as the field "()"
			// and new (x: T): R as "new()".
			name := "()"
			if member.Kind() == "construct_signature" {
				name = "new()"
			}
			fn := &TypeExpr{Pos: c.pos(member), Kind: TypeFunc, Params: c.params(member.ChildByFieldName("parameters"))}
			if tp := member.ChildByFieldName("type_parameters"); tp != nil {
				fn.TypeParams = c.typeParams(tp)
			}
			if ret := member.ChildByFieldName("return_type"); ret != nil {
				fn.Result = c.typeAnnotation(ret)
			}
			t.Fields = append(t.Fields, &Field{Pos: c.pos(member), Name: name, Type: fn})
		case "comment":
		default:
			c.unsupported(member, "object type member")
		}
	}
}

func (c *converter) propertyName(n *tree_sitter.Node) string {
	if n == nil {
		return ""
	}
	if n.Kind() == "string" {
		return c.stringValue(n)
	}
	return c.text(n)
}

// ---- statements ----

func (c *converter) block(n *tree_sitter.Node) *Block {
	b := &Block{Pos: c.pos(n)}
	if n.Kind() != "statement_block" {
		if s := c.stmt(n); s != nil {
			b.Stmts = append(b.Stmts, s)
		}
		return b
	}
	saved := c.blockLocals
	c.blockLocals = nil
	for _, child := range namedChildren(n) {
		if s := c.stmt(child); s != nil {
			b.Stmts = appendStmt(b.Stmts, s)
		}
	}
	if len(c.blockLocals) > 0 {
		// The block's types, at the top level: the block, and those
		// types, read them by their names there.
		names := c.blockLocals
		rename := func(t *TypeExpr) {
			if t.Kind == TypeName {
				if n, ok := names[t.Name]; ok {
					t.Name = n
				}
			}
		}
		EachTypeExpr(b, rename)
		for _, td := range c.local {
			EachTypeExpr(td, rename)
		}
	}
	c.blockLocals = saved
	return b
}

func (c *converter) stmt(n *tree_sitter.Node) Stmt {
	pos := c.pos(n)
	switch n.Kind() {
	case "comment", "empty_statement":
		return nil
	case "statement_block":
		return c.block(n)
	case "lexical_declaration":
		// let a = 1, b = 2 is one declaration after the other.
		var stmts []Stmt
		for _, d := range namedChildren(n) {
			if d.Kind() != "variable_declarator" {
				continue
			}
			if s := c.varDeclarator(d, n.Child(0).Kind() == "const"); s != nil {
				stmts = appendStmt(stmts, s)
			}
		}
		if len(stmts) == 1 {
			return stmts[0]
		}
		return flat(pos, stmts)
	case "variable_declaration":
		c.unsupported(n, "var declaration (use const or let)")
		return nil
	case "expression_statement":
		inner := namedChildren(n)
		if len(inner) == 0 {
			return nil
		}
		return c.exprStmt(inner[0])
	case "if_statement":
		s := &IfStmt{Pos: pos, Cond: c.expr(n.ChildByFieldName("condition")), Then: c.block(n.ChildByFieldName("consequence"))}
		if alt := n.ChildByFieldName("alternative"); alt != nil {
			inner := namedChildren(alt)[0]
			if inner.Kind() == "if_statement" {
				s.Else = c.stmt(inner)
			} else {
				s.Else = c.block(inner)
			}
		}
		return s
	case "for_statement":
		s := &ForStmt{Pos: pos, Body: c.block(n.ChildByFieldName("body"))}
		if init := n.ChildByFieldName("initializer"); init != nil && init.Kind() != "empty_statement" {
			s.Init = c.stmt(init)
		}
		if cond := n.ChildByFieldName("condition"); cond != nil && cond.Kind() != "empty_statement" {
			if cond.Kind() == "expression_statement" {
				cond = namedChildren(cond)[0]
			}
			s.Cond = c.expr(cond)
		}
		if inc := n.ChildByFieldName("increment"); inc != nil {
			s.Post = c.exprStmt(inc)
		}
		return s
	case "for_in_statement":
		left := n.ChildByFieldName("left")
		s := &ForOfStmt{Pos: pos, In: !hasToken(n, "of")}
		if s.In && left.Kind() != "identifier" {
			c.unsupported(left, "for...in pattern")
			return nil
		}
		switch left.Kind() {
		case "identifier":
			s.Name = c.text(left)
		case "array_pattern", "object_pattern":
			if simpleArrayPattern(left) {
				names, ok := c.arrayPattern(left)
				if !ok {
					return nil
				}
				s.Names = names
				break
			}
			// for (const { a } of xs): each element, destructured.
			s.Name = c.temp("e")
			s.Iter, s.Body = c.expr(n.ChildByFieldName("right")), c.block(n.ChildByFieldName("body"))
			isConst := hasToken(n, "const")
			s.Body.Stmts = append(c.destructure(left, &Ident{Pos: c.pos(left), Name: s.Name}, isConst), s.Body.Stmts...)
			return s
		default:
			c.unsupported(left, "for...of pattern")
			return nil
		}
		s.Iter, s.Body = c.expr(n.ChildByFieldName("right")), c.block(n.ChildByFieldName("body"))
		return s
	case "while_statement":
		return &WhileStmt{Pos: pos, Cond: c.expr(n.ChildByFieldName("condition")), Body: c.block(n.ChildByFieldName("body"))}
	case "do_statement":
		return &WhileStmt{Pos: pos, Do: true, Cond: c.expr(n.ChildByFieldName("condition")), Body: c.block(n.ChildByFieldName("body"))}
	case "switch_statement":
		s := &SwitchStmt{Pos: pos, Disc: c.expr(n.ChildByFieldName("value"))}
		body := n.ChildByFieldName("body")
		for _, cn := range namedChildren(body) {
			if cn.Kind() != "switch_case" && cn.Kind() != "switch_default" {
				continue
			}
			sc := &SwitchCase{Pos: c.pos(cn)}
			value := cn.ChildByFieldName("value")
			if value != nil {
				sc.Test = c.expr(value)
			}
			for _, st := range namedChildren(cn) {
				if value != nil && st.Id() == value.Id() || st.Kind() == "comment" {
					continue
				}
				if x := c.stmt(st); x != nil {
					sc.Body = appendStmt(sc.Body, x)
				}
			}
			s.Cases = append(s.Cases, sc)
		}
		return s
	case "return_statement":
		s := &ReturnStmt{Pos: pos}
		if inner := namedChildren(n); len(inner) > 0 {
			s.Value = c.expr(inner[0])
		}
		return s
	case "break_statement":
		s := &BreakStmt{Pos: pos}
		if l := n.ChildByFieldName("label"); l != nil {
			s.Label = c.text(l)
		}
		return s
	case "continue_statement":
		s := &ContinueStmt{Pos: pos}
		if l := n.ChildByFieldName("label"); l != nil {
			s.Label = c.text(l)
		}
		return s
	case "labeled_statement":
		body := n.ChildByFieldName("body")
		switch body.Kind() {
		case "for_statement", "for_in_statement", "while_statement", "do_statement":
		default:
			c.unsupported(n, "label on a statement that is not a loop")
			return nil
		}
		return &LabeledStmt{Pos: pos, Label: c.text(n.ChildByFieldName("label")), Body: c.stmt(body)}
	case "throw_statement":
		return &ThrowStmt{Pos: pos, Value: c.expr(namedChildren(n)[0])}
	case "try_statement":
		s := &TryStmt{Pos: pos, Body: c.block(n.ChildByFieldName("body"))}
		handler := n.ChildByFieldName("handler")
		if handler != nil {
			if param := handler.ChildByFieldName("parameter"); param != nil {
				s.CatchName = c.text(param)
			}
			s.Catch = c.block(handler.ChildByFieldName("body"))
		}
		if fin := n.ChildByFieldName("finalizer"); fin != nil {
			body := fin.ChildByFieldName("body")
			if body == nil {
				body = namedChildren(fin)[0]
			}
			if s.Catch == nil {
				s.Finally = c.block(body)
				return s
			}
			return &TryStmt{Pos: pos, Body: &Block{Pos: pos, Stmts: []Stmt{s}}, Finally: c.block(body)}
		}
		return s
	case "type_alias_declaration", "interface_declaration":
		// type Outcome = Row | "none", in a function: a type of the file,
		// named for the function's block alone.
		tmp := &File{}
		c.topLevel(tmp, n, false)
		for _, td := range tmp.Types {
			name := fmt.Sprintf("%s__local%d", td.Name, len(c.local)+1)
			if c.blockLocals == nil {
				c.blockLocals = map[string]string{}
			}
			c.blockLocals[td.Name] = name
			td.Name = name
			c.local = append(c.local, td)
		}
		return nil
	case "class_declaration", "abstract_class_declaration":
		return c.unsupportedStmt(n, "class")
	case "function_declaration":
		// function set(key: string, value: string) { ... } in a
		// function: a const of an arrow, where it is written.
		fd := c.funcDecl(n, false, false)
		if fd == nil || len(fd.TypeParams) > 0 || fd.Generator || fd.Body == nil {
			return c.unsupportedStmt(n, "nested generic or generator function declaration (use a top-level function)")
		}
		return &VarStmt{Pos: fd.Pos, Const: true, Name: fd.Name,
			Value: &ArrowFunc{Pos: fd.Pos, Async: fd.Async, Params: fd.Params, Result: fd.Result, Body: fd.Body}}
	}
	c.unsupported(n, "statement")
	return nil
}

// arrayPattern reads [a, , b]: the names by position, "" for a hole.
func (c *converter) arrayPattern(n *tree_sitter.Node) ([]string, bool) {
	names := []string{""}
	for i := uint(0); i < n.ChildCount(); i++ {
		child := n.Child(i)
		switch child.Kind() {
		case "[", "]", "comment":
		case ",":
			names = append(names, "")
		case "identifier":
			names[len(names)-1] = c.text(child)
		default:
			c.unsupported(child, "destructuring element")
			return nil, false
		}
	}
	if names[len(names)-1] == "" {
		names = names[:len(names)-1] // [a, b,] or []
	}
	return names, true
}

func (c *converter) varDeclarator(n *tree_sitter.Node, isConst bool) Stmt {
	s := &VarStmt{Pos: c.pos(n), Const: isConst}
	name := n.ChildByFieldName("name")
	switch name.Kind() {
	case "identifier":
		s.Name = c.text(name)
	case "array_pattern", "object_pattern":
		if simpleArrayPattern(name) {
			names, ok := c.arrayPattern(name)
			if !ok {
				return nil
			}
			if v := n.ChildByFieldName("value"); v != nil && v.Kind() == "array" && n.ChildByFieldName("type") == nil {
				// let [a, b] = [0, 1]: a declaration for each value.
				if decls := c.literalDecls(s.Pos, names, v, isConst); decls != nil {
					return decls
				}
			}
			s.Names = names
			break
		}
		// const { a, b } = v: declarations reading v.
		v := n.ChildByFieldName("value")
		if v == nil || n.ChildByFieldName("type") != nil {
			c.unsupported(name, "destructuring pattern without a value, or with a type")
			return nil
		}
		return flat(s.Pos, c.destructure(name, c.expr(v), isConst))
	default:
		c.unsupported(name, "destructuring pattern")
		return nil
	}
	if t := n.ChildByFieldName("type"); t != nil {
		s.Type = c.typeAnnotation(t)
	}
	if v := n.ChildByFieldName("value"); v != nil {
		s.Value = c.expr(v)
	}
	return s
}

// exprStmt converts an expression used as a statement. Assignments and
// updates become AssignStmt; everything else is an ExprStmt.
func (c *converter) exprStmt(n *tree_sitter.Node) Stmt {
	pos := c.pos(n)
	if n.Kind() == "call_expression" && !optionalCall(n) {
		if s := c.assignStmt(pos, c.expr(n)); s != nil {
			return s
		}
	}
	if n.Kind() == "call_expression" && !optionalCall(n) {
		// (groups[k] ??= []).push(x): the assignment, then the call on
		// its target, read again.
		if fn := n.ChildByFieldName("function"); fn != nil && fn.Kind() == "member_expression" {
			obj := fn.ChildByFieldName("object")
			for obj != nil && obj.Kind() == "parenthesized_expression" && len(namedChildren(obj)) == 1 {
				obj = namedChildren(obj)[0]
			}
			if obj != nil && (obj.Kind() == "augmented_assignment_expression" || obj.Kind() == "assignment_expression") {
				left := obj.ChildByFieldName("left")
				target := c.expr(left)
				var pre []Stmt
				if ix, ok := target.(*IndexExpr); ok && !ix.Optional && isPlace(ix.X) && !isPlace(target) {
					// groups[key(x)] ??= []: the key once, in a constant.
					name := c.temp("key")
					pre = append(pre, &VarStmt{Pos: pos, Const: true, Name: name, Value: ix.Index})
					ix.Index = &Ident{Pos: pos, Name: name}
				}
				if left.Kind() != "array_pattern" && left.Kind() != "object_pattern" && isPlace(target) {
					first := c.exprStmt(obj)
					if a, ok := first.(*AssignStmt); ok && len(pre) > 0 {
						// The assignment reads and sets the same place.
						a.Target = Clone(target)
						if b, ok := a.Value.(*BinaryExpr); ok && (b.Op == "??" || b.Op == "||" || b.Op == "&&") {
							b.X = Clone(target)
						}
					}
					if call, ok := c.expr(n).(*CallExpr); ok {
						if m, ok := call.Fn.(*MemberExpr); ok {
							m.X = target
							return &Block{Pos: pos, Flat: true, Stmts: append(pre, first, &ExprStmt{Pos: pos, X: call})}
						}
					}
				}
			}
		}
	}
	if n.Kind() == "call_expression" && optionalCall(n) {
		// f?.(x) as a statement: if (f != null) f(x).
		if ce, ok := c.expr(n).(*CondExpr); ok {
			return &IfStmt{Pos: pos, Cond: ce.Cond, Then: &Block{Pos: pos, Stmts: []Stmt{&ExprStmt{Pos: pos, X: ce.Then}}}}
		}
		return nil
	}
	switch n.Kind() {
	case "assignment_expression":
		if left := n.ChildByFieldName("left"); left.Kind() == "array_pattern" {
			return c.arrayAssign(pos, left, n.ChildByFieldName("right"))
		}
		return &AssignStmt{Pos: pos, Op: "=", Target: c.expr(n.ChildByFieldName("left")), Value: c.expr(n.ChildByFieldName("right"))}
	case "augmented_assignment_expression":
		op := c.text(n.ChildByFieldName("operator"))
		switch op {
		case "+=", "-=", "*=", "/=", "%=", "**=", "<<=", ">>=", ">>>=", "&=", "|=", "^=":
		case "||=", "&&=", "??=":
			// a ??= b is a = a ?? b: a is read again, as JavaScript does
			// to test it.
			left := n.ChildByFieldName("left")
			v := &BinaryExpr{Pos: pos, Op: op[:2], X: c.expr(left), Y: c.expr(n.ChildByFieldName("right"))}
			return &AssignStmt{Pos: pos, Op: "=", Target: c.expr(left), Value: v}
		default:
			c.unsupported(n, "assignment operator "+op)
		}
		return &AssignStmt{Pos: pos, Op: op, Target: c.expr(n.ChildByFieldName("left")), Value: c.expr(n.ChildByFieldName("right"))}
	case "update_expression":
		op := "+="
		if c.text(n.ChildByFieldName("operator")) == "--" {
			op = "-="
		}
		return &AssignStmt{Pos: pos, Op: op, Target: c.expr(n.ChildByFieldName("argument")), Value: &NumberLit{Pos: pos, Text: "1", Value: 1}}
	case "sequence_expression":
		c.unsupported(n, "comma expression")
		return nil
	}
	return &ExprStmt{Pos: pos, X: c.expr(n)}
}

// ---- expressions ----

func (c *converter) expr(n *tree_sitter.Node) Expr {
	if n == nil {
		return nil
	}
	pos := c.pos(n)
	switch n.Kind() {
	case "parenthesized_expression":
		x := c.expr(namedChildren(n)[0])
		delete(c.tails, x) // (a - b!).c is as written
		delete(c.loose, x)
		if c.parens == nil {
			c.parens = map[Expr]bool{}
		}
		c.parens[x] = true
		return x
	case "identifier", "shorthand_property_identifier":
		if c.text(n) == "undefined" {
			return &NullLit{Pos: pos, Undefined: true}
		}
		return &Ident{Pos: pos, Name: c.text(n)}
	case "instantiation_expression":
		// rows.map(toStored<TSnapshot>): the instance of a generic
		// function, as a value.
		fn, args := n.ChildByFieldName("function"), n.ChildByFieldName("type_arguments")
		if inner := namedChildren(n); fn == nil && len(inner) > 0 {
			fn = inner[0]
		}
		if fn != nil && fn.Kind() == "identifier" && args != nil {
			id := &Ident{Pos: pos, Name: c.text(fn)}
			for _, a := range namedChildren(args) {
				id.TypeArgs = append(id.TypeArgs, c.typeExpr(a))
			}
			return id
		}
	case "undefined":
		return &NullLit{Pos: pos, Undefined: true}
	case "jsx_element", "jsx_self_closing_element":
		return c.jsx(n)
	case "null":
		return &NullLit{Pos: pos}
	case "true", "false":
		return &BoolLit{Pos: pos, Value: n.Kind() == "true"}
	case "number":
		if text := c.text(n); strings.HasSuffix(text, "n") && !strings.HasPrefix(text, "0x") && !strings.HasPrefix(text, "0X") || strings.HasSuffix(text, "n") && len(text) > 2 && strings.HasPrefix(strings.ToLower(text), "0x") {
			// 2n, 0xffn: a bigint.
			digits := strings.ReplaceAll(strings.TrimSuffix(text, "n"), "_", "")
			if v, ok := new(big.Int).SetString(digits, 0); ok {
				return &NumberLit{Pos: pos, Text: v.String(), BigInt: true}
			}
			c.errorf(n, "GODE_PARSE_001", "invalid bigint %q", text)
			return &NumberLit{Pos: pos, Text: "0", BigInt: true}
		}
		value, ok := parseNumber(c.text(n))
		if !ok {
			c.errorf(n, "GODE_PARSE_001", "invalid number %q", c.text(n))
		}
		return &NumberLit{Pos: pos, Text: c.text(n), Value: value}
	case "string":
		return &StringLit{Pos: pos, Value: c.stringValue(n)}
	case "regex":
		lit := &RegexLit{Pos: pos}
		if p := n.ChildByFieldName("pattern"); p != nil {
			lit.Pattern = c.text(p)
		}
		if f := n.ChildByFieldName("flags"); f != nil {
			lit.Flags = c.text(f)
		}
		return lit
	case "template_string":
		return c.template(n)
	case "binary_expression":
		op := c.text(n.ChildByFieldName("operator"))
		switch op {
		case "+", "-", "*", "/", "%", "**", "==", "!=", "===", "!==", "<", "<=", ">", ">=", "&&", "||", "??", "instanceof",
			"<<", ">>", ">>>", "&", "|", "^", "in":
		default:
			c.unsupported(n, "operator "+op)
		}
		return c.binary(pos, op, c.expr(n.ChildByFieldName("left")), c.expr(n.ChildByFieldName("right")))
	case "unary_expression":
		op := c.text(n.ChildByFieldName("operator"))
		switch op {
		case "!", "-", "+", "typeof", "~", "delete":
		case "void":
			// void 0: undefined.
			switch arg := n.ChildByFieldName("argument"); arg.Kind() {
			case "number", "string", "true", "false", "null", "undefined":
				return &NullLit{Pos: pos, Undefined: true}
			}
			// void f(): f(), its value dropped, as x as void is.
			return &AssertExpr{Pos: pos, X: c.expr(n.ChildByFieldName("argument")), Op: "as", Type: &TypeExpr{Pos: pos, Kind: TypeName, Name: "void"}}
		default:
			c.unsupported(n, "operator "+op)
		}
		return &UnaryExpr{Pos: pos, Op: op, X: c.expr(n.ChildByFieldName("argument"))}
	case "ternary_expression":
		return &CondExpr{Pos: pos, Cond: c.expr(n.ChildByFieldName("condition")), Then: c.expr(n.ChildByFieldName("consequence")), Else: c.expr(n.ChildByFieldName("alternative"))}
	case "member_expression":
		property := n.ChildByFieldName("property")
		if obj := n.ChildByFieldName("object"); obj != nil && obj.Kind() == "identifier" && c.text(obj) == "globalThis" &&
			n.ChildByFieldName("optional_chain") == nil && globalFuncs[c.text(property)] {
			// globalThis.setTimeout(...): the global function.
			return &Ident{Pos: pos, Name: c.text(property)}
		}
		return c.postfix(c.expr(n.ChildByFieldName("object")), func(x Expr) Expr {
			return &MemberExpr{Pos: x.ExprPos(), X: x, Name: c.text(property), Optional: n.ChildByFieldName("optional_chain") != nil}
		})
	case "subscript_expression":
		index := c.expr(n.ChildByFieldName("index"))
		return c.postfix(c.expr(n.ChildByFieldName("object")), func(x Expr) Expr {
			return &IndexExpr{Pos: x.ExprPos(), X: x, Index: index, Optional: n.ChildByFieldName("optional_chain") != nil}
		})
	case "call_expression":
		if optionalCall(n) {
			return c.optionalCall(n)
		}
		fn := n.ChildByFieldName("function")
		args := n.ChildByFieldName("arguments")
		if fn != nil && fn.Kind() == "import" && args != nil {
			// import("x"): a name dynamicImports makes the module's.
			if a := namedChildren(args); len(a) == 1 && a[0].Kind() == "string" {
				if c.imports == nil {
					c.imports = map[string]string{}
				}
				name := c.temp("import")
				src := c.text(a[0])
				c.imports[name] = moduleName(src[1 : len(src)-1])
				return &Ident{Pos: pos, Name: name}
			}
			c.unsupported(n, "import() of a module not named by a string")
			return &NullLit{Pos: pos}
		}
		if args != nil && args.Kind() == "template_string" && c.text(fn) == "String.raw" {
			// String.raw`a\n${x}`: the template as written, escapes kept.
			return c.templateOf(args, true)
		}
		if args != nil && args.Kind() == "template_string" {
			return c.taggedTemplate(n, fn, args)
		}
		if args == nil || args.Kind() != "arguments" {
			c.unsupported(n, "tagged template")
			return &CallExpr{Pos: pos, Fn: c.expr(fn)}
		}
		typeArgs := n.ChildByFieldName("type_arguments")
		if fn.Kind() == "instantiation_expression" {
			// r.json<{ title: string }>(), as tree-sitter reads it:
			// (r.json<...>)().
			if inner := fn.ChildByFieldName("function"); inner != nil {
				typeArgs = fn.ChildByFieldName("type_arguments")
				fn = inner
			}
		}
		awaited := false
		if fn.Kind() == "await_expression" && typeArgs != nil && len(namedChildren(fn)) == 1 {
			// await r.json<T>(), which tree-sitter reads as
			// (await r.json)<T>(): the await of the call.
			fn, awaited = namedChildren(fn)[0], true
		}
		callee := c.expr(fn)
		call := &CallExpr{Pos: pos}
		for _, ta := range namedChildren(typeArgs) {
			call.TypeArgs = append(call.TypeArgs, c.typeExpr(ta))
		}
		for _, arg := range namedChildren(args) {
			if arg.Kind() == "spread_element" {
				call.Args = append(call.Args, &SpreadExpr{Pos: c.pos(arg), X: c.expr(namedChildren(arg)[0])})
				continue
			}
			call.Args = append(call.Args, c.expr(arg))
		}
		if obj := objectAssign(callee, call.Args); obj != nil {
			return obj
		}
		if awaited {
			call.Fn = callee
			return &AwaitExpr{Pos: pos, X: call}
		}
		return c.postfix(callee, func(x Expr) Expr {
			call.Fn = x
			if c.tails[callee] != nil {
				call.Pos = x.ExprPos()
			}
			return call
		})
	case "new_expression":
		ctor := n.ChildByFieldName("constructor")
		e := &NewExpr{Pos: pos, Name: c.text(ctor)}
		for _, ta := range namedChildren(n.ChildByFieldName("type_arguments")) {
			e.TypeArgs = append(e.TypeArgs, c.typeExpr(ta))
		}
		if args := n.ChildByFieldName("arguments"); args != nil {
			for _, arg := range namedChildren(args) {
				if arg.Kind() == "spread_element" {
					e.Args = append(e.Args, &SpreadExpr{Pos: c.pos(arg), X: c.expr(namedChildren(arg)[0])})
					continue
				}
				e.Args = append(e.Args, c.expr(arg))
			}
		}
		return e
	case "await_expression":
		return awaitOf(pos, c.expr(namedChildren(n)[0]))
	case "yield_expression":
		y := &YieldExpr{Pos: pos, Delegate: hasToken(n, "*")}
		if args := namedChildren(n); len(args) > 0 {
			y.X = c.expr(args[0])
		}
		return y
	case "object":
		obj := &ObjectLit{Pos: pos}
		for _, prop := range namedChildren(n) {
			switch prop.Kind() {
			case "pair":
				key := prop.ChildByFieldName("key")
				if key.Kind() == "computed_property_name" && len(namedChildren(key)) == 1 {
					inner := namedChildren(key)[0]
					switch inner.Kind() {
					case "string", "number":
						obj.Props = append(obj.Props, &Prop{Pos: c.pos(prop), Key: c.propertyName(inner), Value: c.expr(prop.ChildByFieldName("value"))})
					default:
						obj.Props = append(obj.Props, &Prop{Pos: c.pos(prop), KeyExpr: c.expr(inner), Value: c.expr(prop.ChildByFieldName("value"))})
					}
					continue
				}
				obj.Props = append(obj.Props, &Prop{Pos: c.pos(prop), Key: c.propertyName(key), Value: c.expr(prop.ChildByFieldName("value"))})
			case "shorthand_property_identifier":
				obj.Props = append(obj.Props, &Prop{Pos: c.pos(prop), Key: c.text(prop), Value: &Ident{Pos: c.pos(prop), Name: c.text(prop)}})
			case "spread_element":
				v := c.expr(namedChildren(prop)[0])
				if b, ok := v.(*BinaryExpr); ok && (b.Op == "??" || b.Op == "||") {
					if o, ok := b.Y.(*ObjectLit); ok && len(o.Props) == 0 {
						// ...(x ?? {}): ...x, which spreads nothing of
						// undefined, null or another falsy value as {} does.
						v = b.X
					}
				}
				obj.Props = append(obj.Props, &Prop{Pos: c.pos(prop), Spread: true, Value: v})
			case "method_definition":
				// read(input) { ... }: the property holds the function, an
				// arrow, as it does not read this.
				name, body := prop.ChildByFieldName("name"), prop.ChildByFieldName("body")
				getter := hasToken(prop, "get") && name != nil && name.Kind() == "property_identifier" && len(namedChildren(prop.ChildByFieldName("parameters"))) == 0
				if name == nil || body == nil || name.Kind() != "property_identifier" || hasToken(prop, "get") && !getter || hasToken(prop, "set") || hasToken(prop, "*") || usesThis(body) {
					c.unsupported(prop, "object member")
					continue
				}
				fn := &ArrowFunc{Pos: c.pos(prop), Async: hasToken(prop, "async"), Params: c.params(prop.ChildByFieldName("parameters")), Body: c.block(body)}
				if tp := prop.ChildByFieldName("type_parameters"); tp != nil {
					fn.TypeParams = c.typeParams(tp)
				}
				if ret := prop.ChildByFieldName("return_type"); ret != nil {
					fn.Result = c.typeAnnotation(ret)
				}
				obj.Props = append(obj.Props, &Prop{Pos: c.pos(prop), Key: c.text(name), Value: fn, Getter: getter})
			case "comment":
			default:
				c.unsupported(prop, "object member")
			}
		}
		return obj
	case "array":
		arr := &ArrayLit{Pos: pos}
		for _, elem := range namedChildren(n) {
			if elem.Kind() == "spread_element" {
				arr.Elems = append(arr.Elems, &SpreadExpr{Pos: c.pos(elem), X: c.expr(namedChildren(elem)[0])})
				continue
			}
			arr.Elems = append(arr.Elems, c.expr(elem))
		}
		return arr
	case "arrow_function":
		fn := &ArrowFunc{Pos: pos, Async: hasToken(n, "async")}
		if single := n.ChildByFieldName("parameter"); single != nil {
			fn.Params = []*Param{{Pos: c.pos(single), Name: c.text(single)}}
		} else {
			fn.Params = c.params(n.ChildByFieldName("parameters"))
		}
		if ret := n.ChildByFieldName("return_type"); ret != nil {
			fn.Result = c.typeAnnotation(ret)
		}
		body := n.ChildByFieldName("body")
		if body.Kind() == "statement_block" {
			fn.Body = c.block(body)
		} else {
			fn.Expr = c.expr(body)
			if call, ok := fn.Expr.(*CallExpr); ok && !fn.Async && fn.Result == nil && isPromiseAllCall(call) {
				// () => Promise.all([a(), b()]): a function returning the
				// promise is, to whoever awaits it, async () => await
				// Promise.all([a(), b()]).
				fn.Async = true
				fn.Expr = &AwaitExpr{Pos: call.Pos, X: call}
			}
		}
		return fn
	case "as_expression", "satisfies_expression":
		kids := namedChildren(n)
		a := &AssertExpr{Pos: pos, X: c.expr(kids[0]), Op: "as"}
		if n.Kind() == "satisfies_expression" {
			a.Op = "satisfies"
		}
		if len(kids) < 2 || strings.TrimSpace(c.text(n)[kids[0].EndByte()-n.StartByte():]) == "as const" {
			a.Op = "const"
			return a
		}
		a.Type = c.typeExpr(kids[1])
		return a
	case "non_null_expression":
		inner := namedChildren(n)[0]
		x := c.expr(inner)
		k := inner.Kind()
		if slot := c.rightmost(x); slot != nil && (k == "binary_expression" || k == "unary_expression") && c.tails[x] == nil {
			// a - b!: tree-sitter reads (a - b)!, TypeScript a - (b!).
			*slot = &AssertExpr{Pos: (*slot).ExprPos(), X: *slot, Op: "!"}
			if c.tails == nil {
				c.tails, c.loose = map[Expr]*Expr{}, map[Expr]bool{}
			}
			c.tails[x] = slot
			c.loose[x] = true
			return x
		}
		return c.postfix(x, func(x Expr) Expr { return &AssertExpr{Pos: x.ExprPos(), X: x, Op: "!"} })
	case "this":
		return &Ident{Pos: pos, Name: "this"}
	case "super":
		return &Ident{Pos: pos, Name: "super"}
	case "meta_property":
		if c.text(n) == "new.target" {
			// In a constructor, the class new made: this.constructor,
			// whose name (new.target.name) is what programs read.
			return &MemberExpr{Pos: pos, X: &Ident{Pos: pos, Name: "this"}, Name: "constructor"}
		}
		if c.text(n) == "import.meta" && !c.decl {
			// Of the module's file: its url, filename and dirname.
			c.importMeta = true
			file := c.path
			if abs, err := filepath.Abs(file); err == nil {
				file = abs
			}
			return &CallExpr{Pos: pos, Fn: &Ident{Pos: pos, Name: "__godeImportMeta"}, Args: []Expr{&StringLit{Pos: pos, Value: filepath.ToSlash(file)}}}
		}
		c.unsupported(n, c.text(n))
		return &NullLit{Pos: pos}
	case "function_expression":
		if fn := c.functionExpr(n); fn != nil {
			return fn
		}
		c.unsupported(n, "function expression (use an arrow function)")
		return &NullLit{Pos: pos}
	case "assignment_expression", "augmented_assignment_expression", "update_expression":
		s, ok := c.exprStmt(n).(*AssignStmt)
		if !ok {
			return &NullLit{Pos: pos}
		}
		postfix := false
		if n.Kind() == "update_expression" {
			// x++ has its argument first; ++x its operator.
			postfix = n.ChildByFieldName("argument").StartByte() < n.ChildByFieldName("operator").StartByte()
		}
		return &AssignExpr{Pos: pos, Assign: s, Postfix: postfix}
	}
	c.unsupported(n, "expression")
	return &NullLit{Pos: pos}
}

func (c *converter) template(n *tree_sitter.Node) Expr { return c.templateOf(n, false) }

// templateOf reads a template string, its escapes resolved or, raw, as
// written.
// functionExpr reads function name(...) { ... }, an expression, as the
// arrow function it is when it reads no this, arguments nor its own name;
// nil otherwise.
func (c *converter) functionExpr(n *tree_sitter.Node) *ArrowFunc {
	name := ""
	if id := n.ChildByFieldName("name"); id != nil {
		name = c.text(id)
	}
	body := n.ChildByFieldName("body")
	if body == nil {
		return nil
	}
	uses := false
	var visit func(x *tree_sitter.Node)
	visit = func(x *tree_sitter.Node) {
		if uses {
			return
		}
		switch x.Kind() {
		case "this":
			uses = true
			return
		case "identifier":
			if t := c.text(x); t == "arguments" || t == name && name != "" {
				uses = true
				return
			}
		case "function_expression", "function_declaration", "class_body", "method_definition":
			// Their this and arguments are their own.
			return
		}
		for _, ch := range namedChildren(x) {
			visit(ch)
		}
	}
	visit(body)
	if uses {
		return nil
	}
	fn := &ArrowFunc{Pos: c.pos(n), Async: hasToken(n, "async"), Params: c.params(n.ChildByFieldName("parameters"))}
	if ret := n.ChildByFieldName("return_type"); ret != nil {
		fn.Result = c.typeAnnotation(ret)
	}
	fn.Body = c.block(body)
	return fn
}

// declareGlobal reads the vars of declare global { var x: T }, and its
// interfaces and types (interface Window { ... }), declared types of the
// file.
func (c *converter) declareGlobal(file *File, block *tree_sitter.Node) {
	for _, d := range namedChildren(block) {
		if d.Kind() == "interface_declaration" || d.Kind() == "type_alias_declaration" {
			before := len(file.Types)
			c.topLevel(file, d, false)
			for _, t := range file.Types[before:] {
				t.Declare = true
			}
			continue
		}
		if d.Kind() != "variable_declaration" && d.Kind() != "lexical_declaration" {
			if d.Kind() != "comment" {
				c.unsupported(d, "declare global member")
			}
			continue
		}
		for _, v := range namedChildren(d) {
			if v.Kind() != "variable_declarator" {
				continue
			}
			id := v.ChildByFieldName("name")
			if id == nil || id.Kind() != "identifier" {
				c.unsupported(v, "declare global member")
				continue
			}
			vs := &VarStmt{Pos: c.pos(v), Name: c.text(id)}
			if t := v.ChildByFieldName("type"); t != nil {
				vs.Type = c.typeAnnotation(t)
			}
			c.globals = append(c.globals, vs)
		}
	}
}

// globalVars makes the vars of declare global the file's: a let of each,
// which globalThis.x reads and sets. The program is one process: the
// var is the program's (another file that reads globalThis.x is not
// supported).
func (c *converter) globalVars(file *File) {
	if len(c.globals) == 0 {
		return
	}
	names := map[string]bool{}
	for _, g := range c.globals {
		names[g.Name] = true
	}
	Rewrite(file, func(e Expr) Expr {
		if m, ok := e.(*MemberExpr); ok && names[m.Name] {
			if id, ok := m.X.(*Ident); ok && id.Name == "globalThis" {
				return &Ident{Pos: m.Pos, Name: m.Name}
			}
		}
		return e
	})
	var decls []Stmt
	for _, g := range c.globals {
		decls = append(decls, g)
	}
	file.Stmts = append(decls, file.Stmts...)
}

// taggedTemplate is tag`a${x}b`, a call of tag with the template's
// strings, ["a", "b"], and its values, x: Tagged marks it.
func (c *converter) taggedTemplate(n, fn, args *tree_sitter.Node) Expr {
	pos := c.pos(n)
	t := c.templateOf(args, false).(*TemplateLit)
	strs := &ArrayLit{Pos: c.pos(args)}
	for _, part := range t.Parts {
		strs.Elems = append(strs.Elems, &StringLit{Pos: c.pos(args), Value: part})
	}
	call := &CallExpr{Pos: pos, Args: append([]Expr{strs}, t.Exprs...), Tagged: true}
	if fn.Kind() == "instantiation_expression" {
		if inner := fn.ChildByFieldName("function"); inner != nil {
			if ta := fn.ChildByFieldName("type_arguments"); ta != nil {
				for _, x := range namedChildren(ta) {
					call.TypeArgs = append(call.TypeArgs, c.typeExpr(x))
				}
			}
			fn = inner
		}
	}
	if ta := n.ChildByFieldName("type_arguments"); ta != nil {
		for _, x := range namedChildren(ta) {
			call.TypeArgs = append(call.TypeArgs, c.typeExpr(x))
		}
	}
	if text, ok := c.tagTypes[args.StartByte()]; ok {
		call.TypeArgs = append(call.TypeArgs, c.typeArgsOf(n, text)...)
	}
	call.Fn = c.expr(fn)
	return call
}

// typeArgsOf reads text, the type arguments of a tagged template that
// tagTypeArgs took out, as types: their positions are n's.
func (c *converter) typeArgsOf(n *tree_sitter.Node, text string) []*TypeExpr {
	src := []byte("type gode_T = f<" + text + ">\n")
	p := tree_sitter.NewParser()
	defer p.Close()
	if err := p.SetLanguage(tsLanguage); err != nil {
		return nil
	}
	tree := p.Parse(src, nil)
	if tree == nil {
		return nil
	}
	defer tree.Close()
	var out []*TypeExpr
	sub := &converter{path: c.path, src: src, decl: c.decl}
	var find func(x *tree_sitter.Node)
	find = func(x *tree_sitter.Node) {
		if x.Kind() == "type_arguments" && out == nil {
			for _, a := range namedChildren(x) {
				t := sub.typeExpr(a)
				out = append(out, t)
			}
			return
		}
		for _, ch := range namedChildren(x) {
			find(ch)
		}
	}
	find(tree.RootNode())
	pos := c.pos(n)
	for _, t := range out {
		setTypePos(t, pos)
	}
	c.diags = append(c.diags, sub.diags...)
	return out
}

// setTypePos gives t and the types in it the position pos.
func setTypePos(t *TypeExpr, pos Pos) {
	if t == nil {
		return
	}
	t.Pos = pos
	setTypePos(t.Elem, pos)
	setTypePos(t.Result, pos)
	for _, x := range t.Args {
		setTypePos(x, pos)
	}
	for _, x := range t.Members {
		setTypePos(x, pos)
	}
	for _, f := range t.Fields {
		setTypePos(f.Type, pos)
	}
	for _, p := range t.Params {
		setTypePos(p.Type, pos)
	}
}

// misreadTags reports a tagged template with type arguments that
// tree-sitter read without an error, but as the tag of what is before it:
// (t) =>\n t.q<Row[]>`...` as a call of the arrow.
func misreadTags(root *tree_sitter.Node, src []byte) bool {
	_, args := tagTypeArgs(src)
	for at := range args {
		n := root.DescendantForByteRange(at, at+1)
		for n != nil && n.Kind() != "template_string" {
			n = n.Parent()
		}
		if n == nil {
			continue
		}
		call := n.Parent()
		if call == nil || call.Kind() != "call_expression" {
			return true
		}
		if fn := call.ChildByFieldName("function"); fn == nil || fn.Kind() != "instantiation_expression" {
			return true
		}
	}
	return false
}

// tagTypeArgs is src with the type arguments of its tagged templates,
// tag<T>`...`, written as spaces, and their text by where the template
// starts.
func tagTypeArgs(src []byte) ([]byte, map[uint]string) {
	out := append([]byte(nil), src...)
	args := map[uint]string{}
	for _, i := range openingBackticks(src) {
		j := i - 1
		for j >= 0 && (src[j] == ' ' || src[j] == '\t' || src[j] == '\n' || src[j] == '\r') {
			j--
		}
		if j < 0 || src[j] != '>' {
			continue
		}
		// The < it closes.
		depth, braces, k := 0, 0, j
		for ; k >= 0; k-- {
			switch src[k] {
			case '>':
				if k > 0 && src[k-1] == '=' {
					continue // =>
				}
				depth++
			case '<':
				depth--
			case '}':
				braces++
			case '{':
				braces--
			case ';':
				// { a: string; b: number }, a type's.
				if braces <= 0 {
					k = -1
				}
			case '`':
				k = -1
			}
			if depth == 0 || k < 0 {
				break
			}
		}
		if k <= 0 || depth != 0 {
			continue
		}
		prev := src[k-1]
		if !(prev == '_' || prev == '$' || prev == ')' || prev == ']' || prev >= 'a' && prev <= 'z' || prev >= 'A' && prev <= 'Z' || prev >= '0' && prev <= '9') {
			continue
		}
		args[uint(i)] = string(src[k+1 : j])
		for x := k; x <= j; x++ {
			if out[x] != '\n' {
				out[x] = ' '
			}
		}
	}
	return out, args
}

// openingBackticks are where src's template strings start: the backticks
// of its code, not those in strings, comments and templates, nor those
// that end a template.
func openingBackticks(src []byte) []int {
	var out []int
	inTemplate := false
	braces := 0
	var resume []int // the brace depth a ${ of a template ends at
	for i := 0; i < len(src); i++ {
		ch := src[i]
		if inTemplate {
			switch {
			case ch == '\\':
				i++
			case ch == '`':
				inTemplate = false
			case ch == '$' && i+1 < len(src) && src[i+1] == '{':
				resume = append(resume, braces)
				braces++
				inTemplate = false
				i++
			}
			continue
		}
		switch {
		case ch == '/' && i+1 < len(src) && src[i+1] == '/':
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case ch == '/' && i+1 < len(src) && src[i+1] == '*':
			i += 2
			for i+1 < len(src) && !(src[i] == '*' && src[i+1] == '/') {
				i++
			}
			i++
		case ch == '\'' || ch == '"':
			for i++; i < len(src) && src[i] != ch && src[i] != '\n'; i++ {
				if src[i] == '\\' {
					i++
				}
			}
		case ch == '`':
			out = append(out, i)
			inTemplate = true
		case ch == '{':
			braces++
		case ch == '}':
			braces--
			if n := len(resume); n > 0 && resume[n-1] == braces {
				resume = resume[:n-1]
				inTemplate = true
			}
		}
	}
	return out
}

func (c *converter) templateOf(n *tree_sitter.Node, raw bool) Expr {
	t := &TemplateLit{Pos: c.pos(n)}
	var part strings.Builder
	for _, child := range namedChildren(n) {
		switch child.Kind() {
		case "string_fragment":
			part.WriteString(c.text(child))
		case "escape_sequence":
			if raw {
				part.WriteString(c.text(child))
				continue
			}
			part.WriteString(cookEscape(c.text(child)))
		case "template_substitution":
			t.Parts = append(t.Parts, part.String())
			part.Reset()
			t.Exprs = append(t.Exprs, c.expr(namedChildren(child)[0]))
		}
	}
	t.Parts = append(t.Parts, part.String())
	return t
}

// moduleName is the module an import names: next/server.js is next's
// file of next/server, the module next/server.
func moduleName(source string) string {
	if strings.HasPrefix(source, "next/") && strings.HasSuffix(source, ".js") && !strings.Contains(strings.TrimPrefix(source, "next/"), "/") {
		return strings.TrimSuffix(source, ".js")
	}
	return source
}

func (c *converter) stringValue(n *tree_sitter.Node) string {
	var b strings.Builder
	for _, child := range namedChildren(n) {
		switch child.Kind() {
		case "string_fragment":
			b.WriteString(c.text(child))
		case "escape_sequence":
			b.WriteString(cookEscape(c.text(child)))
		}
	}
	return b.String()
}

// cookEscape resolves one JavaScript escape sequence such as \n or é.
func cookEscape(seq string) string {
	if len(seq) < 2 {
		return seq
	}
	switch seq[1] {
	case 'n':
		return "\n"
	case 't':
		return "\t"
	case 'r':
		return "\r"
	case 'b':
		return "\b"
	case 'f':
		return "\f"
	case 'v':
		return "\v"
	case '0':
		return "\x00"
	case 'x':
		if v, err := strconv.ParseUint(seq[2:], 16, 32); err == nil {
			return string(rune(v))
		}
	case 'u':
		hex := strings.TrimSuffix(strings.TrimPrefix(seq[2:], "{"), "}")
		if v, err := strconv.ParseUint(hex, 16, 32); err == nil && utf8.ValidRune(rune(v)) {
			return string(rune(v))
		}
	case '\n':
		return ""
	}
	return seq[1:]
}

func parseNumber(text string) (float64, bool) {
	clean := strings.ReplaceAll(text, "_", "")
	lower := strings.ToLower(clean)
	for _, prefix := range []struct {
		p    string
		base int
	}{{"0x", 16}, {"0o", 8}, {"0b", 2}} {
		if strings.HasPrefix(lower, prefix.p) {
			v, err := strconv.ParseUint(lower[2:], prefix.base, 64)
			return float64(v), err == nil
		}
	}
	v, err := strconv.ParseFloat(clean, 64)
	return v, err == nil
}

func namedChildren(n *tree_sitter.Node) []*tree_sitter.Node {
	if n == nil {
		return nil
	}
	out := make([]*tree_sitter.Node, 0, n.NamedChildCount())
	for i := uint(0); i < n.NamedChildCount(); i++ {
		child := n.NamedChild(i)
		if child.Kind() == "comment" {
			continue
		}
		out = append(out, child)
	}
	return out
}

// hasToken reports whether n has a direct anonymous child with this text,
// such as the async keyword or the ? of an optional property.
func hasToken(n *tree_sitter.Node, token string) bool {
	for i := uint(0); i < n.ChildCount(); i++ {
		child := n.Child(i)
		if !child.IsNamed() && child.Kind() == token {
			return true
		}
	}
	return false
}

func firstErrorNode(n *tree_sitter.Node) *tree_sitter.Node {
	if n.IsError() || n.IsMissing() {
		return n
	}
	for i := uint(0); i < n.ChildCount(); i++ {
		child := n.Child(i)
		if child.HasError() || child.IsMissing() {
			return firstErrorNode(child)
		}
	}
	return n
}

func snippet(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if len(text) > 60 {
		return text[:57] + "..."
	}
	return text
}

// objectAssign is Object.assign({}, a, b) as the object literal
// {...a, ...b}: a new object with their properties, later ones first.
// nil for other calls, and when the target is not a new object.
func objectAssign(fn Expr, args []Expr) Expr {
	m, ok := fn.(*MemberExpr)
	if !ok || m.Name != "assign" || len(args) < 2 {
		return nil
	}
	if id, ok := m.X.(*Ident); !ok || id.Name != "Object" {
		return nil
	}
	target, ok := args[0].(*ObjectLit)
	if !ok || len(target.Props) > 0 {
		return nil
	}
	out := &ObjectLit{Pos: m.Pos}
	for _, a := range args[1:] {
		if lit, ok := a.(*ObjectLit); ok {
			out.Props = append(out.Props, lit.Props...)
			continue
		}
		out.Props = append(out.Props, &Prop{Pos: a.ExprPos(), Value: a, Spread: true})
	}
	return out
}

// optionalCall reports whether n is f?.(...).
func optionalCall(n *tree_sitter.Node) bool {
	for i := uint(0); i < n.ChildCount(); i++ {
		if ch := n.Child(i); ch != nil && (ch.Kind() == "optional_chain" || ch.Kind() == "?.") {
			return true
		}
	}
	return false
}

// optionalCall reads f?.(x) of a name or a property path f, which may
// be undefined: f != null ? f(x) : undefined, f read again as JavaScript
// reads it once (a path has no effects).
func (c *converter) optionalCall(n *tree_sitter.Node) Expr {
	pos := c.pos(n)
	fn := n.ChildByFieldName("function")
	args := n.ChildByFieldName("arguments")
	callee := c.expr(fn)
	if m, ok := callee.(*MemberExpr); ok && args != nil && args.Kind() == "arguments" && !isOptionalPath(callee) && len(optionalLinks(callee)) == 0 && !hasAwait(args) {
		// state().resolve?.(id): the object read once, by an arrow
		// called with it, ((o) => o.resolve != null ? o.resolve(id) :
		// undefined)(state()).
		c.temps++
		o := &Ident{Pos: pos, Name: fmt.Sprintf("__godeOpt%d", c.temps)}
		method := func() Expr { return &MemberExpr{Pos: m.Pos, X: &Ident{Pos: pos, Name: o.Name}, Name: m.Name} }
		call := &CallExpr{Pos: pos, Fn: method()}
		for _, arg := range namedChildren(args) {
			if arg.Kind() == "spread_element" {
				call.Args = append(call.Args, &SpreadExpr{Pos: c.pos(arg), X: c.expr(namedChildren(arg)[0])})
				continue
			}
			call.Args = append(call.Args, c.expr(arg))
		}
		body := &CondExpr{Pos: pos, Cond: &BinaryExpr{Pos: pos, Op: "!=", X: method(), Y: &NullLit{Pos: pos}}, Then: call, Else: &NullLit{Pos: pos, Undefined: true}}
		return &CallExpr{Pos: pos, Fn: &ArrowFunc{Pos: pos, Params: []*Param{{Pos: pos, Name: o.Name}}, Expr: body}, Args: []Expr{m.X}}
	}
	if args == nil || args.Kind() != "arguments" || !isOptionalPath(callee) {
		c.unsupported(n, "optional call of something other than a name or a property, as f?.(x) or obj.onDone?.()")
		return &NullLit{Pos: pos, Undefined: true}
	}
	call := &CallExpr{Pos: pos, Fn: callee}
	for _, arg := range namedChildren(args) {
		if arg.Kind() == "spread_element" {
			call.Args = append(call.Args, &SpreadExpr{Pos: c.pos(arg), X: c.expr(namedChildren(arg)[0])})
			continue
		}
		call.Args = append(call.Args, c.expr(arg))
	}
	// a?.b?.(x): a != null && a.b != null ? a.b(x) : undefined, each
	// part read anew.
	optionals := len(optionalLinks(callee))
	plainPath(callee)
	var cond Expr
	for j := optionals - 1; j >= -1; j-- {
		fresh := c.expr(fn)
		links := optionalLinks(fresh)
		plainPath(fresh)
		part := fresh
		if j >= 0 {
			part = links[j].X
		}
		test := Expr(&BinaryExpr{Pos: pos, Op: "!=", X: part, Y: &NullLit{Pos: pos}})
		if cond != nil {
			test = &BinaryExpr{Pos: pos, Op: "&&", X: cond, Y: test}
		}
		cond = test
	}
	return &CondExpr{Pos: pos, Cond: cond, Then: call, Else: &NullLit{Pos: pos, Undefined: true}}
}

// isOptionalPath reports whether e is a name or a chain of properties of
// one, some read with ?., as context.logger?.info.
// AwaitOf is awaitOf, for the checker's own awaits.
func AwaitOf(pos Pos, x Expr) Expr { return awaitOf(pos, x) }

// isPromiseAllCall reports a call of Promise.all.
func isPromiseAllCall(call *CallExpr) bool {
	m, ok := call.Fn.(*MemberExpr)
	if !ok || m.Name != "all" || m.Optional {
		return false
	}
	id, ok := m.X.(*Ident)
	return ok && id.Name == "Promise"
}

// awaitOf is await x. Of a conditional, await (ok ? f() :
// Promise.resolve(null)), it is the conditional of each branch awaited,
// which JavaScript runs alike: the condition, then the branch it picks,
// awaited.
func awaitOf(pos Pos, x Expr) Expr {
	if cond, ok := x.(*CondExpr); ok {
		return &CondExpr{Pos: cond.Pos, Cond: cond.Cond, Then: awaitOf(pos, cond.Then), Else: awaitOf(pos, cond.Else)}
	}
	return &AwaitExpr{Pos: pos, X: x}
}

// hasAwait reports whether n holds an await outside a function of its
// own.
func hasAwait(n *tree_sitter.Node) bool {
	switch n.Kind() {
	case "await_expression", "yield_expression":
		return true
	case "arrow_function", "function_expression", "function_declaration", "method_definition":
		return false
	}
	for i := uint(0); i < n.NamedChildCount(); i++ {
		if hasAwait(n.NamedChild(i)) {
			return true
		}
	}
	return false
}

func isOptionalPath(e Expr) bool {
	switch e := e.(type) {
	case *Ident:
		return true
	case *MemberExpr:
		return isOptionalPath(e.X)
	}
	return false
}

// optionalLinks are the properties of path e read with ?., the outer
// first.
func optionalLinks(e Expr) []*MemberExpr {
	var out []*MemberExpr
	for {
		m, ok := e.(*MemberExpr)
		if !ok {
			return out
		}
		if m.Optional {
			out = append(out, m)
		}
		e = m.X
	}
}

// plainPath reads the properties of path e with a plain ".".
func plainPath(e Expr) {
	for {
		m, ok := e.(*MemberExpr)
		if !ok {
			return
		}
		m.Optional = false
		e = m.X
	}
}

// isPathExpr reports whether e is a name or a chain of properties of
// one, as this.handlers.onDone.
func isPathExpr(e Expr) bool {
	switch e := e.(type) {
	case *Ident:
		return true
	case *MemberExpr:
		return !e.Optional && isPathExpr(e.X)
	}
	return false
}

// isPlace reports whether e is a name, a property path or an element of
// one with a name or literal index: reading it again has no effects.
func isPlace(e Expr) bool {
	switch e := e.(type) {
	case *Ident:
		return true
	case *MemberExpr:
		return !e.Optional && isPlace(e.X)
	case *IndexExpr:
		switch e.Index.(type) {
		case *Ident, *StringLit, *NumberLit:
			return !e.Optional && isPlace(e.X)
		}
	}
	return false
}

// assignStmt reads Object.assign(target, { a: x, b }) as a statement,
// of a target that is a name or a property path and sources written as
// object literals: the values, in order, then target.a = x, target.b =
// b, as JavaScript sets them after reading every source.
func (c *converter) assignStmt(pos Pos, e Expr) Stmt {
	call, ok := e.(*CallExpr)
	if !ok || len(call.Args) < 2 {
		return nil
	}
	m, ok := call.Fn.(*MemberExpr)
	if !ok || m.Name != "assign" || m.Optional {
		return nil
	}
	if id, ok := m.X.(*Ident); !ok || id.Name != "Object" || !isPlace(call.Args[0]) {
		return nil
	}
	var props []*Prop
	for _, a := range call.Args[1:] {
		lit, ok := a.(*ObjectLit)
		if !ok {
			return nil
		}
		for _, p := range lit.Props {
			if p.Spread {
				return nil
			}
		}
		props = append(props, lit.Props...)
	}
	out := &Block{Pos: pos, Flat: true}
	var sets []Stmt
	for _, p := range props {
		v := c.temp("val")
		out.Stmts = append(out.Stmts, &VarStmt{Pos: p.Pos, Const: true, Name: v, Value: p.Value})
		var target Expr
		if p.KeyExpr != nil {
			k := c.temp("key")
			out.Stmts = append(out.Stmts, &VarStmt{Pos: p.Pos, Const: true, Name: k, Value: p.KeyExpr})
			target = &IndexExpr{Pos: p.Pos, X: Clone(call.Args[0]), Index: &Ident{Pos: p.Pos, Name: k}}
		} else {
			target = &MemberExpr{Pos: p.Pos, X: Clone(call.Args[0]), Name: p.Key}
		}
		sets = append(sets, &AssignStmt{Pos: p.Pos, Op: "=", Target: target, Value: &Ident{Pos: p.Pos, Name: v}})
	}
	out.Stmts = append(out.Stmts, sets...)
	return out
}

// usesThis reports whether n reads this outside a function of its own
// that binds another.
func usesThis(n *tree_sitter.Node) bool {
	if n.Kind() == "this" {
		return true
	}
	switch n.Kind() {
	case "function_declaration", "function_expression", "class_declaration", "class":
		return false
	}
	for i := uint(0); i < n.NamedChildCount(); i++ {
		if usesThis(n.NamedChild(i)) {
			return true
		}
	}
	return false
}

// isIdent reports whether e is the name n.
func isIdent(e Expr, n string) bool {
	id, ok := e.(*Ident)
	return ok && id.Name == n
}

// typeReExports writes the types a file re-exports under other names,
// export type { Ctx as TenantCtx } from "./ctx", as aliases of its own:
// type TenantCtx = Ctx, of Ctx imported. The files of a program share
// their names, which a renamed export would not.
func typeReExports(f *File) {
	kept := f.ReExports[:0]
	for _, re := range f.ReExports {
		if !re.TypeOnly || re.All {
			kept = append(kept, re)
			continue
		}
		var names, as []string
		for i, n := range re.Names {
			if re.As[i] == n || re.As[i] == "default" {
				names, as = append(names, n), append(as, re.As[i])
				continue
			}
			local := n
			if re.Source != "" {
				local = importedAs(f, n, re.Source)
				if local == "" {
					// A package's type, by a name of the file's own; a
					// file's of the program, by its name, which the
					// program's files share.
					local = n
					if !strings.HasPrefix(re.Source, ".") {
						local = fmt.Sprintf("%s__reexport%d", n, len(f.Imports)+1)
					}
					f.Imports = append(f.Imports, &Import{Pos: re.Pos, Names: []string{n}, Locals: []string{local}, Source: re.Source, TypeOnly: true})
				}
			}
			f.Types = append(f.Types, &TypeDecl{Pos: re.Pos, Name: re.As[i], Exported: true,
				Type: &TypeExpr{Pos: re.Pos, Kind: TypeName, Name: local}})
		}
		if len(names) > 0 {
			re.Names, re.As = names, as
			kept = append(kept, re)
		}
	}
	f.ReExports = kept
}

// importedAs is the name f imports name of source by, if it does.
func importedAs(f *File, name, source string) string {
	for _, imp := range f.Imports {
		if imp.Source != source {
			continue
		}
		for i, n := range imp.Names {
			if n == name {
				if i < len(imp.Locals) && imp.Locals[i] != "" {
					return imp.Locals[i]
				}
				return n
			}
		}
	}
	return ""
}

// globalFuncs are the global functions globalThis.f names as f.
var globalFuncs = map[string]bool{
	"setTimeout": true, "clearTimeout": true, "setInterval": true, "clearInterval": true,
	"queueMicrotask": true, "structuredClone": true,
}
