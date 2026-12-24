// Package syntax defines the TypeScript syntax tree used by the typed
// pipeline. Every node carries its source position, so later stages report
// diagnostics at the exact place in the user's file.
package syntax

import "github.com/Gode-Ts/gode-compiler/internal/prisma"

// Pos is a 1-based line and column (in bytes) in a source file.
type Pos struct {
	Line int `json:"line"`
	Col  int `json:"col"`
}

// File is one parsed TypeScript source file.
type File struct {
	Path    string    `json:"path"`
	Imports []*Import `json:"imports,omitempty"`
	Types   []*TypeDecl
	Funcs   []*FuncDecl
	// Stmts holds top-level statements in source order: module variables and
	// executable statements such as app.get(...) registrations.
	Stmts []Stmt
	// DefaultExport names the identifier in `export default x`, if any.
	DefaultExport string
	// Modules are `declare module "name" { ... }` blocks, which type npm
	// packages.
	Modules []*ModuleDecl
	Classes []*ClassDecl
	Enums   []*EnumDecl
	// Client marks a "use client" file of Next.js.
	Client bool
	// ImportMeta marks a file that reads import.meta, a call of
	// __godeImportMeta with the file's path (see check.NodeURLSource).
	ImportMeta bool
	// ReExports are export { a, b as c } from "source", export * from
	// "source" and export { a, b } of names the file declares (Source "").
	ReExports []*ReExport
}

// ReExport is an export of names the file does not declare where it
// exports them: export { a, b as c } from "./b", export * from "./b", or
// export { a } of a name declared elsewhere in the file.
type ReExport struct {
	Pos    Pos
	Source string   // "" for export { a, b } of the file's own names
	Names  []string // the names exported, as the source has them
	As     []string // As[i] is the name Names[i] is exported as
	// All is export * from "source".
	All      bool
	TypeOnly bool
}

// EnumDecl is enum Level { Debug, Info = 2 } or enum Color { Red = "red" }.
type EnumDecl struct {
	Pos      Pos
	Name     string
	Exported bool
	Members  []*EnumMember
}

// EnumMember is a member of an enum, Value nil when it has none written.
type EnumMember struct {
	Pos   Pos
	Name  string
	Value Expr
}

// Import is `import def, { a, b as c } from "source"`.
type Import struct {
	Pos     Pos
	Default string
	Names   []string // imported names
	Locals  []string // local names, Locals[i] for Names[i]
	Source  string
	// Namespace is the local name of import * as z.
	Namespace string
	// TypeOnly is set for import type { ... }.
	TypeOnly bool
}

// ModuleDecl is `declare module "name" { ... }`: the typed surface of an
// npm package.
type ModuleDecl struct {
	Pos   Pos
	Name  string
	Types []*TypeDecl
	Funcs []*FuncDecl // Exported marks export function
	// Consts are `const x: T` declarations; ExportedConsts lists those
	// written `export const`.
	Consts         []*VarStmt
	ExportedConsts map[string]bool
	// Default names the default export: `export default function f` or
	// `export default x`.
	Default string
	// Typings is set when the block was read from the package's own
	// declaration file, and Skipped then gives, for each export left out,
	// why gode cannot use it.
	Typings string
	Skipped map[string]string
	// Opaque gives, for each export that gode reads with some of its
	// types as opaque JavaScript values (unknown), which and why.
	Opaque map[string]string
	// Data are the consts of data, as const empty: Result<JsonObject>,
	// whose value is read once, as the type their declaration gives.
	Data map[string]bool
	// Classes maps exports that are classes, whose constructors the
	// program can call with new, to their type names.
	Classes map[string]string
	// Components are the exports that are React components, as
	// const Activity: FC<Props> of an icon library: a Next.js app renders
	// them as client components.
	Components map[string]bool
	// Namespaces holds, for an exported function merged with a namespace
	// (dayjs, with dayjs.extend), the namespace's functions, as the type
	// of an object.
	Namespaces map[string]*VarStmt
}

