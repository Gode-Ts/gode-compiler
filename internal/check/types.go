// Package check type-checks a syntax.File against the TypeScript subset godec
// compiles, resolves every identifier, call and member access, and records
// the results in Info for the Go emitter.
package check

import (
	"fmt"
	"go/types"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// Kind classifies a Type.
type Kind int

const (
	KInvalid  Kind = iota // after an error; assignable everywhere to avoid cascades
	KNumber               // float64
	KString               // string
	KBool                 // bool
	KVoid                 // no value
	KNull                 // the type of null and undefined literals
	KUnknown              // a value of unknown shape (Go any)
	KArray                // []Elem
	KRecord               // map[string]Elem
	KStruct               // *Struct, or Struct for external types
	KNullable             // Elem | null | undefined
	KFunc                 // a function value
	KError                // an Error object (Go error)
	KLib                  // an opaque library object, such as a gopress Response
	KHandle               // a JavaScript object from an npm package, used through its methods
	// KOneOf is a union of types of different kinds, Members, as a property
	// of an options object may take a function or another value. Go holds
	// it as any; the program can set it, not read it.
	KOneOf
	// KTuple is a fixed-length array [A, B] whose elements, Members, have
	// types of their own. Go holds it as a *godeTupleN.
	KTuple
	KDate // a JavaScript Date (*godeDate)
	KMap  // Map<Key, Elem> (*godeMap[K, V]), in insertion order
	KSet  // Set<Elem> (*godeSet[T]), in insertion order
	// KIter is the iterator of Map and Set keys(), values() and entries()
	// (iter.Seq[Elem]), which for...of, spread and Array.from read live.
	KIter
	// KRegExp is a JavaScript RegExp (*godeRegExp).
	KRegExp
	// KGo is a value of a Go package the program imports as "go:path",
	// of the Go type GoT: used through its methods and fields.
	KGo
	// KSymbol is a JavaScript symbol (*godeSymbol), Symbol("d") or
	// Symbol.for("key"): told apart by identity.
	KSymbol
	// KClassRef is a class of the program used as a value, typeof C, as
	// { handler: OrderHandler }: Ref names it.
	KClassRef
	// KCtor is a class as a type, new (...args: any[]) => T: Func is
	// what new makes of it (nil for a type of no new, as { readonly
	// prototype: object }), Abstract marks abstract new, and Struct
	// holds the properties the type reads of the class, as its name or
	// one keyed by a symbol, [key]?: M. Go holds one as a *godeCtor.
	KCtor
	// KBigInt is a JavaScript bigint (*godeBig), as 2n or BigInt(x).
	KBigInt
)

// Type is a TypeScript type the compiler understands.
type Type struct {
	Kind Kind
	// Weak marks a KSet a WeakSet: of objects, held by their identity.
	Weak   bool
	Elem   *Type
	Key    *Type // the keys of a KMap
	Struct *Struct
	Func   *Func
	Lib    string
	Class  *JSClass // KHandle
	// Members are the types of a KOneOf.
	Members []*Type
	// Keys are the strings a KString may be, for a literal ("name") or
	// keyof X in the declarations of a package; nil for any string.
	Keys []string
	// Enum marks Keys of the program's own values, a schema's z.enum([...])
	// or an array of strings as const: a string passes as one, as the
	// program's own unions of literals are strings.
	Enum bool
	// NumLit is the number a KNumber of a literal type is, as written
	// (contractVersion: 2, z.literal(2)): a test of it narrows a union.
	// It is a number all the same, of any other.
	NumLit string
	// Undef marks a KNullable whose missing value is undefined rather than
	// null: T | undefined, an optional field or parameter, x?.y, find().
	// console.log prints it so.
	Undef bool
	// Null marks a KNullable written T | null: null, and not undefined,
	// is what it holds when it holds no T.
	Null bool
	// Rx is what is known of a KRegExp made from a literal.
	Rx *RxInfo
	// Match marks the string array of a RegExp match, which also has
	// index, input and groups.
	Match bool
	// HTML marks a KString of HTML, a React node (see jsx.go).
	HTML bool
	// JSONArg marks the KUnknown of an argument that is JSON (a Prisma
	// query's): an object literal given it is a Record of JSONArg, an
	// array literal an array of it, whatever their shapes.
	JSONArg bool
	// GoT is the Go type of a KGo.
	GoT types.Type
	// Zod is what a zod schema reads, for a KLib of zod.
	Zod *ZodInfo
	// Ref is the class of a KClassRef.
	Ref *ClassRef
	// Classes are the classes a KCtor of a list of classes holds,
	// [CreateNoteHandler, ClearNotesHandler]: it passes as a class type
	// each of them passes as.
	Classes []*ClassRef
	// Either marks a ResultAsync that stands for Result<T, E> |
	// ResultAsync<T, E> (| a Promise of them), which Go holds alike: a
	// Result passes as one, and it is read as a ResultAsync.
	Either bool
	// Abstract marks a KCtor of abstract new (...) => T, which a class
	// passes as, abstract or not, and new does not make.
	Abstract bool
	// ReadFunc marks a union of the program with a function member, as
	// ((id: string) => string) | Record<string, string>, which typeof
	// tells apart: the program reads it.
	ReadFunc bool
}

// ClassRef is a class of the program as a value: a function to
// JavaScript, which the program passes, compares and reads the name of.
type ClassRef struct {
	Name    string // as declared in the program
	GoName  string // the Go variable that stands for it
	Extends string // the class it extends, as declared, or ""
	// Written and ExtendsWritten are the names JavaScript knows them
	// by, when the program renamed them (a workspace package's).
	Written, ExtendsWritten string
	// Class is the class, nil for a generic one.
	Class *ClassInfo
	// Decorators are the class's @d, as checked.
	Decorators []*Decorator
	typ        *Type
}

// Decorator is a @d of a class: Expr is d, a function of Type that
// takes the class.
type Decorator struct {
	Expr syntax.Expr
	Type *Func
}

// Type is the class as a value, typeof C.
func (r *ClassRef) Type() *Type { return r.typ }

// JSName is the class's name in JavaScript.
func (r *ClassRef) JSName() string {
	if r.Written != "" {
		return r.Written
	}
	return r.Name
}

// JSExtends is the name of the class it extends in JavaScript.
func (r *ClassRef) JSExtends() string {
	if r.ExtendsWritten != "" {
		return r.ExtendsWritten
	}
	return r.Extends
}

// UndefOf is t | undefined.
func UndefOf(t *Type) *Type {
	if t.Kind == KNullable || t.Kind == KInvalid || t.Kind == KUnknown || t.Kind == KNull {
		return t
	}
	return &Type{Kind: KNullable, Elem: t, Undef: true}
}

// KeysOf is the type of a string that is one of keys.
func KeysOf(keys ...string) *Type {
	return &Type{Kind: KString, Keys: keys}
}

// NumLitOf is the number type of the literal text, 2 of contractVersion: 2.
func NumLitOf(text string) *Type {
	return &Type{Kind: KNumber, NumLit: numLitKey(text)}
}

// numLitKey is text as a number, read so that 2 and 2.0 are one.
func numLitKey(text string) string {
	v, err := strconv.ParseFloat(strings.ReplaceAll(text, "_", ""), 64)
	if err != nil {
		return text
	}
	return strconv.FormatFloat(v, 'g', -1, 64)
}

// JSClass is a class or interface of an npm package whose values the
// program holds as JavaScript objects and uses through their methods and
// properties.
type JSClass struct {
	Name   string
	GoName string
	Module string
	// Export is the name the module exports the class under, for new.
	Export string
	decl   *syntax.TypeDecl
	path   string
	// A generic class is instantiated by each use, as List<number>: Of
	// is the generic class and TypeArgs bind its type parameters, in
	// order in Args. The generic class itself, without them, only
	// serves to construct instances.
	Of       *namedType
	Args     []*Type
	TypeArgs map[string]*Type
	// Members are built when first used.
	methods map[string][]*FuncInfo
	// unusable says why each method left out cannot be called.
	unusable map[string]string
	getters  map[string]*FuncInfo
	ctors    []*FuncInfo
}

// Struct is an object type. Named structs come from type aliases and
// interfaces; anonymous ones from object literals without a contextual type.
type Struct struct {
	Name   string // TypeScript name; empty when anonymous
	GoName string
	Fields []*Field
	// Class is set for the instances of a class of the program.
	Class *ClassInfo
	// Variant marks an anonymous member of a union, which gode names
	// after the union, but shows as written.
	Variant bool
	// External structs are declared with `declare type` and defined in Go by
	// the runtime. They keep Go value semantics; program structs are pointers,
	// which gives them JavaScript reference semantics.
	External bool
	// Incomplete structs, of npm packages, leave out required properties
	// gode cannot represent: values of them come from the package, and the
	// program can read them but not build them or send them back.
	Incomplete bool
	// Dynamic marks a struct of the runtime written as JSON by its own
	// keys, as a zod issue.
	Dynamic bool
	// Of and Args are set on an instance of a generic npm interface, as
	// Box<number>.
	Of   *namedType
	Args []*Type
	// Embeds is the interface the first of whose extends names, whose
	// properties come first: Go embeds its struct, so a value of this
	// type is one of it, the same object.
	Embeds *Struct
	// Implemented marks an interface a class implements: a value of it
	// may stand for an instance, which console.log and JSON write.
	Implemented bool
	// Getters are the properties an object literal of the type gives with
	// a getter, get isRunning() { ... }: Go keeps the getter with the
	// value, and reads the property through it.
	Getters map[string]bool
}

// HasGetter reports whether a value of t may give the property name with
// a getter.
func HasGetter(t *Type, name string) bool {
	t = NonNull(t)
	if t == nil || t.Kind != KStruct {
		return false
	}
	for st := t.Struct; st != nil; st = st.Embeds {
		if st.Getters[name] {
			return true
		}
	}
	return false
}

// HasGetters reports whether a value of t may give properties with
// getters, which a copy of it or its JSON reads first.
func HasGetters(t *Type) bool {
	t = NonNull(t)
	if t == nil || t.Kind != KStruct {
		return false
	}
	for st := t.Struct; st != nil; st = st.Embeds {
		if len(st.Getters) > 0 {
			return true
		}
	}
	return false
}

// EmbedsStruct reports whether s has the struct d embedded, at any
// depth.
func EmbedsStruct(s, d *Struct) bool {
	for e := s.Embeds; e != nil; e = e.Embeds {
		if e == d {
			return true
		}
	}
	return false
}

// Field is a struct property.
type Field struct {
	Name   string
	GoName string
	// Readonly marks a property the program does not set: readonly, or
	// a method of an interface.
	Readonly bool
	// Private marks a #name of a class, which console.log and JSON leave
	// out.
	Private  bool
	Type     *Type
	Optional bool
	// Unset marks a class property that is not there until it is set.
	Unset bool
	// Literal is the string of a property typed as a string literal,
	// kind: "circle", which can tell apart the members of a union.
	Literal string
	// Action marks a function prop of a client component, which holds a
	// server action: the server sends a reference to it, the JSON of
	// {id, args} in a string, and the browser calls it by a POST.
	Action bool
}

// Func is a function signature.
type Func struct {
	// MaybeSync marks an async function of Promise<void> | void, which
	// a function returning nothing passes as.
	MaybeSync bool
	Params    []*Type
	Names     []string
	Result    *Type // KVoid when nothing is returned
	Async     bool
	// Throws is set for functions that can raise an error; in Go they return
	// an extra error value. Async functions always return one.
	Throws bool
	// NPMCallback is set for the type of a function the program passes to
	// an npm package. Such a function may throw, so in Go it always
	// returns an error, and it may take fewer parameters than Params.
	NPMCallback bool
	// NilUndefined is set for a callback declared to return T | undefined:
	// its null result is undefined in JavaScript, where otherwise it is
	// null.
	NilUndefined bool
	// Guard is set for a type guard, returning x is T.
	Guard *Guard
	// Rest is set when the last parameter is ...xs: T[], an array of the
	// arguments from there on.
	Rest bool
	// Generic is set for a generic method of an object type of the
	// program, run<T>(...): this Func is it with its type parameters
	// unknown, and each call types an instance.
	Generic *GenericFunc
}

// Guard says that where a function returns true, its parameter Param has
// type Type.
type Guard struct {
	Param int
	Type  *Type
}

var (
	Invalid = &Type{Kind: KInvalid}
	Number  = &Type{Kind: KNumber}
	String  = &Type{Kind: KString}
	Bool    = &Type{Kind: KBool}
	Void    = &Type{Kind: KVoid}
	Null    = &Type{Kind: KNull}
	// Undefined is the type of undefined: null, which an unknown holds
	// apart from it.
	Undefined = &Type{Kind: KNull, Undef: true}
	Unknown   = &Type{Kind: KUnknown}
	ErrorT    = &Type{Kind: KError}
	DateT     = &Type{Kind: KDate}
)

func ArrayOf(elem *Type) *Type    { return &Type{Kind: KArray, Elem: elem} }
func RecordOf(elem *Type) *Type   { return &Type{Kind: KRecord, Elem: elem} }
func MapOf(key, elem *Type) *Type { return &Type{Kind: KMap, Key: key, Elem: elem} }
func SetOf(elem *Type) *Type      { return &Type{Kind: KSet, Elem: elem} }
func IterOf(elem *Type) *Type     { return &Type{Kind: KIter, Elem: elem} }

// NonNullIf is NonNull(t) when strip is set: an optional tuple element
// read as its type.
func NonNullIf(t *Type, strip bool) *Type {
	if strip {
		return NonNull(t)
	}
	return t
}

// MaxTuple is the most elements a tuple may have.
const MaxTuple = 8

// TupleOf is the tuple [members...].
func TupleOf(members ...*Type) *Type { return &Type{Kind: KTuple, Members: members} }
func LibType(name string) *Type      { return &Type{Kind: KLib, Lib: name} }

// NullableOf returns t | null. Nullable types do not nest.
func NullableOf(t *Type) *Type {
	if t.Kind == KNullable || t.Kind == KInvalid || t.Kind == KUnknown || t.Kind == KNull {
		return t
	}
	return &Type{Kind: KNullable, Elem: t}
}

// NonNull strips null and undefined from t.
func NonNull(t *Type) *Type {
	if t == nil {
		// A type not known where it is read, reported there.
		return Invalid
	}
	if t.Kind == KNullable {
		return t.Elem
	}
	return t
}

// IsReference reports whether Go represents t with a type that is nil-able by
// itself, so t | null needs no extra pointer.
func (t *Type) IsReference() bool {
	switch t.Kind {
	case KArray, KRecord, KFunc, KUnknown, KError, KLib, KHandle, KOneOf, KTuple, KDate, KMap, KSet, KIter, KRegExp, KSymbol, KClassRef, KCtor, KBigInt:
		return true
	case KStruct:
		return !t.Struct.External
	case KGo:
		switch t.GoT.Underlying().(type) {
		case *types.Pointer, *types.Interface, *types.Map, *types.Slice, *types.Signature, *types.Chan:
			return true
		}
	}
	return false
}

func (t *Type) String() string { return t.str(nil) }

// str writes t; seen holds the anonymous members of unions being written,
// which a recursive type, type Node = { left: Node } | ..., meets again.
func (t *Type) str(seen map[*Struct]bool) string {
	switch t.Kind {
	case KTuple:
		parts := make([]string, len(t.Members))
		for i, m := range t.Members {
			parts[i] = m.str(seen)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case KInvalid:
		return "<invalid>"
	case KNumber:
		return "number"
	case KString:
		if t.HTML {
			return "React.ReactNode"
		}
		if t.Keys != nil {
			quoted := make([]string, len(t.Keys))
			for i, k := range t.Keys {
				quoted[i] = strconv.Quote(k)
			}
			return strings.Join(quoted, " | ")
		}
		return "string"
	case KBool:
		return "boolean"
	case KVoid:
		return "void"
	case KNull:
		return "null"
	case KUnknown:
		if len(t.Members) > 0 {
			parts := make([]string, len(t.Members))
			for i, m := range t.Members {
				parts[i] = m.str(seen)
			}
			return strings.Join(parts, " | ")
		}
		return "unknown"
	case KArray:
		if t.Elem.Kind == KNullable || t.Elem.Kind == KFunc {
			return "(" + t.Elem.str(seen) + ")[]"
		}
		return t.Elem.str(seen) + "[]"
	case KRecord:
		if IsSymbolRecord(t) {
			return "Record<symbol, " + t.Elem.str(seen) + ">"
		}
		return "Record<string, " + t.Elem.str(seen) + ">"
	case KMap:
		return "Map<" + t.Key.str(seen) + ", " + t.Elem.str(seen) + ">"
	case KSet:
		if t.Weak {
			return "WeakSet<" + t.Elem.str(seen) + ">"
		}
		return "Set<" + t.Elem.str(seen) + ">"
	case KIter:
		return "IterableIterator<" + t.Elem.str(seen) + ">"
	case KStruct:
		if t.Struct.Name != "" && !t.Struct.Variant {
			return t.Struct.Name
		}
		if seen[t.Struct] {
			if t.Struct.Name != "" {
				return t.Struct.Name
			}
			return "{ ... }"
		}
		seen = maps.Clone(seen)
		if seen == nil {
			seen = map[*Struct]bool{}
		}
		seen[t.Struct] = true
		parts := make([]string, 0, len(t.Struct.Fields))
		for _, f := range t.Struct.Fields {
			opt := ""
			if f.Optional {
				opt = "?"
			}
			if f.Literal != "" && f.Type.Kind == KBool {
				parts = append(parts, fmt.Sprintf("%s%s: %s", f.Name, opt, f.Literal))
				continue
			}
			if f.Literal != "" {
				parts = append(parts, fmt.Sprintf("%s%s: %s", f.Name, opt, strconv.Quote(f.Literal)))
				continue
			}
			parts = append(parts, fmt.Sprintf("%s%s: %s", f.Name, opt, f.Type.str(seen)))
		}
		return "{ " + strings.Join(parts, ", ") + " }"
	case KNullable:
		return t.Elem.str(seen) + " | null"
	case KFunc:
		params := make([]string, 0, len(t.Func.Params))
		for i, p := range t.Func.Params {
			name := fmt.Sprintf("arg%d", i)
			if i < len(t.Func.Names) {
				name = t.Func.Names[i]
			}
			if t.Func.Rest && i == len(t.Func.Params)-1 {
				name = "..." + name
			}
			params = append(params, name+": "+p.str(seen))
		}
		result := t.Func.Result.str(seen)
		if t.Func.Async {
			result = "Promise<" + result + ">"
		}
		return "(" + strings.Join(params, ", ") + ") => " + result
	case KError:
		return "Error"
	case KDate:
		return "Date"
	case KRegExp:
		return "RegExp"
	case KSymbol:
		return "symbol"
	case KBigInt:
		return "bigint"
	case KClassRef:
		return "typeof " + t.Ref.Name
	case KCtor:
		return ctorString(t)
	case KLib:
		if IsResultLike(t) {
			name := "Result"
			if IsResultAsync(t) {
				name = "ResultAsync"
			}
			args := "<" + t.Members[0].str(seen) + ", " + t.Members[1].str(seen) + ">"
			if t.Either {
				return "Result" + args + " | ResultAsync" + args
			}
			return name + args
		}
		if t.Lib == LibNodeBuffer {
			return "Buffer"
		}
		if t.Lib == LibPromise {
			return "Promise<" + t.Elem.str(seen) + ">"
		}
		return t.Lib
	case KHandle:
		return t.Class.Name
	case KGo:
		return types.TypeString(t.GoT, func(p *types.Package) string { return p.Name() })
	case KOneOf:
		parts := make([]string, len(t.Members))
		for i, m := range t.Members {
			parts[i] = m.str(seen)
			if m.Kind == KFunc {
				parts[i] = "(" + parts[i] + ")"
			}
		}
		return strings.Join(parts, " | ")
	}
	return "?"
}

// Identical reports whether a and b are the same type.
func Identical(a, b *Type) bool {
	if a == b {
		return true
	}
	if a.Kind != b.Kind || a.HTML != b.HTML {
		return false
	}
	switch a.Kind {
	case KClassRef:
		return a.Ref == b.Ref
	case KCtor:
		return a.Abstract == b.Abstract && (a.Func == nil) == (b.Func == nil) && (a.Func == nil || identicalFuncs(a.Func, b.Func)) && identicalProps(a.Struct, b.Struct) && slices.Equal(a.Classes, b.Classes)
	case KUnknown:
		return Assignable(a, b) && Assignable(b, a) && len(a.Members) == len(b.Members)
	case KArray, KRecord, KNullable, KSet, KIter:
		return a.Weak == b.Weak && Identical(a.Elem, b.Elem)
	case KMap:
		return Identical(a.Key, b.Key) && Identical(a.Elem, b.Elem)
	case KStruct:
		if a.Struct == b.Struct {
			return true
		}
		if a.Struct.Name != "" || b.Struct.Name != "" || len(a.Struct.Fields) != len(b.Struct.Fields) {
			return false
		}
		for i, f := range a.Struct.Fields {
			g := b.Struct.Fields[i]
			if f.Name != g.Name || f.Optional != g.Optional || f.Literal != g.Literal || !Identical(f.Type, g.Type) {
				return false
			}
		}
		return true
	case KFunc:
		if len(a.Func.Params) != len(b.Func.Params) || a.Func.Async != b.Func.Async || a.Func.Rest != b.Func.Rest || !Identical(a.Func.Result, b.Func.Result) {
			return false
		}
		for i := range a.Func.Params {
			if !Identical(a.Func.Params[i], b.Func.Params[i]) {
				return false
			}
		}
		return true
	case KLib:
		if IsResultLike(a) && IsResultLike(b) {
			return a.Lib == b.Lib && a.Either == b.Either && Identical(a.Members[0], b.Members[0]) && Identical(a.Members[1], b.Members[1])
		}
		if a.Zod != nil && b.Zod != nil && a.Lib == b.Lib {
			return Identical(a.Zod.Out, b.Zod.Out)
		}
		if a.Lib == LibPromise && b.Lib == LibPromise {
			return Identical(a.Elem, b.Elem)
		}
		return a.Lib == b.Lib
	case KHandle:
		return a.Class == b.Class
	case KGo:
		return types.Identical(a.GoT, b.GoT)
	case KOneOf, KTuple:
		if len(a.Members) != len(b.Members) {
			return false
		}
		for i := range a.Members {
			if !Identical(a.Members[i], b.Members[i]) {
				return false
			}
		}
	}
	return true
}

// Assignable reports whether a value of type src can be stored where dst is
// expected.
func Assignable(src, dst *Type) bool {
	if src.Kind == KInvalid || dst.Kind == KInvalid || isNeverT(src) {
		return true
	}
	if EmptyArray(src) && NonNull(dst).Kind == KArray {
		return true
	}
	if src.Kind == KString && src.Keys == nil && dst.Kind == KString && dst.Enum {
		// A string where a union of literals of a schema is read
		// (z.enum([...]).default(defaults.sort), status: row.status):
		// the program's own unions of literals are strings, so a value
		// of one passes, as TypeScript lets it.
		return true
	}
	if IsResultLike(src) && IsResultLike(dst) {
		// A Result does not pass as a ResultAsync, nor one as the other,
		// but either passes as Result | ResultAsync.
		return (src.Lib == dst.Lib || dst.Either) && (!src.Either || dst.Either) && resultAssignable(src, dst) ||
			dataCovariant(src, dst, 0, false)
	}
	if src.Kind == KLib && dst.Kind == KLib && src.Zod != nil && dst.Zod != nil && src.Lib == dst.Lib {
		// A schema passes as a ZodType of what it reads, or ZodTypeAny;
		// a ZodTypeAny, ZodType<any>, as any.
		if dst.Zod.Dynamic {
			// An object schema passes as z.ZodObject<z.ZodRawShape>.
			return src.Zod.Kind == "object" || src.Zod.AnyOut
		}
		return dst.Zod.Out.Kind == KUnknown || src.Zod.AnyOut || Assignable(src.Zod.Out, dst.Zod.Out)
	}
	if zodStandard(src, dst) {
		// A zod schema where a Standard Schema is read.
		return true
	}
	if ResultAsObject(src, dst) {
		// A Result where an object of its members is read.
		return true
	}
	if IsHTML(dst) && src.Kind == KNull {
		// React renders null as nothing: return null of a component.
		return true
	}
	if dst.Kind == KVoid && src.Kind == KNull && src.Undef {
		// undefined is the value of void: a fallback of a Promise<void>.
		return true
	}
	if IsHTML(dst) && !IsHTML(src) {
		// A node is HTML JSX made: a string becomes one in JSX, escaped.
		return false
	}
	if dst.Kind == KUnknown && len(dst.Members) > 0 {
		// string | number: one of its members, or a union of some.
		in := func(t *Type) bool {
			return slices.ContainsFunc(dst.Members, func(m *Type) bool { return m.Kind == t.Kind })
		}
		switch {
		case src.Kind == KUnknown:
			return len(src.Members) > 0 && !slices.ContainsFunc(src.Members, func(m *Type) bool { return !in(m) })
		case src.Kind == KNullable:
			return in(Null) && in(src.Elem)
		}
		return in(src)
	}
	if dst.Kind == KUnknown {
		return src.Kind != KVoid
	}
	if dst.Kind == KNullable {
		return src.Kind == KNull || Assignable(NonNull(src), dst.Elem)
	}
	if dst.Kind == KCtor {
		return ctorAssignable(src, dst)
	}
	if dst.Kind == KOneOf && src.Kind == KUnknown && len(src.Members) > 0 && IsMixedUnion(dst) {
		// Some of the primitives of a mixed union.
		for _, m := range src.Members {
			if OneOfMember(m, dst) == nil {
				return false
			}
		}
		return true
	}
	if dst.Kind == KOneOf && src.Kind != KOneOf {
		return OneOfMember(src, dst) != nil
	}
	if src.Kind == KGo && dst.Kind == KGo {
		// As Go assigns: a *os.File where an io.Writer is expected.
		return types.AssignableTo(src.GoT, dst.GoT)
	}
	if dst.Kind == KOneOf && src.Kind == KOneOf && (IsObjectUnion(dst) || IsMixedUnion(dst)) && (IsObjectUnion(src) || IsMixedUnion(src)) {
		// Some of the members of a union, as a union of them.
		for _, m := range src.Members {
			if OneOfMember(m, dst) == nil {
				return false
			}
		}
		return true
	}
	if dst.Kind == KIter && (src.Kind == KArray || src.Kind == KSet) && Identical(src.Elem, dst.Elem) {
		// An array or a Set where an Iterable<T> is expected: Go
		// iterates over it.
		return true
	}
	if dst.Kind == KString && dst.Keys != nil {
		// A property name: one of the keys, known as the program wrote it.
		return src.Kind == KString && src.Keys != nil && subset(src.Keys, dst.Keys)
	}
	if s := classOf(src); s != nil && dst.Kind == KError {
		return s.IsError()
	}
	if s, d := classOf(src), classOf(dst); s != nil && d != nil {
		// An instance of a class is an instance of the classes it extends.
		return s.IsA(d)
	}
	if s := classOf(src); s != nil && dst.Kind == KStruct && dst.Struct.Class == nil && s.Implements(dst.Struct) {
		// An instance of a class where an interface it implements is
		// expected.
		return true
	}
	if src.Kind == KArray && dst.Kind == KArray && classOf(src.Elem) != nil && dst.Elem.Kind == KStruct && dst.Elem.Struct.Class == nil && classOf(src.Elem).Implements(dst.Elem.Struct) {
		return true
	}
	if src.Kind == KStruct && dst.Kind == KStruct && EmbedsStruct(src.Struct, dst.Struct) {
		// A Person where the Named it extends is expected.
		return true
	}
	if src.Kind == KArray && dst.Kind == KArray && src.Elem.Kind == KStruct && dst.Elem.Kind == KStruct && EmbedsStruct(src.Elem.Struct, dst.Elem.Struct) {
		// Person[] as Named[]: a new array of the same objects.
		return true
	}
	if src.Kind == KFunc && dst.Kind == KFunc && RestFits(src.Func, dst.Func) {
		return true
	}
	if src.Kind == KFunc && dst.Kind == KFunc && FewerParams(src.Func, dst.Func) {
		return true
	}
	if src.Kind == KFunc && dst.Kind == KFunc && ResultWidens(src.Func, dst.Func) {
		return true
	}
	if src.Kind == KFunc && dst.Kind == KFunc && SyncAsAsync(src.Func, dst.Func) {
		return true
	}
	if src.Kind == KFunc && dst.Kind == KFunc && AsyncWidens(src.Func, dst.Func) {
		return true
	}
	if src.Kind == KFunc && dst.Kind == KFunc && resultFuncFits(src.Func, dst.Func) {
		// () => okAsync(1) as () => ResultAsync<number, Error>: Go holds
		// every Result alike, so the function is the same.
		return true
	}
	if src.Kind == KStruct && dst.Kind == KRecord && RecordFields(src.Struct, dst.Elem) {
		return true
	}
	if !Identical(src, dst) && DataCovariant(src, dst) {
		return true
	}
	return Identical(src, dst)
}

// DataCovariant reports data of type src that reads as dst, as TypeScript
// allows, though Go needs a copy: Result<{ open: number }> as
// Result<JsonObject>, the member of one union of objects as the member of
// the other its property names, and plain objects with the same
// properties, each of which is read as the other's. Go copies it.
func DataCovariant(src, dst *Type) bool {
	return dataCovariant(src, dst, 0, false)
}

// DataNarrows reports data of type src that x as dst reads with fewer
// properties, which TypeScript allows of an object that has more: Go
// copies it as dst, its properties only, a copy writes to it do not
// reach.
func DataNarrows(src, dst *Type) bool {
	return !Identical(src, dst) && dataCovariant(src, dst, 0, true)
}

func dataCovariant(src, dst *Type, depth int, narrow bool) bool {
	if depth > 16 {
		return false
	}
	elem := func(s, d *Type) bool {
		if d.Kind == KNullable && (s.Kind == KNull || Identical(s, d.Elem)) {
			// { publishedAt: null } or { name: "Ana" } read as a
			// { publishedAt: Date | null, name: string | null }.
			return true
		}
		if d.Kind == KNullable && s.Kind == KStruct && NonNull(d.Elem).Kind == KRecord && RecordFields(s.Struct, d.Elem.Elem) {
			// data: EventData read as a Record<string, unknown> | null.
			return true
		}
		if IsMixedUnion(d) && slices.ContainsFunc(d.Members, func(m *Type) bool { return Identical(s, m) }) {
			// weight: ["400"] read as a string | string[]: that member.
			return true
		}
		if s.Kind == KCtor && len(s.Classes) > 0 && d.Kind == KCtor && ctorAssignable(s, d) {
			// [...handlers] of a list of classes as Handler classes: each
			// class as the other class type.
			return true
		}
		if s.Kind == KClassRef && d.Kind == KCtor && ctorAssignable(s, d) {
			// useClass: Clock read as a provider's class type.
			return true
		}
		if s.Kind == KFunc && d.Kind == KFunc && !Identical(s, d) && Assignable(s, d) {
			// useFactory: () => true read as (...deps: unknown[]) => T.
			return true
		}
		return Identical(s, d) || dataCovariant(s, d, depth+1, narrow) || d.Kind == KUnknown && len(d.Members) == 0 && s.Kind != KVoid ||
			s.Kind == KFunc && d.Kind == KFunc && resultFuncFits(s.Func, d.Func) ||
			s.Kind == KStruct && d.Kind == KRecord && RecordFields(s.Struct, d.Elem)
	}
	switch {
	case src.Kind == KFunc && (dst.Kind == KFunc || dst.Kind == KNullable && dst.Elem.Kind == KFunc):
		// (ctx) => ({ actorUserId, source }) as (ctx) => AuditContext: a
		// function of the same parameters whose result Go copies as the
		// other's.
		s, d := src.Func, NonNull(dst).Func
		if len(s.Params) != len(d.Params) || s.Rest || d.Rest || s.Async != d.Async || s.Throws || d.Throws || s.NPMCallback || d.NPMCallback || s.Generic != nil || d.Generic != nil {
			return false
		}
		for i := range s.Params {
			if !Identical(s.Params[i], d.Params[i]) {
				return false
			}
		}
		if s.Result == nil || d.Result == nil || s.Result.Kind == KVoid || d.Result.Kind == KVoid || Identical(s.Result, d.Result) {
			return false
		}
		return dataCovariant(s.Result, d.Result, depth+1, narrow) || d.Result.Kind == KNullable && (Identical(s.Result, d.Result.Elem) || dataCovariant(s.Result, d.Result.Elem, depth+1, narrow))
	case src.Kind == KNullable && dst.Kind == KNullable:
		return elem(src.Elem, dst.Elem)
	case IsResultLike(src) && IsResultLike(dst) && src.Lib == dst.Lib && src.Either == dst.Either:
		// ResultAsync<InvitationRecord, Error> as ResultAsync<
		// PortInvitationRecord, Error>, records of the same properties of
		// two modules: its value, or its error, copied as the other's.
		sv, dv, se, de := ResultValue(src), ResultValue(dst), ResultError(src), ResultError(dst)
		if Identical(sv, dv) && Identical(se, de) {
			return false
		}
		return (Identical(sv, dv) || dataCovariant(sv, dv, depth+1, narrow)) && (Identical(se, de) || dataCovariant(se, de, depth+1, narrow))
	case src.Kind == KArray && dst.Kind == KArray:
		return elem(src.Elem, dst.Elem)
	case src.Kind == KRecord && dst.Kind == KRecord:
		return elem(src.Elem, dst.Elem)
	case src.Kind == KTuple && dst.Kind == KTuple:
		// [string, Definition] read as [string, EntryDef]: each element
		// as the other's.
		if len(src.Members) != len(dst.Members) {
			return false
		}
		for i, m := range src.Members {
			if !elem(m, dst.Members[i]) {
				return false
			}
		}
		return true
	case src.Kind == KStruct && dst.Kind == KRecord:
		return RecordFields(src.Struct, dst.Elem)
	case IsObjectUnion(src) && (IsObjectUnion(dst) && Discriminant(dst) == "" || IsMixedUnion(dst)):
		// Objects of different shapes, a module's providers, read as the
		// union of a container's registrations: each member as the first
		// member of dst it is copied as.
		for _, m := range src.Members {
			if copyMember(m, dst, depth+1, narrow) == nil {
				return false
			}
		}
		return true
	case IsMixedUnion(src) && IsMixedUnion(dst) && !Identical(src, dst):
		// A context, a failure or a Result of the context, read as the
		// same union written of other names (a type Fail = { ok: false;
		// message: string }): each member as the member of dst it is, or
		// whose data it is copied as.
		for _, m := range src.Members {
			if copyMember(m, dst, depth+1, narrow) == nil {
				return false
			}
		}
		return true
	case IsObjectUnion(src) && IsObjectUnion(dst):
		disc := Discriminant(dst)
		if disc == "" || Discriminant(src) != disc {
			return false
		}
		for _, m := range src.Members {
			d := memberNamed(dst, disc, FieldLiteral(m.Struct, disc))
			if d == nil || !elem(m, d) {
				return false
			}
		}
		return true
	case src.Kind == KStruct && dst.Kind == KStruct:
		s, d := src.Struct, dst.Struct
		if !plainData(s) && !(narrow && copyable(s)) || !plainData(d) && !(narrow && copyable(d)) {
			// A Snapshot as the State that extends it with optional
			// properties: copied into one, as of an interface that
			// embeds the other. The other way is the one embedded.
			if !copyable(s) || !copyable(d) || EmbedsStruct(s, d) || d.Embeds == nil || !EmbedsStruct(d, s) {
				return false
			}
		}
		// Properties d has not: s is copied as a d, keeping its own,
		// as TypeScript lets an object with more be passed where fewer
		// are read, when the properties of one or the other cannot be
		// set, so that the copy need not share writes.
		readonly := narrow || !slices.ContainsFunc(d.Fields, func(f *Field) bool { return !f.Readonly }) ||
			!slices.ContainsFunc(s.Fields, func(f *Field) bool { return !f.Readonly })
		for _, g := range s.Fields {
			if fieldOf(d, g.Name) == nil && !readonly {
				return false
			}
		}
		for _, f := range d.Fields {
			g := fieldOf(s, f.Name)
			if g == nil && f.Optional {
				continue // not there: undefined
			}
			if g == nil || g.Optional && !f.Optional || g.Literal != f.Literal {
				return false
			}
			if g.Optional && f.Optional && !Identical(optionalCore(g.Type), optionalCore(f.Type)) && !(optionalCore(g.Type).Kind == KStruct && optionalCore(f.Type).Kind == KStruct) {
				// Go holds an optional property as a pointer; only one
				// of the same type is copied as it is, or an object,
				// which a pointer holds either way, copied as the other.
				return false
			}
			if g.Optional && f.Optional {
				if !elem(optionalCore(g.Type), optionalCore(f.Type)) {
					return false
				}
				continue
			}
			if !elem(g.Type, f.Type) {
				return false
			}
		}
		return true
	}
	return false
}

// CopyMember is the member of the union dst a member m of a union of
// objects of no discriminant is copied as: the first one it is, or that
// its data reads as; nil of none.
func CopyMember(m, dst *Type, narrow bool) *Type { return copyMember(m, dst, 0, narrow) }

func copyMember(m, dst *Type, depth int, narrow bool) *Type {
	for _, d := range dst.Members {
		if Identical(m, d) {
			return d
		}
	}
	for _, d := range dst.Members {
		if d.Kind == KStruct && dataCovariant(m, d, depth, narrow) {
			return d
		}
	}
	return nil
}

// optionalCore is the type of an optional property: payload?: T |
// undefined is payload?: T.
// OptionalCore is the type of an optional property, t without its
// "| undefined", which Go holds as the same pointer.
func OptionalCore(t *Type) *Type { return optionalCore(t) }

func optionalCore(t *Type) *Type {
	if t.Kind == KNullable && t.Undef {
		return t.Elem
	}
	return t
}

// plainData reports an object type, not a class's nor Go's, with no
// methods to keep: data that can be copied property by property.
func plainData(st *Struct) bool {
	return st.Class == nil && !st.External && !st.Implemented && st.Embeds == nil
}

// copyable reports an object type, not a class's nor Go's, that can be
// built property by property, as a copy: one that embeds the interface it
// extends too.
func copyable(st *Struct) bool {
	return st.Class == nil && !st.External && !st.Implemented
}

// MemberNamed is the member of the union of objects t whose property disc
// is lit.
func MemberNamed(t *Type, disc, lit string) *Type { return memberNamed(t, disc, lit) }

func memberNamed(t *Type, disc, lit string) *Type {
	for _, m := range t.Members {
		if FieldLiteral(m.Struct, disc) == lit {
			return m
		}
	}
	return nil
}

// RecordFields reports a plain object that can be read as a Record of
// elem: its properties, all required, are elems. It is copied.
func RecordFields(st *Struct, elem *Type) bool {
	if st.Class != nil || st.External || st.Implemented || st.Embeds != nil {
		return false
	}
	for _, f := range st.Fields {
		if f.Optional || f.Private {
			return false
		}
		if !Assignable(f.Type, elem) && !(classOf(f.Type) != nil && AdaptsTo(f.Type, NonNull(elem))) {
			// { acme: new Consumer(...) } as a Record of a port: each
			// instance passes as the port by its shape.
			return false
		}
	}
	return true
}

// FewerParams reports a function src that can stand for dst taking fewer
// parameters, the first ones of dst, as TypeScript allows; its result is
// dst's or dropped where dst returns nothing.
// SyncAsAsync reports whether src, a function returning nothing, passes
// as dst, of a result Promise<void> | void: it finishes at once.
func SyncAsAsync(src, dst *Func) bool {
	if !dst.Async || !dst.MaybeSync || src.Async || src.NPMCallback || src.Rest || dst.Rest || len(src.Params) > len(dst.Params) {
		return false
	}
	if src.Result.Kind != KVoid && !Identical(src.Result, dst.Result) {
		// (ctx) => T of T | Promise<T>: what it returns at once.
		return false
	}
	for i, p := range src.Params {
		if !Identical(p, dst.Params[i]) {
			return false
		}
	}
	return true
}

// AsyncWidens reports an async function whose Promise<T> passes as one
// of Promise<T | null> (or T | undefined), of the same parameters: a
// Promise<Rec> where a Promise<Rec | null> is read.
func AsyncWidens(src, dst *Func) bool {
	if !src.Async || !dst.Async || src.Rest || dst.Rest || src.NPMCallback || dst.NPMCallback || src.Generic != nil || dst.Generic != nil || len(src.Params) != len(dst.Params) {
		return false
	}
	r, d := src.Result, dst.Result
	if r == nil || d == nil || r.Kind == KVoid || r.Kind == KNullable || r.Kind == KNull || d.Kind != KNullable || !Identical(r, d.Elem) {
		return false
	}
	for i := range src.Params {
		if !Identical(src.Params[i], dst.Params[i]) {
			return false
		}
	}
	return true
}

// RestFits reports whether src, of parameters of unknown or of one rest
// of unknown[], passes as dst, of one rest of unknown[], as a provider's
// useFactory: (...dependencies: readonly unknown[]) => T takes () => T
// and (publisher: unknown) => T. Each parameter is the argument at its
// place, undefined where there is none, and a result passes as unknown.
func RestFits(src, dst *Func) bool {
	if !dst.Rest || len(dst.Params) != 1 || src.Async != dst.Async || src.Throws != dst.Throws ||
		src.NPMCallback || dst.NPMCallback || src.Guard != nil {
		return false
	}
	rest := dst.Params[0]
	if rest.Kind != KArray || rest.Elem.Kind != KUnknown {
		return false
	}
	if src.Rest {
		if len(src.Params) != 1 || !Identical(src.Params[0], rest) {
			return false
		}
	} else {
		for _, p := range src.Params {
			if p.Kind != KUnknown {
				return false
			}
		}
	}
	if Identical(src.Result, dst.Result) && src.Rest {
		return false // the same function type
	}
	// A listener of no result where one of unknown is read: undefined.
	return Identical(src.Result, dst.Result) || dst.Result.Kind == KUnknown && len(dst.Result.Members) == 0
}

// ResultWidens reports a function whose result passes as unknown, of the
// same parameters: () => Fields where () => unknown is read (a release
// info's getter), also () => void, whose result is undefined.
func ResultWidens(src, dst *Func) bool {
	if src.Rest || dst.Rest || src.Async != dst.Async || src.Throws != dst.Throws || src.NPMCallback || dst.NPMCallback ||
		src.Guard != nil || src.Generic != nil || dst.Generic != nil || len(src.Params) != len(dst.Params) {
		return false
	}
	if src.Result == nil || dst.Result == nil || dst.Result.Kind != KUnknown || len(dst.Result.Members) > 0 || src.Result.Kind == KUnknown {
		return false
	}
	for i, p := range src.Params {
		if !Identical(p, dst.Params[i]) {
			return false
		}
	}
	return true
}

func FewerParams(src, dst *Func) bool {
	if len(src.Params) >= len(dst.Params) || src.Rest || dst.Rest || src.Async != dst.Async ||
		src.NPMCallback || dst.NPMCallback || src.Guard != nil {
		return false
	}
	for i, p := range src.Params {
		if !Identical(p, dst.Params[i]) {
			return false
		}
	}
	return Identical(src.Result, dst.Result) || dst.Result.Kind == KVoid && !dst.Async
}

// OneOfMember returns the member of a KOneOf that src is set as: the
// first it is assignable to, or for a function the callback it fits.
func OneOfMember(src, dst *Type) *Type {
	for _, m := range dst.Members {
		if m.Kind == KFunc && m.Func.NPMCallback {
			if src.Kind == KInvalid || NonNull(src).Kind == KFunc && callbackFits(src, m) {
				return m
			}
			continue
		}
		if Assignable(src, m) {
			return m
		}
	}
	return nil
}

func subset(xs, of []string) bool {
	for _, x := range xs {
		if !slices.Contains(of, x) {
			return false
		}
	}
	return true
}

// IsSymbolRecord reports whether t is Record<symbol, M>: an object read
// for what it holds under symbols, which Go holds as the object.
func IsSymbolRecord(t *Type) bool {
	return t.Kind == KRecord && t.Key != nil && t.Key.Kind == KSymbol
}
