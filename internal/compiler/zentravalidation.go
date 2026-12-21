package compiler

import (
	_ "embed"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/diagnostics"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// The validation decorators of @zentra-os/decorators: @ZentraCommand,
// @ZentraQuery and @ZentraEntity make a class whose create(input) parses
// the input with a zod schema of its properties' decorators (@RequiredText
// title!: string), and whose instances hold what it read. They do it by
// changing the class as the program runs (its prototype, Object.create),
// which Go does not: gode writes such a class as the TypeScript it stands
// for, and compiles zentra/validation.ts for the module.

//go:embed zentra/validation.ts
var zentraValidationSource []byte

const (
	zentraDecorators = "@zentra-os/decorators"
	zentraValidation = "@zentra-os/decorators/validation"
)

// providedSource is the source gode compiles for the file path of the
// workspace package pkg in place of the file's own.
func providedSource(pkg *workspacePkg, path string) ([]byte, bool) {
	if pkg.name != zentraDecorators {
		return nil, false
	}
	if rel, err := filepath.Rel(pkg.dir, path); err == nil {
		src, ok := zentraProvided[filepath.ToSlash(rel)]
		if ok && zentraV1(pkg.dir) {
			src, _ = zentraV1Source(filepath.ToSlash(rel), src)
		}
		return src, ok
	}
	return nil, false
}

// fieldSchemas are the zod schemas of the property decorators, written
// with z, the package's zp, %s for the decorator's arguments and %T for
// the property's type.
var fieldSchemas = map[string]string{
	"RequiredText":   "__zentraZp.requiredText",
	"Id":             "__zentraZp.id",
	"ZodEmail":       "__zentraZp.email",
	"Page":           "__zentraZp.page",
	"PageSize":       "__zentraZp.pageSize",
	"PositiveInt":    "__zentraZp.positiveInt",
	"NonNegativeInt": "__zentraZp.nonNegativeInt",
	"OptionalText":   "__zentraZp.optionalText",
	"NullableText":   "__zentraZp.nullableText",
	"BooleanField":   "__zentraZ.boolean()",
	"DateField":      "__zentraDateField<%T>()",
	"SortField(":     "__zentraZp.sortField(%s)",
	"EnumField(":     "__zentraZ.enum(%s)",
	"ArrayField(":    "__zentraZ.array(%s)",
	"ObjectField(":   "__zentraZ.object(%s)",
	"RecordField(":   "__zentraRecordField<%T>(%s)",
	"ZodSchema(":     "%s",
	"DateField(":     "__zentraDateField<%T>(%s)",
}

// validationNames are what @zentra-os/decorators exports of its
// validation module, which the package's index also exports.
var validationNames = map[string]bool{
	"ZentraCommand": true, "ZentraQuery": true, "ZentraEntity": true,
	"ValidatedCommand": true, "ValidatedQuery": true, "ValidatedEntity": true,
	"Optional": true, "Nullable": true, "Refine": true, "PostProcess": true,
	"FactoryMethod": true, "FactoryMethodEntry": true,
}

func init() {
	for k := range fieldSchemas {
		validationNames[strings.TrimSuffix(k, "(")] = true
	}
}

// zentraFields reads the validation decorators of the program's classes
// in f, writing each class as what they make of it.
func zentraFields(f *syntax.File) diagnostics.List {
	// The validation names of the package's index are read from its
	// validation module, which is all they need.
	var moved []*syntax.Import
	for _, imp := range f.Imports {
		if imp.Source != zentraDecorators || imp.Default != "" || imp.Namespace != "" {
			continue
		}
		v := &syntax.Import{Pos: imp.Pos, Source: zentraValidation, TypeOnly: imp.TypeOnly}
		var names, locals []string
		for i, n := range imp.Names {
			as := n
			if i < len(imp.Locals) {
				as = imp.Locals[i]
			}
			if validationNames[n] {
				v.Names, v.Locals = append(v.Names, n), append(v.Locals, as)
			} else {
				names, locals = append(names, n), append(locals, as)
			}
		}
		if len(v.Names) > 0 {
			imp.Names, imp.Locals = names, locals
			moved = append(moved, v)
		}
	}
	if len(moved) > 0 {
		kept := f.Imports[:0]
		for _, imp := range f.Imports {
			if imp.Source != zentraDecorators || len(imp.Names) > 0 || imp.Default != "" || imp.Namespace != "" {
				kept = append(kept, imp)
			}
		}
		f.Imports = append(kept, moved...)
	}
	names := map[string]string{} // local name -> the module's
	for _, imp := range f.Imports {
		if imp.Source != zentraValidation || imp.TypeOnly {
			continue
		}
		for i, n := range imp.Names {
			as := n
			if i < len(imp.Locals) {
				as = imp.Locals[i]
			}
			names[as] = n
		}
	}
	if len(names) == 0 {
		return nil
	}
	var diags diagnostics.List
	used := false
	for _, cd := range f.Classes {
		ok, d := zentraClass(f, cd, names)
		diags = append(diags, d...)
		used = used || ok
	}
	if used {
		f.Imports = append(f.Imports,
			&syntax.Import{Names: []string{"z"}, Locals: []string{"__zentraZ"}, Source: "zod/v3"},
			&syntax.Import{Names: []string{"zentraValidationZp", "zentraValidatedCreate", "zentraValidatedCreatePost", "zentraDateField", "zentraRecordField", "zentraNoAfterCreate", "ZentraValidationResult"},
				Locals: []string{"__zentraZp", "__zentraCreate", "__zentraCreatePost", "__zentraDateField", "__zentraRecordField", "__zentraNoAfterCreate", "__ZentraResult"}, Source: zentraValidation})
	}
	return diags
}

// decoratorName is the module's name of the decorator d, called (with
// "(" after it) or not, and its arguments; "" for another decorator.
func decoratorName(d syntax.Expr, names map[string]string) (string, []syntax.Expr) {
	switch d := d.(type) {
	case *syntax.Ident:
		return names[d.Name], nil
	case *syntax.CallExpr:
		if id, ok := d.Fn.(*syntax.Ident); ok && names[id.Name] != "" {
			return names[id.Name] + "(", d.Args
		}
	}
	return "", nil
}

// zentraClass writes cd, if a validation decorator makes it, as what it
// stands for, and reports whether it did.
func zentraClass(f *syntax.File, cd *syntax.ClassDecl, names map[string]string) (bool, diagnostics.List) {
	var diags diagnostics.List
	errorf := func(pos syntax.Pos, format string, args ...any) {
		diags = append(diags, diagnostics.Errorf(f.Path, diagnostics.Position{Line: pos.Line, Column: pos.Col}, "GODE_SUBSET_001", format, args...))
	}
	kind := ""
	var label syntax.Expr
	var refinements []syntax.Expr
	post := false
	var kept []syntax.Expr
	for _, d := range cd.Decorators {
		name, args := decoratorName(d, names)
		switch name {
		case "ZentraCommand(", "ZentraQuery(":
			if len(args) != 1 {
				errorf(d.ExprPos(), "%s) takes the name", name)
				continue
			}
			kind, label = strings.TrimSuffix(name, "("), args[0]
		case "ZentraEntity(":
			kind = "ZentraEntity"
		case "Refine(":
			if len(args) != 1 {
				errorf(d.ExprPos(), "@Refine takes a function")
				continue
			}
			refinements = append(refinements, args[0])
		case "PostProcess(":
			post = true
		default:
			kept = append(kept, d)
		}
	}
	if kind == "" {
		if len(refinements) > 0 || post {
			errorf(cd.Pos, "@Refine and @PostProcess of %s are read on a @ZentraCommand, @ZentraQuery or @ZentraEntity class", cd.Name)
			return false, diags
		}
		// The decorators of its properties and @FactoryMethod record
		// what only a @ZentraCommand, @ZentraQuery or @ZentraEntity
		// reads: the class does its own validation, and they do nothing.
		for _, fd := range cd.Fields {
			var keep []syntax.Expr
			for _, d := range fd.Decorators {
				if name, _ := decoratorName(d, names); name == "" {
					keep = append(keep, d)
				}
			}
			fd.Decorators = keep
		}
		for _, m := range cd.Methods {
			var keep []syntax.Expr
			for _, d := range m.Decorators {
				if name, _ := decoratorName(d, names); name != "FactoryMethod(" {
					keep = append(keep, d)
				}
			}
			m.Decorators = keep
		}
		return false, diags
	}
	cd.Decorators = kept
	// Refinements run in the order the decorators are applied: the last
	// one first.
	for i, j := 0, len(refinements)-1; i < j; i, j = i+1, j-1 {
		refinements[i], refinements[j] = refinements[j], refinements[i]
	}
	if cd.Ctor != nil {
		errorf(cd.Ctor.Pos, "a @%s class is made by create(input), which runs no constructor", kind)
		return false, diags
	}
	for _, m := range cd.Methods {
		var keep []syntax.Expr
		for _, d := range m.Decorators {
			if name, _ := decoratorName(d, names); name != "FactoryMethod(" {
				keep = append(keep, d)
			}
		}
		m.Decorators = keep
	}

	// The properties' schemas, as the decorators are applied: the last
	// one first, @Optional and @Nullable changing the one before.
	type field struct {
		decl   *syntax.ClassField
		schema string
		index  int
	}
	var fields []*field
	byName := map[string]*field{}
	var args []syntax.Expr
	arg := func(e syntax.Expr) string {
		args = append(args, e)
		return fmt.Sprintf("__zentraArg%d", len(args)-1)
	}
	var props []*syntax.ClassField
	for _, fd := range cd.Fields {
		var keep []syntax.Expr
		for i := len(fd.Decorators) - 1; i >= 0; i-- {
			d := fd.Decorators[i]
			name, dargs := decoratorName(d, names)
			switch name {
			case "":
				keep = append([]syntax.Expr{d}, keep...)
				continue
			case "Optional", "Nullable":
				if fl := byName[fd.Name]; fl != nil {
					fl.schema = "(" + fl.schema + ")." + strings.ToLower(name) + "()"
				}
				continue
			}
			tmpl, ok := fieldSchemas[name]
			if !ok {
				errorf(d.ExprPos(), "@%s is not a decorator of a property", strings.TrimSuffix(name, "("))
				continue
			}
			var parts []string
			for _, a := range dargs {
				parts = append(parts, arg(a))
			}
			index := len(fields)
			if fl := byName[fd.Name]; fl != nil {
				index = fl.index
			}
			schema := strings.ReplaceAll(tmpl, "%T", fmt.Sprintf("__ZentraT%d", index))
			if strings.Contains(schema, "%s") {
				schema = fmt.Sprintf(schema, strings.Join(parts, ", "))
			}
			if fl := byName[fd.Name]; fl != nil {
				fl.schema = schema
				continue
			}
			fl := &field{decl: fd, schema: schema, index: index}
			byName[fd.Name] = fl
			fields = append(fields, fl)
		}
		fd.Decorators = keep
		switch {
		case byName[fd.Name] != nil:
			if fd.Type == nil {
				// @Page page = 1: the type of the literal. create(input)
				// makes the instance with Object.create, so the
				// initializer never runs; the decorator's schema gives
				// the default.
				fd.Type = literalTypeExpr(fd.Value)
				fd.Value = nil
			}
			if fd.Type == nil {
				errorf(fd.Pos, "%s.%s needs a type", cd.Name, fd.Name)
				return false, diags
			}
			if post {
				// Object.assign(instance, data) sets what the data has.
				fd.Unset = true
				props = append(props, fd)
			}
		case fd.Static || len(keep) > 0:
			props = append(props, fd)
		case fd.Value != nil:
			errorf(fd.Pos, "%s.%s: a @%s class is made by create(input), which sets no property but those its decorators read", cd.Name, fd.Name, kind)
			return false, diags
		}
	}
	cd.Fields = props

	// The class, written out: what it reads is placeholders, set below.
	data := "zentraData" + cd.Name
	schema := "zentraSchema" + cd.Name
	var b strings.Builder
	types := map[string]*syntax.TypeExpr{}
	fmt.Fprintf(&b, "type %s = {", data)
	for i, fl := range fields {
		opt := ""
		if fl.decl.Optional {
			opt = "?"
		}
		ph := fmt.Sprintf("__ZentraT%d", i)
		types[ph] = fl.decl.Type
		fmt.Fprintf(&b, " %s%s: %s;", fl.decl.Name, opt, ph)
	}
	b.WriteString(" }\n")
	fmt.Fprintf(&b, "const %s = __zentraZ.object({", schema)
	for _, fl := range fields {
		fmt.Fprintf(&b, " %s: %s,", fl.decl.Name, fl.schema)
	}
	b.WriteString(" })")
	// A refinement takes what the schema reads, which may have more
	// properties than it names: it is called with it.
	var hoisted strings.Builder
	for i, r := range refinements {
		fn := arg(r)
		if _, ok := r.(*syntax.Ident); !ok {
			name := fmt.Sprintf("zentraRefine%s%d", cd.Name, i)
			fmt.Fprintf(&hoisted, "const %s = %s\n", name, fn)
			fn = name
		}
		fmt.Fprintf(&b, ".superRefine((data, ctx) => %s(data, ctx))", fn)
	}
	b.WriteString("\n")
	fmt.Fprintf(&b, "class __ZentraShadow {\n  readonly __data: %s\n  private constructor(data: %s) {\n", data, data)
	if cd.Extends != "" {
		b.WriteString("    super()\n")
	}
	b.WriteString("    this.__data = data\n")
	if post {
		for _, fl := range fields {
			fmt.Fprintf(&b, "    this.%s = data.%s\n", fl.decl.Name, fl.decl.Name)
		}
	}
	b.WriteString("  }\n")
	switch kind {
	case "ZentraCommand":
		fmt.Fprintf(&b, "  get commandName(): string {\n    return %s\n  }\n", arg(label))
	case "ZentraQuery":
		fmt.Fprintf(&b, "  get queryName(): string {\n    return %s\n  }\n", arg(label))
	}
	fmt.Fprintf(&b, "  toPrimitives(): %s {\n    return this.__data\n  }\n", data)

	if kind == "ZentraCommand" {
		entity := data
		if len(cd.ExtendsArgs) == 1 {
			entity = "__ZentraEntity"
			types[entity] = cd.ExtendsArgs[0]
		}
		fmt.Fprintf(&b, "  toEntity(): %s {\n    return this.__data\n  }\n", entity)
	}
	var made []string
	for i, fl := range fields {
		t := fmt.Sprintf("__ZentraT%d", i)
		if fl.decl.Optional {
			t += " | undefined"
		}
		made = append(made, fmt.Sprintf("%s: data.%s as %s", fl.decl.Name, fl.decl.Name, t))
	}
	input := "input"
	if kind == "ZentraQuery" {
		input = "input ?? {}"
	}
	build := fmt.Sprintf("(data) => new %s({ %s })", cd.Name, strings.Join(made, ", "))
	if post {
		after := "(instance) => instance.afterCreate()"
		if !slices.ContainsFunc(cd.Methods, func(m *syntax.ClassMethod) bool { return m.Name == "afterCreate" && !m.Static }) {
			after = "__zentraNoAfterCreate"
		}
		fmt.Fprintf(&b, "  static create(input: unknown): __ZentraResult<%s> {\n    return __zentraCreatePost(%s, %s, %s, %s)\n  }\n", cd.Name, schema, input, build, after)
	} else {
		fmt.Fprintf(&b, "  static create(input: unknown): __ZentraResult<%s> {\n    return __zentraCreate(%s, %s, %s)\n  }\n", cd.Name, schema, input, build)
	}
	b.WriteString("}\n")

	shadow, d := syntax.Parse(f.Path, []byte(hoisted.String()+b.String()))
	if d.HasErrors() {
		panic("gode: the class written for " + cd.Name + " does not parse: " + d.String() + "\n" + b.String())
	}
	setPos(reflect.ValueOf(shadow), cd.Pos)
	syntax.Rewrite(shadow, func(e syntax.Expr) syntax.Expr {
		if id, ok := e.(*syntax.Ident); ok && strings.HasPrefix(id.Name, "__zentraArg") {
			var i int
			fmt.Sscanf(strings.TrimPrefix(id.Name, "__zentraArg"), "%d", &i)
			return args[i]
		}
		return e
	})
	placeTypes(reflect.ValueOf(shadow), types)
	written := shadow.Classes[0]
	cd.Fields = append(written.Fields, cd.Fields...)
	cd.Ctor = written.Ctor
	cd.Methods = append(written.Methods, cd.Methods...)
	if len(cd.ExtendsArgs) > 0 {
		// ValidatedCommand<TEntity>: toEntity() reads TEntity.
		cd.ExtendsArgs = nil
	}
	f.Types = append(f.Types, shadow.Types...)
	f.Stmts = append(f.Stmts, shadow.Stmts...)
	return true, diags
}

var (
	typeExprType = reflect.TypeOf(syntax.TypeExpr{})
	posType      = reflect.TypeOf(syntax.Pos{})
)

// placeTypes sets each type named in types, under v, to a copy of the
// type it names.
func placeTypes(v reflect.Value, types map[string]*syntax.TypeExpr) {
	switch v.Kind() {
	case reflect.Interface, reflect.Pointer:
		if v.IsNil() {
			return
		}
		if v.Kind() == reflect.Pointer && v.Elem().Type() == typeExprType {
			te := v.Interface().(*syntax.TypeExpr)
			if te.Kind == syntax.TypeName && len(te.Args) == 0 {
				if t := types[te.Name]; t != nil {
					*te = *syntax.Clone(t)
					return
				}
			}
		}
		placeTypes(v.Elem(), types)
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).IsExported() {
				placeTypes(v.Field(i), types)
			}
		}
	case reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			placeTypes(v.Index(i), types)
		}
	}
}