// TypeDecl is a type alias or an interface, or, in declarations of npm
// packages, a class.
type TypeDecl struct {
	prisma   *prisma.Schema
	Pos      Pos
	Name     string
	Exported bool
	Declare  bool
	Type     *TypeExpr
	// Class is set for a class; Type then holds its instance members,
	// methods as function-typed fields (an overloaded method appears once
	// per overload), and Ctors its constructor signatures.
	Class bool
	Ctors []*TypeExpr
	// Statics are a declared class's public static methods, as
	// function-typed fields: RequiredText.create(input).
	Statics []*Field
	// TypeParams and Extends are only read in declaration files.
	TypeParams []*TypeParam
	Extends    []*TypeExpr
	// Handle is set by the declaration reader for a type whose values gode
	// keeps as JavaScript objects, calling their methods: a class, or an
	// interface with methods. Skipped gives why members were left out.
	Handle  bool
	Skipped map[string]string
	// Lazy is set for a type of the declaration standing for a package's
	// "use client" file: it is resolved where it is used, not before.
	Lazy bool
	// Origin identifies, for a data type the declaration reader lowered,
	// the declaration it came from (its file and position). Two packages
	// whose typings use the same declaration, as one importing the other's
	// type, give it the same Origin: TypeScript sees one type.
	Origin string
}

// FuncDecl is a function declaration, or `declare function` when Declare is
// set (Body is nil then).
type FuncDecl struct {
	Pos      Pos
	Name     string
	Exported bool
	Declare  bool
	Async    bool
	Params   []*Param
	Result   *TypeExpr
	Body     *Block
	// Generator marks function*, whose body yields its values.
	Generator bool
	// TypeParams make a generic function: each call checks an instance.
	TypeParams []*TypeParam
	// ThisType is the type of a static method's this parameter, which
	// names the class it is called on: create<C>(this: C, ...).
	ThisType *TypeExpr
	// ServerAction marks a Next.js server action: a function of a
	// "use server" file, or one whose body starts with "use server".
	ServerAction bool
	// Client is set, to its index plus one, on the declaration that
	// stands for a component of a "use client" file, which React renders.
	Client int
	// Unsupported holds what of the function's body gode does not
	// compile, as Pos and message, also among the file's diagnostics: a
	// package of another checkout leaves such a function out, unless the
	// program calls it.
	Unsupported []Unsupported `json:"-"`
}

// Unsupported is a construct gode does not compile, where it is.
type Unsupported struct {
	Pos     Pos
	Message string
}

// TypeParam is <T extends Constraint = Default>.
type TypeParam struct {
	Name       string
	Constraint *TypeExpr
	Default    *TypeExpr
}

// Param is a function or arrow parameter.
type Param struct {
	Pos      Pos
	Name     string
	Type     *TypeExpr
	Optional bool
	// Rest is ...name: the arguments from here on, as an array.
	Rest bool
	// Property marks a constructor parameter that declares a property:
	// constructor(public x: number), private, protected or readonly.
	Property bool
	Readonly bool
	// Default is the value of x = v when the caller leaves x out.
	Default Expr
	// Destructure declares the parts of a destructured parameter, as
	// ({ a, b }: T); the parser moves it to the start of the body.
	Destructure []Stmt
}

// TypeExpr is a written type.
type TypeExpr struct {
	Pos     Pos
	Kind    TypeKind
	Name    string      // TypeName: identifier; TypeLiteral: literal text
	Args    []*TypeExpr // TypeName: generic arguments
	Elem    *TypeExpr   // TypeArray
	Fields  []*Field    // TypeObject
	Members []*TypeExpr // TypeUnion
	Params  []*Param    // TypeFunc
	Result  *TypeExpr   // TypeFunc
	// TypeParams of a generic function type, <T>(x: T) => R.
	TypeParams []*TypeParam
	// TypeVar marks a TypeName that refers to a type parameter of the
	// function it is in, set by the declaration reader.
	TypeVar bool
	// MapOptional is the ? modifier of a TypeMapped: 1 for ?, -1 for -?.
	MapOptional int
	// Incomplete marks a lowered TypeObject that left out required
	// properties gode cannot represent: it can be received, not built.
	Incomplete bool
}

type TypeKind string

