package syntax

import (
	tree_sitter "github.com/tree-sitter/go-tree-sitter"
)

// DeclFile is a declaration file (.d.ts) of an npm package. It is read
// leniently: a declaration outside what gode can represent is kept with
// Err set, so that only using it is an error.
type DeclFile struct {
	Path  string
	Decls []*Decl
}

// DeclKind says what a declaration file statement is.
type DeclKind int

const (
	DeclFunc          DeclKind = iota // function f(...): T
	DeclVar                           // const x: T
	DeclType                          // type T = ... / interface T { ... }
	DeclNamespace                     // namespace N { ... }
	DeclImport                        // import ... from "source"
	DeclExport                        // export { a as b } [from "source"]
	DeclExportAll                     // export * from "source"
	DeclExportAssign                  // export = x
	DeclExportDefault                 // export default x
	DeclOther                         // anything else, such as a class
	// DeclAugment is declare module "source" { ... } in a module: its body
	// adds to the declarations of source.
	DeclAugment
)

// Decl is one statement of a declaration file.
type Decl struct {
	Pos      Pos
	Kind     DeclKind
	Name     string
	Exported bool
	Default  bool // export default function f
	Func     *FuncDecl
	Type     *TypeExpr // DeclVar
	TypeDecl *TypeDecl
	Body     []*Decl // DeclNamespace
	Source   string
	// Specs are the names of an import or export clause. For an import,
	// Name is the imported name ("default", or "*" for import * as x) and
	// Local the local one; for an export, Name is the local or source name
	// and Local the exported one.
	Specs []Spec
	// Err says why the declaration cannot be used.
	Err string
}

// Spec is one name of an import or export clause.
type Spec struct{ Name, Local string }

// ParseDecls reads a declaration file. It does not fail: statements it
// cannot read are DeclOther with Err set.
func ParseDecls(path string, src []byte) *DeclFile {
	p := tree_sitter.NewParser()
	defer p.Close()
	f := &DeclFile{Path: path}
	if err := p.SetLanguage(tsLanguage); err != nil {
		return f
	}
	tree := p.Parse(src, nil)
	if tree == nil {
		return f
	}
	defer tree.Close()
	c := &converter{path: path, src: src, decl: true}
	f.Decls = c.decls(namedChildren(tree.RootNode()))
	return f
}

func (c *converter) decls(nodes []*tree_sitter.Node) []*Decl {
	var out []*Decl
	for _, n := range nodes {
		out = append(out, c.declStmt(n, false)...)
	}
	return out
}

