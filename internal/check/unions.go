package check

import (
	"slices"
	"strconv"

	"github.com/Gode-Ts/gode-compiler/internal/names"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// A union of object types of the program, { kind: "circle"; r: number }
// | { kind: "square"; side: number }, is a KOneOf of structs: Go holds
// it as an any, a pointer to the struct of the member it is. Comparing a
// literal property (the discriminant, of a different literal in each, or
// a tag, of one in several) narrows the union to members, as TypeScript
// does, and so does "k" in x; Go asserts the member's type. A value read
// from unknown (JSON, a zod schema's output) is the member its
// discriminant names, or else the first that fits it (unionDecoder).

// extractMembers is Extract<from, pattern> (keep) or Exclude (not keep) of
// a union of objects by a pattern of literal properties, as
// Extract<Context, { ok: true }>: the members whose literal properties
// are the pattern's. A member alone is the member.
func (c *Checker) extractMembers(keep bool, from, pattern *Type) (*Type, bool) {
	if pattern.Kind != KStruct {
		return nil, false
	}
	members := from.Members
	switch from.Kind {
	case KOneOf:
	case KStruct:
		members = []*Type{from}
	default:
		return nil, false
	}
	matches := func(m *Type) bool {
		if m.Kind != KStruct {
			return false
		}
		for _, pf := range pattern.Struct.Fields {
			f := fieldNamed(m.Struct, pf.Name)
			if f == nil || pf.Literal != "" && f.Literal != pf.Literal {
				return false
			}
		}
		return true
	}
	var kept []*Type
	for _, m := range members {
		if matches(m) == keep {
			kept = append(kept, m)
		}
	}
	switch {
	case len(kept) == 0:
		return Never, true
	case len(kept) == 1:
		return kept[0], true
	case len(kept) == len(members):
		return from, true
	}
	return &Type{Kind: KOneOf, Members: kept}, true
}

// objectUnion reports whether members are object types of the program.
func (c *Checker) objectUnion(members []*Type) bool {
	if c.typeModule != "" {
		return false
	}
	for _, m := range members {
		if m.Kind != KStruct || m.Struct.External || m.Struct.Class != nil {
			return false
		}
	}
	return true
}

// newUnion makes the union of members, naming its anonymous members
// after the union and their discriminant, as ShapeCircle: Go tells the
// members apart by their types.
// objectsUnion is the union of the object types a and b, named ones or
// unions of them, as a ?? b of the two is: nil for other types.
func (c *Checker) objectsUnion(pos syntax.Pos, a, b *Type) *Type {
	var members []*Type
	add := func(t *Type) bool {
		ts := []*Type{t}
		if IsObjectUnion(t) {
			ts = t.Members
		}
		for _, m := range ts {
			if m.Kind != KStruct || m.Struct.Name == "" || !plainData(m.Struct) && !copyable(m.Struct) {
				return false
			}
			if !slices.ContainsFunc(members, func(x *Type) bool { return Identical(x, m) }) {
				members = append(members, m)
			}
		}
		return true
	}
	if !add(a) || !add(b) || len(members) < 2 {
		return nil
	}
	return c.newUnion(pos, members)
}

func (c *Checker) newUnion(pos syntax.Pos, members []*Type) *Type {
	t := &Type{Kind: KOneOf, Members: members}
	base := c.unionName
	if base == "" {
		base = "Union"
	}
	for i, m := range members {
		st := m.Struct
		if st.Name != "" {
			continue
		}
		suffix := ""
		for _, f := range st.Fields {
			if f.Literal != "" {
				suffix = f.Literal
				break
			}
		}
		if suffix == "" {
			suffix = string(rune('A' + i%26))
		}
		st.GoName = c.freshTypeName(names.Exported(base) + names.Exported(suffix))
		st.Name, st.Variant = st.GoName, true
		c.Info.Structs = append(c.Info.Structs, st)
	}
	return t
}

// freshTypeName is name, or name with a number when a type has it.
func (c *Checker) freshTypeName(name string) string {
	taken := func(n string) bool {
		if c.named[n] != nil {
			return true
		}
		return slices.ContainsFunc(c.Info.Structs, func(st *Struct) bool { return st.GoName == n })
	}
	out := name
	for i := 2; taken(out); i++ {
		out = name + itoa(i)
	}
	return out
}

func itoa(i int) string {
	if i < 10 {
		return string(rune('0' + i))
	}
	return itoa(i/10) + string(rune('0'+i%10))
}

// discriminatedStructs reports whether members are object types (not
// classes) that a property tells apart.
func discriminatedStructs(members []*Type) bool {
	for _, m := range members {
		if m.Kind != KStruct || m.Struct.Class != nil {
			return false
		}
	}
	return Discriminant(&Type{Kind: KOneOf, Members: members}) != ""
}

// IsObjectUnion reports whether t is a union of object types of the
// program.
func IsObjectUnion(t *Type) bool {
	if t.Kind != KOneOf || len(t.Members) < 2 {
		return false
	}
	for _, m := range t.Members {
		if m.Kind != KStruct {
			return false
		}
	}
	return true
}

// FieldLiteral is the literal type of the property name of st: a for
// kind: "a", true for ok: true.
func FieldLiteral(st *Struct, name string) string {
	if f := fieldOf(st, name); f != nil {
		return fieldLit(f)
	}
	return ""
}

// fieldLit is the literal type of the property f: as written, a for
// kind: "a", or of a type of one string, as a zod object's
// z.literal("a") gives.
func fieldLit(f *Field) string {
	if f.Literal != "" {
		return f.Literal
	}
	if f.Type.Kind == KString && len(f.Type.Keys) == 1 {
		return f.Type.Keys[0]
	}
	return ""
}

// FieldOf is the property name of st, or nil.
func FieldOf(st *Struct, name string) *Field { return fieldOf(st, name) }

func fieldOf(st *Struct, name string) *Field {
	for _, f := range st.Fields {
		if f.Name == name {
			return f
		}
	}
	return nil
}

// Discriminant is the property that tells apart the members of a union
// of object types: on each of them, with a different string literal
// type. "" when there is none.
func Discriminant(t *Type) string {
	if !IsObjectUnion(t) {
		return ""
	}
	for _, f := range t.Members[0].Struct.Fields {
		if fieldLit(f) == "" || f.Optional {
			continue
		}
		seen := map[string]bool{}
		ok := true
		for _, m := range t.Members {
			g := fieldOf(m.Struct, f.Name)
			if g == nil || fieldLit(g) == "" || g.Optional || seen[fieldLit(g)] {
				ok = false
				break
			}
			seen[fieldLit(g)] = true
		}
		if ok {
			return f.Name
		}
	}
	return ""
}

// presenceOf tells apart the two members of a union of object types by
// the property name, when no literal property does: has, where it is
// required and not null, and lacks, where it is missing or undefined, as
// { value: T; issues?: undefined } | { issues: Issue[] }. nil when name
// does not.
func presenceOf(t *Type, name string) (has, lacks *Type) {
	if !IsObjectUnion(t) || len(t.Members) != 2 || Discriminant(t) != "" {
		return nil, nil
	}
	for i := 0; i < 2; i++ {
		a, b := t.Members[i], t.Members[1-i]
		f := fieldOf(a.Struct, name)
		if f == nil || f.Optional || f.Type.Kind == KNull || f.Type.Kind == KNullable || f.Type.Kind == KUnknown || f.Type.Kind == KInvalid {
			continue
		}
		if g := fieldOf(b.Struct, name); g == nil || g.Type.Kind == KNull || g.Type.Kind == KVoid {
			// Missing, or exclude?: never, never there.
			return a, b
		}
	}
	return nil, nil
}

// presenceSplit splits the members of a union of object types, none of
// them told apart by a literal property, by the property name: has,
// where it is required and not null, and lacks, where it is missing or
// undefined, as "useValue" in provider tells them. nil when name does
// not, as on a member where it is optional.
func presenceSplit(t *Type, name string) (has, lacks []*Type) {
	if !IsObjectUnion(t) || Discriminant(t) != "" {
		return nil, nil
	}
	for _, m := range t.Members {
		f := fieldOf(m.Struct, name)
		switch {
		case f == nil || f.Type.Kind == KNull || f.Type.Kind == KVoid:
			lacks = append(lacks, m)
		case f.Optional || f.Type.Kind == KNullable || f.Type.Kind == KUnknown || f.Type.Kind == KInvalid:
			if f.Type.Kind == KUnknown && !f.Optional {
				// useValue: unknown, of { provide; useValue }: there,
				// whatever it holds.
				has = append(has, m)
				continue
			}
			return nil, nil
		default:
			has = append(has, m)
		}
	}
	if len(has) == 0 || len(lacks) == 0 {
		return nil, nil
	}
	return has, lacks
}

// mixedPresenceSplit splits the members of t, a mixed union, by whether
// they may have the property name: the object types that declare it, or
// the rest; nil when none or all do.
func mixedPresenceSplit(t *Type, name string) (has, lacks []*Type) {
	for _, m := range t.Members {
		if m.Kind == KLib && m.Lib == LibResult && resultMethods[name] {
			// "isErr" in value, of a Result: a method it has.
			has = append(has, m)
			continue
		}
		if m.Kind == KStruct && classOf(m) == nil && fieldOf(m.Struct, name) != nil {
			has = append(has, m)
		} else {
			lacks = append(lacks, m)
		}
	}
	if len(has) == 0 || len(lacks) == 0 {
		return nil, nil
	}
	return has, lacks
}

// IsResultUnion reports whether the union t is of Results and object
// types, as what "isErr" in value narrows ResultLike<T> | T to.
func IsResultUnion(t *Type) bool {
	if t.Kind != KOneOf || len(t.Members) < 2 {
		return false
	}
	results := 0
	for _, m := range t.Members {
		switch {
		case m.Kind == KLib && m.Lib == LibResult:
			results++
		case m.Kind == KStruct && classOf(m) == nil:
		default:
			return false
		}
	}
	return results > 0 && results < len(t.Members)
}

// resultUnionMethod is the field isErr or isOk, () => boolean, of each
// object type of the Result union t, nil if one lacks it.
func resultUnionMethod(t *Type, name string) *Field {
	if (name != "isErr" && name != "isOk") || !IsResultUnion(t) {
		return nil
	}
	var first *Field
	for _, m := range t.Members {
		if m.Kind != KStruct {
			continue
		}
		f := fieldOf(m.Struct, name)
		if f == nil || f.Optional || f.Type.Kind != KFunc || len(f.Type.Func.Params) != 0 || f.Type.Func.Result.Kind != KBool || f.Type.Func.Async || f.Type.Func.Throws {
			return nil
		}
		if first == nil {
			first = f
		}
	}
	return first
}

// ResultUnionAs reports whether each member of the Result union x reads
// as the object type t: a Result as an object of its members, an object
// as itself or a copy of t's properties.
func ResultUnionAs(x, t *Type) bool {
	if !IsResultUnion(x) || t.Kind != KStruct || t.Struct.Class != nil {
		return false
	}
	for _, m := range x.Members {
		if m.Kind == KLib {
			if !ResultAsObject(m, t) {
				return false
			}
		} else if !Assignable(m, t) && !DataNarrows(m, t) {
			return false
		}
	}
	return true
}

// resultMethods are the methods every Result of neverthrow has.
var resultMethods = map[string]bool{"isOk": true, "isErr": true, "map": true, "mapErr": true, "andThen": true, "orElse": true, "match": true, "unwrapOr": true, "asyncMap": true, "asyncAndThen": true, "andTee": true, "orTee": true, "andThrough": true, "_unsafeUnwrap": true, "_unsafeUnwrapErr": true}

// UniqueProp is the property only the member m of the union t has, which
// "useClass" in provider tells it apart by, or "".
func UniqueProp(t, m *Type) string {
	for _, f := range m.Struct.Fields {
		if has, _ := presenceSplit(t, f.Name); len(has) == 1 && has[0] == m {
			return f.Name
		}
	}
	return ""
}

// presenceTold reports whether each member of the union t has a property
// only it has, as { provide; useClass } | { provide; useFactory } |
// { provide; useValue }.
func presenceTold(t *Type) bool {
	if !IsObjectUnion(t) || len(t.Members) < 3 {
		return false
	}
	for _, m := range t.Members {
		if UniqueProp(t, m) == "" {
			return false
		}
	}
	return true
}

// PresenceProp is a property that tells apart the members of the union t
// by being there or not, or "".
func PresenceProp(t *Type) string {
	if !IsObjectUnion(t) || len(t.Members) != 2 {
		return ""
	}
	for _, m := range t.Members {
		for _, f := range m.Struct.Fields {
			if has, _ := presenceOf(t, f.Name); has != nil {
				return f.Name
			}
		}
	}
	return ""
}

// truthyIsPresent reports whether a value of t is truthy, so that if
// (x.issues) tells that it is there: an object, not a string or number.
func truthyIsPresent(t *Type) bool {
	switch t.Kind {
	case KArray, KStruct, KRecord, KDate, KFunc, KMap, KSet, KTuple, KError:
		return true
	}
	return false
}

// narrowPresence narrows the name x of x.issues, a union whose members
// it tells apart, where x.issues is truthy (want) or, when only a
// missing one is falsy, where it is not.
func (c *Checker) narrowPresence(m *syntax.MemberExpr, want, exact bool) []*Symbol {
	id, ok := m.X.(*syntax.Ident)
	if !ok || m.Optional {
		return nil
	}
	sym := c.scope.lookup(id.Name)
	if sym == nil || !narrowable(sym) {
		return nil
	}
	has, lacks := presenceOf(sym.Type, m.Name)
	if has == nil {
		return nil
	}
	t := has
	if !want {
		if !exact && !truthyIsPresent(fieldOf(has.Struct, m.Name).Type) {
			return nil
		}
		t = lacks
	}
	view := *sym
	view.Type = t
	view.NarrowedFrom = sym
	if sym.NarrowedFrom != nil {
		view.NarrowedFrom = sym.NarrowedFrom
	}
	return []*Symbol{&view}
}

// unionMembers narrows the union t to the members whose discriminant is
// one of lits (or, with not, none of them): a struct for one member, a
// union for several, nil for none.
func unionMembers(t *Type, lits []string, not bool) *Type {
	return unionMembersBy(t, Discriminant(t), lits, not)
}

// unionMembersBy is unionMembers by the literal property name, which
// may have one literal in several members (tagProp).
func unionMembersBy(t *Type, disc string, lits []string, not bool) *Type {
	var out []*Type
	for _, m := range t.Members {
		if slices.Contains(lits, fieldLit(fieldOf(m.Struct, disc))) != not {
			out = append(out, m)
		}
	}
	switch len(out) {
	case 0:
		return nil
	case 1:
		return out[0]
	case len(t.Members):
		return t
	}
	return &Type{Kind: KOneOf, Members: out}
}

// primField is the property name of every member of the union t,
// required, of primitive types that differ, read as the union of them
// (string | number), which Go holds as an any.
func primField(t *Type, name string) (*Field, *Type) {
	var types []*Type
	var first *Field
	for _, m := range t.Members {
		f := fieldOf(m.Struct, name)
		if f == nil || f.Optional || !isPrimitive(f.Type) {
			return nil, nil
		}
		if first == nil {
			first = f
		}
		types = append(types, f.Type)
	}
	u := primUnion(types, false)
	if u == nil {
		return nil, nil
	}
	return &Field{Name: first.Name, GoName: first.GoName, Type: u}, u
}

// commonField is the property name of every member of the union t,
// with the type it has on all of them.
func commonField(t *Type, name string) (*Field, *Type) {
	var first *Field
	var typ *Type
	for _, m := range t.Members {
		f := fieldOf(m.Struct, name)
		if f == nil {
			return nil, nil
		}
		if first == nil {
			first, typ = f, f.Type
			continue
		}
		if f.Optional != first.Optional && Identical(optionalCore(f.Type), optionalCore(first.Type)) {
			// version, optional in one member and required in another:
			// undefined where it is not there.
			if !first.Optional {
				first = &Field{Name: first.Name, GoName: first.GoName, Type: first.Type, Optional: true, Readonly: first.Readonly}
			}
			typ = first.Type
			continue
		}
		if f.Optional == first.Optional && !f.Optional && f.Type.Kind == KStruct && typ.Kind == KStruct && (EmbedsStruct(f.Type.Struct, typ.Struct) || EmbedsStruct(typ.Struct, f.Type.Struct)) {
			// stats: Stats in one member, DriverStats extends Stats in
			// another: a Stats.
			if EmbedsStruct(typ.Struct, f.Type.Struct) {
				typ = f.Type
			}
			first = &Field{Name: first.Name, GoName: first.GoName, Type: typ, Readonly: first.Readonly}
			continue
		}
		if f.Optional != first.Optional || !Identical(f.Type, first.Type) {
			return nil, nil
		}
	}
	if first.Optional {
		typ = UndefOf(optionalCore(typ))
	}
	return first, typ
}

// tagProp reports whether each member of the union t has the property
// name, required, of a literal type, as a discriminant does, but which
// may be the same in several: mode, of { mode: "exact"; url } | { mode:
// "exact"; url; tenantId } | { mode: "local"; ... }. Comparing it
// narrows t to the members of the literals compared.
func tagProp(t *Type, name string) bool {
	if !IsObjectUnion(t) {
		return false
	}
	for _, m := range t.Members {
		f := fieldOf(m.Struct, name)
		if f == nil || f.Optional || fieldLit(f) == "" {
			return false
		}
	}
	return true
}

// unionSubject is what a test of x narrows: the name x, or the path a.b,
// a property, which a view named by the path narrows as narrowPath does
// (profile.api.mode === "exact" narrows profile.api). cur has the type x
// has now, and root the declared one, which a view narrows from.
func (c *Checker) unionSubject(x syntax.Expr) (cur, root *Symbol) {
	return c.unionSubjectAt(x, false)
}

// unionSubjectAt is unionSubject, through the optional links of a chain
// (p?.api of p?.api.mode === "local", which holds only where p is there)
// when through is set.
func (c *Checker) unionSubjectAt(x syntax.Expr, through bool) (cur, root *Symbol) {
	switch x := x.(type) {
	case *syntax.Ident:
		sym := c.scope.lookup(x.Name)
		if sym == nil || !narrowable(sym) {
			return nil, nil
		}
		if sym.NarrowedFrom != nil {
			return sym, sym.NarrowedFrom
		}
		return sym, sym
	case *syntax.MemberExpr:
		key, t := PathKey(x), c.Info.Types[x]
		if through {
			key = linkKey(x)
			if t != nil && t.Kind == KNullable && optionalLink(x) {
				t = NonNull(t)
			}
		}
		if key == "" || t == nil || x.Optional && !through {
			return nil, nil
		}
		if info := c.Info.Members[x]; info == nil || info.Field == nil && info.Lib != "neverthrow.value" {
			return nil, nil
		}
		if sym := c.scope.lookup(key); sym != nil && sym.NarrowedFrom != nil {
			return sym, sym.NarrowedFrom
		}
		s := &Symbol{Name: key, Kind: SymLocal, Type: t}
		return s, s
	}
	return nil, nil
}

// linkKey is PathKey of a chain with optional links, p?.api.mode read as
// p.api.mode, where it holds.
func linkKey(e syntax.Expr) string {
	switch e := e.(type) {
	case *syntax.Ident:
		return e.Name
	case *syntax.MemberExpr:
		if k := linkKey(e.X); k != "" {
			return k + "." + e.Name
		}
	}
	return ""
}

// optionalLink reports whether the chain e has an optional link, and
// chainRoot is the name it starts at.
func optionalLink(e syntax.Expr) bool {
	for {
		m, ok := e.(*syntax.MemberExpr)
		if !ok {
			return false
		}
		if m.Optional {
			return true
		}
		e = m.X
	}
}

func chainRoot(e syntax.Expr) *syntax.Ident {
	for {
		switch x := e.(type) {
		case *syntax.Ident:
			return x
		case *syntax.MemberExpr:
			e = x.X
		default:
			return nil
		}
	}
}

// unionView is the view of cur, narrowed from root, as t.
func unionView(cur, root *Symbol, t *Type) []*Symbol {
	view := *cur
	view.Type = t
	view.NarrowedFrom = root
	return []*Symbol{&view}
}

// narrowDisc reads x.kind === "circle" for a name x of a union of object
// types: where it holds (eq), x is the member with that kind, and where
// it does not, the others.
func (c *Checker) narrowDisc(left, right syntax.Expr, eq bool) []*Symbol {
	if id, isIdent := left.(*syntax.Ident); isIdent {
		// kind of const { kind } = props: as props.kind.
		if sym := c.scope.lookup(id.Name); sym != nil && sym.Of != nil && sym.Const {
			left = sym.Of
		}
	}
	m, ok := left.(*syntax.MemberExpr)
	if !ok || m.Optional {
		return nil
	}
	if b, isBool := right.(*syntax.BoolLit); isBool {
		return c.narrowUnion(m, []string{strconv.FormatBool(b.Value)}, !eq)
	}
	if n, isNum := c.literalConst(right).(*syntax.NumberLit); isNum && !n.BigInt {
		return c.narrowNumLit(m, numLitKey(n.Text), !eq)
	}
	lit, isLit := right.(*syntax.StringLit)
	if !isLit {
		return nil
	}
	return c.narrowUnion(m, []string{lit.Value}, !eq)
}

// narrowNumLit narrows the name x of x.version === 2 to the members whose
// version may be 2, a number of that literal or of any, and of !== to
// those whose version may be another: of other literals, of any, or
// optional. Of a union some member of which has the property of a literal
// type, as { contractVersion: 2 } | { contractVersion?: 1 }.
func (c *Checker) narrowNumLit(m *syntax.MemberExpr, lit string, not bool) []*Symbol {
	sym, root := c.unionSubjectAt(m.X, !not)
	if sym == nil || !IsObjectUnion(sym.Type) {
		return nil
	}
	typed := false
	var out []*Type
	for _, mt := range sym.Type.Members {
		f := fieldOf(mt.Struct, m.Name)
		var own string
		if f != nil && NonNull(f.Type).Kind == KNumber {
			own = NonNull(f.Type).NumLit
			typed = typed || own != ""
		}
		may := f != nil && NonNull(f.Type).Kind == KNumber && (own == "" || own == lit)
		if not {
			may = f == nil || f.Optional || f.Type.Kind == KNullable || NonNull(f.Type).Kind != KNumber || own != lit
		}
		if may {
			out = append(out, mt)
		}
	}
	if !typed || len(out) == 0 || len(out) == len(sym.Type.Members) {
		return nil
	}
	t := out[0]
	if len(out) > 1 {
		t = &Type{Kind: KOneOf, Members: out}
	}
	return unionView(sym, root, t)
}

// narrowUnion narrows the name x of x.kind to the members whose kind is
// one of lits, or with not none of them.
func (c *Checker) narrowUnion(m *syntax.MemberExpr, lits []string, not bool) []*Symbol {
	if m.Optional {
		return nil
	}
	sym, root := c.unionSubjectAt(m.X, !not)
	if sym == nil || sym.Type.Kind != KOneOf || Discriminant(sym.Type) != m.Name && !tagProp(sym.Type, m.Name) {
		return nil
	}
	t := unionMembersBy(sym.Type, m.Name, lits, not)
	if t == nil || t == sym.Type {
		return nil
	}
	return unionView(sym, root, t)
}

// narrowable reports whether a test of sym narrows it where the test holds:
// a local, a parameter, or a const of the module or one it imports, as an
// npm package's const empty: Result<JsonObject>, which nothing reassigns
// in between.
func narrowable(sym *Symbol) bool {
	return sym.Kind == SymLocal || sym.Kind == SymParam || sym.Kind == SymModuleVar && sym.Const
}

// switchUnion narrows, in each case of switch (x.kind), the name x to
// the members its labels name, and marks a switch with a case for each
// member as exhaustive. A case that the one before falls into is not
// narrowed.
func (c *Checker) switchUnion(s *syntax.SwitchStmt) [][]*Symbol {
	m, ok := s.Disc.(*syntax.MemberExpr)
	if !ok {
		return nil
	}
	id, ok := m.X.(*syntax.Ident)
	if !ok {
		return nil
	}
	sym := c.scope.lookup(id.Name)
	if sym == nil || sym.Type.Kind != KOneOf || Discriminant(sym.Type) != m.Name && !tagProp(sym.Type, m.Name) {
		return nil
	}
	out := make([][]*Symbol, len(s.Cases))
	var all, group []string
	hasDefault, groupDefault, fallen, plain := false, false, false, true
	def := -1
	for i, sc := range s.Cases {
		lit, ok := sc.Test.(*syntax.StringLit)
		b, isBool := sc.Test.(*syntax.BoolLit)
		switch {
		case sc.Test == nil:
			hasDefault, groupDefault = true, true
		case ok:
			all = append(all, lit.Value)
			group = append(group, lit.Value)
		case isBool:
			// switch (r.ok) { case false: ... }
			all = append(all, strconv.FormatBool(b.Value))
			group = append(group, strconv.FormatBool(b.Value))
		default:
			plain = false
		}
		if len(sc.Body) == 0 && i < len(s.Cases)-1 {
			continue // an empty case runs the next one's statements
		}
		switch {
		case !plain || fallen:
		case !groupDefault:
			out[i] = c.narrowUnion(m, group, false)
		case len(group) == 0:
			def = i
		}
		fallen = fallsThrough(sc.Body)
		group, groupDefault = nil, false
	}
	if !plain {
		return out
	}
	if def >= 0 {
		// default: the members no case names.
		out[def] = c.narrowUnion(m, all, true)
	}
	if !hasDefault && unionMembersBy(sym.Type, m.Name, all, true) == nil {
		s.Exhaustive = true
	}
	return out
}

// mixedUnion makes number | Leaf | Node, primitives and object types the
// program tells apart (by a discriminant, when there are several): Go
// holds it as any, and typeof x === "number" picks the primitives or
// the objects. nil when members has anything else.
func (c *Checker) mixedUnion(pos syntax.Pos, members []*Type) *Type {
	var prims, objs, classes []*Type
	arrays := 0
	var errs []*Type
	for _, m := range members {
		switch m.Kind {
		case KError:
			// PrismaClient | Error: instanceof Error tells the error
			// apart.
			if len(errs) > 0 {
				return nil
			}
			errs = append(errs, m)
		case KString, KNumber, KBool, KSymbol:
			p := &Type{Kind: m.Kind}
			if !slices.ContainsFunc(prims, func(q *Type) bool { return q.Kind == m.Kind }) {
				prims = append(prims, p)
			}
		case KCtor, KFunc:
			// string | (new (...args: any[]) => unknown): typeof tells
			// the class, or the function, apart: one of them.
			if len(classes) > 0 {
				return nil
			}
			classes = append(classes, m)
		case KArray:
			// readonly Token[] | Record<string, Token>: Array.isArray
			// tells the array apart.
			arrays++
			objs = append(objs, m)
		case KStruct:
			if m.Struct.External {
				return nil
			}
			objs = append(objs, m)
		case KRecord, KDate:
			// string | Record<string, unknown>, string | Date: the one
			// object type of the union.
			objs = append(objs, m)
		case KLib:
			// string | Result<string, Error>: a Result is the one.
			if !IsResultLike(m) {
				return nil
			}
			objs = append(objs, m)
		default:
			return nil
		}
	}
	results := slices.IndexFunc(objs, IsResultLike)
	if results >= 0 && len(prims) == 0 && len(objs) > 1 {
		// Result<Task, Error> | Task: a Result and object types, which
		// it stands apart from as any value from a Result.
		rest := slices.Delete(slices.Clone(objs), results, results+1)
		if len(rest) == 1 && rest[0].Kind == KArray {
			// Result<T[], Error> | T[]: a Result, or the array.
			return &Type{Kind: KOneOf, Members: append(rest, objs[results])}
		}
		if slices.ContainsFunc(rest, func(o *Type) bool { return o.Kind != KStruct }) {
			return nil
		}
		if len(rest) > 1 {
			if !c.objectUnion(rest) {
				return nil
			}
			c.newUnion(pos, rest)
		}
		return &Type{Kind: KOneOf, Members: append(rest, objs[results])}
	}
	if arrays > 1 || len(classes) > 0 && results >= 0 {
		return nil
	}
	plain := slices.DeleteFunc(slices.Clone(objs), func(o *Type) bool { return o.Kind == KArray })
	if len(plain) == 2 && len(prims) == 0 && len(classes) == 0 && arrays == 0 && len(errs) == 0 && classAndRecord(plain[0], plain[1]) {
		// Headers | Record<string, string>: instanceof tells the
		// instance of the class apart.
		return &Type{Kind: KOneOf, Members: plain}
	}
	// Members typeof, then Array.isArray, tell apart: of two kinds at
	// least.
	kinds := len(prims) + len(classes) + arrays + len(errs)
	if len(plain) > 0 {
		kinds++
	}
	if kinds < 2 {
		return nil
	}
	if len(plain) > 1 && slices.ContainsFunc(plain, func(o *Type) bool { return o.Kind == KRecord || o.Kind == KDate || o.Kind == KLib }) {
		return nil
	}
	if len(plain) > 1 {
		if !c.objectUnion(plain) {
			return nil
		}
		c.newUnion(pos, plain)
	}
	if len(errs) > 0 && (len(plain) > 1 || len(classes) > 0 || results >= 0) {
		// An error among object types instanceof tells apart by class:
		// one of them, or an error.
		return nil
	}
	t := &Type{Kind: KOneOf, Members: append(append(append(prims, classes...), objs...), errs...)}
	t.ReadFunc = len(classes) > 0 && classes[0].Kind == KFunc
	return t
}

// classAndRecord reports an instance of a class of the program and a
// Record, in either order.
func classAndRecord(a, b *Type) bool {
	instance := func(t *Type) bool {
		return t.Kind == KStruct && t.Struct.Class != nil && !t.Struct.External && !t.Struct.Class.Hierarchy()
	}
	return instance(a) && b.Kind == KRecord || instance(b) && a.Kind == KRecord
}

// ClassOrRecord reports a union of an instance of a class and a Record,
// as Headers | Record<string, string>, which instanceof tells apart.
func ClassOrRecord(t *Type) bool {
	return t.Kind == KOneOf && len(t.Members) == 2 && classAndRecord(t.Members[0], t.Members[1])
}

// MixedError is the error member of a mixed union, as of Client | Error;
// nil if it has none.
func MixedError(t *Type) *Type {
	if t.Kind != KOneOf {
		return nil
	}
	for _, m := range t.Members {
		if m.Kind == KError {
			return m
		}
	}
	return nil
}

// withoutMember is the union t without its members of kind k: the one
// left, or the union of those left.
func withoutMember(t *Type, k Kind) *Type {
	var rest []*Type
	for _, m := range t.Members {
		if m.Kind != k {
			rest = append(rest, m)
		}
	}
	if len(rest) == 1 {
		return rest[0]
	}
	u := *t
	u.Members = rest
	return &u
}

// IsMixedUnion reports whether t is a union of primitives and object
// types of the program, as number | Closure.
func IsMixedUnion(t *Type) bool {
	if t.Kind != KOneOf || IsObjectUnion(t) {
		return false
	}
	if ClassOrRecord(t) {
		return true
	}
	prim, obj, result, class, arr, errT := false, false, false, false, false, false
	for _, m := range t.Members {
		switch m.Kind {
		case KError:
			errT = true
		case KString, KNumber, KBool, KSymbol:
			prim = true
		case KCtor, KFunc:
			if m.Kind == KFunc && !t.ReadFunc {
				// A callback of a package's options: set, not read.
				return false
			}
			class = true
		case KArray:
			arr = true
		case KRecord, KDate:
			obj = true
		case KLib:
			if !IsResultLike(m) {
				return false
			}
			result = true
		case KStruct:
			if m.Struct.External {
				return false
			}
			obj = true
		default:
			return false
		}
	}
	return prim && (obj || result || class || arr || errT) || result && (obj || arr) || class && (obj || arr) || arr && obj || errT && (obj || arr)
}

// ObjectPart is the object types of a mixed union, as a union of them,
// the one, or nil.
func ObjectPart(t *Type) *Type {
	if !IsMixedUnion(t) {
		return nil
	}
	var objs []*Type
	for _, m := range t.Members {
		if m.Kind == KStruct {
			objs = append(objs, m)
		}
	}
	return unionOf(objs)
}

// unionOf is the type of a value of one of ts, members of a mixed union.
func unionOf(ts []*Type) *Type {
	if len(ts) == 1 {
		return ts[0]
	}
	allPrim := !slices.ContainsFunc(ts, func(t *Type) bool {
		return t.Kind == KStruct || t.Kind == KRecord || t.Kind == KSymbol || t.Kind == KCtor || t.Kind == KArray || t.Kind == KDate || t.Kind == KLib
	})
	if allPrim {
		return &Type{Kind: KUnknown, Members: ts}
	}
	return &Type{Kind: KOneOf, Members: ts}
}

// typeofNarrowed is the mixed union t, or t | undefined, where typeof
// of it is name (eq) or is not: the members typeof gives name for, or the
// others; nil if that is all of them or none.
func typeofNarrowed(t *Type, name string, eq bool) *Type {
	u := NonNull(t)
	if !IsMixedUnion(u) {
		return nil
	}
	var in []*Type
	for _, m := range u.Members {
		got := typeofName(m)
		if m.Kind == KStruct || m.Kind == KRecord || m.Kind == KDate || m.Kind == KArray || m.Kind == KLib {
			got = "object"
		}
		if (got == name) == eq {
			in = append(in, m)
		}
	}
	if len(in) == 0 || len(in) == len(u.Members) && u == t {
		return nil
	}
	n := unionOf(in)
	if t.Kind == KNullable && !eq {
		// Not a string: one of the others, or missing.
		if t.Undef {
			return UndefOf(n)
		}
		return NullableOf(n)
	}
	return n
}

// typeofView narrows the name of a mixed union for typeof x === name:
// where it holds (eq), to the members typeof gives name for, and where
// it does not, to the others.
func typeofView(sym *Symbol, name string, eq bool) *Symbol {
	t := typeofNarrowed(sym.Type, name, eq)
	if t == nil {
		return nil
	}
	view := *sym
	view.Type = t
	view.NarrowedFrom = sym
	if sym.NarrowedFrom != nil {
		view.NarrowedFrom = sym.NarrowedFrom
	}
	return &view
}

// withoutStruct is the union t without its member m.
func withoutStruct(t *Type, m *Type) *Type {
	var rest []*Type
	for _, x := range t.Members {
		if x != m {
			rest = append(rest, x)
		}
	}
	if len(rest) == 1 {
		return rest[0]
	}
	u := *t
	u.Members = rest
	return &u
}