const (
	TypeName TypeKind = "name"
	// TypeUnsupported is a type gode does not compile, as an object type's
	// new (...) signature in the program; Name holds the error, reported
	// where the type is used.
	TypeUnsupported TypeKind = "unsupported"
	TypeArray       TypeKind = "array"
	TypeObject      TypeKind = "object"
	TypeUnion       TypeKind = "union"
	TypeFunc        TypeKind = "func"
	// TypeCtor is new (Params) => Result, a class whose instances are
	// Result; Name is "abstract" for abstract new (...) => Result.
	TypeCtor    TypeKind = "ctor"
	TypeLiteral TypeKind = "literal"
	// TypeQuery is typeof x.y, read only in declaration files; Name holds
	// the dotted name.
	TypeQuery TypeKind = "typeof"
	// TypeModule is typeof import("./x"), the type of a module's object,
	// with the source in Name: the compiler makes it the object type of
	// the module's exports.
	TypeModule TypeKind = "module"
	// TypeIndex is Elem[Args[0]], as in Map[keyof Map]; keyof X is the
	// TypeName "keyof" with Args [X]. Both are only read in declaration
	// files.
	TypeIndex TypeKind = "index"
	// TypeIntersection is A & B, with the
	// parts in Members.
	TypeIntersection TypeKind = "intersection"
	// TypeMapped is { [Name in Elem]: Result }, read only in declaration
	// files.
	TypeMapped TypeKind = "mapped"
	// TypeTuple is [a: A, b?: B], with the elements in Params, read only
	// in declaration files.
	TypeTuple TypeKind = "tuple"
	// TypeConditional is Elem extends Args[0] ? Members[0] : Members[1],
	// read only in declaration files.
	TypeConditional TypeKind = "conditional"
	// TypePredicate is the result `x is T` of a type guard: Name is the
	// parameter and Elem the type it has where the guard returns true.
	TypePredicate TypeKind = "predicate"
)

// Field is a property in an object type.
type Field struct {
	Pos      Pos
	Name     string
	Optional bool
	// Readonly marks readonly name: T, and a method: a property the
	// program does not set.
	Readonly bool
	Type     *TypeExpr
	// Computed marks [name]: T, the property keyed by the symbol the
	// const name holds.
	Computed bool
}

// Stmt is a statement.
type Stmt interface{ StmtPos() Pos }

// UnsupportedStmt is a statement gode does not compile, as a class
// declared in a function: an error where the code around it is checked,
// so a generic function that is never called need not compile.
type UnsupportedStmt struct {
	Pos       Pos
	Code, Msg string
}

// Expr is an expression.
type Expr interface{ ExprPos() Pos }

type (
	Block struct {
		Pos   Pos
		Stmts []Stmt
		// Flat marks the statements one statement of the source stands
		// for, which the parser puts in the list it is in.
		Flat bool
	}
	// VarStmt is const/let. Names is set instead of Name for array patterns.
	VarStmt struct {
		Pos      Pos
		Const    bool
		Exported bool
		Name     string
		Names    []string // const [a, , b] = ...: by position, "" for a hole
		Type     *TypeExpr
		Value    Expr
		// ServerAction marks an exported const of a "use server" file,
		// a Next.js server action, as createAction(...) makes one.
		ServerAction bool
	}
	ExprStmt struct {
		Pos Pos
		X   Expr
		// NoReturn marks a call of a function returning never, as
		// notFound(): the statements after it do not run.
		NoReturn bool
	}
	// AssignStmt is `target op value` with op "=", "+=", "-=", ... It also
	// represents x++ and x-- as statements (op "+=" / "-=" with value 1).
	AssignStmt struct {
		Pos    Pos
		Op     string
		Target Expr
		Value  Expr
	}
	IfStmt struct {
		Pos  Pos
		Cond Expr
		Then *Block
		Else Stmt // *Block, *IfStmt or nil
	}
	ForStmt struct {
		Pos  Pos
		Init Stmt
		Cond Expr
		Post Stmt
		Body *Block
	}
	ForOfStmt struct {
		Pos Pos
		// In is set for for (const k in record): the keys.
		In   bool
		Name string
		// Names is set for for (const [a, b] of xs): the names by
		// position, "" for a hole.
		Names []string
		Iter  Expr
		Body  *Block
	}
	WhileStmt struct {
		Pos  Pos
		Cond Expr
		Body *Block
		// Do is set for do { ... } while (cond): the body runs first.
		Do bool
	}
	// SwitchStmt is switch (Disc) { case ...: ... default: ... }.
	SwitchStmt struct {
		Pos   Pos
		Disc  Expr
		Cases []*SwitchCase
		// Exhaustive is set by the checker on a switch without default
		// over the property that tells apart the members of a union,
		// with a case for each.
		Exhaustive bool
	}
	ReturnStmt struct {
		Pos   Pos
		Value Expr
		// Body marks the return an arrow's expression body became: its
		// value is dropped where the arrow returns nothing.
		Body bool
	}
	// BreakStmt and ContinueStmt name the loop they leave when Label is
	// set: break outer.
	BreakStmt struct {
		Pos   Pos
		Label string
	}
	ContinueStmt struct {
		Pos   Pos
		Label string
	}
	// LabeledStmt is outer: for (...) {...}, a loop break and continue
	// may name.
	LabeledStmt struct {
		Pos   Pos
		Label string
		Body  Stmt
	}
	ThrowStmt struct {
		Pos   Pos
		Value Expr
	}
	TryStmt struct {
		Pos       Pos
		Body      *Block
		CatchName string
		// Catch or Finally: try { } catch { } finally { } is a try with a
		// finally whose body is the try with the catch.
		Catch   *Block
		Finally *Block
	}
)