// declStmt converts one statement. Diagnostics raised while converting it
// become its Err.
func (c *converter) declStmt(n *tree_sitter.Node, exported bool) (out []*Decl) {
	saved := c.diags
	c.diags = nil
	defer func() {
		if len(c.diags) > 0 {
			for _, d := range out {
				if d.Err == "" {
					d.Err = c.diags[0].Message
				}
			}
		}
		c.diags = saved
	}()
	pos := c.pos(n)
	other := func(what string) []*Decl {
		return []*Decl{{Pos: pos, Kind: DeclOther, Err: what + " is not supported"}}
	}
	switch n.Kind() {
	case "comment", "empty_statement":
		return nil
	case "import_statement":
		if n.HasError() {
			return nil
		}
		d := &Decl{Pos: pos, Kind: DeclImport}
		if source := n.ChildByFieldName("source"); source != nil {
			d.Source = c.stringValue(source)
		}
		for _, clause := range namedChildren(n) {
			if clause.Kind() == "import_require_clause" {
				// import x = require("y"): x is y's export = value, or its
				// namespace.
				parts := namedChildren(clause)
				if len(parts) == 2 && parts[0].Kind() == "identifier" {
					d.Source = c.stringValue(parts[1])
					d.Specs = append(d.Specs, Spec{Name: "=", Local: c.text(parts[0])})
				}
				continue
			}
			if clause.Kind() != "import_clause" {
				continue
			}
			for _, part := range namedChildren(clause) {
				switch part.Kind() {
				case "identifier":
					d.Specs = append(d.Specs, Spec{Name: "default", Local: c.text(part)})
				case "namespace_import":
					if ids := namedChildren(part); len(ids) == 1 {
						d.Specs = append(d.Specs, Spec{Name: "*", Local: c.text(ids[0])})
					}
				case "named_imports":
					for _, spec := range namedChildren(part) {
						if spec.Kind() != "import_specifier" {
							continue
						}
						name := c.text(spec.ChildByFieldName("name"))
						local := name
						if alias := spec.ChildByFieldName("alias"); alias != nil {
							local = c.text(alias)
						}
						d.Specs = append(d.Specs, Spec{Name: name, Local: local})
					}
				}
			}
		}
		return []*Decl{d}
	case "export_statement":
		source := ""
		if s := n.ChildByFieldName("source"); s != nil {
			source = c.stringValue(s)
		}
		if decl := n.ChildByFieldName("declaration"); decl != nil {
			ds := c.declStmt(decl, true)
			if hasToken(n, "default") {
				for _, d := range ds {
					d.Default = true
				}
			}
			return ds
		}
		if value := n.ChildByFieldName("value"); value != nil {
			if hasToken(n, "default") && value.Kind() == "identifier" {
				return []*Decl{{Pos: pos, Kind: DeclExportDefault, Name: c.text(value)}}
			}
			return other("export default of an expression")
		}
		for _, child := range namedChildren(n) {
			switch child.Kind() {
			case "export_clause":
				d := &Decl{Pos: pos, Kind: DeclExport, Source: source}
				for _, spec := range namedChildren(child) {
					if spec.Kind() != "export_specifier" {
						continue
					}
					name := c.text(spec.ChildByFieldName("name"))
					local := name
					if alias := spec.ChildByFieldName("alias"); alias != nil {
						local = c.text(alias)
					}
					d.Specs = append(d.Specs, Spec{Name: name, Local: local})
				}
				return []*Decl{d}
			case "identifier":
				switch {
				case hasToken(n, "="):
					return []*Decl{{Pos: pos, Kind: DeclExportAssign, Name: c.text(child)}}
				case hasToken(n, "as"):
					return nil // export as namespace N, for script use
				}
			case "namespace_export":
				return other("export * as name")
			}
		}
		if source != "" {
			// export * from "x", and export type * from "x", which the
			// grammar does not know.
			return []*Decl{{Pos: pos, Kind: DeclExportAll, Source: source}}
		}
		return other("export form")
	case "ambient_declaration":
		var out []*Decl
		for _, inner := range namedChildren(n) {
			out = append(out, c.declStmt(inner, exported)...)
		}
		return out
	case "function_signature", "function_declaration":
		fd := c.funcDecl(n, exported, true)
		return []*Decl{{Pos: pos, Kind: DeclFunc, Name: fd.Name, Exported: exported, Func: fd}}
	case "lexical_declaration", "variable_declaration":
		var out []*Decl
		for _, d := range namedChildren(n) {
			if d.Kind() != "variable_declarator" {
				continue
			}
			id := d.ChildByFieldName("name")
			typ := d.ChildByFieldName("type")
			if id == nil || typ == nil {
				continue
			}
			out = append(out, &Decl{Pos: c.pos(d), Kind: DeclVar, Name: c.text(id), Exported: exported, Type: c.typeAnnotation(typ)})
		}
		return out
	case "type_alias_declaration", "interface_declaration":
		name := c.text(n.ChildByFieldName("name"))
		var params []*TypeParam
		if tp := n.ChildByFieldName("type_parameters"); tp != nil {
			params = c.typeParams(tp)
		}
		var extends []*TypeExpr
		if n.Kind() == "interface_declaration" {
			for _, child := range namedChildren(n) {
				if child.Kind() != "extends_type_clause" {
					continue
				}
				for _, t := range namedChildren(child) {
					extends = append(extends, c.typeExpr(t))
				}
			}
		}
		var td *TypeDecl
		if n.Kind() == "interface_declaration" {
			// Generic and extending interfaces are read here; the declaration
			// reader decides what it can use.
			td = &TypeDecl{Pos: pos, Name: name, Exported: exported, Type: c.objectType(n.ChildByFieldName("body"))}
		} else {
			td = &TypeDecl{Pos: pos, Name: name, Exported: exported, Type: c.typeExpr(n.ChildByFieldName("value"))}
		}
		td.TypeParams, td.Extends = params, extends
		return []*Decl{{Pos: pos, Kind: DeclType, Name: name, Exported: exported, TypeDecl: td}}
	case "class_declaration", "abstract_class_declaration":
		td := c.classDecl(n, exported)
		return []*Decl{{Pos: pos, Kind: DeclType, Name: td.Name, Exported: exported, TypeDecl: td}}
	case "internal_module", "module":
		name := n.ChildByFieldName("name")
		body := n.ChildByFieldName("body")
		if name != nil && name.Kind() == "string" {
			d := &Decl{Pos: pos, Kind: DeclAugment, Source: c.stringValue(name)}
			if body != nil {
				d.Body = c.decls(namedChildren(body))
			}
			return []*Decl{d}
		}
		if name == nil {
			return other("nested module declaration")
		}
		d := &Decl{Pos: pos, Kind: DeclNamespace, Name: c.text(name), Exported: exported}
		if body != nil {
			d.Body = c.decls(namedChildren(body))
		}
		return []*Decl{d}
	case "enum_declaration":
		name := c.text(n.ChildByFieldName("name"))
		return []*Decl{{Pos: pos, Kind: DeclOther, Name: name, Exported: exported, Err: "enum " + name + " is not supported"}}
	}
	return other(n.Kind())
}