// setPos places what was written for a class, under v, where the class
// is: its errors are reported there.
func setPos(v reflect.Value, pos syntax.Pos) {
	switch v.Kind() {
	case reflect.Interface, reflect.Pointer:
		if !v.IsNil() {
			setPos(v.Elem(), pos)
		}
	case reflect.Struct:
		if v.Type() == posType {
			if v.CanSet() {
				v.Set(reflect.ValueOf(pos))
			}
			return
		}
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).IsExported() {
				setPos(v.Field(i), pos)
			}
		}
	case reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			setPos(v.Index(i), pos)
		}
	}
}

// literalTypeExpr is the type of a literal initializer: number, string or
// boolean; nil for another value.
func literalTypeExpr(e syntax.Expr) *syntax.TypeExpr {
	name := ""
	switch e := e.(type) {
	case *syntax.NumberLit:
		if !e.BigInt {
			name = "number"
		}
	case *syntax.StringLit:
		name = "string"
	case *syntax.BoolLit:
		name = "boolean"
	case *syntax.UnaryExpr:
		if _, ok := e.X.(*syntax.NumberLit); ok && e.Op == "-" {
			name = "number"
		}
	}
	if name == "" {
		return nil
	}
	return &syntax.TypeExpr{Pos: e.ExprPos(), Kind: syntax.TypeName, Name: name}
}
