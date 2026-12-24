package check

import (
	"fmt"
	"slices"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// assertExpr checks x as T, x as const, x satisfies T and x!.
func (c *Checker) assertExpr(e *syntax.AssertExpr, expected *Type) *Type {
	if lit, ok := e.X.(*syntax.ObjectLit); ok && e.Op == "as" {
		// { message, ok: true } as Success<TData>: TypeScript lets it
		// lack properties of the type; Go gives them their zero values.
		if c.asLits == nil {
			c.asLits = map[*syntax.ObjectLit]bool{}
		}
		c.asLits[lit] = true
	}
	if e.Op == "as" && e.Type != nil && e.Type.Kind == syntax.TypeName && e.Type.Name == "never" && len(e.Type.Args) == 0 {
		// Promise.reject(e) as never: a value there never is, which
		// passes as any type.
		x := c.expr(e.X, nil)
		if !isNeverT(x) && x.Kind != KInvalid && expected != nil && expected.Kind != KVoid && (Assignable(x, expected) || x.Kind != KNullable && AdaptsTo(x, NonNull(expected))) {
			// redirect(href as never), as a typed route is passed: the
			// value, of a type the place takes.
			c.Info.Asserts[e] = "same"
			return x
		}
		if !isNeverT(x) && x.Kind != KInvalid {
			c.errorf(e.Pos, "GODE_SUBSET_001", "x as never is supported of Promise.reject(...), and of a value where a type it passes as is expected")
		}
		c.Info.Asserts[e] = "same"
		return Never
	}
	switch e.Op {
	case "const":
		if lit, ok := e.X.(*syntax.ArrayLit); ok && expected == nil && len(lit.Elems) == 0 {
			// [] as const, TypeScript's readonly []: an array of nothing,
			// which passes as an array of any type.
			return c.expr(e.X, emptyElem)
		}
		if lit, ok := e.X.(*syntax.ArrayLit); ok && expected == nil {
			if keys := stringLits(lit.Elems); keys != nil {
				// ["web", "mobile"] as const: an array of those values,
				// which a parameter of (typeof ids)[number] takes.
				// A string of the program's own unions of literals (a
				// Prisma client's enum field) passes as one, as Enum.
				k := KeysOf(keys...)
				k.Enum = true
				return c.expr(e.X, ArrayOf(k))
			}
			if row := c.constRows(lit); row != nil {
				// [["globex-cliente", a], ["acme-cliente", b]] as const:
				// an array of tuples, which for (const [id, tenant] of ...)
				// reads each part of, as TypeScript reads readonly tuples.
				return c.expr(e.X, ArrayOf(row))
			}
		}
		if lit, ok := e.X.(*syntax.ArrayLit); ok && expected == nil && len(lit.Elems) >= 2 && (!slices.ContainsFunc(lit.Elems, isDataObject) || c.classList(lit.Elems)) {
			// A catalog, [{ id: "a", ids: [] }, { id: "b", ids: ["a"] }] as
			// const, or a list of classes, [AcceptApi, RejectApi] as const:
			// an array of one type of them, which find and map read, as
			// without as const.
		} else if lit, ok := e.X.(*syntax.ArrayLit); ok && expected == nil && len(lit.Elems) >= 2 && len(lit.Elems) <= MaxTuple && !slices.ContainsFunc(lit.Elems, isSpread) {
			// [id, task] as const: a tuple, when its elements differ.
			mark := len(c.diags)
			types := make([]*Type, len(lit.Elems))
			same := true
			for i, el := range lit.Elems {
				types[i] = NonNull(c.expr(el, nil))
				if types[i].Kind == KString {
					types[i] = String // the type, not the literal
				}
				same = same && Identical(types[i], types[0])
			}
			c.diags = c.diags[:mark]
			if !same {
				return c.expr(e.X, TupleOf(types...))
			}
		}
		return c.expr(e.X, expected)
	case "!":
		x := c.expr(e.X, nil)
		c.Info.Asserts[e] = "nonnull"
		return NonNull(x)
	case "satisfies":
		t := c.resolveType(e.Type)
		x := c.expr(e.X, t)
		c.want(e.X, x, t)
		c.Info.Asserts[e] = "same"
		return x
	}
	t := c.resolveType(e.Type)
	if id, ok := e.X.(*syntax.Ident); ok && id.Name == "globalThis" && e.Op == "as" && c.scope.lookup("globalThis") == nil {
		// globalThis as typeof globalThis & { [KEY]?: Registry }: one
		// object of the type for the process, which keeps what is set on
		// it, as a registry kept on globalThis does.
		if t.Kind == KCtor && t.Func == nil && t.Struct != nil {
			// { [KEY]?: Registry }, a class's shape elsewhere: here an
			// object of those properties, one for the type.
			if c.globalShapes == nil {
				c.globalShapes = map[*Struct]*Type{}
			}
			if c.globalShapes[t.Struct] == nil {
				st := &Struct{Name: "GlobalThis", GoName: fmt.Sprintf("GodeGlobalThis%d", len(c.globalShapes)+1)}
				for i, f := range t.Struct.Fields {
					g := *f
					if g.GoName == "" {
						// A property keyed by a symbol: Go's field of it.
						g.GoName = fmt.Sprintf("GodeSym%d", i+1)
					}
					st.Fields = append(st.Fields, &g)
				}
				c.Info.Structs = append(c.Info.Structs, st)
				c.globalShapes[t.Struct] = &Type{Kind: KStruct, Struct: st}
			}
			t = c.globalShapes[t.Struct]
		}
		if t.Kind != KStruct || t.Struct.Class != nil || t.Struct.External {
			if t.Kind != KInvalid {
				c.errorf(e.Pos, "GODE_SUBSET_001", "globalThis as T takes an object type of the properties the program keeps on it, as typeof globalThis & { [KEY]?: T }, not %s", t)
			}
			return Invalid
		}
		c.Info.Asserts[e] = "globalThis"
		if c.fn != nil {
			// What it keeps is module state: read and set holding the lock.
			if c.fn.info != nil {
				c.fn.info.UsesModuleState = true
			}
			if c.fn.arrow != nil {
				c.fn.arrow.UsesModuleState = true
			}
		}
		return t
	}
	if inner, ok := e.X.(*syntax.AssertExpr); ok && IsZodSchema(t) && inner.Op == "as" {
		// schema as unknown as ZodType<string>: the schema, read as
		// giving what the type says.
		if s := c.expr(inner.X, nil); IsZodSchema(s) {
			if it := c.resolveType(inner.Type); it.Kind == KUnknown {
				c.Info.Types[inner] = s
				c.Info.Asserts[inner] = "same"
				c.Info.Asserts[e] = "same"
				info := *s.Zod
				info.Out = t.Zod.Out
				return zodSchema(&info)
			}
		}
	}
	if id, ok := e.X.(*syntax.Ident); ok && e.Op == "as" && t.Kind == KUnknown && len(t.Members) == 0 {
		// value as unknown, of a value a check narrowed from unknown:
		// the value as it was.
		if sym := c.scope.lookup(id.Name); sym != nil && sym.NarrowedFrom != nil && sym.NarrowedFrom.Type.Kind == KUnknown && len(sym.NarrowedFrom.Type.Members) == 0 {
			c.expr(e.X, nil)
			c.Info.Asserts[e] = "raw"
			return Unknown
		}
	}
	if inner, ok := e.X.(*syntax.AssertExpr); ok && IsResultLike(t) && inner.Op == "as" {
		if it := c.resolveType(inner.Type); it.Kind == KUnknown && len(it.Members) == 0 {
			if id, ok := inner.X.(*syntax.Ident); ok {
				if sym := c.scope.lookup(id.Name); sym != nil && sym.NarrowedFrom != nil && sym.NarrowedFrom.Type.Kind == KUnknown {
					// value as unknown as Result<T, Error>, of a value a
					// check told is a Result: the Result it holds.
					c.Info.Types[inner] = c.assertExpr(inner, nil)
					c.Info.Asserts[e] = "dynamic"
					return t
				}
			}
		}
		// failed as unknown as Result<T, Error>: the Result, read as
		// holding what the type says (Go holds each as a *godeResult).
		if it := c.resolveType(inner.Type); it.Kind == KUnknown && len(it.Members) == 0 {
			if s := c.expr(inner.X, nil); IsResultLike(s) && IsResultAsync(s) == IsResultAsync(t) {
				c.Info.Types[inner] = s
				c.Info.Asserts[inner] = "same"
				c.Info.Asserts[e] = "same"
				return t
			}
		}
	}
	// JSON.parse(text) as T decodes T; an object or array literal takes
	// T's shape.
	x := c.expr(e.X, t)
	if inner, ok := e.X.(*syntax.AssertExpr); ok && inner.Op == "as" && e.Op == "as" && x.Kind == KUnknown && len(x.Members) == 0 && t.Kind == KStruct {
		// client as unknown as OutboxClient, of an instance of a class
		// that passes as the port by its shape: the port's value of the
		// instance (AdaptsTo).
		if s := c.Info.Types[inner.X]; s != nil && s.Kind == KStruct && classOf(s) != nil && !Assignable(s, t) {
			c.eraseMethods(e.Pos, s)
			if AdaptsTo(s, t) {
				c.Info.Asserts[e] = "adapt"
				return t
			}
			if LooseAdaptsTo(s, t) {
				// Of a port of looser types, as Record<string, unknown>
				// arguments of a Prisma delegate's: each value read
				// through its data.
				c.Info.Asserts[e] = "adaptLoose"
				return t
			}
		}
	}
	switch {
	case t.Kind == KInvalid || x.Kind == KInvalid:
		c.Info.Asserts[e] = "same"
	case ResultUnionAs(x, t):
		// value as { isErr(): boolean; value?: T }, of a Result or such
		// an object: each as that object.
		c.Info.Asserts[e] = "members"
	case widens(x, t):
		// session.user as (typeof session.user & { role?: string }): the
		// object itself, whose type takes the optional properties the
		// program adds to it, as JavaScript adds them to the object.
		widenStruct(NonNull(x).Struct, NonNull(t).Struct)
		c.Info.Asserts[e] = "same"
		return x
	case x.Kind == KNullable && t.Kind == KNullable && x.Elem.Kind == KOneOf && t.Elem.Kind != KOneOf && t.Elem.Kind != KUnknown && !IsResultLike(t.Elem):
		// value as TValue, TValue a Record | null, of value a union of
		// that, a ResultLike and null, which Go holds as an any: the
		// value read as one, as without the null.
		c.Info.Asserts[e] = "dynamic"
	case x.Kind == KNullable && t.Kind == KNullable && x.Elem.Kind == KStruct && t.Elem.Kind == KStruct && classOf(t.Elem) == nil && !sameRepr(x.Elem, t.Elem) && DataNarrows(x, t):
		// (await auth()) as AdminActionSession | null, of a session whose
		// user has more properties: a copy of the type's.
		c.Info.Asserts[e] = "narrow"
	case x.Kind == KString && t.Kind == KString && len(t.Keys) > 0 && Assignable(t, x):
		// raw as Status, of a string, Status a union of string literals
		// (as statuses.includes(raw as Status) tests it): the string.
		c.Info.Asserts[e] = "same"
	case Assignable(x, t):
		c.Info.Asserts[e] = "same"
		if x.Kind == KUnknown && t.Kind != KUnknown {
			c.Info.Asserts[e] = "dynamic"
		}
	case x.Kind == KNullable && Assignable(x.Elem, t):
		c.Info.Asserts[e] = "nonnull"
		return x.Elem
	case DataNarrows(x, t):
		// row as RideRow, of an object with more properties: a copy of
		// RideRow's.
		c.Info.Asserts[e] = "narrow"
	case x.Kind == KUnknown && (NonNull(t).Kind == KError || classOf(NonNull(t)) != nil),
		x.Kind == KError && classOf(NonNull(t)) != nil && classOf(NonNull(t)).Root().ErrorBase:
		// e.cause as Error, x as HttpError: the value itself, nothing
		// if it is not one.
		c.Info.Asserts[e] = "dynamic"
	case (x.Kind == KError || classOf(x) != nil && x.Kind == KStruct) && t.Kind == KStruct && t.Struct.Class == nil && !t.Struct.External && allOptional(t.Struct):
		// cause as { type?: unknown }, as Partial<ZentraError>: a view
		// of the error's properties, each there or not.
		c.Info.Asserts[e] = "view"
	case t.Kind == KVoid:
		// x as void, as a generic T bound to void reads it: nothing.
		c.Info.Asserts[e] = "same"
	case x.Kind == KUnknown && IsMixedUnion(NonNull(t)):
		// token as string | symbol | ProviderClass: Go holds both as
		// an any.
		c.Info.Asserts[e] = "same"
	case (x.Kind == KUnknown || x.Kind == KOneOf) && (HasMethods(NonNull(t)) || AsFromUnknown(NonNull(t)) && NonNull(t).Kind == KStruct && !jsonReadable(NonNull(t), map[*Struct]bool{})):
		// dependency as RepositoryPort: the object, an instance of a
		// class that implements it, or an object of its members, which
		// keeps the instance, as `client as ExtendablePrismaClient`
		// read back `as unknown as PrismaClient` is the client.
		if x.Kind == KUnknown && HasMethods(NonNull(t)) {
			implementedView(NonNull(t))
		}
		if x.Kind == KUnknown && PortLike(NonNull(t)) {
			c.eraseFitting(e.Pos, NonNull(t))
		}
		c.Info.Asserts[e] = "dynamic"
	case (x.Kind == KUnknown || x.Kind == KClassRef || x.Kind == KCtor) && IsSymbolRecord(t):
		// target as Record<symbol, M>: the object itself.
		c.Info.Asserts[e] = "same"
	case x.Kind == KRecord && t.Kind == KStruct && t.Struct.Class == nil && !t.Struct.External && recordFields(x.Elem, t.Struct) && jsonReadable(t, map[*Struct]bool{}):
		// keys as { view: string; manage: string }, of a Record<string,
		// string> filled by key: its entries read as the properties.
		c.Info.Asserts[e] = "dynamic"
	case x.Kind == KCtor && NonNull(t).Kind == KCtor:
		// providerClass as CommandHandlerClass: the same class, read as
		// another class type (Go holds each as a *godeCtor).
		c.Info.Asserts[e] = "same"
	case x.Kind == KUnknown && NonNull(t).Kind == KCtor && AsFromUnknown(NonNull(t)):
		// value as ZentraPageClass, a class type of properties: the
		// class, as a type guard reads it.
		c.Info.Asserts[e] = "dynamic"
	case x.Kind == KUnknown && IsObjectUnion(NonNull(t)) && !slices.ContainsFunc(NonNull(t).Members, func(m *Type) bool { return !jsonReadable(m, map[*Struct]bool{}) }):
		// JSON.parse(text) as Shape, of object types a property tells
		// apart: the one it names.
		c.Info.Asserts[e] = "dynamic"
	case x.Kind == KNullable && IsMixedUnion(x.Elem) && isPrimitive(t) && mixedHolds(x, t):
		// form.get("title") as string, of string | File | null: the
		// string it holds.
		c.Info.Asserts[e] = "dynamic"
	case downcast(NonNull(x), NonNull(t)):
		// user as AppUser, of next-auth's User: the object, read as the
		// type of more properties it is (Go copies what it has).
		c.Info.Asserts[e] = "downcast"
	case x.Kind == KUnknown && len(x.Members) == 0 && NonNull(t).Kind == KFunc && NonNull(t).Func.Generic == nil:
		// args[i] as () => string, of the arguments a container passes
		// a class's constructor: the function itself, nothing (so the
		// parameter's default) where it is not one.
		c.Info.Asserts[e] = "dynamic"
	case x.Kind == KUnknown || x.Kind == KOneOf:
		if !jsonReadable(NonNull(t), map[*Struct]bool{}) {
			c.errorf(e.Pos, "GODE_SUBSET_001", "an unknown value can be read as %s only when JSON can hold it", t)
		}
		c.Info.Asserts[e] = "dynamic"
	case completes(x, t):
		// value as Payload, of a Partial<Payload> whose properties the
		// code checked: the object of each, a missing one's zero value.
		c.Info.Asserts[e] = "complete"
	default:
		c.errorf(e.Pos, "GODE_TYPE_002", "cannot assert %s as %s", x, t)
		c.Info.Asserts[e] = "same"
		return t
	}
	return t
}

// HasMethods reports whether t is an object type of the program (not a
// class's) with a method or a property that holds a function, as a port
// classes implement: what no JSON holds.
func HasMethods(t *Type) bool {
	if t.Kind != KStruct || t.Struct.Class != nil || t.Struct.External {
		return false
	}
	for _, f := range t.Struct.Fields {
		if NonNull(f.Type).Kind == KFunc {
			return true
		}
	}
	return false
}

// allOptional reports an object type whose properties may all be missing,
// as Partial<T> is.
func allOptional(st *Struct) bool {
	for _, f := range st.Fields {
		if !f.Optional {
			return false
		}
	}
	return true
}

// recordFields reports whether each property of an object type may be
// an entry of a Record of elem.
func recordFields(elem *Type, st *Struct) bool {
	for _, f := range st.Fields {
		ft := NonNull(f.Type)
		if elem.Kind == KString && ft.Kind == KString {
			// keys as { readonly [K in keyof T]: K }: a string read as
			// one of the literals, as TypeScript lets it be asserted.
			continue
		}
		if !Assignable(elem, ft) {
			return false
		}
	}
	return len(st.Fields) > 0
}

// constRows is the tuple each row of an as const array of array literals
// of one length is, [string, string] of [["a", x], ["b", y]]: of the type
// of each place, the same in every row; nil of other arrays.
func (c *Checker) constRows(lit *syntax.ArrayLit) *Type {
	n := -1
	for _, el := range lit.Elems {
		row, ok := el.(*syntax.ArrayLit)
		if !ok || slices.ContainsFunc(row.Elems, isSpread) || n >= 0 && len(row.Elems) != n {
			return nil
		}
		n = len(row.Elems)
	}
	if n < 2 || n > MaxTuple {
		return nil
	}
	mark := len(c.diags)
	defer func() { c.diags = c.diags[:mark] }()
	places := make([]*Type, n)
	lits := make([][]string, n) // a place's literals, while all are
	for _, el := range lit.Elems {
		for i, x := range el.(*syntax.ArrayLit).Elems {
			t := NonNull(c.expr(x, nil))
			if t.Kind == KString {
				// "acme-cliente" in each row: one of the literals, as
				// TypeScript reads as const; any string once one is not.
				if s, ok := x.(*syntax.StringLit); ok && (places[i] == nil || lits[i] != nil) {
					if !slices.Contains(lits[i], s.Value) {
						lits[i] = append(lits[i], s.Value)
					}
				} else {
					lits[i] = nil
				}
				t = String
			}
			if t.Kind == KInvalid || places[i] != nil && !Identical(places[i], t) {
				return nil
			}
			places[i] = t
		}
	}
	for i, ks := range lits {
		if ks != nil {
			places[i] = KeysOf(ks...)
		}
	}
	return TupleOf(places...)
}

// isDataObject reports whether e is not an object literal of data: an
// array of such literals only, as const, is an array, not a tuple.
func isDataObject(e syntax.Expr) bool {
	o, ok := e.(*syntax.ObjectLit)
	return !ok || !isDataExpr(o)
}

// downcast reports whether a value of the object type x can be read as t,
// an object type assignable to it that JSON can hold: a type of more
// properties, or of required ones where x's are optional.
func downcast(x, t *Type) bool {
	plain := func(t *Type) bool {
		return t.Kind == KStruct && t.Struct.Class == nil && !t.Struct.External && !HasMethods(t)
	}
	return plain(x) && plain(t) && Assignable(t, x) && jsonReadable(t, map[*Struct]bool{}) && jsonReadable(x, map[*Struct]bool{})
}

// widens reports whether t is x's object type with optional properties
// more, of data, and x's are the same: x as (typeof x & { role?: string }).
func widens(x, t *Type) bool {
	if (x.Kind == KNullable) != (t.Kind == KNullable) {
		return false
	}
	a, b := NonNull(x), NonNull(t)
	if a.Kind != KStruct || b.Kind != KStruct || a.Struct == b.Struct || a.Struct.Class != nil || a.Struct.External || b.Struct.Class != nil || b.Struct.External {
		return false
	}
	for _, f := range a.Struct.Fields {
		g := fieldOf(b.Struct, f.Name)
		if g == nil || g.Optional != f.Optional || !Identical(g.Type, f.Type) {
			return false
		}
	}
	extra := 0
	for _, g := range b.Struct.Fields {
		if fieldOf(a.Struct, g.Name) != nil {
			continue
		}
		if !g.Optional || NonNull(g.Type).Kind == KFunc {
			return false
		}
		extra++
	}
	return extra > 0
}

// widenStruct gives the object type a the optional properties of b it has not.
func widenStruct(a, b *Struct) {
	for _, g := range b.Fields {
		if fieldOf(a, g.Name) == nil {
			f := *g
			a.Fields = append(a.Fields, &f)
		}
	}
}

// completes reports whether x as t reads an object of data whose
// properties are t's, some optional where t's are required, as a
// Partial<T> as T.
func completes(x, t *Type) bool {
	if x.Kind != KStruct || t.Kind != KStruct || !plainData(x.Struct) || !copyable(t.Struct) {
		return false
	}
	some := false
	for _, g := range x.Struct.Fields {
		if fieldOf(t.Struct, g.Name) == nil {
			return false
		}
	}
	for _, f := range t.Struct.Fields {
		g := fieldOf(x.Struct, f.Name)
		switch {
		case g == nil:
			return false
		case Identical(g.Type, f.Type) && g.Optional == f.Optional:
		case g.Optional && !f.Optional && Identical(optionalCore(g.Type), f.Type):
			some = true
		default:
			return false
		}
	}
	return some
}

// stringLits is the values of elements that are all string literals; nil
// if there are none or another.
func stringLits(elems []syntax.Expr) []string {
	var out []string
	for _, el := range elems {
		lit, ok := el.(*syntax.StringLit)
		if !ok {
			return nil
		}
		if !slices.Contains(out, lit.Value) {
			out = append(out, lit.Value)
		}
	}
	return out
}