func (s *Block) StmtPos() Pos           { return s.Pos }
func (s *UnsupportedStmt) StmtPos() Pos { return s.Pos }
func (s *VarStmt) StmtPos() Pos         { return s.Pos }
func (s *ExprStmt) StmtPos() Pos        { return s.Pos }
func (s *AssignStmt) StmtPos() Pos      { return s.Pos }
func (s *IfStmt) StmtPos() Pos          { return s.Pos }
func (s *ForStmt) StmtPos() Pos         { return s.Pos }
func (s *ForOfStmt) StmtPos() Pos       { return s.Pos }
func (s *WhileStmt) StmtPos() Pos       { return s.Pos }
func (s *ReturnStmt) StmtPos() Pos      { return s.Pos }
func (s *BreakStmt) StmtPos() Pos       { return s.Pos }
func (s *LabeledStmt) StmtPos() Pos     { return s.Pos }
func (s *SwitchStmt) StmtPos() Pos      { return s.Pos }

// SwitchCase is case Test: Body, or default: Body when Test is nil. The
// checker sets Cond to Disc === Test.
type SwitchCase struct {
	Pos  Pos
	Test Expr
	Cond Expr
	Body []Stmt
}

func (s *ContinueStmt) StmtPos() Pos { return s.Pos }
func (s *ThrowStmt) StmtPos() Pos    { return s.Pos }
func (s *TryStmt) StmtPos() Pos      { return s.Pos }

type (
	Ident struct {
		Pos  Pos
		Name string
		// TypeArgs are those of an instantiation expression, f<T> as a
		// value.
		TypeArgs []*TypeExpr
	}
	NumberLit struct {
		Pos   Pos
		Text  string
		Value float64
		// BigInt marks a bigint literal, 2n: Text holds its digits.
		BigInt bool
	}
	StringLit struct {
		Pos   Pos
		Value string // cooked: escapes resolved
	}
	// AssignExpr is an assignment used as a value: x = v, x += v, ++x
	// and x++. Its value is the target's after the assignment, but the
	// one before for x++ and x--.
	AssignExpr struct {
		Pos     Pos
		Assign  *AssignStmt
		Postfix bool
	}
	// AssertExpr is X as Type, X as const, X satisfies Type, or X!
	// (Op "as", "const", "satisfies", "!").
	AssertExpr struct {
		Pos  Pos
		X    Expr
		Op   string
		Type *TypeExpr
	}
	// RegexLit is /Pattern/Flags.
	RegexLit struct {
		Pos     Pos
		Pattern string
		Flags   string
	}
	BoolLit struct {
		Pos   Pos
		Value bool
	}
	// NullLit is null, or undefined when Undefined is set.
	NullLit struct {
		Pos       Pos
		Undefined bool
	}
	// TemplateLit has len(Parts) == len(Exprs)+1: Parts[0] Exprs[0] Parts[1] ...
	TemplateLit struct {
		Pos   Pos
		Parts []string
		Exprs []Expr
	}
	BinaryExpr struct {
		Pos  Pos
		Op   string
		X, Y Expr
	}
	UnaryExpr struct {
		Pos Pos
		Op  string // "!", "-", "+", "typeof"
		X   Expr
	}
	CondExpr struct {
		Pos              Pos
		Cond, Then, Else Expr
	}
	MemberExpr struct {
		Pos      Pos
		X        Expr
		Name     string
		Optional bool // a?.b
	}
	IndexExpr struct {
		Pos      Pos
		X, Index Expr
		Optional bool // a?.[i]
	}
	CallExpr struct {
		Pos  Pos
		Fn   Expr
		Args []Expr
		// TypeArgs are explicit type arguments, as in f<number>(x).
		TypeArgs []*TypeExpr
		// Tagged marks a tagged template, tag`a${x}b`: the call
		// tag(["a", "b"], x).
		Tagged bool
	}
	NewExpr struct {
		Pos      Pos
		Name     string
		Args     []Expr
		TypeArgs []*TypeExpr
	}
	AwaitExpr struct {
		Pos Pos
		X   Expr
	}
	ObjectLit struct {
		Pos   Pos
		Props []*Prop
	}
	ArrayLit struct {
		Pos   Pos
		Elems []Expr
	}
	// SpreadExpr is ...X, an element of an array literal or an argument
	// of push and Math.min/max/hypot.
	SpreadExpr struct {
		Pos Pos
		X   Expr
	}
	// ArrowFunc has either Body or Expr.
	// ObjectRest is the ...rest of const { a, ...rest } = X: a copy of X
	// without the properties Omit.
	ObjectRest struct {
		Pos  Pos
		X    Expr
		Omit []string
	}
	ArrowFunc struct {
		// TypeParams of a generic method of an object literal, run<T>(...)
		// { ... }: checked once, with them unknown.
		TypeParams []*TypeParam
		Pos        Pos
		Async      bool
		Params     []*Param
		Result     *TypeExpr
		Body       *Block
		Expr       Expr
		// Ref is set on an arrow the checker writes for a function used
		// as a value, as filter(xs, isString): it calls Ref with the
		// arguments it takes, and has no Params or Expr until checked.
		Ref *Ident
	}
)

// Prop is `key: value`, a shorthand `key`, or a spread `...value`.
type Prop struct {
	Pos    Pos
	Key    string
	Value  Expr
	Spread bool
	// KeyExpr is the key of { [k]: v }, computed; Key is then "".
	KeyExpr Expr
	// Getter marks get key() { ... }: Value is the function, of no
	// parameters, read each time the property is.
	Getter bool
}

func (e *Ident) ExprPos() Pos      { return e.Pos }
func (e *NumberLit) ExprPos() Pos  { return e.Pos }
func (e *StringLit) ExprPos() Pos  { return e.Pos }
func (e *RegexLit) ExprPos() Pos   { return e.Pos }
func (e *AssignExpr) ExprPos() Pos { return e.Pos }
func (e *AssertExpr) ExprPos() Pos { return e.Pos }
func (e *BoolLit) ExprPos() Pos    { return e.Pos }
func (e *NullLit) ExprPos() Pos    { return e.Pos }

// ModuleExpr is the object of the module import("./x") loads, as a value
// (import(...) is Promise.resolve of it): the compiler makes it the
// object of the module's exports.
type ModuleExpr struct {
	Pos    Pos
	Source string
}

func (e *ModuleExpr) ExprPos() Pos  { return e.Pos }
func (e *TemplateLit) ExprPos() Pos { return e.Pos }
func (e *BinaryExpr) ExprPos() Pos  { return e.Pos }
func (e *UnaryExpr) ExprPos() Pos   { return e.Pos }
func (e *CondExpr) ExprPos() Pos    { return e.Pos }
func (e *MemberExpr) ExprPos() Pos  { return e.Pos }
func (e *IndexExpr) ExprPos() Pos   { return e.Pos }
func (e *CallExpr) ExprPos() Pos    { return e.Pos }
func (e *NewExpr) ExprPos() Pos     { return e.Pos }
func (e *AwaitExpr) ExprPos() Pos   { return e.Pos }
func (e *ObjectLit) ExprPos() Pos   { return e.Pos }
func (e *ArrayLit) ExprPos() Pos    { return e.Pos }
func (e *SpreadExpr) ExprPos() Pos  { return e.Pos }
func (e *ObjectRest) ExprPos() Pos  { return e.Pos }
func (e *ArrowFunc) ExprPos() Pos   { return e.Pos }

// YieldExpr is yield x, or yield* xs (Delegate) in a generator.
type YieldExpr struct {
	Pos      Pos
	X        Expr
	Delegate bool
}

func (e *YieldExpr) ExprPos() Pos { return e.Pos }

// Prisma is the schema of the Prisma client the type is of (a model's
// GetPayload), which gode writes; nil for others.
func (d *TypeDecl) Prisma() *prisma.Schema { return d.prisma }

// SetPrisma marks the type as one of the Prisma client of s.
func (d *TypeDecl) SetPrisma(s *prisma.Schema) { d.prisma = s }
