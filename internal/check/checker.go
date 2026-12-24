package check

import (
	"fmt"
	"go/types"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/Gode-Ts/gode-compiler/internal/diagnostics"
	"github.com/Gode-Ts/gode-compiler/internal/names"
	"github.com/Gode-Ts/gode-compiler/internal/prisma"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// SymKind says what a name refers to.
type SymKind int

const (
	SymLocal SymKind = iota
	SymParam
	SymModuleVar
	SymFunc
	SymNamespace // Math, JSON, console, ...
	SymGlobalFunc
	SymLib // a library value such as the gopress import
	// SymNPMObject is an object exported by an npm package, used as
	// x.method(...).
	SymNPMObject
	// SymNPMClass is a class exported by an npm package, used as new C().
	SymNPMClass
	// SymGlobalConst is NaN or Infinity; its GoName is its Go value.
	SymGlobalConst
	// SymClass is a class of the program, used as new C().
	SymClass
	// SymGo is a function, constant or variable of a Go package, GoObj.
	SymGo
)

// Symbol is a declared name.
// ParamDefault is a parameter x = v: Param, the Go parameter, is nil
// when the caller leaves it out; Local, the name the body reads, holds
// Value then.
type ParamDefault struct {
	Param, Local *Symbol
	Value        syntax.Expr
}

type Symbol struct {
	Name   string
	GoName string
	Kind   SymKind
	Type   *Type
	Const  bool
	Func   *FuncInfo
	// NarrowedFrom is set on the view of a nullable variable inside a block
	// where it is known not to be null. The Go variable keeps its nullable
	// type, so the emitter dereferences it when needed.
	NarrowedFrom *Symbol
	// Mutable module variables are shared by concurrent requests; functions
	// that touch them run under a lock.
	Mutable bool
	// NPMObject is set for SymNPMObject.
	NPMObject *npmObject
	// Overloads lists every signature of an npm function, Func among them;
	// a call picks one by its number of arguments.
	Overloads []*FuncInfo
	// Key is the value of a const initialized with a string literal,
	// which can name a property as the literal does.
	Key string
	// Rest is set on a rest parameter, an array no caller holds.
	Rest bool
	// InKey is the view of a.k where "k" in a held, a an instance of a
	// class whose subclasses have k: a.k reads it of the instance, as
	// unknown.
	InKey bool
	// GoObj is what a SymGo names in its Go package.
	GoObj types.Object
	// Cond is the condition a const holds, const isPassenger = passenger
	// !== null: testing the name narrows as the condition does.
	Cond syntax.Expr
	// Of is the property a const was read from, props.kind of const
	// { kind } = props: comparing it narrows props as the property would.
	Of *syntax.MemberExpr
}

// FuncInfo describes a top-level function.
type FuncInfo struct {
	// Recv is the class of a method, getter, setter or constructor;
	// Ctor marks the constructor. This is the receiver in the body.
	// Defaults are the parameters with a default value.
	Defaults []*ParamDefault
	Recv     *ClassInfo
	// TypeArgs bind the type parameters of an instance of a generic
	// function of the program.
	TypeArgs    map[string]*Type
	progGeneric *progGeneric
	// instOf is the generic function this is an instance of, for the
	// type arguments instKey: dropInstances takes it back.
	instOf  *progGeneric
	instKey string
	// typeParams are, of an instance, its generic function's, with
	// their constraints.
	typeParams []*syntax.TypeParam
	// Erased is, of a generic method of a class, its instance with each
	// type parameter unknown, as TypeScript erases them: what a port's
	// generic function, one for every type, calls (AdaptsTo).
	Erased *FuncInfo
	// Super is the name super in a method of a class that extends
	// another; Abstract marks a method without a body.
	Super    *Symbol
	Abstract bool
	// Owner is the class of any member, static ones too.
	Owner   *ClassInfo
	Ctor    bool
	This    *Symbol
	Decl    *syntax.FuncDecl
	Name    string
	GoName  string
	Type    *Func
	Params  []*Symbol
	Declare bool
	// NPM is set for a function exported by an npm package; calls go to the
	// JavaScript bundle.
	NPM *NPMRef
	// generic is set for a generic npm function: a template each call
	// instantiates with the types it infers.
	generic *npmGeneric
	// UsesModuleState is set when the function reads or writes a mutable
	// module variable, directly or through the functions it calls.
	// ReadsState is set when it only reads state outside the program that
	// other requests may write, as a query of a database: such functions
	// run together, and apart from those that write.
	UsesModuleState bool
	ReadsState      bool
	// Client is the index plus one of a component of a "use client"
	// file, which React renders in JavaScript.
	Client         int
	calls          []*FuncInfo
	throwCalls     []*FuncInfo // calls outside try blocks
	throwsDirectly bool
	path           string
	checking       bool
	checked        bool
}

// ArrowInfo describes an arrow function value.
type ArrowInfo struct {
	// RestTuple is the parameter of (...args: [A, B]) => ...: a tuple the
	// arrow makes of the parameters it is, the last ones of Params.
	RestTuple *Symbol
	Type      *Func
	Params    []*Symbol
	// Handler arrows (gopress route handlers) are full functions: they can be
	// async, await and throw. Other arrows are callbacks and can do neither.
	Handler bool
	// Inline is set on the callback of a built-in method, as xs.map(...),
	// which runs within the call; Panics when a call in it can throw: Go
	// carries the error out of the callback as a panic the method's call
	// recovers.
	Inline, Panics bool
	// RestPicks marks plain parameters where a rest one is expected,
	// (x) => ... as a (...xs: number[]) => number: each takes its element
	// of the rest, or the zero value.
	RestPicks bool
	// Defaults are the parameters with a default value, as for a
	// function.
	Defaults []*ParamDefault
	// Value marks an arrow used as a value, kept and called later: it
	// throws as a panic too, which a call of a function value recovers.
	Value           bool
	UsesModuleState bool
	ReadsState      bool
	calls           []*FuncInfo
	throwCalls      []*FuncInfo
	// inFunc and inArrow are the function an inline callback runs in:
	// it reads and writes what the callback does.
	inFunc  *FuncInfo
	inArrow *ArrowInfo
}

// CallKind classifies a resolved call.
type CallKind int

const (
	CallUser    CallKind = iota // a top-level function
	CallValue                   // a local function value
	CallBuiltin                 // String(x), Math.floor(x), s.trim(), xs.map(f), ...
	CallLib                     // a library method such as res.json(v)
	CallGo                      // a function or method of a Go package
)

// CallInfo is the resolution of a call expression.
// NPMValue is a value of an npm package the program holds: Sym, of the
// export Ref.
type NPMValue struct {
	Sym *Symbol
	Ref *NPMRef
	// Data marks a const gode reads as an opaque value (a type it cannot
	// represent): its value, read from JavaScript once, rather than each
	// runtime's object.
	Data bool
}

type CallInfo struct {
	Kind    CallKind
	Func    *FuncInfo
	Builtin string // "Math.floor", "string.trim", "array.map", ...
	Recv    *Type  // receiver type for methods
	// OptRecv is the receiver's type, which may be null, of x?.method():
	// the call is made when x is there, and Inner is the type of the call
	// made.
	OptRecv *Type
	Inner   *Type
	// Go is set for CallGo.
	Go *GoCall
	// Erased is set for a call of a generic method of an object type
	// whose instance Go holds otherwise than the method, which is one
	// function for every type, its type parameters unknown: each
	// argument is the method's, and the result is read as the
	// instance's, Instance.
	Erased, Instance *Func
}

// MemberInfo is the resolution of a member access that is not a call.
// ComputedObject is { tab, [pageParam]: page } of an object type: Base, the
// object of its other properties, and the properties its keys name.
type ComputedObject struct {
	Base  *syntax.ObjectLit
	Props []*ComputedProp
}

// ComputedProp is [key]: value of a ComputedObject: the optional
// properties key may name.
type ComputedProp struct {
	Key, Value syntax.Expr
	Fields     []*Field
}

type MemberInfo struct {
	// ClassGetter reads a getter of a class; ClassSetter, set when the
	// member is assigned, writes its setter.
	ClassGetter, ClassSetter *FuncInfo
	// Narrowed marks a.b read where a check made it not null.
	Narrowed bool
	// NarrowedTo is the primitive typeof narrowed a.b of a union of
	// primitives to, read with a type assertion.
	NarrowedTo *Type
	Field      *Field // struct field
	// Absent marks a property an instance of a generic function reads of
	// a value of a type parameter whose constraint has it optional, and
	// whose type argument has it not: undefined.
	Absent bool
	// Union is set when Field is read on a value of a union of object
	// types, which has it on every member.
	Union   *Type
	Builtin string // "string.length", "array.length", "Math.PI", "error.message", "record.key", "class.subfield"
	// Class is the class of a.k read as "class.subfield", a property of
	// the subclasses that have k.
	Class   *ClassInfo
	Lib     string     // library property
	Getter  *FuncInfo  // property of a JavaScript object
	GoField *types.Var // a field of a Go struct
}

// Info is everything the emitter needs to know about a checked program.
type Info struct {
	// NeverNull are comparisons with null of a value narrowed from one
	// that may be missing, to what is not: always false (=== null) or
	// always true (!== null).
	NeverNull map[*syntax.BinaryExpr]bool
	// ClientRefs are client components used as values, as icon={Star}:
	// the index of each, which the browser makes the component.
	ClientRefs map[*syntax.Ident]int
	// ZodLiterals are the literals z.literal(NAME) reads of a const.
	ZodLiterals map[*syntax.CallExpr]syntax.Expr
	// Settled are the arrows written for the arguments of a parameter
	// declared Promise<T> (settledParams): gen runs each where its call
	// is made and passes a function of what it gave, its value or error.
	Settled map[*syntax.ArrowFunc]bool
	// ClassRefs are the classes the program uses as values.
	ClassRefs []*ClassRef
	Types     map[syntax.Expr]*Type
	Uses      map[*syntax.Ident]*Symbol
	Defs      map[syntax.Stmt][]*Symbol // VarStmt, ForOfStmt and TryStmt (catch name)
	Calls     map[*syntax.CallExpr]*CallInfo
	Members   map[*syntax.MemberExpr]*MemberInfo
	// Coalesced are the a ?? b of two object types: the union of them,
	// which the result is.
	Coalesced map[*syntax.BinaryExpr]*Type
	// Computed are the objects of computed keys of an object type.
	Computed map[*syntax.ObjectLit]*ComputedObject
	Arrows   map[*syntax.ArrowFunc]*ArrowInfo
	// Asserts says how each x as T converts x: "same" (x is a T),
	// "nonnull" (x! or x as T, with x a T | null), "dynamic" (an
	// unknown read as T), or "adapt" (y as unknown as T, of y an
	// instance of a class that passes as the port T: its value of y).
	Asserts map[*syntax.AssertExpr]string
	// TypeofFuncs are the typeof f of a generic function f: "function".
	TypeofFuncs map[*syntax.UnaryExpr]bool
	// LitSpreads holds the spreads of object literals into a typed one,
	// ...{ a: 1 } or ...(ok ? { a: 1 } : {}): their properties set the
	// fields as properties do, where the condition says.
	LitSpreads map[syntax.Expr]bool
	// UnknownSpreads are the unknown values spread into a Record, as
	// { ...(args.where as object | undefined), tenantId }: their
	// properties are read when it runs.
	UnknownSpreads map[syntax.Expr]bool
	// NarrowValues are the props given a component, in JSX, of objects
	// with more properties than it reads: Go copies them as its, as x as
	// T does, which the render reads at once.
	NarrowValues map[syntax.Expr]bool
	// ConstActions are the server actions declared as consts, by name,
	// which the app serves.
	ConstActions []string
	// Parallel marks `const [a, b] = await Promise.all([...])` statements.
	Parallel map[*syntax.VarStmt]bool
	// PromiseAll describes await Promise.all(...) read as an array, and
	// Sleeps await new Promise((r) => setTimeout(r, ms)), by ms.
	PromiseAll map[*syntax.CallExpr]*PromiseAllInfo
	// NewPromises are new Promise(executor) kept as values, of the type
	// each resolves to; AwaitPromises the awaits of such a promise;
	// PromiseRaces await Promise.race([...]).
	NewPromises   map[*syntax.NewExpr]*Type
	AwaitPromises map[*syntax.AwaitExpr]bool
	PromiseRaces  map[*syntax.CallExpr]*PromiseRaceInfo
	Sleeps        map[*syntax.NewExpr]syntax.Expr
	// UsesTimers is set when the program calls setTimeout or setInterval:
	// its main waits for them, as Node does.
	UsesTimers bool
	Funcs      []*FuncInfo
	Structs    []*Struct // named program structs in declaration order
	Classes    []*ClassInfo
	// ModuleVars are top-level variables in declaration order, with their
	// statements.
	ModuleVars []*ModuleVar
	// UsesSQLite is set when the program uses gode:sqlite, whose Go needs
	// modernc.org/sqlite.
	UsesSQLite bool
	// UsesPrisma is set when the program uses a Prisma client, whose Go
	// needs github.com/lib/pq.
	UsesPrisma bool
	// SetupCalls are calls of functions of the program at the top level
	// of a gopress app, run as it is built.
	SetupCalls []*syntax.CallExpr
	// StaticInits are the static blocks of classes, run in order once
	// the module variables are set.
	StaticInits []*FuncInfo
	// Lib holds what a library binding (gopress) recorded.
	Lib any
	// NPMFuncs are the npm functions and methods the program uses, and
	// NPMModules the packages they come from, sorted.
	NPMFuncs []*FuncInfo
	// NPMValues are the values imported from npm packages that the program
	// only passes on, as a dayjs plugin.
	NPMValues  []*NPMValue
	NPMModules []string
	// News maps new C(...) of npm classes to their constructors.
	News map[*syntax.NewExpr]*FuncInfo
	// CtorNews maps new c(...) of c a class type to what it calls.
	CtorNews map[*syntax.NewExpr]*CtorNew
	// CtorCalls maps Reflect.construct(c, args) to what it makes.
	CtorCalls map[*syntax.CallExpr]*CtorNew
	// GoNews are new T() of Go struct types: T's zero value.
	GoNews map[*syntax.NewExpr]*Type
	// ValuesThrow is set when a function value may throw: every call of
	// a function value then recovers the error.
	ValuesThrow bool
	// Labels tells how break and continue use each label.
	Labels map[*syntax.LabeledStmt]LabelUse
	// IndexMembers are obj[key] read as obj.name: key names one property.
	IndexMembers map[*syntax.IndexExpr]*syntax.MemberExpr
	// IndexCalls are obj[i] read as a method's call: bytes[i] of a
	// Uint8Array.
	IndexCalls map[*syntax.IndexExpr]*syntax.CallExpr
	// IndexKeys are obj[key] with key one of several property names,
	// as "sm" | "md" | "lg" of an object with those: the names.
	IndexKeys map[*syntax.IndexExpr][]string
	// SelfRefs are the variables holding an arrow that calls itself:
	// declared before the arrow is set.
	SelfRefs map[*syntax.VarStmt]bool
	// EarlyArrows are the variables holding an arrow that a function
	// declared before them uses (cleanup calls abortFromClient, declared
	// after it): Go declares them first, and sets them where they are.
	EarlyArrows map[*syntax.VarStmt]bool
	// Hoists are the callbacks made of a call's result, xs.sort(byKeys(f)):
	// the call runs once, into Sym, before the method's.
	Hoists map[*syntax.ArrowFunc]*Hoist
	// DynCalls are x[k](...) of a class's instance: a call of the method
	// k names.
	DynCalls map[*syntax.CallExpr]*DynCall
	// DateFormats are the formats of toLocaleDateString and its kin, by
	// call, and of new Intl.DateTimeFormat.
	DateFormats map[syntax.Expr]*DateFormat
	// JSX are the components' elements, by element.
	JSX map[*syntax.JSXElement]*JSXInfo
	// Actions are the server actions given to forms, by attribute.
	Actions map[*syntax.JSXAttr]*ActionInfo
	// UsesNext is set when the program calls the gonext runtime.
	UsesNext bool
	// Lookups marks rec[k] and xs[i] read as T | undefined: undefined when
	// the key or index is not there, as in JavaScript.
	Lookups map[syntax.Expr]bool
	// ErrorNames gives the name of x instanceof RangeError and the other
	// native errors.
	ErrorNames map[*syntax.BinaryExpr]string
	// NarrowTypes is the type x instanceof z.ZodError makes x.
	NarrowTypes map[*syntax.BinaryExpr]*Type
	// CondLogic marks a && b and a || b whose operands have different
	// types, used only as a condition: each is tested as one.
	CondLogic map[*syntax.BinaryExpr]bool
	// WriteBacks are the m.set(k, list) written after a push, pop, shift,
	// unshift or splice statement on const list = m.get(k): the Map entry
	// is the array again, as it is in JavaScript.
	WriteBacks map[*syntax.CallExpr]*syntax.CallExpr
	// BoxedAssign marks x += v of a narrowed nullable number or string,
	// written x = godePtr(*x + v).
	BoxedAssign map[*syntax.AssignStmt]bool
	// Supers maps super(...) in a constructor to the parent's.
	Supers map[*syntax.CallExpr]*FuncInfo
	// InstanceOf maps x instanceof C to C.
	InstanceOf map[*syntax.BinaryExpr]*ClassInfo
	// InstanceOfGeneric maps x instanceof G, of a generic class G, to G:
	// x is an instance of one of its instances, as ClassInfo.InstanceOf
	// tells.
	InstanceOfGeneric map[*syntax.BinaryExpr]any
	// Escapes maps return, break and continue statements inside try
	// blocks they leave to the number of those blocks.
	Escapes map[syntax.Stmt]int
	// ErrorSupers marks super(message) in a class that extends Error.
	ErrorSupers map[*syntax.CallExpr]bool
}

// ModuleVar is a top-level variable.
type ModuleVar struct {
	Stmt *syntax.VarStmt
	Sym  *Symbol
	// SelfRef marks an object whose functions name it: declared, then
	// set, as Go does not let a value name itself.
	SelfRef bool
}

// Library binds an imported module, such as gopress, to the checker.
type Library interface {
	// Bind declares the imported names and returns false if the import is
	// not served by this library.
	Bind(c *Checker, imp *syntax.Import) bool
	// TypeNamed resolves a type name such as Request.
	TypeNamed(name string) (*Type, bool)
	// Member types a property access on a library value.
	Member(c *Checker, e *syntax.MemberExpr, recv *Type) (*Type, bool)
	// Call types a method call on a library value.
	Call(c *Checker, call *syntax.CallExpr, recv *Type, method string) (*Type, bool)
	// TopLevel checks a top-level statement that is not a declaration.
	TopLevel(c *Checker, stmt syntax.Stmt) bool
	// Finish runs after every function body is checked.
	Finish(c *Checker)
}

type scope struct {
	parent *scope
	syms   map[string]*Symbol
	// later holds the names a block declares further down: using one
	// before its declaration throws in JavaScript (the temporal dead
	// zone).
	later map[string]bool
	// fn marks a function's own scope: its body runs later, so a name
	// declared after the function is set by then.
	fn bool
	// arrows are the consts of later holding an arrow whose type its
	// syntax gives, which a function declared before them may use.
	arrows map[string]*syntax.VarStmt
}

// tdz reports a use of name before its declaration in an enclosing block
// of the same function, and whether it did.
func (c *Checker) tdz(pos syntax.Pos, name string) bool {
	for s := c.scope; s != nil; s = s.parent {
		if _, ok := s.syms[name]; ok {
			return false
		}
		if s.later[name] {
			c.errorf(pos, "GODE_BIND_005", "%q is used before its declaration, which JavaScript rejects; rename one of them or move the declaration up", name)
			return true
		}
		if s.fn {
			break
		}
	}
	return false
}

// earlyArrow declares name, used in a function, of a const declared after
// that function in a block around it that holds an arrow whose type its
// syntax gives: its body runs once the const is set, as JavaScript allows.
func (c *Checker) earlyArrow(name string) *Symbol {
	inFunc := false
	for s := c.scope; s != nil; s = s.parent {
		if _, ok := s.syms[name]; ok {
			return nil
		}
		if s.later[name] {
			v := s.arrows[name]
			if v == nil || !inFunc {
				return nil
			}
			a := v.Value.(*syntax.ArrowFunc)
			fn := &Func{Result: Void, Async: a.Async}
			if r := a.Result; r != nil {
				if a.Async && r.Kind == syntax.TypeName && r.Name == "Promise" && len(r.Args) == 1 {
					r = r.Args[0]
				}
				fn.Result = c.resolveType(r)
			}
			for _, p := range a.Params {
				pt := c.resolveType(p.Type)
				if p.Optional {
					pt = UndefOf(pt)
				}
				fn.Params = append(fn.Params, pt)
				fn.Names = append(fn.Names, p.Name)
				fn.Rest = p.Rest
			}
			sym := &Symbol{Name: name, GoName: goLocal(name), Kind: SymLocal, Type: &Type{Kind: KFunc, Func: fn}, Const: true}
			s.syms[name] = sym
			c.Info.Defs[v] = []*Symbol{sym}
			c.Info.EarlyArrows[v] = true
			return sym
		}
		if s.fn {
			inFunc = true
		}
	}
	return nil
}

// syntaxTyped reports whether an arrow's type is in its syntax: its
// parameters typed, and its result too or nothing it returns.
func syntaxTyped(a *syntax.ArrowFunc) bool {
	if a.Ref != nil {
		return false
	}
	for _, p := range a.Params {
		if p.Type == nil || p.Default != nil || p.Destructure != nil {
			return false
		}
	}
	if a.Result != nil {
		return true
	}
	if a.Body == nil {
		return false
	}
	returns := false
	syntax.Walk(a.Body, func(n any) bool {
		switch x := n.(type) {
		case *syntax.ArrowFunc:
			return false
		case *syntax.ReturnStmt:
			if x.Value != nil {
				returns = true
			}
		}
		return !returns
	})
	return !returns
}

// unknownName reports a name that is not declared where it is used: a
// function that uses a variable declared after it is not supported yet.
func (c *Checker) unknownName(pos syntax.Pos, what, name string) {
	for s := c.scope; s != nil; s = s.parent {
		if s.later[name] {
			c.errorf(pos, "GODE_SUBSET_001", "%q is declared after this function; gode needs it declared before the function that uses it", name)
			return
		}
	}
	c.errorf(pos, "GODE_BIND_002", "unknown %s %q", what, name)
}

func (s *scope) lookup(name string) *Symbol {
	for ; s != nil; s = s.parent {
		if sym, ok := s.syms[name]; ok {
			return sym
		}
	}
	return nil
}

// JSONParse stands for JSON.parse, which throws a SyntaxError on text that
// is not JSON.
var JSONParse = &FuncInfo{Name: "JSON.parse", GoName: "JSON.parse", Type: &Func{Result: Unknown, Throws: true}}

// jsonParse checks JSON.parse(text): its value is unknown, or the type
// expected of it, which it is decoded as.
func (c *Checker) jsonParse(e *syntax.CallExpr) *Type {
	expected := c.callExpected
	c.callExpected = nil
	c.Info.Calls[e] = &CallInfo{Kind: CallBuiltin, Builtin: "JSON.parse"}
	if len(e.Args) != 1 {
		c.errorf(e.Pos, "GODE_SUBSET_001", "JSON.parse takes one string; a reviver is not supported")
		c.args(e.Args)
		return Invalid
	}
	c.want(e.Args[0], c.expr(e.Args[0], String), String)
	c.noteCall(e.Pos, JSONParse)
	if expected != nil && jsonReadable(expected, map[*Struct]bool{}) {
		return expected
	}
	return Unknown
}

// jsonReadable reports whether JSON can be decoded as t.
// JSONReadable reports whether JSON can hold a value of t.
func JSONReadable(t *Type) bool { return jsonReadable(t, map[*Struct]bool{}) }

func jsonReadable(t *Type, seen map[*Struct]bool) bool {
	switch t.Kind {
	case KNumber, KString, KBool, KUnknown, KDate, KNull:
		// null too, as a generic TResult bound to it reads.
		return true
	case KArray, KRecord, KNullable:
		return jsonReadable(t.Elem, seen)
	case KTuple:
		for _, m := range t.Members {
			if !jsonReadable(m, seen) {
				return false
			}
		}
		return true
	case KStruct:
		if seen[t.Struct] {
			return true
		}
		seen[t.Struct] = true
		for _, f := range t.Struct.Fields {
			if !jsonReadable(f.Type, seen) {
				return false
			}
		}
		return true
	}
	return false
}

// funcCtx is the function whose body is being checked.
type funcCtx struct {
	result *Type // expected result; nil while an arrow's result is inferred
	// hint is expected of the returned values of an arrow whose result
	// is inferred: pairHint, for [k, v].
	hint     *Type
	inferred []*Type
	// emptyReturns are the return [] of a result being inferred: the
	// element type is the other returns'.
	emptyReturns []*syntax.ArrayLit
	async        bool
	canThrow     bool
	tryDepth     int
	// finallyDepth counts the try blocks with a finally around the code:
	// closures too, that do not catch.
	finallyDepth int
	// inFinally counts the finally blocks around the code, which cannot
	// return, and loopAtFinally the loop depth at each.
	inFinally     int
	loopAtFinally []int
	loopDepth     int
	// switchDepth counts the switches among loopDepth, which break may
	// leave but continue may not.
	switchDepth int
	// yields is the type a generator yields.
	yields    *Type
	loopAtTry []int
	// labels are the labeled loops around, innermost last.
	labels     []loopLabel
	info       *FuncInfo
	arrow      *ArrowInfo
	returnsSet bool
	// outer is set for the callback of a built-in method, which runs
	// within the call: what it throws, the function around it throws.
	outer *funcCtx
}

// Checker type-checks a program.
// implField is a property of a class an interface it implements has.
type implField struct {
	class         *ClassInfo
	field, ifield *Field
	iface         *Struct
}

// fieldWrite is where a property is set outside a constructor.
type fieldWrite struct {
	pos  syntax.Pos
	path string
}

type Checker struct {
	// awaitedReturn is set while the T of Awaited<T> resolves, where a
	// ReturnType of an async function is the type it resolves to.
	awaitedReturn bool
	// fromPromiseArgs are the promise method calls ResultAsync.fromPromise
	// reads (inResultAsyncPromise).
	fromPromiseArgs map[*syntax.CallExpr]bool
	// jsxTag is set while a JSX element's tag is read: a component
	// there is called, not a value.
	jsxTag bool
	// prismaPayloads are the GetPayload types of Prisma clients, by name.
	prismaPayloads map[string]prismaPayloadRef
	// awaitExpected is the type expected of await call, by the call.
	awaitExpected map[*syntax.CallExpr]*Type
	// lateExtends are the interfaces resolved while one they extend was,
	// by its name: they take its properties once it is.
	lateExtends map[string][]lateExtend
	// varsPhase is set while the module variables are checked: a function
	// one of them reads has the variables it reads checked first.
	varsPhase bool
	// staticsDone marks the static fields of classes declared, after which
	// a Class.x not found is none.
	staticsDone bool
	// growing are the variables of an empty array that a later push
	// fills, const acc = []; acc.push(x), and pending the array types of
	// them whose element push has not given yet.
	growing map[*syntax.VarStmt]bool
	pending map[*Type]bool
	// heldVars are the variables of an async call a block awaits later:
	// const p = f(); ...; await p.
	heldVars map[*syntax.VarStmt]bool
	// tupleAll marks the Promise.all calls read as a tuple of their
	// results also when they are of one type.
	tupleAll map[*syntax.CallExpr]bool
	// declsOrdered is set once the module's variables are declared in
	// order: from then on none is declared on demand.
	declsOrdered bool
	// varsBusy are the module variables being checked, in the variables
	// phase.
	varsBusy   map[*syntax.VarStmt]bool
	implFields []implField
	// asLits are the object literals asserted as a type, which may lack
	// its properties.
	asLits      map[*syntax.ObjectLit]bool
	fieldWrites map[*Field][]fieldWrite
	classes     map[string]*ClassInfo
	// genericClasses are the generic classes of the program, whose
	// instances pendingClasses lists until their bodies are checked.
	genericClasses map[string]*genericClass
	// classRefs are the classes used as values, by name.
	classRefs map[string]*ClassRef
	// fileVars are the module variables of each file, in order.
	fileVars map[string][]*syntax.VarStmt
	// anyArgs is set while the parameters of new (...) => T are
	// resolved, which may be (...args: any[]).
	anyArgs bool
	// methodInstIDs numbers the instances of a generic method across the
	// classes that declare it again, so an override's instance has the
	// Go name of the one it overrides.
	methodInstIDs map[string]map[string]int
	enums         map[string]*enumInfo
	numberFormat  *Type // Intl.NumberFormat, once used
	dateFormat    *Type // Intl.DateTimeFormat, once used
	// dateFormatPart is Intl.DateTimeFormatPart, once used.
	dateFormatPart *Type
	// writtenVars and writingClasses are what findWrites found.
	writtenVars    map[string]bool
	writingClasses map[string]bool
	readOnlyVars   map[string]bool
	writtenFields  map[string]bool // names of fields the program assigns
	// setFields are the property names the program sets anywhere, known
	// before any type is resolved.
	setFields map[string]bool
	// jsxProps are the object literals of the props JSX gives a component.
	jsxProps map[*syntax.ObjectLit]bool
	// readParams caches readsParam; callee is the function of the
	// program a call being checked calls.
	readParams map[paramKey]bool
	callee     *FuncInfo
	// settled are the parameters declared Promise<T> read as the promise
	// they are (settledParams).
	settled       map[*syntax.Param]bool
	reactSuspense bool // Suspense is imported from react
	// goPkgs are the Go packages the program imports, and goTypeNames
	// the types it names from them.
	goPkgs      GoPackages
	goTypeNames map[string]*Type
	// componentHook lets a library check the components it gives.
	componentHook func(*Checker, *syntax.JSXElement) *Type
	condCtx       map[*syntax.BinaryExpr]bool
	// chainEq marks x?.y === lit while narrowing reads it as a comparison.
	chainEq map[*syntax.BinaryExpr]bool
	// nullChecked are the names the program compares with null or
	// undefined: a const set to rec[k] may then be undefined.
	nullChecked map[string]bool
	// truthChecked are the names the program tests as conditions, if (!f):
	// a lookup of an object or function there may be undefined too.
	truthChecked map[string]bool
	hoists       int
	// funcGoNames are the Go names of the program's functions, which a
	// type of the same name, as Point for point(), keeps apart from.
	funcGoNames map[string]bool
	// funcGo is the Go name of each function of the program.
	funcGo map[string]string
	// thisClass is the class whose members are being typed.
	thisClass      *ClassInfo
	pendingClasses []*ClassInfo
	// implementsDone is set once classImplements has read the implements
	// clauses of the classes declared.
	implementsDone bool
	// callExpected is the type expected of the call being checked.
	callExpected *Type
	// resultExpected keeps it for each call, for the type parameters of a
	// generic function that only its result mentions: fail<T>(): R<T>.
	resultExpected map[*syntax.CallExpr]*Type
	Info           *Info
	diags          diagnostics.List
	path           string
	named          map[string]*namedType
	module         *scope
	scope          *scope
	fn             *funcCtx
	libs           []Library
	usedLib        Library
	// zodTypes are the types a program imports from zod by their local
	// names.
	zodTypes map[string]string
	// awaitable are the calls that await reads although they do not
	// return a Promise: match and unwrapOr of a ResultAsync. awaitTarget
	// is the call an await is checking, and awaitPending the error a call
	// that returns no Promise would be, which the await reports unless
	// the call gives a ResultAsync.
	awaitable    map[*syntax.CallExpr]bool
	awaitTarget  *syntax.CallExpr
	awaitPending map[*syntax.CallExpr]string
	// promiseOK are the calls of async functions that need no await, as
	// what consumes their promise reads it: p.then(f), Promise.resolve(p),
	// ResultAsync.fromPromise(p, f), return p. promiseCalls are the calls
	// that give a promise: of async functions, Promise.resolve and reject,
	// then.
	promiseOK    map[*syntax.CallExpr]bool
	promiseCalls map[*syntax.CallExpr]bool
	// inTemplate counts the template signatures of generic functions
	// being read, whose types only guide inference.
	inTemplate int
	// resultTypes are the names neverthrow's types are imported as:
	// "Result" or "ResultAsync" by the local name.
	resultTypes map[string]string
	funcs       map[string]*FuncInfo
	// inDistribute counts the distributed conditional types being
	// resolved, in which a never drops a member.
	inDistribute int
	// inline asks the next arrow checked to be a built-in method's
	// callback.
	inline bool
	// callbackCalls are calls made inside callbacks, which cannot propagate
	// errors; they are validated once throwing functions are known.
	callbackCalls []callbackCall
	// valueCallee stands for every function value in the call graph: it
	// throws when one of them may.
	valueCallee *FuncInfo
	// unionAlias is the named union type being resolved.
	unionAlias *namedType
	// errorOptions is ErrorOptions, made when first used.
	errorOptions   *Type
	htmlAttributes *Type
	// elementAttributes is ButtonHTMLAttributes<T> and the others.
	elementAttributes *Type
	globalShapes      map[*Struct]*Type
	settledTypes      map[string]*Type
	// npmBound are the npm exports bound as module names, by name: module
	// and export.
	npmBound map[string]string
	// funcValues are the functions the program uses as values, which a
	// call of a function value may run.
	funcValues map[*FuncInfo]bool
	// modules are the declare module blocks, by package name.
	modules map[string]*npmModule
	zodS    *zodState
	// topVars are the variables declared at the top level, by name, for
	// typeof of one whose type is not known yet.
	topVars map[string]*topVar
	// topFuncs are the functions declared at the top level, by name;
	// earlyFuncs those declared before the others, for typeof.
	topFuncs   map[string]topFunc
	earlyFuncs map[*syntax.FuncDecl]bool
	pendingNPM []npmImport
	// pendingNPMTypes are the npm types the program imports by name.
	pendingNPMTypes []npmTypeImport
	// npmUnions are the unions of objects of npm packages' declarations,
	// by how they print: one type for each use of the same one.
	npmUnions map[string]*Type
	// npmEffects are the npm modules imported for their effects alone,
	// as import "dayjs/locale/es.js".
	npmEffects []string
	// typeModule is the package whose declarations are being resolved;
	// type names there refer to the package's own types first.
	typeModule string
	// unionName names the union type being resolved, for the names of
	// its anonymous members; unions are the unions of object types of
	// the program, checked once all types are known.
	unionName string
	// awaitsBody makes the next arrow checked await the async call its
	// body is, as the callback of Promise.all(xs.map(f)).
	awaitsBody bool
	// typeArgs binds the type parameters of the npm function whose
	// signature is being resolved.
	typeArgs map[string]*Type
	// inMapped counts the mapped types being expanded, where a never
	// property is left out rather than an error.
	inMapped int
	// inferIn is the package whose generic call infers type arguments;
	// inferDepth bounds inferring through its generic types.
	inferIn    string
	inferDepth int
	// guardErrs are the guard calls already reported.
	guardErrs map[*syntax.CallExpr]bool
}

type callbackCall struct {
	path string
	pos  syntax.Pos
	fn   *FuncInfo
}

// typeKeywords are the types a program cannot declare a type of.
var typeKeywords = map[string]bool{
	"number": true, "string": true, "boolean": true, "symbol": true, "bigint": true, "object": true,
	"unknown": true, "any": true, "never": true, "void": true, "undefined": true, "null": true, "this": true,
}

type namedType struct {
	decl     *syntax.TypeDecl
	path     string
	resolved *Type
	busy     bool
	// Types declared in a declare module block carry their package, the
	// name to show and the Go name.
	module, display, goName string
	// insts are the instances of a generic type, by type arguments;
	// nesting counts those being built.
	insts   map[string]*Type
	nesting int
	// selfRef is set when a union type refers to itself while it is
	// resolved, as type Json = string | Json[] | { [k: string]: Json }.
	selfRef bool
}

// Check type-checks the files of one package.
func Check(files []*syntax.File, libs ...Library) (*Info, diagnostics.List) {
	// if (manifest.isErr()) { throw manifest.error } at the top level.
	topLevelGuards(files)
	zodObjectSpreads(files)
	settled := settledParams(files)
	// The properties the program sets, read as object types are
	// resolved, before the checker's own pass over the writes.
	early := &Checker{}
	early.findWrites(files)
	c := &Checker{
		settled:      settled,
		setFields:    early.writtenFields,
		jsxProps:     map[*syntax.ObjectLit]bool{},
		condCtx:      map[*syntax.BinaryExpr]bool{},
		awaitable:    map[*syntax.CallExpr]bool{},
		awaitPending: map[*syntax.CallExpr]string{},
		promiseOK:    map[*syntax.CallExpr]bool{},
		promiseCalls: map[*syntax.CallExpr]bool{},
		Info: &Info{
			Types:             map[syntax.Expr]*Type{},
			ZodLiterals:       map[*syntax.CallExpr]syntax.Expr{},
			Settled:           map[*syntax.ArrowFunc]bool{},
			Uses:              map[*syntax.Ident]*Symbol{},
			Defs:              map[syntax.Stmt][]*Symbol{},
			Calls:             map[*syntax.CallExpr]*CallInfo{},
			Members:           map[*syntax.MemberExpr]*MemberInfo{},
			Computed:          map[*syntax.ObjectLit]*ComputedObject{},
			Coalesced:         map[*syntax.BinaryExpr]*Type{},
			Asserts:           map[*syntax.AssertExpr]string{},
			TypeofFuncs:       map[*syntax.UnaryExpr]bool{},
			LitSpreads:        map[syntax.Expr]bool{},
			UnknownSpreads:    map[syntax.Expr]bool{},
			NarrowValues:      map[syntax.Expr]bool{},
			Arrows:            map[*syntax.ArrowFunc]*ArrowInfo{},
			Parallel:          map[*syntax.VarStmt]bool{},
			PromiseAll:        map[*syntax.CallExpr]*PromiseAllInfo{},
			NewPromises:       map[*syntax.NewExpr]*Type{},
			AwaitPromises:     map[*syntax.AwaitExpr]bool{},
			PromiseRaces:      map[*syntax.CallExpr]*PromiseRaceInfo{},
			Sleeps:            map[*syntax.NewExpr]syntax.Expr{},
			BoxedAssign:       map[*syntax.AssignStmt]bool{},
			Labels:            map[*syntax.LabeledStmt]LabelUse{},
			WriteBacks:        map[*syntax.CallExpr]*syntax.CallExpr{},
			CondLogic:         map[*syntax.BinaryExpr]bool{},
			ErrorNames:        map[*syntax.BinaryExpr]string{},
			NarrowTypes:       map[*syntax.BinaryExpr]*Type{},
			Lookups:           map[syntax.Expr]bool{},
			Hoists:            map[*syntax.ArrowFunc]*Hoist{},
			DynCalls:          map[*syntax.CallExpr]*DynCall{},
			DateFormats:       map[syntax.Expr]*DateFormat{},
			JSX:               map[*syntax.JSXElement]*JSXInfo{},
			Actions:           map[*syntax.JSXAttr]*ActionInfo{},
			SelfRefs:          map[*syntax.VarStmt]bool{},
			EarlyArrows:       map[*syntax.VarStmt]bool{},
			IndexMembers:      map[*syntax.IndexExpr]*syntax.MemberExpr{},
			IndexCalls:        map[*syntax.IndexExpr]*syntax.CallExpr{},
			IndexKeys:         map[*syntax.IndexExpr][]string{},
			News:              map[*syntax.NewExpr]*FuncInfo{},
			ClientRefs:        map[*syntax.Ident]int{},
			NeverNull:         map[*syntax.BinaryExpr]bool{},
			CtorNews:          map[*syntax.NewExpr]*CtorNew{},
			CtorCalls:         map[*syntax.CallExpr]*CtorNew{},
			GoNews:            map[*syntax.NewExpr]*Type{},
			Supers:            map[*syntax.CallExpr]*FuncInfo{},
			InstanceOf:        map[*syntax.BinaryExpr]*ClassInfo{},
			InstanceOfGeneric: map[*syntax.BinaryExpr]any{},
			ErrorSupers:       map[*syntax.CallExpr]bool{},
			Escapes:           map[syntax.Stmt]int{},
		},
		named:          map[string]*namedType{},
		classes:        map[string]*ClassInfo{},
		genericClasses: map[string]*genericClass{},
		funcs:          map[string]*FuncInfo{},
		guardErrs:      map[*syntax.CallExpr]bool{},
		funcValues:     map[*FuncInfo]bool{},
		valueCallee:    &FuncInfo{Name: "a function value", Type: &Func{Result: Invalid}, checked: true},
		libs:           libs,
		modules:        map[string]*npmModule{},
	}
	for _, l := range libs {
		if gp, ok := l.(GoPackages); ok {
			c.goPkgs = gp
		}
	}
	c.module = &scope{parent: universe(), syms: map[string]*Symbol{}}
	c.scope = c.module

	asyncArrowFuncs(files)
	markNoReturn(files)
	c.funcGoNames, c.funcGo = funcGoNames(files)
	c.declareEnums(files)
	c.nullChecked, c.truthChecked = nullCheckedNames(files)
	c.collectModules(files)
	c.topVars = map[string]*topVar{}
	c.fileVars = map[string][]*syntax.VarStmt{}
	c.topFuncs = map[string]topFunc{}
	c.prismaPayloads = prismaPayloadRefs(files)
	for _, f := range files {
		for _, stmt := range f.Stmts {
			if v, ok := stmt.(*syntax.VarStmt); ok && c.topVars[v.Name] == nil {
				c.topVars[v.Name] = &topVar{stmt: v, path: f.Path}
				c.fileVars[f.Path] = append(c.fileVars[f.Path], v)
			}
		}
		for _, fd := range f.Funcs {
			if _, dup := c.topFuncs[fd.Name]; !dup {
				c.topFuncs[fd.Name] = topFunc{fd, f.Path}
			}
		}
	}
	asyncForwarders(files, c.topFuncs)
	for _, f := range files {
		c.path = f.Path
		for _, imp := range f.Imports {
			c.bindImport(imp)
		}
		for _, td := range f.Types {
			if _, dup := c.named[td.Name]; dup {
				c.errorf(td.Pos, "GODE_BIND_001", "duplicate type %q", td.Name)
				continue
			}
			c.named[td.Name] = &namedType{decl: td, path: f.Path}
		}
	}
	c.declareClasses(files)
	for _, f := range files {
		c.path = f.Path
		for _, td := range f.Types {
			if nt := c.named[td.Name]; nt != nil && nt.decl == td && len(td.TypeParams) == 0 && !td.Lazy && !c.readsVarType(td.Type) {
				// A generic type is built for each set of arguments; one
				// of typeof a variable typed from its value, when it is
				// first read.
				c.resolveNamed(td.Name, td.Pos)
			}
		}
	}
	for _, f := range files {
		c.path = f.Path
		for _, cd := range f.Classes {
			c.programClassMembers(c.classes[cd.Name], cd)
			if gc := c.genericClasses[cd.Name]; gc != nil && gc.decl == cd {
				c.genericStatics(gc)
			}
		}
	}
	c.classOverrides()
	c.classImplements()
	for _, f := range files {
		c.path = f.Path
		for _, fd := range f.Funcs {
			if c.earlyFuncs[fd] {
				continue // declared for typeof f in a type
			}
			c.declareFunc(fd)
		}
	}
	c.bindNPMValues()
	c.wrapFuncValues(files)
	// Module variables first: function bodies may use them wherever they are
	// declared. The static fields of classes come before them.
	c.declsOrdered = true
	for _, f := range files {
		c.path = f.Path
		c.staticFields(f)
	}
	c.findWrites(files)
	c.varsPhase = true
	for _, f := range files {
		c.path = f.Path
		for _, stmt := range f.Stmts {
			if v, ok := stmt.(*syntax.VarStmt); ok {
				if top := c.topVars[v.Name]; top != nil && top.stmt == v && top.done {
					continue // a schema typeof read before
				}
				c.varsBusy = map[*syntax.VarStmt]bool{v: true}
				c.importedVarsFirst(v, c.varsBusy)
				c.moduleVar(v)
			}
		}
	}
	c.varsPhase, c.varsBusy = false, nil
	for _, f := range files {
		c.path = f.Path
		for _, cd := range f.Classes {
			c.classDecorators(cd)
		}
	}
	for _, f := range files {
		c.path = f.Path
		for _, fi := range c.Info.Funcs {
			if fi.Decl.Body != nil && c.funcs[fi.Name] == fi && fileOf(f, fi.Decl) {
				c.ensureBody(fi)
			}
		}
		for _, cd := range f.Classes {
			c.classBodies(c.classes[cd.Name])
		}
		for _, stmt := range f.Stmts {
			if _, ok := stmt.(*syntax.VarStmt); ok {
				continue
			}
			if c.usedLib == nil || !c.usedLib.TopLevel(c, stmt) {
				c.setupStmt(stmt)
			}
		}
	}
	c.linkOverrides()
	for i := 0; i < len(c.pendingClasses); i++ {
		c.classBodies(c.pendingClasses[i])
	}
	c.checkImplements()
	c.markErased()
	c.propagate()
	for _, fi := range c.Info.Funcs {
		if fi.Decl != nil && fi.Decl.Generator && fi.Type.Throws && !fi.Type.Async {
			c.path = fi.path
			c.errorf(fi.Decl.Pos, "GODE_SUBSET_001", "a generator whose body may throw is not supported yet")
		}
	}
	if c.usedLib != nil {
		c.usedLib.Finish(c)
	}
	// The instances of a generic function report the same errors once.
	seen := map[string]bool{}
	diags := c.diags[:0]
	for _, d := range c.diags {
		k := fmt.Sprint(d)
		if !seen[k] {
			seen[k] = true
			diags = append(diags, d)
		}
	}
	return c.Info, diags
}

func fileOf(f *syntax.File, fd *syntax.FuncDecl) bool {
	for _, x := range f.Funcs {
		if x == fd {
			return true
		}
	}
	return false
}

// Errorf reports a diagnostic at pos in the file being checked.
func (c *Checker) Errorf(pos syntax.Pos, code, format string, args ...any) {
	c.errorf(pos, code, format, args...)
}

func (c *Checker) errorf(pos syntax.Pos, code, format string, args ...any) {
	c.diags = append(c.diags, diagnostics.Errorf(c.path, diagnostics.Position{Line: pos.Line, Column: pos.Col}, code, format, args...))
}

func (c *Checker) warnf(pos syntax.Pos, code, format string, args ...any) {
	d := diagnostics.Errorf(c.path, diagnostics.Position{Line: pos.Line, Column: pos.Col}, code, format, args...)
	d.Severity = diagnostics.Warning
	c.diags = append(c.diags, d)
}

func (c *Checker) bindImport(imp *syntax.Import) {
	if imp.Namespace != "" && imp.Source != "zod" && imp.Source != "zod/v3" {
		c.errorf(imp.Pos, "GODE_SUBSET_001", "import * as %s is only supported for zod; import the names, as import { name } from %q", imp.Namespace, imp.Source)
		return
	}
	if strings.HasPrefix(imp.Source, "./") || strings.HasPrefix(imp.Source, "../") || strings.HasPrefix(imp.Source, "@/") {
		// Another file of the program, which shares its names: what it
		// exports is there already.
		if imp.Default != "" {
			c.errorf(imp.Pos, "GODE_SUBSET_001", "import a file of the program by its names, as import { name } from %q", imp.Source)
		}
		for i, name := range imp.Names {
			if i < len(imp.Locals) && imp.Locals[i] != name {
				c.errorf(imp.Pos, "GODE_SUBSET_001", "renaming %s on import is not supported: the files of a program share their names", name)
			}
		}
		return
	}
	if exports, ok := reactExports[imp.Source]; ok {
		for _, name := range imp.Names {
			if !exports[name] {
				c.errorf(imp.Pos, "GODE_BIND_003", "%s has no export %q gode supports", imp.Source, name)
			}
		}
		if imp.Default != "" && imp.Source != "react" {
			c.errorf(imp.Pos, "GODE_BIND_003", "%s has no default export", imp.Source)
		}
		for i, name := range imp.Names {
			if i < len(imp.Locals) && imp.Locals[i] != name {
				c.errorf(imp.Pos, "GODE_SUBSET_001", "renaming %s on import is not supported", name)
			}
			if name == "Suspense" {
				c.reactSuspense = true
			}
			if name == "renderToStaticMarkup" {
				c.Declare(&Symbol{Name: name, GoName: name, Kind: SymGlobalFunc})
			}
		}
		return
	}
	if IsGoImport(imp.Source) {
		c.bindGo(imp)
		return
	}
	if exports, ok := nextExports[imp.Source]; ok {
		c.bindNext(imp, exports)
		return
	}
	if c.asyncHooksBind(imp) {
		return
	}
	if c.nodeURLBind(imp) {
		return
	}
	if imp.Source == "gode:sqlite" {
		for _, name := range imp.Names {
			if !sqliteExports[name] {
				c.errorf(imp.Pos, "GODE_BIND_003", "gode:sqlite has no export %q", name)
			}
		}
		return
	}
	for _, lib := range c.libs {
		if lib.Bind(c, imp) {
			c.usedLib = addLib(c.usedLib, lib)
			return
		}
	}
	if imp.Default == "" && len(imp.Names) == 0 && !imp.TypeOnly && !strings.HasSuffix(imp.Source, ".css") {
		// import "dayjs/locale/es.js": the module runs, in each
		// JavaScript runtime, as Node runs it; it needs no types.
		c.npmEffects = append(c.npmEffects, imp.Source)
		return
	}
	if m, ok := c.modules[imp.Source]; ok {
		c.bindNPMImport(imp, m)
		return
	}
	c.errorf(imp.Pos, "GODE_BIND_003", "cannot import %q: declare the package's types in a .d.ts file with declare module %q { ... }", imp.Source, imp.Source)
}

// Declare adds a module-level symbol; libraries use it to bind imports.
func (c *Checker) Declare(sym *Symbol) { c.module.syms[sym.Name] = sym }

// ---- types ----

func (c *Checker) resolveNamed(name string, pos syntax.Pos) *Type {
	nt := c.named[name]
	if nt.resolved != nil {
		if nt.busy {
			nt.selfRef = true
		}
		return nt.resolved
	}
	if nt.busy {
		// Recursive object types resolve through the struct placeholder.
		c.errorf(pos, "GODE_TYPE_001", "type %q refers to itself through a non-object type", name)
		return Invalid
	}
	nt.busy = true
	defer func() { nt.busy = false }()
	saved, savedModule := c.path, c.typeModule
	c.path, c.typeModule = nt.path, nt.module
	defer func() { c.path, c.typeModule = saved, savedModule }()
	if nt.decl.Handle {
		nt.resolved = &Type{Kind: KHandle, Class: &JSClass{Name: nt.display, GoName: nt.goName, Module: nt.module, decl: nt.decl, path: nt.path}}
		return nt.resolved
	}
	if nt.decl.Type != nil && nt.module == "" && classShaped(nt.decl.Type) && len(nt.decl.Extends) == 0 {
		// The type of a class: a KCtor.
		nt.resolved = c.resolveType(nt.decl.Type)
		return nt.resolved
	}
	if te := nt.decl.Type; te != nil && te.Kind == syntax.TypeObject && nt.module == "" && !nt.decl.Declare && len(te.Fields) == 0 && len(nt.decl.Extends) == 1 && len(nt.decl.TypeParams) == 0 {
		// interface A extends B {}: B itself, as TypeScript lets a B
		// pass as an A.
		if t := c.resolveType(nt.decl.Extends[0]); t.Kind == KStruct && t.Struct.Class == nil && !t.Struct.External {
			nt.resolved = t
			return t
		}
	}
	if nt.decl.Type != nil && nt.decl.Type.Kind == syntax.TypeObject {
		st := &Struct{Name: name, GoName: c.typeGoName(name), External: nt.decl.Declare, Incomplete: nt.decl.Type.Incomplete}
		if nt.goName != "" {
			st.Name, st.GoName = nt.display, nt.goName
		}
		nt.resolved = &Type{Kind: KStruct, Struct: st}
		st.Fields = c.fields(nt.decl.Type)
		if nt.module == "" && !st.External {
			st.Fields = c.extendFields(st, nt.decl, st.Fields)
		}
		if !st.External {
			c.Info.Structs = append(c.Info.Structs, st)
		}
		// The interfaces that extend this one, resolved while it was
		// (it names them), take its properties now.
		late := c.lateExtends[name]
		delete(c.lateExtends, name)
		for _, l := range late {
			l.st.Fields = c.extendFields(l.st, l.td, l.own)
		}
		return nt.resolved
	}
	if nt.decl.Type != nil && nt.decl.Type.Kind == syntax.TypeUnion && nt.module == "" {
		// A union of object types may be recursive, through its members:
		// they see a placeholder, the union once it is resolved.
		placeholder := &Type{Kind: KOneOf}
		nt.resolved = placeholder
		savedName, savedAlias := c.unionName, c.unionAlias
		c.unionName, c.unionAlias = name, nt
		if nt.display != "" {
			c.unionName = nt.display
		}
		t := c.resolveType(nt.decl.Type)
		c.unionName, c.unionAlias = savedName, savedAlias
		*placeholder = *t
		return placeholder
	}
	nt.resolved = c.resolveType(nt.decl.Type)
	return nt.resolved
}

// jsonShaped reports whether the members of a union are those of a JSON
// value: primitives, arrays, records and object types, and the union
// itself.
func jsonShaped(members []*Type) bool {
	for _, m := range members {
		switch m.Kind {
		case KString, KNumber, KBool, KArray, KRecord, KUnknown, KOneOf:
		case KStruct:
			if m.Struct.Class != nil || m.Struct.External {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// brandedType is the primitive of a branded type, as
// string & { readonly __brand: unique symbol }: at run time a string,
// the object type there only for TypeScript. It is nil for other
// intersections.
func (c *Checker) brandedType(te *syntax.TypeExpr) *Type {
	var prim *Type
	for _, m := range te.Members {
		if m.Kind == syntax.TypeObject {
			continue
		}
		if m.Kind != syntax.TypeName || len(m.Args) > 0 {
			return nil
		}
		switch m.Name {
		case "string", "number", "boolean":
		default:
			return nil
		}
		if prim != nil {
			return nil
		}
		prim = c.resolveType(m)
	}
	return prim
}

// namedRef resolves a reference to the named type key: a generic one is
// instantiated with the reference's type arguments.
func (c *Checker) namedRef(key string, te *syntax.TypeExpr) *Type {
	nt := c.named[key]
	params := nt.decl.TypeParams
	if len(params) == 0 {
		return c.resolveNamed(key, te.Pos)
	}
	shown := nt.display
	if shown == "" {
		shown = te.Name
	}
	if len(te.Args) > len(params) {
		c.errorf(te.Pos, "GODE_TYPE_001", "%s takes %d type argument(s), got %d", shown, len(params), len(te.Args))
		return Invalid
	}
	args := make([]*Type, len(params))
	for i, a := range te.Args {
		args[i] = c.resolveType(a)
		if args[i].Kind == KInvalid {
			return Invalid
		}
	}
	for i := len(te.Args); i < len(params); i++ {
		if params[i].Default == nil {
			c.errorf(te.Pos, "GODE_TYPE_001", "%s needs %d type argument(s)", shown, len(params))
			return Invalid
		}
		c.inDecl(nt, bindParams(params[:i], args), func() { args[i] = c.resolveType(params[i].Default) })
	}
	return c.instance(nt, args, te.Pos)
}

func bindParams(params []*syntax.TypeParam, args []*Type) map[string]*Type {
	out := map[string]*Type{}
	for i, tp := range params {
		out[tp.Name] = args[i]
	}
	return out
}

// inDecl runs f where the declaration of nt is, with its type
// parameters bound by typeArgs.
func (c *Checker) inDecl(nt *namedType, typeArgs map[string]*Type, f func()) {
	saved, savedModule, savedArgs := c.path, c.typeModule, c.typeArgs
	c.path, c.typeModule, c.typeArgs = nt.path, nt.module, typeArgs
	defer func() { c.path, c.typeModule, c.typeArgs = saved, savedModule, savedArgs }()
	f()
}

// instance returns the generic type nt instantiated with args, built once
// per distinct set: a struct of its own, or a JavaScript class whose
// members are typed with args.
func (c *Checker) instance(nt *namedType, args []*Type, pos syntax.Pos) *Type {
	ids := make([]string, len(args))
	shown := make([]string, len(args))
	for i, a := range args {
		ids[i], shown[i] = typeID(a), a.String()
	}
	key := strings.Join(ids, ";")
	if t, ok := nt.insts[key]; ok {
		return t
	}
	name := nt.display
	if name == "" {
		name = nt.decl.Name
	}
	if nt.nesting >= 4 {
		// Nest<T> { inner: Nest<T[]> }.
		c.errorf(pos, "GODE_TYPE_001", "type %s nests itself too deeply", name)
		return Invalid
	}
	if nt.insts == nil {
		nt.insts = map[string]*Type{}
	}
	display := name + "<" + strings.Join(shown, ", ") + ">"
	goName := fmt.Sprintf("%s_%d", nt.goName, len(nt.insts)+1)
	if nt.goName == "" {
		// A type of the program, apart from the instances of a generic
		// function of the same name, pair<A, B>() returning Pair<A, B>.
		goName = fmt.Sprintf("%s_T%d", c.typeGoName(nt.decl.Name), len(nt.insts)+1)
	}
	bind := bindParams(nt.decl.TypeParams, args)
	if nt.decl.Handle {
		t := &Type{Kind: KHandle, Class: &JSClass{Name: display, GoName: goName, Module: nt.module, decl: nt.decl, path: nt.path, Of: nt, Args: args, TypeArgs: bind}}
		nt.insts[key] = t
		return t
	}
	nt.nesting++
	defer func() { nt.nesting-- }()
	var t *Type
	c.inDecl(nt, bind, func() {
		if te := nt.decl.Type; te != nil && te.Kind == syntax.TypeObject {
			st := &Struct{Name: display, GoName: goName, Incomplete: te.Incomplete, Of: nt, Args: args}
			t = &Type{Kind: KStruct, Struct: st}
			nt.insts[key] = t
			st.Fields = c.fields(te)
			if nt.module == "" {
				st.Fields = c.extendFields(st, nt.decl, st.Fields)
			} else {
				// Only what crosses to JavaScript: the program's own
				// generic types keep their functions, and the types they
				// share them with are not marked.
				c.dropUnsendable(st, te.Pos)
			}
			c.Info.Structs = append(c.Info.Structs, st)
			return
		}
		t = c.resolveType(nt.decl.Type)
		nt.insts[key] = t
	})
	return t
}

// dropUnsendable leaves out the optional properties of an instance that
// cannot cross to JavaScript with its type arguments, as the declaration
// reader does for a type it instantiates: an options object's callback
// that takes a JavaScript object inside data, say.
func (c *Checker) dropUnsendable(st *Struct, pos syntax.Pos) {
	var kept []*Field
	for _, f := range st.Fields {
		if f.Optional {
			one := &Type{Kind: KStruct, Struct: &Struct{Fields: []*Field{f}}}
			markCallbacks(one, map[*Struct]bool{})
			mark := len(c.diags)
			c.npmBoundary(pos, one, false)
			if len(c.diags) > mark {
				c.diags = c.diags[:mark]
				continue
			}
		}
		kept = append(kept, f)
	}
	st.Fields = kept
}

func (c *Checker) fields(te *syntax.TypeExpr) []*Field {
	out := make([]*Field, 0, len(te.Fields))
	seen := map[string]bool{}
	for _, f := range te.Fields {
		if seen[f.Name] {
			c.errorf(f.Pos, "GODE_BIND_001", "duplicate property %q", f.Name)
			continue
		}
		seen[f.Name] = true
		typ := Invalid
		if f.Type == nil {
			c.errorf(f.Pos, "GODE_TYPE_001", "property %q needs a type", f.Name)
		} else {
			typ = c.resolveType(f.Type)
		}
		if f.Optional && typ.Kind == KNullable && typ.Undef {
			// status?: T | undefined, as status?: T.
			typ = typ.Elem
		}
		// A property the program never sets is as readonly: an object
		// with more may be passed as a copy, which need share no writes.
		unset := c.setFields != nil && c.typeModule == "" && !c.setFields["*"] && !c.setFields[f.Name]
		field := &Field{Name: f.Name, GoName: names.Exported(f.Name), Type: typ, Optional: f.Optional, Readonly: f.Readonly || unset}
		if f.Computed {
			// [key]: T, key a const of a symbol.
			if !c.symbolConst(f.Name) {
				c.errorf(f.Pos, "GODE_TYPE_001", "a property [%s] is keyed by a const of a symbol, Symbol(...) or Symbol.for(...)", f.Name)
			}
			field.Name, field.GoName = SymbolKey(f.Name), ""
		}
		if f.Type != nil && f.Type.Kind == syntax.TypeLiteral && len(f.Type.Name) >= 2 && (f.Type.Name[0] == '"' || f.Type.Name[0] == '\'') {
			field.Literal = f.Type.Name[1 : len(f.Type.Name)-1]
		}
		if f.Type != nil && f.Type.Kind == syntax.TypeLiteral && (f.Type.Name == "true" || f.Type.Name == "false") {
			// ok: true | ok: false tells a union's members apart too.
			field.Literal = f.Type.Name
		}
		out = append(out, field)
	}
	uniqueGoNames(out)
	return out
}

// ResolveType converts a written type.
func (c *Checker) ResolveType(te *syntax.TypeExpr) *Type { return c.resolveType(te) }

func (c *Checker) resolveType(te *syntax.TypeExpr) *Type {
	if te == nil {
		return Invalid
	}
	if te.Kind == syntax.TypeUnsupported {
		c.errorf(te.Pos, "GODE_SUBSET_001", "%s", te.Name)
		return Invalid
	}
	switch te.Kind {
	case syntax.TypePredicate:
		return Bool // its guard is read with the function
	case syntax.TypeName:
		if c.typeModule != "" {
			switch {
			case te.Name == "keyof" && len(te.Args) == 1, (te.Name == "Pick" || te.Name == "Omit") && len(te.Args) == 2:
				return c.keyType(te)
			}
		}
		if te.Name == "keyof" && len(te.Args) == 1 {
			// keyof Events: the names of its properties.
			return c.keyType(te)
		}
		if te.Name == "__GodeJSON" {
			return JSONArg
		}
		if ref, ok := c.prismaPayloads[te.Name]; ok {
			// Prisma.OrderGetPayload<{ include: { lines: true } }>.
			return c.prismaPayloadType(te, ref.schema, ref.model, ref.suffix)
		}
		if te.Name == "InstanceType" && len(te.Args) == 1 && c.named[te.Name] == nil {
			// InstanceType<C>: what new makes of a class, or of a
			// constructor type.
			switch t := NonNull(c.resolveType(te.Args[0])); {
			case t.Kind == KClassRef && t.Ref != nil && t.Ref.Class != nil:
				return t.Ref.Class.Type
			case t.Kind == KCtor && t.Func != nil:
				return t.Func.Result
			case t.Kind == KInvalid:
				return Invalid
			case t.Kind == KUnknown:
				return Unknown
			default:
				c.errorf(te.Pos, "GODE_TYPE_001", "InstanceType needs a class, as InstanceType<typeof C>, not %s", t)
				return Invalid
			}
		}
		if te.Name == "Awaited" && len(te.Args) == 1 && c.named[te.Name] == nil {
			// Awaited<T>: what T settles to. A Promise<T> is T already;
			// Awaited<ReturnType<typeof f>> of an async f is its result,
			// and of a ResultAsync<T, E> the Result<T, E>.
			saved := c.awaitedReturn
			c.awaitedReturn = true
			t := c.resolveType(te.Args[0])
			c.awaitedReturn = saved
			if IsResultLike(t) && t.Lib == LibResultAsync {
				return resultLike(false, ResultValue(t), ResultError(t))
			}
			return t
		}
		if (te.Name == "Parameters" || te.Name == "ReturnType") && len(te.Args) == 1 && c.named[te.Name] == nil {
			// Parameters<typeof f>, ReturnType<typeof f>: of a function
			// of the program.
			if t := c.genericParameters(te); t != nil {
				return t
			}
			fn := NonNull(c.resolveType(te.Args[0]))
			if fn.Kind != KFunc {
				if fn.Kind != KInvalid {
					c.errorf(te.Pos, "GODE_TYPE_001", "%s needs a function type, as %s<typeof f>, not %s", te.Name, te.Name, fn)
				}
				return Invalid
			}
			if te.Name == "ReturnType" {
				if fn.Func.Result == nil {
					// ReturnType<typeof f>, of f's result inferred from
					// its body, read before it is checked: now.
					if q := te.Args[0]; q.Kind == syntax.TypeQuery && len(q.Args) == 0 {
						c.declareEarly(q.Name)
						if fi := c.funcs[q.Name]; fi != nil && fi.Type == fn.Func {
							c.funcResult(fi)
						}
					}
					if fn.Func.Result == nil {
						c.errorf(te.Pos, "GODE_TYPE_001", "ReturnType of a function whose result is not known here; give the function a return type")
						return Invalid
					}
				}
				if fn.Func.Async && c.awaitedReturn {
					// Awaited<ReturnType<typeof f>>: what f resolves to.
					return fn.Func.Result
				}
				if fn.Func.Async {
					c.errorf(te.Pos, "GODE_TYPE_001", "ReturnType of an async function, a Promise, is not supported; write the type it resolves to")
					return Invalid
				}
				return fn.Func.Result
			}
			if len(fn.Func.Params) == 0 || len(fn.Func.Params) > MaxTuple {
				c.errorf(te.Pos, "GODE_TYPE_001", "Parameters of a function of %d parameters is not supported", len(fn.Func.Params))
				return Invalid
			}
			return TupleOf(fn.Func.Params...)
		}
		if te.Name == "ConstructorParameters" && len(te.Args) == 1 && c.named[te.Name] == nil {
			// ConstructorParameters<typeof C>: of a class of the program,
			// its constructor's, or those of the class it extends.
			if t := c.ctorParameters(te); t != nil {
				return t
			}
			c.errorf(te.Pos, "GODE_TYPE_001", "ConstructorParameters needs a class of the program with a constructor of 1 to %d parameters, as ConstructorParameters<typeof C>", MaxTuple)
			return Invalid
		}
		if (te.Name == "Pick" || te.Name == "Omit") && len(te.Args) == 2 && c.named[te.Name] == nil {
			// Pick<User, "id" | "name">: the object type with those
			// properties, or without them.
			x := NonNull(c.resolveType(te.Args[0]))
			keys := c.literalKeys(te.Args[1])
			var t *Type = Invalid
			if x.Kind == KStruct && x.Struct.Class != nil && keys != nil && te.Name == "Pick" {
				// Pick<PrismaClient, "$queryRaw" | "user"> of a class: of its
				// instances, which have its methods, as itself. Its members
				// may not be known yet; one it has not is an error where it
				// is read.
				return x
			}
			if x.Kind == KStruct && keys != nil {
				var fields []*Field
				for _, f := range x.Struct.Fields {
					if slices.Contains(keys, f.Name) == (te.Name == "Pick") {
						fields = append(fields, f)
					}
				}
				t = &Type{Kind: KStruct, Struct: &Struct{Fields: fields}}
			}
			if t.Kind != KStruct {
				c.errorf(te.Pos, "GODE_TYPE_001", "%s needs an object type and the names of its properties, as %s<User, \"id\" | \"name\">", te.Name, te.Name)
				return Invalid
			}
			return t
		}
		return c.namedTypeRef(te)
	case syntax.TypeMapped:
		if c.typeModule != "" {
			return c.mappedType(te)
		}
		// The program's, once the keys it maps are known, as { [K in
		// keyof T]: T[K]["key"] } of a generic type instantiated: an error
		// where it is used otherwise, as a generic type that is never
		// instantiated is never read.
		if t := c.mappedType(te); t.Kind == KStruct {
			return t
		}
		c.errorf(te.Pos, "GODE_SUBSET_001", "mapped types are not supported yet, but over keyof of an object type")
		return Invalid
	case syntax.TypeModule:
		c.errorf(te.Pos, "GODE_SUBSET_001", "typeof import(%q) is supported of a file of the program or of a workspace package", te.Name)
		return Invalid
	case syntax.TypeQuery:
		if c.typeModule == "" {
			return c.typeQuery(te)
		}
	case syntax.TypeConditional:
		if c.typeModule != "" && len(te.Args) == 1 && len(te.Members) == 2 {
			return c.conditionalType(te)
		}
		if c.typeModule == "" && len(te.Args) == 1 && len(te.Members) == 2 {
			// T extends ResultAsync<infer V, unknown> ? V : never, of a
			// type the program declares: as one of a declaration file.
			return c.conditionalType(programConditional(te))
		}
		if c.typeModule == "" {
			c.errorf(te.Pos, "GODE_SUBSET_001", "conditional types are not supported yet")
			return Invalid
		}
	case syntax.TypeIndex:
		if len(te.Args) == 1 {
			// Events[K], with K bound to a property's name.
			return c.indexType(te)
		}
		c.errorf(te.Pos, "GODE_TYPE_001", "indexed access types are not supported")
		return Invalid
	case syntax.TypeArray:
		return ArrayOf(c.resolveType(te.Elem))
	case syntax.TypeTuple:
		if len(te.Params) == 0 || len(te.Params) > MaxTuple {
			c.errorf(te.Pos, "GODE_TYPE_001", "tuples of 1 to %d elements are supported", MaxTuple)
			return Invalid
		}
		var members []*Type
		for _, p := range te.Params {
			t := c.resolveType(p.Type)
			if p.Optional {
				t = NullableOf(t)
			}
			members = append(members, t)
		}
		return TupleOf(members...)
	case syntax.TypeObject:
		if c.typeModule == "" && classShaped(te) {
			return c.classShape(te)
		}
		return &Type{Kind: KStruct, Struct: &Struct{Fields: c.fields(te), Incomplete: te.Incomplete}}
	case syntax.TypeCtor:
		return c.ctorType(te)
	case syntax.TypeIntersection:
		if c.typeModule != "" {
			break
		}
		if t := c.brandedType(te); t != nil {
			return t
		}
		if t, ok := c.ctorIntersection(te); ok {
			return t
		}
		if t := c.overloadIntersection(te); t != nil {
			return t
		}
		// A & { extra: T }: one object type with the properties of
		// each, the later declaring one again.
		var fields []*Field
		for _, m := range te.Members {
			t := c.resolveType(m)
			if t.Kind == KInvalid {
				return Invalid
			}
			if t.Kind == KNullable && t.Elem.Kind == KStruct {
				// (typeof session.user) & { role?: string }, of a User |
				// undefined: undefined & an object type is never, so it is
				// the User's.
				t = t.Elem
			}
			if t.Kind != KStruct || t.Struct.External || t.Struct.Class != nil {
				c.errorf(m.Pos, "GODE_TYPE_001", "intersections are only supported of object types, not %s", t)
				return Invalid
			}
			fields = mergeFields(fields, t.Struct.Fields)
		}
		return &Type{Kind: KStruct, Struct: &Struct{Fields: fields}}
	case syntax.TypeLiteral:
		switch {
		case te.Name == "true" || te.Name == "false":
			return Bool
		case len(te.Name) > 0 && te.Name[0] == '"':
			return String
		default:
			return NumLitOf(te.Name)
		}
	case syntax.TypeUnion:
		var rest []*Type
		var fn *Type
		nullable := false
		for _, m := range te.Members {
			if m.Kind == syntax.TypeName && (m.Name == "null" || m.Name == "undefined") {
				nullable = true
				continue
			}
			if m.Kind == syntax.TypeName && m.Name == "never" && len(m.Args) == 0 && c.typeArgs["never"] == nil {
				continue // T | never is T
			}
			if m.Kind == syntax.TypeFunc && fn == nil && c.typeModule != "" {
				fn = c.resolveType(m)
				continue
			}
			t := c.resolveType(m)
			if t == never || isNeverT(t) {
				continue // a member a conditional type drops, or never
			}
			if t.Kind == KVoid {
				// T | void: T, or undefined.
				nullable = true
				continue
			}
			if t.Kind == KNull || t.Kind == KNullable {
				// T | TNullish, resolved: null as written.
				nullable = true
				if t.Kind == KNull {
					continue
				}
				t = t.Elem
			}
			members := []*Type{t}
			if t.Kind == KOneOf {
				members = t.Members // a union inside a union
			}
			if t.Kind == KUnknown && len(t.Members) > 0 {
				// PropertyKey | Segment: a union of primitives inside.
				members = nil
				for _, m := range t.Members {
					if m.Kind == KNull {
						nullable = true
					} else {
						members = append(members, m)
					}
				}
			}
			for _, t := range members {
				if t.Kind == KFunc && fn == nil {
					fn = t
					continue
				}
				if !slices.ContainsFunc(rest, func(r *Type) bool { return Identical(r, t) }) {
					rest = append(rest, t)
				}
			}
		}
		if c.typeModule == "" && len(rest) > 1 && slices.ContainsFunc(rest, func(t *Type) bool { return t.Kind == KUnknown && len(t.Members) == 0 }) {
			// Result<T, Error> | T of T unknown: unknown, as TypeScript
			// reads it.
			return Unknown
		}
		if c.typeModule != "" && fn == nil && len(rest) > 1 && discriminatedStructs(rest) {
			// { ok: true; data: T } | { ok: false; error: E } in the
			// declarations of a package: a union of object types, as in
			// the program, which the program reads and narrows. Each use
			// of Result<T> with the same T is one type, as Go names its
			// members.
			key := (&Type{Kind: KOneOf, Members: rest}).String()
			if c.npmUnions == nil {
				c.npmUnions = map[string]*Type{}
			}
			t := c.npmUnions[key]
			if t == nil {
				t = c.newUnion(te.Pos, rest)
				c.npmUnions[key] = t
			}
			if nullable {
				return NullableOf(t)
			}
			return t
		}
		if c.typeModule != "" && (fn != nil && len(rest) > 0 || len(rest) > 1) {
			// Types of different kinds, in the declarations of a package:
			// a property set to a function or another value, or the
			// result of a callback, which returns one of them.
			if fn != nil {
				rest = append(rest, fn)
			}
			t := &Type{Kind: KOneOf, Members: rest}
			if nullable {
				return NullableOf(t)
			}
			return t
		}
		if fn == nil && len(rest) > 1 && c.typeModule == "" {
			if t := ctorUnion(rest); t != nil {
				// CommandClass | QueryClass: a class of either.
				if nullable {
					return NullableOf(t)
				}
				return t
			}
		}
		if fn != nil {
			rest = append(rest, fn)
		}
		if len(rest) > 1 {
			rest = coveredResults(rest)
		}
		if len(rest) == 0 {
			return Null
		}
		if len(rest) > 1 && fn != nil && !fn.Func.NPMCallback && c.typeModule == "" {
			// ((id: string) => string) | Record<string, string>: typeof
			// tells the function apart.
			if t := c.mixedUnion(te.Pos, rest); t != nil {
				if nullable {
					return NullableOf(t)
				}
				return t
			}
		}
		if len(rest) > 1 && fn == nil && c.objectUnion(rest) {
			t := c.newUnion(te.Pos, rest)
			if nullable {
				return NullableOf(t)
			}
			return t
		}
		if len(rest) > 1 && fn == nil {
			if t := resultEither(rest); t != nil {
				if nullable {
					return NullableOf(t)
				}
				return t
			}
			if t := primUnion(rest, nullable); t != nil {
				return t
			}
			// A union that holds itself is JSON's, or none (below).
			if selfRef := c.unionAlias != nil && c.unionAlias.decl.Type == te && c.unionAlias.selfRef; !selfRef {
				if t := c.mixedUnion(te.Pos, rest); t != nil {
					if nullable {
						return NullableOf(t)
					}
					return t
				}
			}
		}
		if len(rest) > 1 && fn == nil && c.unionAlias != nil && c.unionAlias.decl.Type == te && c.unionAlias.selfRef && jsonShaped(rest) {
			// type Json = string | number | Json[] | { [k: string]: Json }:
			// any JSON value, which the program narrows as an unknown.
			return Unknown
		}
		if len(rest) > 1 {
			c.errorf(te.Pos, "GODE_TYPE_001", "union types are only supported as T | null, unions of string, number and boolean, unions of literals of one type, or unions of object types told apart by a property, as { kind: \"a\" } | { kind: \"b\" }")
			return Invalid
		}
		if nullable && undefOnly(te) {
			return UndefOf(rest[0])
		}
		if nullable && nullOnly(te) {
			if t := NullableOf(rest[0]); t.Kind == KNullable && !t.Undef {
				cp := *t
				cp.Null = true
				return &cp
			}
		}
		if nullable {
			return NullableOf(rest[0])
		}
		return rest[0]
	case syntax.TypeFunc:
		if len(te.TypeParams) > 0 && c.typeModule == "" {
			return c.genericFuncType(te)
		}
		fn := &Func{}
		for _, p := range te.Params {
			pt := c.resolveType(p.Type)
			if p.Optional && !p.Rest {
				// (text: string, times?: number) => string: times may be
				// left out.
				pt = UndefOf(pt)
			}
			if p.Rest && pt.Kind == KTuple {
				// (...args: [string, number]) => R: (a: string, b: number) => R.
				for i, m := range pt.Members {
					fn.Params = append(fn.Params, m)
					fn.Names = append(fn.Names, fmt.Sprintf("%s%d", p.Name, i))
				}
				continue
			}
			fn.Params = append(fn.Params, pt)
			fn.Names = append(fn.Names, p.Name)
			fn.Rest = p.Rest
		}
		if r := maybePromise(te.Result, c.typeArgs); r != nil {
			// () => Promise<T>: an async function; so is () => Promise<T>
			// | void, which may also return without a promise.
			fn.Async = true
			fn.MaybeSync = te.Result.Kind == syntax.TypeUnion
			fn.Result = c.resolveType(r)
		} else {
			fn.Result = c.resolveType(te.Result)
		}
		if fn.Result.Kind == KStruct && fn.Result.Struct == nil {
			fn.Result = Invalid
		}
		fn.NilUndefined = nilUndefined(te.Result)
		fn.Guard = c.guard(fn.Names, te.Result)
		return &Type{Kind: KFunc, Func: fn}
	}
	return Invalid
}

func (c *Checker) namedTypeRef(te *syntax.TypeExpr) *Type {
	if c.typeModule == "" {
		if name, ok := c.zodRoot(te.Name); ok {
			return c.zodTypeRef(te, name)
		}
	}
	if t, ok := c.typeArgs[te.Name]; ok && len(te.Args) == 0 {
		return t
	}
	if t, ok := c.goTypeNames[te.Name]; ok && len(te.Args) == 0 && c.typeModule == "" {
		return t
	}
	if ei := c.enums[te.Name]; ei != nil && c.typeModule == "" && len(te.Args) == 0 {
		if ei.str {
			return String
		}
		return Number
	}
	if te.Name == "this" && c.typeModule == "" {
		// A method returning this: an instance of its class.
		if c.thisClass != nil {
			return c.thisClass.Type
		}
		c.errorf(te.Pos, "GODE_TYPE_001", "the type this is only supported in the methods of a class")
		return Invalid
	}
	if nt, ok := c.named[te.Name]; ok && c.typeModule == "" && nt.module == "" && !typeKeywords[te.Name] && len(nt.decl.TypeParams) == len(te.Args) {
		// interface Record { ... } of the program: its own, as a name
		// the program declares hides the standard library's.
		return c.namedRef(te.Name, te)
	}
	arity := func(n int) bool {
		if len(te.Args) != n {
			c.errorf(te.Pos, "GODE_TYPE_001", "%s needs %d type argument(s)", te.Name, n)
			return false
		}
		return true
	}
	switch te.Name {
	case "number":
		return Number
	case "string":
		return String
	case "boolean":
		return Bool
	case "symbol":
		return SymbolT
	case "bigint":
		return BigIntT
	case "void":
		return Void
	case "null", "undefined":
		return Null
	case "unknown", "object":
		// object: any value that is not a primitive, which gode holds
		// as it holds unknown.
		return Unknown
	case "NodeJS.Timeout", "NodeJS.Timer", "NodeJS.Immediate":
		// What setTimeout gives in Node: gode's timers give a number,
		// the id clearTimeout takes, of which unref() and the others
		// are read.
		return Number
	case "NodeJS.Signals":
		// The names of the signals, "SIGTERM" and the others.
		return String
	case "Error", "TypeError", "RangeError", "SyntaxError":
		// TypeError and the others are Errors, which gode holds as one.
		return ErrorT
	case "ErrorOptions":
		return c.errorOptionsType()
	case "Date":
		return DateT
	case "RegExp":
		return RegExpT
	case "Intl.NumberFormat":
		return c.numberFormatType()
	case "Intl.DateTimeFormat":
		return c.dateFormatType()
	case "Intl.DateTimeFormatPart":
		return c.dateFormatPartType()
	case "Intl.DateTimeFormatPartTypes":
		return DateTimeFormatPartTypes
	case "React.ReactNode", "ReactNode", "JSX.Element", "React.JSX.Element", "React.ReactElement", "ReactElement":
		return HTML
	case "React.HTMLAttributes", "HTMLAttributes":
		// The attributes of any HTML element, its type argument the
		// element's; <div {...props}> writes them.
		return c.htmlAttributesType()
	case "AllHTMLAttributes", "React.AllHTMLAttributes", "AnchorHTMLAttributes", "React.AnchorHTMLAttributes", "ButtonHTMLAttributes", "React.ButtonHTMLAttributes", "TdHTMLAttributes", "React.TdHTMLAttributes", "ThHTMLAttributes", "React.ThHTMLAttributes", "InputHTMLAttributes", "React.InputHTMLAttributes", "ImgHTMLAttributes", "React.ImgHTMLAttributes", "LabelHTMLAttributes", "React.LabelHTMLAttributes", "FormHTMLAttributes", "React.FormHTMLAttributes", "SelectHTMLAttributes", "React.SelectHTMLAttributes", "TextareaHTMLAttributes", "React.TextareaHTMLAttributes", "TableHTMLAttributes", "React.TableHTMLAttributes", "LiHTMLAttributes", "React.LiHTMLAttributes", "SVGProps", "React.SVGProps", "SVGAttributes", "React.SVGAttributes":
		// ButtonHTMLAttributes<HTMLButtonElement> and the others: the
		// attributes of elements, as gode reads them.
		return c.elementAttributesType()
	case "React.FC", "FC", "React.FunctionComponent", "FunctionComponent":
		// FC<Props>: a component, a function of its props that gives a
		// node; of no props, a component gode reads no type of.
		if len(te.Args) == 1 {
			return &Type{Kind: KFunc, Func: &Func{Params: []*Type{c.resolveType(te.Args[0])}, Names: []string{"props"}, Result: HTML}}
		}
		return Unknown
	case "React.Key", "Key":
		// A key: a string or a number.
		return primUnion([]*Type{String, Number}, false)
	case "React.DetailedHTMLProps", "DetailedHTMLProps":
		// DetailedHTMLProps<AnchorHTMLAttributes<E>, E>: the attributes.
		if len(te.Args) == 2 {
			return c.resolveType(te.Args[0])
		}
	case "React.ComponentProps", "ComponentProps", "React.ComponentPropsWithRef", "ComponentPropsWithRef", "React.ComponentPropsWithoutRef", "ComponentPropsWithoutRef":
		// ComponentProps<"button">: the element's attributes; of typeof
		// Card, the props Card takes.
		if len(te.Args) == 1 {
			if a := te.Args[0]; a.Kind == syntax.TypeLiteral && strings.HasPrefix(a.Name, `"`) {
				return c.elementAttributesType()
			}
			if t := c.resolveType(te.Args[0]); t.Kind == KFunc && len(t.Func.Params) == 1 {
				return t.Func.Params[0]
			}
			return Unknown
		}
	case "React.MouseEventHandler", "MouseEventHandler":
		// A handler of clicks, of an event gode reads no type of.
		return &Type{Kind: KFunc, Func: &Func{Params: []*Type{Unknown}, Names: []string{"event"}, Result: Void}}
	case "React.Ref", "Ref", "React.RefObject", "RefObject", "React.ComponentClass", "ComponentClass", "React.ForwardRefExoticComponent", "ForwardRefExoticComponent", "React.ExoticComponent", "ExoticComponent":
		// A ref, or a component of a class or of forwardRef: the
		// browser's, of no type gode reads.
		return Unknown
	case "React.ComponentType", "ComponentType", "React.ElementType", "ElementType":
		// A component given as a value (icon={Star}): the browser's, of
		// no type gode reads; <Icon /> of one renders it.
		return Unknown
	case "React.CSSProperties", "CSSProperties":
		// A style: its properties, strings and numbers, in their order.
		return CSSProperties
	case "RegExpMatchArray", "RegExpExecArray":
		return MatchArray
	case "never":
		// The result of a function that does not return, as notFound().
		return Void
	case "any":
		if c.anyArgs {
			// new (...args: any[]) => T: a class whatever it takes.
			return Unknown
		}
		c.errorf(te.Pos, "GODE_TYPE_001", "any is not supported; use a concrete type or unknown")
		return Invalid
	case "Array":
		if !arity(1) {
			return Invalid
		}
		return ArrayOf(c.resolveType(te.Args[0]))
	case "ClassDecorator":
		// A decorator of a class, as (target) => defineMetadata(target,
		// key, value): a function of the class that gives nothing (a
		// decorator that gives a class is not supported).
		if !arity(0) {
			return Invalid
		}
		target := &Type{Kind: KCtor, Func: &Func{Params: []*Type{ArrayOf(Unknown)}, Rest: true, Result: Unknown}, Abstract: true, Struct: &Struct{}}
		return &Type{Kind: KFunc, Func: &Func{Params: []*Type{target}, Result: Void}}
	case "TemplateStringsArray":
		// The strings of a tagged template, tag`a${x}b`: ["a", "b"].
		if !arity(0) {
			return Invalid
		}
		return ArrayOf(String)
	case "PropertyKey":
		// string | number | symbol: gode has no symbols.
		return primUnion([]*Type{String, Number}, false)
	case "NonNullable":
		if !arity(1) {
			return Invalid
		}
		return NonNull(c.resolveType(te.Args[0]))
	case "Generator", "IterableIterator", "Iterable", "Iterator", "IteratorObject":
		// What a generator returns, and what it takes: an iterator.
		if len(te.Args) < 1 || len(te.Args) > 3 {
			c.errorf(te.Pos, "GODE_TYPE_001", "%s needs the type of its values", te.Name)
			return Invalid
		}
		return IterOf(c.resolveType(te.Args[0]))
	case "Map", "ReadonlyMap":
		if !arity(2) {
			return Invalid
		}
		return c.mapType(te.Pos, c.resolveType(te.Args[0]), c.resolveType(te.Args[1]))
	case "Set", "ReadonlySet":
		if !arity(1) {
			return Invalid
		}
		return c.setType(te.Pos, c.resolveType(te.Args[0]))
	case "WeakSet":
		if !arity(1) {
			return Invalid
		}
		return c.weakSetType(te.Pos, c.resolveType(te.Args[0]))
	case "Record":
		if !arity(2) {
			return Invalid
		}
		if a := te.Args[0]; a.Kind == syntax.TypeName && a.Name == "never" && len(a.Args) == 0 && c.typeArgs["never"] == nil {
			// Record<never, never>: an object of no properties, {}.
			return &Type{Kind: KStruct, Struct: &Struct{}}
		}
		key := c.resolveType(te.Args[0])
		if key.Kind == KSymbol {
			// Record<symbol, M>, as a class read for the metadata
			// Object.defineProperty gave it under a symbol: the object
			// itself, read by symbol.
			return &Type{Kind: KRecord, Key: SymbolT, Elem: c.resolveType(te.Args[1])}
		}
		if key.Kind != KString && key.Kind != KUnknown {
			c.errorf(te.Pos, "GODE_TYPE_001", "Record keys must be string or symbol")
		}
		return RecordOf(c.resolveType(te.Args[1]))
	case "Promise", "PromiseLike":
		// A promise the program is given, as Next.js passes a page its
		// params, is already settled: Promise<T> is T, and await of it
		// the value.
		if !arity(1) {
			return Invalid
		}
		return c.resolveType(te.Args[0])
	case "Exclude", "Extract":
		// Exclude<"a" | "b" | "c", "c">: gode holds a union of literals as
		// the primitive it is of, and so the type that is left of it.
		if !arity(2) {
			return Invalid
		}
		from := c.resolveType(te.Args[0])
		pattern := c.resolveType(te.Args[1])
		switch from.Kind {
		case KString, KNumber, KBool, KInvalid:
			return from
		}
		if t, ok := c.extractMembers(te.Name == "Extract", from, pattern); ok {
			return t
		}
		if c.inTemplate > 0 {
			// Extract<TContext, { ok: true }> in a generic signature,
			// read to guide inference: its instances read it.
			return Unknown
		}
		c.errorf(te.Pos, "GODE_SUBSET_001", "%s is supported of unions of literals, as %s<\"a\" | \"b\", \"b\">, and of unions of objects by their literal properties, as %s<Result, { ok: true }>", te.Name, te.Name, te.Name)
		return Invalid
	case "Partial", "Required", "Readonly":
		if c.typeModule == "" {
			// Partial<Opts>: Opts with every property optional, Required
			// with none, Readonly as it is.
			if !arity(1) {
				return Invalid
			}
			t := c.resolveType(te.Args[0])
			if a := te.Args[0]; t.Kind == KStruct && t.Struct.Class != nil && a.Kind == syntax.TypeName && a.Name == "Pick" && len(a.Args) == 2 {
				// Partial<Pick<PrismaClient, "$queryRaw">> of a class: an
				// instance of it, whose methods a check reads (typeof
				// native?.$queryRaw === "function") before it is used.
				return t
			}
			if t.Kind != KStruct || te.Name == "Readonly" {
				if t.Kind != KInvalid && te.Name != "Readonly" && t.Kind != KRecord {
					// Partial<Record<K, V>> is the record: a key may be
					// missing from one already.
					c.errorf(te.Pos, "GODE_TYPE_001", "%s needs an object type, got %s", te.Name, t)
				}
				return t
			}
			fields := make([]*Field, len(t.Struct.Fields))
			for i, f := range t.Struct.Fields {
				g := *f
				g.Optional = te.Name == "Partial"
				fields[i] = &g
			}
			return &Type{Kind: KStruct, Struct: &Struct{Fields: fields}}
		}
	}
	if c.typeModule != "" {
		if key := npmTypeKey(c.typeModule, te.Name); c.named[key] != nil {
			return c.namedRef(key, te)
		}
	}
	if ci := c.classes[te.Name]; ci != nil && len(te.Args) == 0 {
		return ci.Type
	}
	if gc := c.genericClasses[te.Name]; gc != nil && c.typeModule == "" {
		args := make([]*Type, len(te.Args))
		for i, a := range te.Args {
			args[i] = c.resolveType(a)
		}
		if ci := c.classInstance(te.Pos, gc, args); ci != nil {
			return ci.Type
		}
		return Invalid
	}
	if nt, ok := c.named[te.Name]; ok {
		if len(te.Args) > 0 && len(nt.decl.TypeParams) == 0 {
			c.errorf(te.Pos, "GODE_TYPE_001", "generic types are not supported")
		}
		return c.namedRef(te.Name, te)
	}
	if t, ok := c.resultTypeRef(te); ok {
		return t
	}
	if t, ok := c.zodImported(te); ok {
		return t
	}
	if c.usedLib != nil {
		if t, ok := c.usedLib.TypeNamed(te.Name); ok {
			return t
		}
	}
	if te.Name == "Buffer" && len(te.Args) == 0 {
		return BufferT // Node's
	}
	if te.Name == "BufferEncoding" && len(te.Args) == 0 {
		return String // the name of one, checked where it is written out
	}
	if webOpaque[te.Name] && len(te.Args) == 0 {
		// request: Request, of a fetch handler's context: a value the
		// program keeps and passes, not one gode reads.
		return Unknown
	}
	c.errorf(te.Pos, "GODE_BIND_002", "unknown type %q", te.Name)
	return Invalid
}

// webOpaque are the types of the Web's fetch API, Request and Response,
// which a declaration may name for a value it only passes on.
var webOpaque = map[string]bool{"Request": true, "Response": true}

// ---- functions ----

func (c *Checker) declareFunc(fd *syntax.FuncDecl) {
	if prev := c.module.syms[fd.Name]; prev != nil {
		c.errorf(fd.Pos, "GODE_BIND_001", "duplicate symbol %q", fd.Name)
		return
	}
	if !fd.Async && fd.Body != nil && len(fd.Body.Stmts) == 1 {
		// function sleep(ms) { return new Promise((r) => setTimeout(r, ms)) },
		// or delay(ms, v) resolving to v after ms.
		if r, ok := fd.Body.Stmts[0].(*syntax.ReturnStmt); ok {
			if n, ok := r.Value.(*syntax.NewExpr); ok && n.Name == "Promise" && sleepMs(n) != nil {
				fd.Async = true
				fd.Body = sleepBody(n)
			}
		}
	}
	if len(fd.TypeParams) > 0 {
		c.declareGeneric(fd)
		return
	}
	fi := &FuncInfo{Decl: fd, Name: fd.Name, GoName: c.funcGoName(fd.Name), Declare: fd.Declare, Client: fd.Client, path: c.path}
	fi.Type = c.signature(fd.Pos, fd.Name, fd.Params, fd.Result, fd.Async, fd.Declare)
	if fd.Generator {
		switch {
		case fd.Async:
			c.errorf(fd.Pos, "GODE_SUBSET_001", "async generators are not supported yet")
		case fi.Type.Result == nil || fi.Type.Result.Kind != KIter:
			c.errorf(fd.Pos, "GODE_TYPE_001", "generator %q needs its type, as Generator<T>", fd.Name)
			fi.Type.Result = IterOf(Invalid)
		}
	}
	if fi.Client > 0 && len(fi.Type.Params) > 0 {
		fi.Type.Params[0] = c.clientProps(fd.Pos, fd.Name, fi.Type.Params[0])
	}
	c.params(fi, fd.Params)
	c.funcs[fd.Name] = fi
	c.Info.Funcs = append(c.Info.Funcs, fi)
	c.module.syms[fd.Name] = &Symbol{Name: fd.Name, GoName: fi.GoName, Kind: SymFunc, Type: &Type{Kind: KFunc, Func: fi.Type}, Const: true, Func: fi}
}

// params makes the symbols of fi's parameters. A parameter with a
// default value is two: the Go parameter, undefined when left out, and
// the name the body reads, set to the value or the default.
func (c *Checker) params(fi *FuncInfo, params []*syntax.Param) {
	for i, p := range params {
		sym := &Symbol{Name: p.Name, GoName: goLocal(p.Name), Kind: SymParam, Type: fi.Type.Params[i], Rest: p.Rest}
		fi.Params = append(fi.Params, sym)
		if p.Default != nil {
			sym.GoName += "_"
			local := &Symbol{Name: p.Name, GoName: goLocal(p.Name), Kind: SymParam, Type: NonNull(sym.Type)}
			fi.Defaults = append(fi.Defaults, &ParamDefault{Param: sym, Local: local, Value: p.Default})
		}
	}
}

func (c *Checker) signature(pos syntax.Pos, name string, params []*syntax.Param, result *syntax.TypeExpr, async, declare bool) *Func {
	fn := &Func{Async: async}
	for i, p := range params {
		var t *Type
		switch {
		case p.Rest && !declare:
			if i != len(params)-1 {
				c.errorf(p.Pos, "GODE_TYPE_002", "a rest parameter must be the last one")
			}
			fn.Rest = true
			if p.Type == nil {
				c.errorf(p.Pos, "GODE_TYPE_001", "parameter %q needs a type annotation", p.Name)
				t = Invalid
			} else if t = c.resolveType(p.Type); t.Kind != KArray && t.Kind != KInvalid {
				c.errorf(p.Type.Pos, "GODE_SUBSET_001", "a rest parameter must be an array, T[], got %s", t)
				t = Invalid
			}
		case p.Type != nil:
			t = c.resolveType(p.Type)
		case p.Default != nil && !declare:
			// x = 1: the type of the value
			if t = c.literalType(p.Default); t == nil {
				c.errorf(p.Pos, "GODE_TYPE_001", "parameter %q needs a type annotation", p.Name)
				t = Invalid
			}
		default:
			c.errorf(p.Pos, "GODE_TYPE_001", "parameter %q needs a type annotation", p.Name)
			t = Invalid
		}
		if p.Default != nil && t.Kind == KNullable {
			c.errorf(p.Pos, "GODE_SUBSET_001", "a default value for parameter %q, which may be null, is not supported", p.Name)
		}
		if p.Optional || p.Default != nil {
			t = UndefOf(t)
		}
		fn.Params = append(fn.Params, t)
		fn.Names = append(fn.Names, p.Name)
	}
	switch {
	case result == nil && declare:
		c.errorf(pos, "GODE_TYPE_001", "function %q needs a return type annotation", name)
		fn.Result = Invalid
	case result == nil:
		// Inferred from the return statements when the body is checked.
		fn.Result = nil
	case result.Kind == syntax.TypeName && result.Name == "Promise":
		// declare function f(): Promise<T> describes an async function,
		// and so does a function that returns a Promise without being
		// async: it returns a promise it got, of p.then(f), of
		// Promise.reject(e).
		fn.Async = true
		if len(result.Args) != 1 {
			c.errorf(result.Pos, "GODE_TYPE_001", "Promise needs 1 type argument")
			fn.Result = Invalid
		} else {
			fn.Result = c.resolveType(result.Args[0])
		}
	case result.Kind == syntax.TypeName && result.Name == "ReturnType" && len(result.Args) == 1 && c.asyncFuncType(result.Args[0]):
		// override async consume(...): ReturnType<RateLimiter["consume"]>,
		// a Promise of what the method resolves to: async, of that.
		fn.Async = true
		saved := c.awaitedReturn
		c.awaitedReturn = true
		fn.Result = c.resolveType(result)
		c.awaitedReturn = saved
	default:
		if async {
			c.errorf(result.Pos, "GODE_TYPE_002", "async function %q must return Promise<T>", name)
		}
		fn.Result = c.resolveType(result)
		fn.Guard = c.guard(fn.Names, result)
	}
	return fn
}

// asyncFuncType reports whether te is the type of an async function, as
// typeof f or C["method"] of an async f or method.
func (c *Checker) asyncFuncType(te *syntax.TypeExpr) bool {
	mark := len(c.diags)
	t := c.resolveType(te)
	c.diags = c.diags[:mark]
	return t.Kind == KFunc && t.Func.Async
}

// guard reads the result x is T of a type guard with the given
// parameters.
func (c *Checker) guard(names []string, te *syntax.TypeExpr) *Guard {
	if te == nil || te.Kind != syntax.TypePredicate {
		return nil
	}
	i := slices.Index(names, te.Name)
	if i < 0 {
		c.errorf(te.Pos, "GODE_TYPE_001", "%q is not a parameter", te.Name)
		return nil
	}
	return &Guard{Param: i, Type: c.resolveType(te.Elem)}
}

// ensureBody checks a function body once. A call to a function whose
// return type is inferred checks the callee first.
func (c *Checker) ensureBody(fi *FuncInfo) {
	if fi.checked || fi.Decl.Body == nil {
		return
	}
	if fi.checking {
		if fi.Type.Result == nil {
			c.errorf(fi.Decl.Pos, "GODE_TYPE_001", "recursive function %q needs a return type annotation", fi.Name)
			fi.Type.Result = Invalid
		}
		return
	}
	fi.checking = true
	savedScope, savedFn, savedPath, savedArgs := c.scope, c.fn, c.path, c.typeArgs
	c.path, c.typeArgs = fi.path, fi.TypeArgs
	if c.varsPhase {
		// A function read by a module variable is checked before the
		// variables of other files it reads are: they come first.
		c.scope, c.fn = c.module, nil
		for _, p := range fi.Decl.Params {
			if p.Default != nil {
				// fallbackMessage = DEFAULT_MESSAGE: its default reads
				// them too.
				c.varsFirst(p.Default, c.varsBusy, true)
			}
		}
		c.varsFirst(fi.Decl.Body, c.varsBusy, true, fi.Decl.Params...)
	}
	c.funcBody(fi)
	c.scope, c.fn, c.path, c.typeArgs = savedScope, savedFn, savedPath, savedArgs
	fi.checking = false
	fi.checked = true
}

// FuncResult returns a function's result type, inferring it if needed.
func (c *Checker) funcResult(fi *FuncInfo) *Type {
	c.ensureBody(fi)
	if fi.Type.Result == nil {
		fi.Type.Result = Invalid
	}
	return fi.Type.Result
}

func (c *Checker) funcBody(fi *FuncInfo) {
	c.scope = &scope{parent: c.module, syms: map[string]*Symbol{}, fn: true}
	if fi.This != nil {
		c.scope.syms["this"] = fi.This
	}
	if fi.Super != nil {
		c.scope.syms["super"] = fi.Super
	}
	c.fn = &funcCtx{result: fi.Type.Result, async: fi.Type.Async, canThrow: true, info: fi}
	if fi.Decl.Generator && fi.Type.Result != nil && fi.Type.Result.Kind == KIter {
		// Its body returns nothing; it yields.
		c.fn.result, c.fn.yields = Void, fi.Type.Result.Elem
	}
	for _, p := range fi.Params {
		c.scope.syms[p.Name] = p
		for _, d := range fi.Defaults {
			if d.Param == p {
				// The default sees the parameters before it.
				c.want(d.Value, c.expr(d.Value, d.Local.Type), d.Local.Type)
				c.scope.syms[p.Name] = d.Local
			}
		}
	}
	c.block(fi.Decl.Body, false)
	c.checkAliases(fi.Decl.Body)
	c.settleEmptyReturns()
	if fi.Type.Result == nil {
		if onlyNull(c.fn.inferred) && fi.Name != "" && unicode.IsUpper(rune(fi.Name[0])) {
			// A component that renders nothing, as a parallel route's
			// default.tsx: return null is a React node.
			fi.Type.Result = HTML
		} else {
			fi.Type.Result = c.inferResult(fi.Decl.Pos, c.fn.inferred)
		}
	}
	if fi.Type.Result.Kind != KVoid && fi.Type.Result.Kind != KInvalid && !fi.Decl.Generator && !alwaysExits(fi.Decl.Body.Stmts) {
		c.errorf(fi.Decl.Pos, "GODE_TYPE_002", "function %q must return a %s on every path", fi.Name, fi.Type.Result)
	}
}

// settleEmptyReturns types the return [] of the function being checked,
// whose result is inferred, as the array the other returns give, or as
// [] alone (an error) when none does.
func (c *Checker) settleEmptyReturns() {
	fn := c.fn
	if len(fn.emptyReturns) == 0 {
		return
	}
	var arr *Type
	for _, r := range fn.inferred {
		if r.Kind == KArray && r.Elem != nil && r.Elem.Kind != KInvalid {
			arr = r
			break
		}
	}
	for _, lit := range fn.emptyReturns {
		if arr != nil {
			c.want(lit, c.expr(lit, arr), arr)
			continue
		}
		fn.inferred = append(fn.inferred, c.expr(lit, nil))
	}
	fn.emptyReturns = nil
}

// maybePromise is T of a function's result Promise<T>, of Promise<T> |
// void (Promise<void> | void of a publisher that may finish at once), or
// of T | Promise<T> of a type parameter T bound in typeArgs; nil for
// another.
func maybePromise(r *syntax.TypeExpr, typeArgs map[string]*Type) *syntax.TypeExpr {
	if r == nil {
		return nil
	}
	if r.Kind == syntax.TypeName && r.Name == "Promise" && len(r.Args) == 1 {
		return r.Args[0]
	}
	if r.Kind != syntax.TypeUnion {
		return nil
	}
	var inner *syntax.TypeExpr
	var others []*syntax.TypeExpr
	for _, m := range r.Members {
		switch {
		case m.Kind == syntax.TypeName && m.Name == "Promise" && len(m.Args) == 1 && inner == nil:
			inner = m.Args[0]
		default:
			others = append(others, m)
		}
	}
	if inner == nil || len(others) == 0 {
		return nil
	}
	voidInner := inner.Kind == syntax.TypeName && (inner.Name == "void" || inner.Name == "undefined") && len(inner.Args) == 0
	for _, m := range others {
		switch {
		case voidInner && m.Kind == syntax.TypeName && (m.Name == "void" || m.Name == "undefined") && len(m.Args) == 0:
		case sameTypeName(m, inner) && len(inner.Args) == 0 && typeArgs[inner.Name] != nil:
			// T | Promise<T> of a type parameter T, as a generic
			// function's callback that may or may not wait. Of another
			// type it is the T, which instanceof Promise tells apart.
		default:
			return nil
		}
	}
	return inner
}

// sameTypeName reports whether a and b are the same named type, as T and
// T, or Row<string> and Row<string>.
func sameTypeName(a, b *syntax.TypeExpr) bool {
	if a == nil || b == nil || a.Kind != syntax.TypeName || b.Kind != syntax.TypeName || a.Name != b.Name || len(a.Args) != len(b.Args) {
		return false
	}
	for i := range a.Args {
		if !sameTypeName(a.Args[i], b.Args[i]) {
			return false
		}
	}
	return true
}

func onlyNull(returns []*Type) bool {
	for _, r := range returns {
		if r.Kind != KNull {
			return false
		}
	}
	return len(returns) > 0
}

// inferResult unifies the types of a function's return statements.
func (c *Checker) inferResult(pos syntax.Pos, returns []*Type) *Type {
	result := Void
	for _, r := range returns {
		switch {
		case r.Kind == KVoid || r.Kind == KInvalid:
		case result.Kind == KVoid:
			result = r
		case Identical(r, result):
		case r.Kind == KNull:
			result = NullableOf(result)
		case result.Kind == KNull:
			result = NullableOf(r)
		case Assignable(r, result):
		case Assignable(result, r):
			result = r
		default:
			c.errorf(pos, "GODE_TYPE_002", "returns of different types (%s and %s); add a return type annotation", result, r)
			return Invalid
		}
	}
	if result.Kind == KNull {
		c.errorf(pos, "GODE_TYPE_001", "cannot infer a return type from null; add a return type annotation")
		return Invalid
	}
	for _, r := range returns {
		if r.Kind == KVoid && result.Kind != KVoid {
			c.errorf(pos, "GODE_TYPE_002", "some returns have no value; add a return type annotation")
			return Invalid
		}
	}
	return result
}

// joinState adds what a callee reads and writes to what *writes and *reads
// say, and reports whether they changed.
func joinState(writes, reads *bool, calleeWrites, calleeReads bool) bool {
	changed := calleeWrites && !*writes || calleeReads && !*reads
	*writes = *writes || calleeWrites
	*reads = *reads || calleeReads
	return changed
}

// propagate computes which functions throw and touch module state, through
// the call graph.
func (c *Checker) propagate() {
	for {
		for _, fi := range c.Info.Funcs {
			// A client component renders in JavaScript, which may throw.
			fi.Type.Throws = fi.throwsDirectly && !fi.Declare || fi.Client > 0
		}
		for changed := true; changed; {
			changed = false
			for _, fi := range c.Info.Funcs {
				for _, callee := range fi.throwCalls {
					if callee.Type.Throws && !fi.Type.Throws {
						fi.Type.Throws = true
						changed = true
					}
				}
				for _, callee := range fi.calls {
					changed = joinState(&fi.UsesModuleState, &fi.ReadsState, callee.UsesModuleState, callee.ReadsState) || changed
				}
			}
			values := c.valueCallee
			for _, arrow := range c.Info.Arrows {
				for _, callee := range arrow.calls {
					changed = joinState(&arrow.UsesModuleState, &arrow.ReadsState, callee.UsesModuleState, callee.ReadsState) || changed
				}
				// An inline callback runs within the function around it; an
				// arrow kept as a value, when a function value is called.
				switch {
				case arrow.inArrow != nil:
					changed = joinState(&arrow.inArrow.UsesModuleState, &arrow.inArrow.ReadsState, arrow.UsesModuleState, arrow.ReadsState) || changed
				case arrow.inFunc != nil:
					changed = joinState(&arrow.inFunc.UsesModuleState, &arrow.inFunc.ReadsState, arrow.UsesModuleState, arrow.ReadsState) || changed
				}
				if arrow.Value {
					changed = joinState(&values.UsesModuleState, &values.ReadsState, arrow.UsesModuleState, arrow.ReadsState) || changed
				}
			}
			for fi := range c.funcValues {
				changed = joinState(&values.UsesModuleState, &values.ReadsState, fi.UsesModuleState, fi.ReadsState) || changed
			}
		}
		valuesThrow := false
		for _, arrow := range c.Info.Arrows {
			for _, callee := range arrow.throwCalls {
				if callee.Type.Throws {
					switch {
					case arrow.Inline, arrow.Value:
						arrow.Panics = true
					default:
						arrow.Type.Throws = true
					}
				}
			}
			valuesThrow = valuesThrow || arrow.Value && arrow.Panics
		}
		// A function of the program taken as a value ({ parse }) that
		// throws is one.
		for fi := range c.funcValues {
			valuesThrow = valuesThrow || fi.Type.Throws && !fi.Type.Async
		}
		// A method that throws, of a class used as an interface it
		// implements (a repository as its port), is a function value.
		for _, ci := range c.classes {
			for _, st := range ci.Interfaces {
				for _, m := range ci.ImplMembers(st) {
					valuesThrow = valuesThrow || m.Method != nil && m.Method.Type.Throws && !m.Method.Type.Async
				}
			}
		}
		// A function value that throws makes every call of one throw,
		// which may make more of them throw.
		if valuesThrow == c.valueCallee.Type.Throws {
			break
		}
		c.valueCallee.Type.Throws = valuesThrow
	}
	c.Info.ValuesThrow = c.valueCallee.Type.Throws
	seen := map[callbackCall]bool{}
	for _, call := range c.callbackCalls {
		if (call.fn.Type.Throws || call.fn.Type.Async) && !seen[call] {
			seen[call] = true
			saved := c.path
			c.path = call.path
			c.errorf(call.pos, "GODE_SUBSET_001", "%s can raise an error, which a callback cannot pass on; use a for...of loop", call.fn.Name)
			c.path = saved
		}
	}
}

// ---- module variables ----

func (c *Checker) moduleVar(v *syntax.VarStmt) {
	if v.Names != nil {
		c.errorf(v.Pos, "GODE_SUBSET_001", "destructuring is not supported at the top level")
		return
	}
	if prev := c.module.syms[v.Name]; prev != nil {
		c.errorf(v.Pos, "GODE_BIND_001", "duplicate symbol %q", v.Name)
		return
	}
	if c.usedLib != nil {
		if sym := c.libModuleVar(v); sym != nil {
			c.module.syms[v.Name] = sym
			return
		}
	}
	var early *Symbol
	if v.Type != nil && isZodLazy(v.Value) {
		// const json: z.ZodType<Json> = z.lazy(() => z.array(json)): the
		// schema, named in its own function, is there for it.
		early = &Symbol{Name: v.Name, GoName: goModuleVar(v.Name), Kind: SymModuleVar, Type: c.resolveType(v.Type), Const: v.Const}
		c.module.syms[v.Name] = early
	}
	var typ *Type
	selfRef := false
	if early == nil && v.Type != nil && v.Const && v.Value != nil && namedInFunc(v.Value, v.Name) {
		// const providers: Registration[] = [{ useFactory: () => run(h,
		// { providers }) }]: a value whose functions name it, there for
		// them as its type tells.
		selfRef = true
		early = &Symbol{Name: v.Name, GoName: goModuleVar(v.Name), Kind: SymModuleVar, Type: c.resolveType(v.Type), Const: true}
		c.module.syms[v.Name] = early
		typ = c.varType(v)
	} else if shape := c.selfMethodsShape(v); early == nil && shape != nil {
		selfRef = true
		// const Rules = { key(s: S): string {...}, closing(...): T[] {
		// ... Rules.key(s) ... } }: an object of functions that call each
		// other through its name, there for them as their types tell.
		early = &Symbol{Name: v.Name, GoName: goModuleVar(v.Name), Kind: SymModuleVar, Type: shape, Const: true}
		c.module.syms[v.Name] = early
		got := c.expr(v.Value, shape)
		c.assign(v.Value.ExprPos(), got, shape)
		typ = shape
	} else if typ == nil {
		typ = c.varType(v)
	}
	mutable := !v.Const || typ.Kind == KArray || typ.Kind == KRecord || typ.Kind == KMap || typ.Kind == KSet || (typ.Kind == KStruct && !typ.Struct.External)
	if v.Const && typ.Kind == KStruct && typ.Struct.Class != nil && c.immutableInstance(typ.Struct.Class, v.Name) {
		// const db = new Database(path): an object whose fields never
		// change after its constructor, which requests share safely.
		mutable = false
	}
	if v.Const && typ.Kind == KStruct && typ.Struct.Class == nil && !typ.Struct.External && c.readOnlyVars[v.Name] && c.unwrittenFields(typ.Struct) {
		// export const metadata = { title: { template: "%s · App" } },
		// only serialized.
		mutable = false
	}
	if v.Const && (typ.Kind == KArray || typ.Kind == KRecord) && goBasic0(typ.Elem) && c.readOnlyVars[v.Name] {
		// const PRIORITIES = ["alta", ...] or const LABELS: Record<string,
		// string> = { ... }, only read: shared safely.
		mutable = false
	}
	if v.Const && typ.Kind == KArray && c.readOnlyVars[v.Name] && c.unwrittenValue(typ.Elem) {
		// const FILTERS = [{ key: "all", label: "Todas" }, ...], only
		// read, and no object's key or label is ever assigned.
		mutable = false
	}
	sym := &Symbol{Name: v.Name, GoName: goModuleVar(v.Name), Kind: SymModuleVar, Type: typ, Const: v.Const, Mutable: mutable}
	if early != nil {
		*early = *sym
		sym = early
	}
	c.module.syms[v.Name] = sym
	c.Info.Defs[v] = []*Symbol{sym}
	c.Info.ModuleVars = append(c.Info.ModuleVars, &ModuleVar{Stmt: v, Sym: sym, SelfRef: selfRef})
}

// namedInFunc reports whether a function within e names name.
func namedInFunc(e syntax.Expr, name string) bool {
	found := false
	syntax.Walk(e, func(n any) bool {
		if a, ok := n.(*syntax.ArrowFunc); ok {
			syntax.Walk(a, func(m any) bool {
				if id, ok := m.(*syntax.Ident); ok && id.Name == name {
					found = true
				}
				return !found
			})
			return false
		}
		return !found
	})
	return found
}

// selfMethodsShape is, of a const object literal of no type whose
// properties are all methods of parameter and result types written, one of
// which names the const, the object type those methods make; nil for
// others.
func (c *Checker) selfMethodsShape(v *syntax.VarStmt) *Type {
	if v.Type != nil || !v.Const || v.Value == nil {
		return nil
	}
	lit, ok := v.Value.(*syntax.ObjectLit)
	if !ok || len(lit.Props) == 0 {
		return nil
	}
	var fields []*Field
	for _, p := range lit.Props {
		a, ok := p.Value.(*syntax.ArrowFunc)
		if !ok || p.Spread || p.KeyExpr != nil || p.Getter || p.Key == "" || a.Result == nil || len(a.TypeParams) > 0 || a.Ref != nil {
			return nil
		}
		fn := &Func{Async: a.Async}
		r := a.Result
		if a.Async {
			if r.Kind != syntax.TypeName || r.Name != "Promise" || len(r.Args) != 1 {
				return nil
			}
			r = r.Args[0]
		}
		for _, prm := range a.Params {
			if prm.Type == nil || prm.Default != nil {
				return nil
			}
			pt := c.resolveType(prm.Type)
			if prm.Optional {
				pt = UndefOf(pt)
			}
			fn.Params = append(fn.Params, pt)
			fn.Names = append(fn.Names, prm.Name)
			fn.Rest = prm.Rest
		}
		fn.Result = c.resolveType(r)
		if fn.Result.Kind == KInvalid || slices.ContainsFunc(fn.Params, func(t *Type) bool { return t.Kind == KInvalid }) {
			return nil
		}
		fields = append(fields, &Field{Name: p.Key, GoName: names.Exported(p.Key), Readonly: true, Type: &Type{Kind: KFunc, Func: fn}})
	}
	self := false
	syntax.Walk(lit, func(n any) bool {
		if id, ok := n.(*syntax.Ident); ok && id.Name == v.Name {
			self = true
		}
		return !self
	})
	if !self {
		return nil
	}
	return &Type{Kind: KStruct, Struct: &Struct{Fields: fields}}
}

// libModuleVar lets the library claim `const app = gopress()`.
func (c *Checker) libModuleVar(v *syntax.VarStmt) *Symbol {
	call, ok := v.Value.(*syntax.CallExpr)
	if !ok || !c.isLibCall(call) {
		return nil
	}
	t := c.expr(call, nil)
	if t.Kind != KLib {
		c.errorf(v.Pos, "GODE_SUBSET_001", "unsupported library value")
	}
	sym := &Symbol{Name: v.Name, GoName: goLocal(v.Name), Kind: SymLib, Type: t, Const: true}
	c.Info.Defs[v] = []*Symbol{sym}
	return sym
}

// isLibCall reports whether call is lib() or lib.method() on a library
// binding, such as gopress() or gopress.Router().
func (c *Checker) isLibCall(call *syntax.CallExpr) bool {
	fn := call.Fn
	for {
		switch f := fn.(type) {
		case *syntax.Ident:
			sym := c.scope.lookup(f.Name)
			// A zod schema, a Result and a UUID are variables of the
			// program.
			return sym != nil && sym.Kind == SymLib && sym.Type.Lib != LibZod &&
				!strings.HasPrefix(sym.Type.Lib, libResultFn+".") && !strings.HasPrefix(sym.Type.Lib, libNodeCrypto+".") &&
				!strings.HasPrefix(sym.Type.Lib, libUUID+".")
		case *syntax.MemberExpr:
			fn = f.X
		case *syntax.CallExpr:
			fn = f.Fn
		default:
			return false
		}
	}
}

func (c *Checker) varType(v *syntax.VarStmt) *Type {
	if v.Type != nil {
		t := c.resolveType(v.Type)
		if v.Value == nil {
			if v.Const {
				c.errorf(v.Pos, "GODE_PARSE_001", "const %q needs a value", v.Name)
			}
			return t
		}
		got := c.expr(v.Value, t)
		c.assign(v.Value.ExprPos(), got, t)
		return t
	}
	if v.Value == nil {
		c.errorf(v.Pos, "GODE_TYPE_001", "%q needs a type annotation or a value", v.Name)
		return Invalid
	}
	t := c.expr(v.Value, nil)
	checked := c.nullChecked[v.Name] || c.truthChecked[v.Name] && !isPrimitive(t) && t.Kind != KUnknown
	if _, ix := v.Value.(*syntax.IndexExpr); ix && checked && t.Kind != KNullable && t.Kind != KInvalid && (IsRecordLookup(c.Info, v.Value) || IsArrayLookup(c.Info, v.Value)) {
		// const v = rec[k]; if (v === undefined) ...: v may be undefined.
		t = UndefOf(t)
		c.Info.Lookups[v.Value] = true
		c.Info.Types[v.Value] = t
	}
	switch t.Kind {
	case KNull:
		c.errorf(v.Pos, "GODE_TYPE_001", "cannot infer the type of %q from null; add a type annotation such as T | null", v.Name)
		return Invalid
	case KVoid:
		c.errorf(v.Pos, "GODE_TYPE_002", "%q gets the result of a function that returns nothing", v.Name)
		return Invalid
	}
	return t
}

func (c *Checker) assign(pos syntax.Pos, src, dst *Type) {
	if !Identical(src, dst) {
		c.erasePorted(pos, src, dst)
	}
	if !Assignable(src, dst) && !(src.Kind != KNullable && AdaptsTo(src, NonNull(dst))) {
		c.errorf(pos, "GODE_TYPE_002", "type %s is not assignable to %s", src, dst)
	}
}

// erasePorted makes the erased instances of the generic methods of an
// instance of a class, or of the one a Result holds, that a port's value
// of it calls (eraseMethods).
func (c *Checker) erasePorted(pos syntax.Pos, t, dst *Type) {
	port := func(d *Type) bool {
		d = NonNull(d)
		return d.Kind == KStruct && d.Struct.Class == nil && !d.Struct.External
	}
	switch {
	case classOf(t) != nil && port(dst):
		c.eraseMethods(pos, t)
	case IsResultLike(t) && IsResultLike(dst) && len(t.Members) > 0 && len(dst.Members) > 0 && classOf(t.Members[0]) != nil && port(dst.Members[0]):
		c.eraseMethods(pos, t.Members[0])
	}
}

// ---- statements ----

func (c *Checker) block(b *syntax.Block, newScope bool) {
	if b == nil {
		return
	}
	if newScope {
		c.push()
		defer c.pop()
	}
	own := c.scope
	for _, stmt := range b.Stmts {
		if v, ok := stmt.(*syntax.VarStmt); ok {
			if own.later == nil {
				own.later = map[string]bool{}
			}
			for _, name := range declNames(v) {
				own.later[name] = true
			}
			if v.Names == nil && v.Type == nil && isEmptyArray(v.Value) && pushedAfter(b.Stmts, v) {
				// const acc = [] that acc.push(x) fills: of x's type.
				if c.growing == nil {
					c.growing = map[*syntax.VarStmt]bool{}
				}
				c.growing[v] = true
			}
			if v.Names == nil && v.Type == nil && v.Value != nil && awaitedAfter(b.Stmts, v) {
				// const p = f(), awaited later: a promise the block holds.
				if c.heldVars == nil {
					c.heldVars = map[*syntax.VarStmt]bool{}
				}
				c.heldVars[v] = true
			}
			if a, ok := v.Value.(*syntax.ArrowFunc); ok && v.Const && v.Names == nil && v.Type == nil && syntaxTyped(a) {
				if own.arrows == nil {
					own.arrows = map[string]*syntax.VarStmt{}
				}
				own.arrows[v.Name] = v
			}
		}
	}
	for i := 0; i < len(b.Stmts); i++ {
		stmt := b.Stmts[i]
		c.stmt(stmt)
		if v, ok := stmt.(*syntax.VarStmt); ok {
			for _, name := range declNames(v) {
				delete(own.later, name)
			}
		}
		// `if (x === null) return ...` narrows x for the rest of the block,
		// as break and continue do.
		if ifs, ok := stmt.(*syntax.IfStmt); ok && ifs.Else == nil && leaves(ifs.Then.Stmts) {
			if narrowed := c.narrowing(ifs.Cond, false); len(narrowed) > 0 {
				c.push()
				defer c.pop()
				for _, sym := range narrowed {
					c.scope.syms[sym.Name] = sym
				}
			}
		}
		assignNarrowed := c.assignNarrowing(stmt)
		// A narrowed name or path that the statement assigns may be null
		// again, and so may the paths through it.
		for _, name := range assignedNames(stmt) {
			for _, sym := range c.narrowedUnder(name) {
				c.push()
				defer c.pop()
				c.scope.syms[sym.Name] = sym.NarrowedFrom
			}
		}
		if len(assignNarrowed) > 0 {
			c.push()
			defer c.pop()
			for _, sym := range assignNarrowed {
				c.scope.syms[sym.Name] = sym
			}
		}
	}
}

// assignNarrowing is what an assignment narrows after it: x = v, v not
// null, narrows x, and if (!x) x = v narrows x when the condition being
// false narrows it and the branch ends assigning it so.
func (c *Checker) assignNarrowing(stmt syntax.Stmt) []*Symbol {
	if a, ok := stmt.(*syntax.AssignStmt); ok && nonNullAssign(c, a) {
		switch t := a.Target.(type) {
		case *syntax.Ident:
			if sym := c.scope.lookup(t.Name); sym != nil && sym.NarrowedFrom != nil {
				// Still narrowed, once the assignment has made it null
				// again.
				return []*Symbol{sym}
			}
			return c.narrowIdent(t)
		case *syntax.MemberExpr:
			info := c.Info.Members[t]
			key := PathKey(t)
			if info == nil || info.Field == nil || key == "" {
				return nil
			}
			ft := info.Field.Type
			if info.Field.Optional && ft.Kind != KNullable {
				ft = NullableOf(ft)
			}
			if ft.Kind != KNullable {
				return nil
			}
			return []*Symbol{{Name: key, Kind: SymLocal, Type: ft.Elem, NarrowedFrom: &Symbol{Name: key, Kind: SymLocal, Type: ft}}}
		}
		return nil
	}
	ifs, ok := stmt.(*syntax.IfStmt)
	if !ok || ifs.Else != nil {
		return nil
	}
	var out []*Symbol
	for _, sym := range c.narrowing(ifs.Cond, false) {
		if setsNonNull(c, ifs.Then.Stmts, sym.Name) {
			out = append(out, sym)
		}
	}
	return out
}

// setsNonNull tells whether stmts assign key a value that is not null,
// and nothing after that assigns it again.
func setsNonNull(c *Checker, stmts []syntax.Stmt, key string) bool {
	for i := len(stmts) - 1; i >= 0; i-- {
		if a, ok := stmts[i].(*syntax.AssignStmt); ok && PathKey(a.Target) == key {
			return nonNullAssign(c, a)
		}
		for _, name := range assignedNames(stmts[i]) {
			if name == key || strings.HasPrefix(key, name+".") {
				return false
			}
		}
	}
	return false
}

// assignedNames lists the names and paths s assigns, anywhere in it.
func assignedNames(s syntax.Stmt) []string {
	var names []string
	syntax.Walk(s, func(n any) bool {
		if a, ok := n.(*syntax.AssignStmt); ok {
			if k := PathKey(a.Target); k != "" {
				names = append(names, k)
			}
		}
		return true
	})
	return names
}

// narrowedUnder lists the narrowed views of key and of the paths
// through it in scope.
func (c *Checker) narrowedUnder(key string) []*Symbol {
	var out []*Symbol
	seen := map[string]bool{}
	for s := c.scope; s != nil; s = s.parent {
		for name, sym := range s.syms {
			if seen[name] {
				continue
			}
			seen[name] = true
			if sym.NarrowedFrom != nil && (name == key || strings.HasPrefix(name, key+".")) {
				out = append(out, sym)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// declNames lists the names a variable statement declares.
func declNames(v *syntax.VarStmt) []string {
	if v.Names == nil {
		return []string{v.Name}
	}
	var names []string
	for _, n := range v.Names {
		if n != "" {
			names = append(names, n)
		}
	}
	return names
}

func (c *Checker) push() { c.scope = &scope{parent: c.scope, syms: map[string]*Symbol{}} }
func (c *Checker) pop()  { c.scope = c.scope.parent }

func (c *Checker) define(pos syntax.Pos, sym *Symbol) {
	if _, dup := c.scope.syms[sym.Name]; dup {
		c.errorf(pos, "GODE_BIND_001", "%q is already declared in this block", sym.Name)
	}
	c.scope.syms[sym.Name] = sym
}

func (c *Checker) stmt(s syntax.Stmt) {
	switch s := s.(type) {
	case *syntax.UnsupportedStmt:
		c.errorf(s.Pos, s.Code, "%s", s.Msg)
	case *syntax.Block:
		c.block(s, true)
	case *syntax.VarStmt:
		c.localVar(s)
	case *syntax.ExprStmt:
		if y, ok := s.X.(*syntax.YieldExpr); ok {
			c.yield(y)
			break
		}
		if as, ok := s.X.(*syntax.AssertExpr); ok && as.Op == "as" && as.Type != nil && as.Type.Kind == syntax.TypeName && as.Type.Name == "void" {
			// void f(): f, for what it does; its promise, if it gives
			// one, dropped.
			if call, ok := as.X.(*syntax.CallExpr); ok && c.asyncCallee(call) && !c.maybeSyncCallee(call) {
				// void emit() of an async emit starts it, as JavaScript
				// does: it runs until it first waits, and the code after
				// goes on while it does.
				pos := call.Pos
				arrow := &syntax.ArrowFunc{Pos: pos, Async: true, Body: &syntax.Block{Pos: pos, Stmts: []syntax.Stmt{
					&syntax.ExprStmt{Pos: pos, X: &syntax.AwaitExpr{Pos: pos, X: call}},
				}}}
				s.X = &syntax.CallExpr{Pos: pos, Fn: &syntax.Ident{Pos: pos, Name: DetachFunc}, Args: []syntax.Expr{arrow}}
				c.expr(s.X, nil)
				break
			}
			if call, ok := as.X.(*syntax.CallExpr); ok {
				c.promiseOK[call] = true
			}
			c.expr(s.X, nil)
			break
		}
		t := c.expr(s.X, nil)
		if u, ok := s.X.(*syntax.UnaryExpr); ok && u.Op == "delete" {
			break
		}
		if _, isCall := s.X.(*syntax.CallExpr); !isCall {
			if _, isAwait := s.X.(*syntax.AwaitExpr); !isAwait {
				c.errorf(s.Pos, "GODE_SUBSET_001", "expression statement has no effect")
			}
		}
		_ = t
	case *syntax.AssignStmt:
		c.assignStmt(s)
	case *syntax.IfStmt:
		c.truthy(s.Cond)
		c.push()
		for _, sym := range c.narrowing(s.Cond, true) {
			c.scope.syms[sym.Name] = sym
		}
		c.block(s.Then, true)
		c.pop()
		if s.Else != nil {
			c.push()
			for _, sym := range c.narrowing(s.Cond, false) {
				c.scope.syms[sym.Name] = sym
			}
			c.stmt(s.Else)
			c.pop()
		}
	case *syntax.ForStmt:
		c.push()
		if s.Init != nil {
			c.stmt(s.Init)
		}
		if s.Cond != nil {
			c.truthy(s.Cond)
			// The condition narrows the body and the step after it; an
			// assignment there makes the name nullable again after it.
			if narrowed := c.narrowing(s.Cond, true); len(narrowed) > 0 {
				c.push()
				for _, sym := range narrowed {
					c.scope.syms[sym.Name] = sym
				}
				defer c.pop()
			}
		}
		c.loop(s.Body)
		if s.Post != nil {
			c.stmt(s.Post)
		}
		c.pop()
	case *syntax.ForOfStmt:
		iter := c.expr(s.Iter, nil)
		if !s.In {
			s.Iter, iter = c.iterable(s.Iter, iter)
		}
		elem := Invalid
		switch {
		case s.In && iter.Kind == KRecord:
			elem = String // the keys
		case !s.In && iter.Kind == KMap:
			elem = TupleOf(iter.Key, iter.Elem)
		case !s.In && (iter.Kind == KSet || iter.Kind == KIter):
			elem = iter.Elem
		case s.In && iter.Kind != KInvalid:
			c.errorf(s.Iter.ExprPos(), "GODE_SUBSET_001", "for...in is supported over Record<string, T>, got %s; use for...of over an array", iter)
		case iter.Kind == KArray:
			elem = iter.Elem
		case iter.Kind == KString:
			elem = String // its code points
		case iter.Kind == KInvalid:
		default:
			c.errorf(s.Iter.ExprPos(), "GODE_TYPE_002", "for...of needs an array, got %s", iter)
		}
		c.push()
		if s.Names != nil {
			// for (const [k, v] of pairs)
			syms := c.destructure(s.Pos, s.Names, elem, true)
			for _, sym := range syms {
				if sym != nil {
					c.define(s.Pos, sym)
				}
			}
			c.Info.Defs[s] = syms
		} else {
			sym := &Symbol{Name: s.Name, GoName: goLocal(s.Name), Kind: SymLocal, Type: elem, Const: true}
			c.define(s.Pos, sym)
			c.Info.Defs[s] = []*Symbol{sym}
		}
		c.loop(s.Body)
		c.pop()
	case *syntax.WhileStmt:
		if s.Do {
			c.loop(s.Body)
			c.truthy(s.Cond)
			break
		}
		c.truthy(s.Cond)
		// while (x !== null) narrows x in the body.
		if narrowed := c.narrowing(s.Cond, true); len(narrowed) > 0 {
			c.push()
			for _, sym := range narrowed {
				c.scope.syms[sym.Name] = sym
			}
			c.loop(s.Body)
			c.pop()
			break
		}
		c.loop(s.Body)
	case *syntax.SwitchStmt:
		c.switchStmt(s)
	case *syntax.ReturnStmt:
		c.returnStmt(s)
	case *syntax.LabeledStmt:
		if c.fn == nil {
			c.stmt(s.Body)
			break
		}
		for _, l := range c.fn.labels {
			if l.stmt.Label == s.Label {
				c.errorf(s.Pos, "GODE_BIND_001", "label %q is already in use", s.Label)
			}
		}
		_, do := s.Body.(*syntax.WhileStmt)
		do = do && s.Body.(*syntax.WhileStmt).Do
		c.fn.labels = append(c.fn.labels, loopLabel{stmt: s, depth: c.fn.loopDepth + 1, do: do})
		c.stmt(s.Body)
		c.fn.labels = c.fn.labels[:len(c.fn.labels)-1]
	case *syntax.BreakStmt, *syntax.ContinueStmt:
		_, isContinue := s.(*syntax.ContinueStmt)
		label := ""
		switch s := s.(type) {
		case *syntax.BreakStmt:
			label = s.Label
		case *syntax.ContinueStmt:
			label = s.Label
		}
		if label != "" {
			c.labeledJump(s, label, isContinue)
			break
		}
		if c.fn == nil || c.fn.loopDepth == 0 || isContinue && c.fn.loopDepth == c.fn.switchDepth {
			c.errorf(s.StmtPos(), "GODE_SUBSET_001", "break and continue must be inside a loop")
		} else if n := len(c.fn.loopAtFinally); n > 0 && c.fn.loopAtFinally[n-1] == c.fn.loopDepth {
			c.errorf(s.StmtPos(), "GODE_SUBSET_001", "break and continue cannot leave a finally block")
		} else {
			// The try blocks between the statement and its loop.
			n := 0
			for _, d := range c.fn.loopAtTry {
				if d == c.fn.loopDepth {
					n++
				}
			}
			if n > 0 {
				c.Info.Escapes[s] = n
			}
		}
	case *syntax.ThrowStmt:
		c.throwStmt(s)
	case *syntax.TryStmt:
		if s.Finally != nil {
			// The body runs in a closure that does not catch; the finally
			// block runs after it, however it ends.
			c.fn.finallyDepth++
			c.fn.loopAtTry = append(c.fn.loopAtTry, c.fn.loopDepth)
			c.block(s.Body, true)
			c.fn.loopAtTry = c.fn.loopAtTry[:len(c.fn.loopAtTry)-1]
			c.fn.finallyDepth--
			c.fn.loopAtFinally = append(c.fn.loopAtFinally, c.fn.loopDepth)
			c.fn.inFinally++
			c.block(s.Finally, true)
			c.fn.inFinally--
			c.fn.loopAtFinally = c.fn.loopAtFinally[:len(c.fn.loopAtFinally)-1]
			return
		}
		c.fn.tryDepth++
		c.fn.loopAtTry = append(c.fn.loopAtTry, c.fn.loopDepth)
		c.block(s.Body, true)
		c.fn.loopAtTry = c.fn.loopAtTry[:len(c.fn.loopAtTry)-1]
		c.fn.tryDepth--
		c.push()
		if s.CatchName != "" {
			sym := &Symbol{Name: s.CatchName, GoName: goLocal(s.CatchName), Kind: SymLocal, Type: ErrorT, Const: true}
			c.define(s.Pos, sym)
			c.Info.Defs[s] = []*Symbol{sym}
		}
		c.block(s.Catch, false)
		c.pop()
	default:
		c.errorf(s.StmtPos(), "GODE_SUBSET_001", "unsupported statement")
	}
}

// switchStmt checks switch (x) { case a: ... }: each case compares with
// ===, and the cases share one scope.
func (c *Checker) switchStmt(s *syntax.SwitchStmt) {
	c.expr(s.Disc, nil)
	defaults := 0
	for _, sc := range s.Cases {
		if sc.Test == nil {
			defaults++
			continue
		}
		sc.Cond = &syntax.BinaryExpr{Pos: sc.Test.ExprPos(), Op: "===", X: s.Disc, Y: sc.Test}
		c.expr(sc.Cond, nil)
	}
	if defaults > 1 {
		c.errorf(s.Pos, "GODE_TYPE_002", "a switch has one default")
	}
	narrowed := c.switchUnion(s)
	c.fn.loopDepth++
	c.fn.switchDepth++
	c.push()
	for i, sc := range s.Cases {
		if i < len(narrowed) && len(narrowed[i]) > 0 {
			c.push()
			for _, sym := range narrowed[i] {
				c.scope.syms[sym.Name] = sym
			}
			c.block(&syntax.Block{Stmts: sc.Body}, false)
			c.pop()
			continue
		}
		c.block(&syntax.Block{Stmts: sc.Body}, false)
	}
	c.pop()
	c.fn.switchDepth--
	c.fn.loopDepth--
}

func (c *Checker) loop(body *syntax.Block) {
	c.fn.loopDepth++
	c.block(body, true)
	c.fn.loopDepth--
}

func (c *Checker) localVar(v *syntax.VarStmt) {
	if c.heldVars[v] && c.fn != nil && c.fn.async && c.startsPromise(v.Value) {
		// const p = f(), or ok ? f() : Promise.resolve([]), awaited
		// later: f runs there, and p is the promise it settles.
		pos := v.Value.ExprPos()
		arrow := &syntax.ArrowFunc{Pos: pos, Async: true, Expr: syntax.AwaitOf(pos, v.Value)}
		v.Value = &syntax.CallExpr{Pos: pos, Fn: &syntax.Ident{Pos: pos, Name: StartFunc}, Args: []syntax.Expr{arrow}}
	}
	if v.Names != nil {
		if aw, ok := v.Value.(*syntax.AwaitExpr); ok {
			if call, ok := aw.X.(*syntax.CallExpr); ok && isPromiseAll(call.Fn) {
				c.parallelVar(v)
				return
			}
		}
		c.tupleVar(v)
		return
	}
	if c.Info.EarlyArrows[v] {
		// Declared already, for a function before it that uses it.
		sym := c.Info.Defs[v][0]
		c.want(v.Value, c.expr(v.Value, sym.Type), sym.Type)
		return
	}
	if self := c.selfArrow(v); self != nil {
		// const visit = (n: string): string[] => ... visit(d) ...: the
		// arrow calls itself, so its name is there in its body.
		sym := &Symbol{Name: v.Name, GoName: goLocal(v.Name), Kind: SymLocal, Type: self, Const: v.Const}
		c.define(v.Pos, sym)
		c.Info.Defs[v] = []*Symbol{sym}
		c.Info.SelfRefs[v] = true
		c.want(v.Value, c.varType(v), self)
		return
	}
	var typ *Type
	if c.growing[v] {
		// const acc = [], of the type of what acc.push gives it first.
		typ = &Type{Kind: KArray, Elem: Unknown}
		if c.pending == nil {
			c.pending = map[*Type]bool{}
		}
		c.pending[typ] = true
		c.Info.Types[v.Value] = typ
	} else {
		typ = c.varType(v)
	}
	sym := &Symbol{Name: v.Name, GoName: goLocal(v.Name), Kind: SymLocal, Type: typ, Const: v.Const}
	if lit, ok := v.Value.(*syntax.StringLit); ok && v.Const && v.Type == nil {
		sym.Key = lit.Value
	}
	if _, isBool := v.Value.(*syntax.BinaryExpr); isBool && v.Const && v.Type == nil && typ.Kind == KBool {
		// const isPassenger = passenger !== null: a condition that
		// narrows where the name is tested.
		sym.Cond = v.Value
	}
	if m, ok := v.Value.(*syntax.MemberExpr); ok && v.Const && !m.Optional && PathKey(m) != "" {
		// const { kind } = props: kind === "passenger" narrows props.
		sym.Of = m
	}
	c.define(v.Pos, sym)
	c.Info.Defs[v] = []*Symbol{sym}
}

// selfArrow is the type of const f = (x: T): R => ..., an arrow with its
// types written that uses its own name; nil for other variables.
func (c *Checker) selfArrow(v *syntax.VarStmt) *Type {
	arrow, ok := v.Value.(*syntax.ArrowFunc)
	if !ok || v.Type != nil || arrow.Result == nil || arrow.Async || arrow.Ref != nil {
		return nil
	}
	for _, p := range arrow.Params {
		if p.Type == nil || p.Default != nil || p.Optional {
			return nil
		}
	}
	uses := false
	syntax.Walk(arrow, func(n any) bool {
		if id, ok := n.(*syntax.Ident); ok && id.Name == v.Name {
			uses = true
		}
		return !uses
	})
	if !uses {
		return nil
	}
	fn := &Func{Result: c.resolveType(arrow.Result)}
	for _, p := range arrow.Params {
		fn.Params = append(fn.Params, c.resolveType(p.Type))
		fn.Names = append(fn.Names, p.Name)
		fn.Rest = p.Rest
	}
	return &Type{Kind: KFunc, Func: fn}
}

// tupleVar checks const [a, , b] = t for a tuple t: each name is its
// element at that position.
func (c *Checker) tupleVar(v *syntax.VarStmt) {
	var t *Type
	if v.Value == nil {
		c.errorf(v.Pos, "GODE_SUBSET_001", "a destructured variable needs a value")
		t = Invalid
	} else {
		var want *Type
		if v.Type != nil {
			want = c.resolveType(v.Type)
		}
		t = c.expr(v.Value, want)
		if want != nil {
			c.want(v.Value, t, want)
			t = want
		}
	}
	syms := c.destructure(v.Pos, v.Names, t, v.Const)
	for _, sym := range syms {
		if sym != nil {
			c.define(v.Pos, sym)
		}
	}
	c.Info.Defs[v] = syms
}

// destructure returns the variables [a, , b] names in a value of type t,
// nil for a hole.
func (c *Checker) destructure(pos syntax.Pos, names []string, t *Type, isConst bool) []*Symbol {
	if t.Kind == KArray {
		// const [a, b] = xs: xs[0] and xs[1], undefined past the end.
		syms := make([]*Symbol, len(names))
		for i, name := range names {
			if name != "" {
				syms[i] = &Symbol{Name: name, GoName: goLocal(name), Kind: SymLocal, Type: UndefOf(t.Elem), Const: isConst}
			}
		}
		return syms
	}
	if t.Kind != KTuple && t.Kind != KInvalid {
		c.errorf(pos, "GODE_SUBSET_001", "array destructuring needs an array or a tuple, as [A, B], or await Promise.all([...]); got %s", t)
		t = Invalid
	}
	if t.Kind == KTuple && len(names) > len(t.Members) {
		c.errorf(pos, "GODE_TYPE_002", "%s has %d element(s), not %d", t, len(t.Members), len(names))
	}
	syms := make([]*Symbol, len(names))
	for i, name := range names {
		if name == "" {
			continue
		}
		et := Invalid
		if t.Kind == KTuple && i < len(t.Members) {
			et = t.Members[i]
		}
		syms[i] = &Symbol{Name: name, GoName: goLocal(name), Kind: SymLocal, Type: et, Const: isConst}
	}
	return syms
}

// parallelVar checks `const [a, b] = await Promise.all([f(x), g(y)])`, the
// only way to run awaits concurrently.
func (c *Checker) parallelVar(v *syntax.VarStmt) {
	fail := func() {
		c.errorf(v.Pos, "GODE_SUBSET_001", "array destructuring is only supported as const [a, b] = await Promise.all([f(), g()])")
	}
	await, ok := v.Value.(*syntax.AwaitExpr)
	if !ok {
		fail()
		return
	}
	call, ok := await.X.(*syntax.CallExpr)
	if !ok || !isPromiseAll(call.Fn) || len(call.Args) != 1 {
		fail()
		return
	}
	arr, ok := call.Args[0].(*syntax.ArrayLit)
	if !ok || len(arr.Elems) != len(v.Names) {
		c.errorf(v.Pos, "GODE_SUBSET_001", "Promise.all must get an array literal with one call per destructured name")
		return
	}
	if !c.fn.async {
		c.errorf(v.Pos, "GODE_SUBSET_001", "await is only valid inside async functions")
	}
	syms := make([]*Symbol, len(v.Names))
	for i, elem := range arr.Elems {
		elemCall, ok := elem.(*syntax.CallExpr)
		if !ok && !isSpreadElem(elem) {
			// params or ok ? load() : Promise.resolve(null): an async
			// arrow, called where it is written, that awaits it.
			pos := elem.ExprPos()
			elemCall = &syntax.CallExpr{Pos: pos, Fn: &syntax.ArrowFunc{Pos: pos, Async: true, Expr: syntax.AwaitOf(pos, elem)}}
			arr.Elems[i], ok = elemCall, true
		}
		var t *Type = Invalid
		if !ok {
			c.errorf(elem.ExprPos(), "GODE_SUBSET_001", "Promise.all elements must be calls to async functions")
		} else {
			// A call of an async function, or one giving a ResultAsync,
			// as await reads it: its Result.
			t = c.awaitCall(elemCall)
		}
		syms[i] = &Symbol{Name: v.Names[i], GoName: goLocal(v.Names[i]), Kind: SymLocal, Type: t, Const: v.Const}
	}
	for _, sym := range syms {
		c.define(v.Pos, sym)
	}
	c.Info.Defs[v] = syms
	c.Info.Parallel[v] = true
}

// isPromiseAllSettled reports Promise.allSettled.
func isPromiseAllSettled(fn syntax.Expr) bool {
	m, ok := fn.(*syntax.MemberExpr)
	if !ok || m.Name != "allSettled" {
		return false
	}
	id, ok := m.X.(*syntax.Ident)
	return ok && id.Name == "Promise"
}

// isPromiseResolve reports whether fn is Promise.resolve.
// pushedAfter reports whether a statement of stmts after v pushes one
// value to the variable v declares, v.push(x).
func pushedAfter(stmts []syntax.Stmt, v *syntax.VarStmt) bool {
	after, found := false, false
	for _, s := range stmts {
		if s == syntax.Stmt(v) {
			after = true
			continue
		}
		if !after {
			continue
		}
		syntax.Walk(s, func(n any) bool {
			if call, ok := n.(*syntax.CallExpr); ok && len(call.Args) == 1 && !isSpread(call.Args[0]) {
				if m, ok := call.Fn.(*syntax.MemberExpr); ok && m.Name == "push" && !m.Optional {
					if id, ok := m.X.(*syntax.Ident); ok && id.Name == v.Name {
						found = true
					}
				}
			}
			return !found
		})
		if found {
			return true
		}
	}
	return false
}

// awaitedAfter reports whether a statement of stmts after v awaits the
// variable v declares, as await p or in Promise.all([p, q]).
func awaitedAfter(stmts []syntax.Stmt, v *syntax.VarStmt) bool {
	after := false
	found := false
	for _, s := range stmts {
		if s == syntax.Stmt(v) {
			after = true
			continue
		}
		if !after {
			continue
		}
		syntax.Walk(s, func(n any) bool {
			switch x := n.(type) {
			case *syntax.AwaitExpr:
				if id, ok := x.X.(*syntax.Ident); ok && id.Name == v.Name {
					found = true
				}
			case *syntax.CallExpr:
				if isPromiseAll(x.Fn) && len(x.Args) == 1 {
					if arr, ok := x.Args[0].(*syntax.ArrayLit); ok {
						for _, el := range arr.Elems {
							if id, ok := el.(*syntax.Ident); ok && id.Name == v.Name {
								found = true
							}
						}
					}
				}
			}
			return !found
		})
		if found {
			return true
		}
	}
	return false
}

// startsPromise reports a value that is an async call, not awaited, or a
// conditional of one and of another or Promise.resolve(...): a promise a
// variable holds.
func (c *Checker) startsPromise(e syntax.Expr) bool {
	switch x := e.(type) {
	case *syntax.CallExpr:
		return c.asyncCallee(x) && !c.maybeSyncCallee(x) && !c.promiseOK[x]
	case *syntax.CondExpr:
		then, els := c.startsPromise(x.Then), c.startsPromise(x.Else)
		resolved := func(b syntax.Expr) bool {
			call, ok := b.(*syntax.CallExpr)
			return ok && isPromiseResolve(call.Fn)
		}
		return then && (els || resolved(x.Else)) || els && resolved(x.Then)
	}
	return false
}

func isPromiseResolve(fn syntax.Expr) bool {
	m, ok := fn.(*syntax.MemberExpr)
	if !ok || m.Name != "resolve" {
		return false
	}
	id, ok := m.X.(*syntax.Ident)
	return ok && id.Name == "Promise"
}

// isPromiseRace reports whether fn is Promise.race.
func isPromiseRace(fn syntax.Expr) bool {
	m, ok := fn.(*syntax.MemberExpr)
	if !ok || m.Name != "race" {
		return false
	}
	id, ok := m.X.(*syntax.Ident)
	return ok && id.Name == "Promise"
}

func isPromiseAll(fn syntax.Expr) bool {
	m, ok := fn.(*syntax.MemberExpr)
	if !ok || m.Name != "all" {
		return false
	}
	id, ok := m.X.(*syntax.Ident)
	return ok && id.Name == "Promise"
}

// assignExpr checks an assignment used as a value. Its target is read
// again for the value, so it must be a name or a property or element of
// one, without calls.
func (c *Checker) assignExpr(e *syntax.AssignExpr) *Type {
	if !rereadable(e.Assign.Target) {
		c.errorf(e.Pos, "GODE_SUBSET_001", "an assignment used as a value must assign a name, or a property or element of one")
	}
	c.assignStmt(e.Assign)
	t := c.Info.Types[e.Assign.Target]
	if t == nil {
		return Invalid
	}
	// (x = 5), with x a number | null, is the number 5; but xs[i],
	// which is undefined past the end, keeps the target's type.
	if v := c.Info.Types[e.Assign.Value]; e.Assign.Op == "=" && v != nil && t.Kind == KNullable && v.Kind != KNullable && v.Kind != KNull && v.Kind != KInvalid {
		if _, isIndex := e.Assign.Value.(*syntax.IndexExpr); !isIndex {
			return t.Elem
		}
	}
	return t
}

// rereadable reports whether reading e twice gives the same value with
// no other effect.
func rereadable(e syntax.Expr) bool {
	switch e := e.(type) {
	case *syntax.Ident, *syntax.NumberLit, *syntax.StringLit:
		return true
	case *syntax.MemberExpr:
		return !e.Optional && rereadable(e.X)
	case *syntax.IndexExpr:
		return !e.Optional && rereadable(e.X) && rereadable(e.Index)
	}
	return false
}

func (c *Checker) assignStmt(s *syntax.AssignStmt) {
	var target *Type
	switch t := s.Target.(type) {
	case *syntax.Ident:
		if c.tdz(t.Pos, t.Name) {
			if s.Value != nil {
				c.expr(s.Value, nil)
			}
			return
		}
		sym := c.scope.lookup(t.Name)
		if sym == nil {
			c.unknownName(t.Pos, "name", t.Name)
			return
		}
		c.useSymbol(t, sym)
		if sym.NarrowedFrom != nil && (sym.Type.IsReference() || s.Op == "=") {
			// The assignment writes the variable as declared: it may
			// make it null again, and the statements after it see it
			// so, unless the value is not null (see assignedNonNull).
			sym = sym.NarrowedFrom
			c.useSymbol(t, sym)
		}
		switch {
		case sym.NarrowedFrom != nil:
			// x += 1 of a narrowed number or string: Go boxes the
			// result anew.
			c.Info.BoxedAssign[s] = true
			if sym.NarrowedFrom.Const {
				c.errorf(t.Pos, "GODE_TYPE_002", "cannot assign to %q because it is a constant", t.Name)
			}
		case sym.Const:
			c.errorf(t.Pos, "GODE_TYPE_002", "cannot assign to %q because it is a constant", t.Name)
		case sym.Kind != SymLocal && sym.Kind != SymParam && sym.Kind != SymModuleVar:
			c.errorf(t.Pos, "GODE_TYPE_002", "cannot assign to %q", t.Name)
		}
		target = sym.Type
		c.Info.Types[t] = target
	case *syntax.MemberExpr:
		target = c.expr(t, nil)
		if info := c.Info.Members[t]; info != nil && info.Union != nil {
			c.errorf(t.Pos, "GODE_SUBSET_001", "property %q cannot be set on a union, %s; narrow %s to one member first", t.Name, info.Union, describe(t.X))
			target = Invalid
		}
		if info := c.Info.Members[t]; info != nil && info.NarrowedTo != nil {
			// a.b = v writes the property as declared.
			info.NarrowedTo = nil
			target = c.memberOf(t, c.Info.Types[t.X])
		}
		if info := c.Info.Members[t]; info != nil && info.Narrowed {
			// a.b = v writes the property as declared, null or not.
			info.Narrowed = false
			target = info.Field.Type
			if info.Field.Optional {
				target = NullableOf(target)
			}
			c.Info.Types[t] = target
		}
		if info := c.Info.Members[t]; info != nil && info.ClassGetter != nil {
			// p.x = v of a getter writes its setter.
			owner := info.ClassGetter.Recv
			if xt := c.Info.Types[t.X]; xt != nil && classOf(NonNull(xt)) != nil {
				owner = classOf(NonNull(xt))
			}
			if set := owner.Setter(t.Name); set != nil {
				info.ClassSetter = set
				c.noteCall(t.Pos, set)
				if len(set.Type.Params) == 1 {
					target = set.Type.Params[0]
				}
				break
			}
			c.errorf(t.Pos, "GODE_TYPE_002", "property %q of %s has a getter but no setter", t.Name, info.ClassGetter.Recv.Name)
			break
		}
		if info := c.Info.Members[t]; info == nil || info.Field == nil && info.Builtin != "record.key" {
			c.errorf(t.Pos, "GODE_SUBSET_001", "cannot assign to %s", t.Name)
		}
		if info := c.Info.Members[t]; info != nil && info.Field != nil && info.Field.Optional && Assignable(Null, target) {
			target = NullableOf(info.Field.Type)
		}
		if info := c.Info.Members[t]; info != nil && info.Field != nil && (c.fn == nil || c.fn.arrow != nil || c.fn.info == nil || !c.fn.info.Ctor) {
			if c.fieldWrites == nil {
				c.fieldWrites = map[*Field][]fieldWrite{}
			}
			c.fieldWrites[info.Field] = append(c.fieldWrites[info.Field], fieldWrite{pos: t.Pos, path: c.path})
		}
	case *syntax.IndexExpr:
		target = c.expr(t, nil)
		if x := c.Info.Types[t.X]; x != nil && x.Kind == KString {
			c.errorf(t.Pos, "GODE_TYPE_002", "strings are immutable")
		}
	default:
		c.errorf(s.Pos, "GODE_SUBSET_001", "unsupported assignment target")
		return
	}
	value := c.expr(s.Value, target)
	switch s.Op {
	case "=":
		c.assign(s.Value.ExprPos(), value, target)
	case "+=":
		if target.Kind == KString && (value.Kind == KString || value.Kind == KNumber || value.Kind == KBool) {
			return
		}
		fallthrough
	default:
		if target.Kind == KBigInt && value.Kind == KBigInt {
			// total += line: bigints.
			switch s.Op {
			case "/=", "%=", "**=":
				c.markThrow(s.Pos)
			case ">>>=":
				c.errorf(s.Pos, "GODE_TYPE_002", "BigInts have no unsigned right shift, use >> instead")
			}
			return
		}
		if target.Kind != KNumber && target.Kind != KInvalid || value.Kind != KNumber && value.Kind != KInvalid {
			c.errorf(s.Pos, "GODE_TYPE_002", "operator %s needs numbers, got %s and %s", s.Op, target, value)
		}
	}
}

// awaitBranches is e, a ternary, with each branch that is a call of an
// async function awaited, as returning it from an async function, or
// handing it on as a promise, awaits it.
func (c *Checker) awaitBranches(e *syntax.CondExpr) *syntax.CondExpr {
	branch := func(x syntax.Expr) syntax.Expr {
		switch b := x.(type) {
		case *syntax.CondExpr:
			return c.awaitBranches(b)
		case *syntax.CallExpr:
			if c.asyncCallee(b) && !c.maybeSyncCallee(b) {
				return &syntax.AwaitExpr{Pos: b.Pos, X: b}
			}
		}
		return x
	}
	return &syntax.CondExpr{Pos: e.Pos, Cond: e.Cond, Then: branch(e.Then), Else: branch(e.Else)}
}

// asyncBranches reports a ternary of which a branch is a call of an
// async function.
func (c *Checker) asyncBranches(e *syntax.CondExpr) bool {
	for _, x := range []syntax.Expr{e.Then, e.Else} {
		switch b := x.(type) {
		case *syntax.CondExpr:
			if c.asyncBranches(b) {
				return true
			}
		case *syntax.CallExpr:
			if c.asyncCallee(b) && !c.maybeSyncCallee(b) {
				return true
			}
		}
	}
	return false
}

func (c *Checker) returnStmt(s *syntax.ReturnStmt) {
	fn := c.fn
	if cond, ok := s.Value.(*syntax.CondExpr); ok && fn.async {
		// return n === 1 ? 1 : compare(id), in an async function: each
		// branch that is an async call returns what it resolves to.
		s.Value = c.awaitBranches(cond)
	}
	if call, ok := s.Value.(*syntax.CallExpr); ok && fn.async && c.asyncCallee(call) {
		// return f() of an async f, in an async function, returns what
		// f resolves to: return await f().
		s.Value = &syntax.AwaitExpr{Pos: call.Pos, X: call}
	} else if ok && fn.async {
		// return p of a promise p, as of a method: what it resolves to.
		c.promiseOK[call] = true
	}
	if fn.inFinally > 0 {
		c.errorf(s.Pos, "GODE_SUBSET_001", "return inside finally is not supported")
	}
	if n := fn.tryDepth + fn.finallyDepth; n > 0 {
		c.Info.Escapes[s] = n
	}
	if fn.result == nil { // inferring an arrow's result
		if s.Value == nil {
			fn.inferred = append(fn.inferred, Void)
			return
		}
		if lit, ok := s.Value.(*syntax.ArrayLit); ok && len(lit.Elems) == 0 && fn.hint == nil {
			// return [] beside return [entry]: typed once they are.
			fn.emptyReturns = append(fn.emptyReturns, lit)
			return
		}
		mark := len(c.diags)
		t := c.expr(s.Value, fn.hint)
		if fn.async && IsResultAsync(t) && len(c.diags) == mark {
			// return r of a ResultAsync r, in an async function: what it
			// resolves to, its Result, as of return err(e) beside it.
			s.Value = &syntax.AwaitExpr{Pos: s.Value.ExprPos(), X: s.Value}
			t = c.expr(s.Value, fn.hint)
		}
		fn.inferred = append(fn.inferred, t)
		return
	}
	if s.Value == nil {
		if fn.result.Kind != KVoid && fn.result.Kind != KInvalid {
			c.errorf(s.Pos, "GODE_TYPE_002", "missing return value of type %s", fn.result)
		}
		return
	}
	if fn.result.Kind == KVoid {
		// `return res.json(...)` in a handler returns nothing useful; allow
		// returning a void call so early returns read naturally.
		if t := c.expr(s.Value, nil); t.Kind != KVoid && t.Kind != KInvalid && !isNeverT(t) && !s.Body {
			c.errorf(s.Pos, "GODE_TYPE_002", "this function returns nothing, but the return has a %s", t)
		}
		return
	}
	mark := len(c.diags)
	got := c.expr(s.Value, fn.result)
	if fn.async && IsResultAsync(got) && IsResultLike(fn.result) && !IsResultAsync(fn.result) && len(c.diags) == mark {
		// return run(...) of a ResultAsync, in an async function of a
		// Result: what it resolves to, as JavaScript awaits a thenable.
		s.Value = &syntax.AwaitExpr{Pos: s.Value.ExprPos(), X: s.Value}
		got = c.expr(s.Value, fn.result)
	}
	c.assign(s.Value.ExprPos(), got, fn.result)
}

func (c *Checker) throwStmt(s *syntax.ThrowStmt) {
	t := c.expr(s.Value, nil)
	if ci := classOf(t); ci != nil && ci.IsError() {
		t = ErrorT
	}
	if t.Kind != KError && t.Kind != KInvalid {
		c.errorf(s.Pos, "GODE_TYPE_002", "only Error values can be thrown, as in throw new Error(\"message\")")
	}
	c.markThrow(s.Pos)
}

// markThrow records that the current function may raise an error here.
func (c *Checker) markThrow(pos syntax.Pos) {
	fn := c.fn
	if fn == nil {
		c.errorf(pos, "GODE_SUBSET_001", "errors cannot be raised at the top level")
		return
	}
	if !fn.canThrow && fn.arrow != nil && fn.arrow.Inline {
		// throw in the callback of a built-in method: it panics, and the
		// method's call raises the error where it is, out to the function
		// it is in, or the try around it.
		for fn.arrow != nil && fn.arrow.Inline && fn.tryDepth == 0 {
			fn.arrow.Panics = true
			if fn.outer == nil {
				break
			}
			fn = fn.outer
		}
		if fn.tryDepth > 0 || fn.arrow != nil && fn.arrow.Inline {
			return
		}
	}
	if !fn.canThrow {
		c.errorf(pos, "GODE_SUBSET_001", "callbacks cannot throw or await; use a for...of loop")
		return
	}
	if fn.tryDepth > 0 {
		return
	}
	if fn.info != nil {
		fn.info.throwsDirectly = true
	}
	if fn.arrow != nil {
		if fn.arrow.Value {
			fn.arrow.Panics = true
		} else {
			fn.arrow.Type.Throws = true
		}
	}
}

// alwaysExits reports whether a statement list ends in return or throw on
// every path.
// AlwaysExits reports whether running stmts always ends in a return or
// a throw.
func AlwaysExits(stmts []syntax.Stmt) bool { return alwaysExits(stmts) }

func alwaysExits(stmts []syntax.Stmt) bool {
	if len(stmts) == 0 {
		return false
	}
	switch s := stmts[len(stmts)-1].(type) {
	case *syntax.ReturnStmt, *syntax.ThrowStmt:
		return true
	case *syntax.ExprStmt:
		return s.NoReturn
	case *syntax.Block:
		return alwaysExits(s.Stmts)
	case *syntax.IfStmt:
		if s.Else == nil || !alwaysExits(s.Then.Stmts) {
			return false
		}
		switch e := s.Else.(type) {
		case *syntax.Block:
			return alwaysExits(e.Stmts)
		default:
			return alwaysExits([]syntax.Stmt{e})
		}
	case *syntax.TryStmt:
		if s.Finally != nil {
			return alwaysExits(s.Body.Stmts) || alwaysExits(s.Finally.Stmts)
		}
		return alwaysExits(s.Body.Stmts) && alwaysExits(s.Catch.Stmts)
	case *syntax.SwitchStmt:
		// With a default, every case returns or throws, falling through
		// to the next, and none breaks out.
		hasDefault := false
		for i, sc := range s.Cases {
			hasDefault = hasDefault || sc.Test == nil
			if breaks(sc.Body) || i == len(s.Cases)-1 && !alwaysExits(sc.Body) {
				return false
			}
			if len(sc.Body) > 0 && !alwaysExits(sc.Body) && !fallsThrough(sc.Body) {
				return false
			}
		}
		return hasDefault || s.Exhaustive
	}
	return false
}

// leaves reports whether a statement list never runs into the statements
// after it: it returns, throws, breaks or continues on every path.
func leaves(stmts []syntax.Stmt) bool {
	if len(stmts) == 0 {
		return false
	}
	switch s := stmts[len(stmts)-1].(type) {
	case *syntax.BreakStmt, *syntax.ContinueStmt:
		return true
	case *syntax.Block:
		return leaves(s.Stmts)
	case *syntax.IfStmt:
		if s.Else == nil || !leaves(s.Then.Stmts) {
			return alwaysExits(stmts)
		}
		if e, ok := s.Else.(*syntax.Block); ok {
			return leaves(e.Stmts)
		}
		return leaves([]syntax.Stmt{s.Else})
	}
	return alwaysExits(stmts)
}

// fallsThrough reports whether a case's statements run into the next case.
func fallsThrough(stmts []syntax.Stmt) bool { return !alwaysExits(stmts) && !breaks(stmts) }

// breaks reports whether a break in stmts leaves the switch around them:
// one not inside a loop or another switch.
func breaks(stmts []syntax.Stmt) bool {
	for _, s := range stmts {
		switch s := s.(type) {
		case *syntax.BreakStmt:
			return true
		case *syntax.Block:
			if breaks(s.Stmts) {
				return true
			}
		case *syntax.IfStmt:
			if breaks(s.Then.Stmts) || s.Else != nil && breaks([]syntax.Stmt{s.Else}) {
				return true
			}
		case *syntax.TryStmt:
			if breaks(s.Body.Stmts) || s.Catch != nil && breaks(s.Catch.Stmts) || s.Finally != nil && breaks(s.Finally.Stmts) {
				return true
			}
		}
	}
	return false
}

// ---- narrowing ----

// narrowing returns the non-null views of variables that cond proves are not
// null when it evaluates to want.
func (c *Checker) narrowing(cond syntax.Expr, want bool) []*Symbol {
	switch e := cond.(type) {
	case *syntax.UnaryExpr:
		if e.Op == "!" {
			return c.narrowing(e.X, !want)
		}
	case *syntax.Ident:
		if sym := c.scope.lookup(e.Name); sym != nil && sym.Cond != nil && sym.Const && NonNull(sym.Type).Kind == KBool {
			// const isPassenger = passenger !== null; isPassenger ? ...:
			// the condition, of consts, as TypeScript's aliased ones.
			var out []*Symbol
			for _, n := range c.narrowing(sym.Cond, want) {
				if orig := c.scope.lookup(n.Name); orig != nil && orig.Const || strings.Contains(n.Name, ".") && constRoot(c, n.Name) {
					out = append(out, n)
				}
			}
			return out
		}
		if want {
			return c.narrowIdent(e)
		}
	case *syntax.MemberExpr:
		if syms := c.narrowUnion(e, []string{"true"}, !want); syms != nil {
			// if (r.ok): r is the member with ok: true.
			return syms
		}
		if syms := c.narrowPresence(e, want, false); syms != nil {
			// if (r.issues): r is the member that has issues.
			return syms
		}
		if want && (e.Optional || inChain(e.X)) {
			// x?.y holds: x is there, and so is x.y; x?.y.z holds: so do
			// x?.y and x.y.z.
			syms := c.narrowing(e.X, true)
			if key, t := chainKey(e.X), c.Info.Types[e]; key != "" && t != nil && t.Kind == KNullable {
				path := key + "." + e.Name
				syms = append(syms, &Symbol{Name: path, Kind: SymLocal, Type: t.Elem, NarrowedFrom: &Symbol{Name: path, Kind: SymLocal, Type: t}})
			}
			return syms
		}
		if want {
			return c.narrowPath(e)
		}
	case *syntax.AssignExpr:
		// (x = f()) narrows x as x does.
		if id, ok := e.Assign.Target.(*syntax.Ident); ok && e.Assign.Op == "=" {
			return c.narrowing(id, want)
		}
	case *syntax.CallExpr:
		if m, ok := e.Fn.(*syntax.MemberExpr); ok && len(e.Args) == 1 && m.Name == "isArray" {
			if id, ok := m.X.(*syntax.Ident); ok && id.Name == "Array" {
				if v := c.narrowIsArrayUnion(e.Args[0], want); v != nil {
					return v
				}
				if want {
					return c.narrowIsArray(e.Args[0])
				}
			}
		}
		if m, ok := e.Fn.(*syntax.MemberExpr); ok && m.Optional && want {
			// x?.trim() holds: x is there.
			return append(c.narrowing(m.X, true), c.narrowGuard(e, want)...)
		}
		return c.narrowGuard(e, want)
	case *syntax.BinaryExpr:
		if eq := e.Op == "===" || e.Op == "=="; (eq && want || (e.Op == "!==" || e.Op == "!=") && !want) && chainOperand(e) != nil && !c.chainEq[e] {
			// data.data?.status === "error": the chain holds, so data.data
			// is there, as TypeScript reads it; and the comparison narrows
			// as it does of a path.
			if c.chainEq == nil {
				c.chainEq = map[*syntax.BinaryExpr]bool{}
			}
			c.chainEq[e] = true
			rest := c.narrowing(e, want)
			delete(c.chainEq, e)
			return append(c.narrowing(chainOperand(e), true), rest...)
		}
		if lit, ok := e.X.(*syntax.StringLit); ok && e.Op == "in" {
			// "isErr" in value, of a union: the members with it, or not.
			if id, ok := e.Y.(*syntax.Ident); ok {
				if sym := c.scope.lookup(id.Name); sym != nil && narrowable(sym) && IsMixedUnion(sym.Type) {
					// "isErr" in value, of ResultLike<T> | T[]: the object
					// types with it, or the rest.
					if has, lacks := mixedPresenceSplit(sym.Type, lit.Value); has != nil {
						view := *sym
						view.Type = unionOf(lacks)
						if want {
							view.Type = unionOf(has)
						}
						view.NarrowedFrom = sym
						if sym.NarrowedFrom != nil {
							view.NarrowedFrom = sym.NarrowedFrom
						}
						return []*Symbol{&view}
					}
				}
			}
			// "tenantId" in profile.api, of a union of object types, a
			// name's or a property's: the members with it, or not.
			if sym, root := c.unionSubject(e.Y); sym != nil && IsObjectUnion(sym.Type) {
				if has, lacks := presenceSplit(sym.Type, lit.Value); has != nil && (len(has) > 1 || len(lacks) > 1) {
					if want {
						return unionView(sym, root, unionOf(has))
					}
					return unionView(sym, root, unionOf(lacks))
				}
				if has, lacks := presenceOf(sym.Type, lit.Value); has != nil {
					if want {
						return unionView(sym, root, has)
					}
					return unionView(sym, root, lacks)
				}
			}
		}
		if lit, ok := e.X.(*syntax.StringLit); ok && e.Op == "in" && want {
			// "summary" in error, of an AppError whose JobError has a
			// summary: error.summary is there, an unknown.
			if key, t := PathKey(e.Y), c.Info.Types[e.Y]; key != "" && t != nil && t.Kind == KStruct && classOf(t) != nil && fieldNamed(t.Struct, lit.Value) == nil {
				return []*Symbol{{Name: key + "." + lit.Value, Kind: SymLocal, Type: Unknown, InKey: true}}
			}
			// "execute" in value, of an unknown value: value.execute is
			// there, an unknown, as TypeScript reads it.
			if key, t := PathKey(e.Y), c.Info.Types[e.Y]; key != "" && t != nil && (t.Kind == KUnknown || t.Kind == KError && !errorBuiltin(lit.Value)) {
				// "status" in error, of an Error: error.status is there,
				// an unknown, read off the error's class.
				return []*Symbol{{Name: key + "." + lit.Value, Kind: SymLocal, Type: Unknown, InKey: true}}
			}
		}
		if e.Op == "instanceof" && !want {
			// client instanceof Error fails, of PrismaClient | Error: the
			// client; entry instanceof File, of string | File: the string.
			if id, ok := e.X.(*syntax.Ident); ok {
				if nt := c.Info.NarrowTypes[e]; nt != nil {
					if sym := c.scope.lookup(id.Name); sym != nil && narrowable(sym) {
						if u := NonNull(sym.Type); IsMixedUnion(u) && slices.Contains(u.Members, nt) {
							view := *sym
							view.Type = withoutMember(u, nt.Kind)
							if nt.Kind == KStruct {
								view.Type = withoutStruct(u, nt)
							}
							if sym.Type.Kind == KNullable {
								view.Type = NullableOf(view.Type)
							}
							view.NarrowedFrom = sym
							if sym.NarrowedFrom != nil {
								view.NarrowedFrom = sym.NarrowedFrom
							}
							return []*Symbol{&view}
						}
					}
				}
			}
			// value instanceof Date fails: of string | Date, a string.
			if id, ok := e.X.(*syntax.Ident); ok {
				if nt := c.Info.NarrowTypes[e]; nt != nil && nt.Kind == KDate {
					if sym := c.scope.lookup(id.Name); sym != nil && IsMixedUnion(NonNull(sym.Type)) && narrowable(sym) {
						if v := typeofView(sym, "object", false); v != nil {
							return []*Symbol{v}
						}
					}
				}
			}
			return nil
		}
		if e.Op == "instanceof" && want {
			// x instanceof C holds: x is a C.
			if id, ok := e.X.(*syntax.Ident); ok && (c.Info.InstanceOf[e] != nil || c.Info.NarrowTypes[e] != nil) {
				if sym := c.scope.lookup(id.Name); sym != nil {
					view := *sym
					if t := c.Info.NarrowTypes[e]; t != nil {
						view.Type = t
					} else {
						view.Type = c.Info.InstanceOf[e].Type
					}
					view.NarrowedFrom = sym
					if sym.NarrowedFrom != nil {
						view.NarrowedFrom = sym.NarrowedFrom
					}
					return []*Symbol{&view}
				}
			}
			return nil
		}
		switch e.Op {
		case "&&":
			if want {
				// What x proves holds where y is read: x !== null &&
				// x.kind === "a" narrows x twice.
				first := c.narrowing(e.X, true)
				c.push()
				for _, sym := range first {
					c.scope.syms[sym.Name] = sym
				}
				second := c.narrowing(e.Y, true)
				c.pop()
				return append(first, second...)
			}
		case "||":
			if want {
				// tab === "a" || tab === "b" holds: tab is one of the two.
				return joinNarrowings(c.narrowing(e.X, true), c.narrowing(e.Y, true))
			}
			if !want {
				first := c.narrowing(e.X, false)
				c.push()
				for _, sym := range first {
					c.scope.syms[sym.Name] = sym
				}
				second := c.narrowing(e.Y, false)
				c.pop()
				return append(first, second...)
			}
		case "!==", "!=", "===", "==":
			notEqual := e.Op == "!==" || e.Op == "!="
			// x.kind === "circle": x is a circle where it holds, and one of
			// the others where it does not.
			for _, side := range [][2]syntax.Expr{{e.X, e.Y}, {e.Y, e.X}} {
				if syms := c.narrowDisc(side[0], side[1], notEqual != want); syms != nil {
					if root := chainRoot(side[0]); notEqual != want && root != nil && optionalLink(side[0]) {
						// p?.api.mode === "local" holds: p is there.
						syms = append(syms, c.narrowIdent(root)...)
					}
					return syms
				}
			}
			// r.issues !== undefined: r is the member that has issues.
			if m, ok := e.X.(*syntax.MemberExpr); ok && isNullLit(e.Y) {
				if syms := c.narrowPresence(m, notEqual == want, true); syms != nil {
					return syms
				}
			}
			if notEqual != want {
				// typeof x === "string" holds: x is a string.
				if sym := c.narrowTypeof(e.X, e.Y); sym != nil {
					return []*Symbol{sym}
				}
				if sym := c.narrowTypeof(e.Y, e.X); sym != nil {
					return []*Symbol{sym}
				}
				// tab === "viajes" holds: tab is that string, not null.
				if syms := c.narrowLiteralEq(e.X, e.Y); syms != nil {
					return syms
				}
				if syms := c.narrowLiteralEq(e.Y, e.X); syms != nil {
					return syms
				}
				// x?.kind === event.type holds, of a value that is never
				// undefined: x is there.
				for _, side := range [][2]syntax.Expr{{e.X, e.Y}, {e.Y, e.X}} {
					m, ok := side[0].(*syntax.MemberExpr)
					if !ok || !m.Optional {
						continue
					}
					id, ok := m.X.(*syntax.Ident)
					if other := c.Info.Types[side[1]]; ok && other != nil && other.Kind != KNullable && other.Kind != KNull && other.Kind != KInvalid && other.Kind != KUnknown && !isNullLit(side[1]) {
						return c.narrowIdent(id)
					}
				}
				return nil
			}
			if sym := c.narrowTypeofElse(e.X, e.Y); sym != nil {
				return []*Symbol{sym}
			}
			if sym := c.narrowTypeofElse(e.Y, e.X); sym != nil {
				return []*Symbol{sym}
			}
			// x !== null holds: x is not null.
			if id, ok := assignedIdent(e.X); ok && isNullLit(e.Y) {
				return c.narrowIdent(id)
			}
			if id, ok := assignedIdent(e.Y); ok && isNullLit(e.X) {
				return c.narrowIdent(id)
			}
			if m, ok := e.X.(*syntax.MemberExpr); ok && isNullLit(e.Y) {
				if m.Optional {
					// where?.status !== undefined: where is there, and
					// so is where.status.
					return c.narrowing(m, true)
				}
				return c.narrowPath(m)
			}
			if m, ok := e.Y.(*syntax.MemberExpr); ok && isNullLit(e.X) {
				if m.Optional {
					return c.narrowing(m, true)
				}
				return c.narrowPath(m)
			}
		}
	}
	return nil
}

// primUnion is a union of string, number and boolean (maybe null): an
// unknown that holds only its members. nil when one is not a primitive.
func primUnion(members []*Type, nullable bool) *Type {
	var out []*Type
	for _, m := range members {
		var p *Type
		switch m.Kind {
		case KString:
			p = String
		case KNumber:
			p = Number
		case KBool:
			p = Bool
		default:
			return nil
		}
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	if len(out) < 2 {
		return nil
	}
	if nullable {
		out = append(out, Null)
	}
	return &Type{Kind: KUnknown, Members: out}
}

// narrowTypeofElse reads typeof x === "string" on a union of primitives
// where it does not hold: x is one of the other members.
func (c *Checker) narrowTypeofElse(op, name syntax.Expr) *Symbol {
	u, ok := op.(*syntax.UnaryExpr)
	lit, isLit := name.(*syntax.StringLit)
	if !ok || u.Op != "typeof" || !isLit {
		return nil
	}
	if m, ok := u.X.(*syntax.MemberExpr); ok {
		// typeof r.qty !== "number": the one other primitive.
		key, t := PathKey(m), c.Info.Types[m]
		if key != "" && t != nil {
			if to := typeofNarrowed(t, lit.Value, false); to != nil {
				// typeof input.context !== "string", of string |
				// Record<string, unknown>: the Record, or missing.
				orig := &Symbol{Name: key, Kind: SymLocal, Type: t}
				return &Symbol{Name: key, Kind: SymLocal, Type: to, NarrowedFrom: orig}
			}
		}
		if key == "" || t == nil || t.Kind != KUnknown || len(t.Members) == 0 {
			return nil
		}
		var rest []*Type
		for _, mt := range t.Members {
			if typeofName(mt) != lit.Value {
				rest = append(rest, mt)
			}
		}
		if len(rest) != 1 || !isPrimitive(rest[0]) || len(rest) == len(t.Members) {
			return nil
		}
		orig := &Symbol{Name: key, Kind: SymLocal, Type: t}
		return &Symbol{Name: key, Kind: SymLocal, Type: rest[0], NarrowedFrom: orig}
	}
	id, ok := u.X.(*syntax.Ident)
	if !ok {
		return nil
	}
	sym := c.scope.lookup(id.Name)
	if sym != nil && IsMixedUnion(NonNull(sym.Type)) && narrowable(sym) {
		return typeofView(sym, lit.Value, false)
	}
	if sym == nil || sym.Type.Kind != KUnknown || len(sym.Type.Members) == 0 || !narrowable(sym) {
		return nil
	}
	var rest []*Type
	for _, m := range sym.Type.Members {
		if typeofName(m) != lit.Value {
			rest = append(rest, m)
		}
	}
	if len(rest) == len(sym.Type.Members) {
		return nil
	}
	view := *sym
	switch {
	case len(rest) == 1 && rest[0].Kind != KNull:
		view.Type = rest[0]
	case len(rest) == 2 && rest[1].Kind == KNull:
		return nil // T | null, still an any
	default:
		view.Type = &Type{Kind: KUnknown, Members: rest}
		return &view // the same any, fewer members
	}
	view.NarrowedFrom = sym
	if sym.NarrowedFrom != nil {
		view.NarrowedFrom = sym.NarrowedFrom
	}
	return &view
}

// typeofName is what typeof gives for a value of a primitive type.
func typeofName(t *Type) string {
	switch t.Kind {
	case KString:
		return "string"
	case KNumber:
		return "number"
	case KBool:
		return "boolean"
	case KSymbol:
		return "symbol"
	case KCtor, KClassRef, KFunc:
		return "function"
	case KNull:
		return "object"
	}
	return ""
}

// narrowTypeof reads typeof x === "string" on an unknown x: where it
// holds, x is a string, number or boolean.
func (c *Checker) narrowTypeof(op, name syntax.Expr) *Symbol {
	u, ok := op.(*syntax.UnaryExpr)
	lit, isLit := name.(*syntax.StringLit)
	if !ok || u.Op != "typeof" || !isLit {
		return nil
	}
	if m, ok := u.X.(*syntax.MemberExpr); ok {
		// typeof r.qty === "number", of a union of primitives.
		key, t := PathKey(m), c.Info.Types[m]
		if key != "" && t != nil {
			if to := typeofNarrowed(t, lit.Value, true); to != nil {
				// typeof input.context === "string", of string |
				// Record<string, unknown>, which may be missing.
				orig := &Symbol{Name: key, Kind: SymLocal, Type: t}
				return &Symbol{Name: key, Kind: SymLocal, Type: to, NarrowedFrom: orig}
			}
			if t.Kind == KNullable && isPrimitive(t.Elem) && typeofName(t.Elem) == lit.Value {
				// typeof claims.iat === "number", of an iat?: number: there.
				orig := &Symbol{Name: key, Kind: SymLocal, Type: t}
				return &Symbol{Name: key, Kind: SymLocal, Type: t.Elem, NarrowedFrom: orig}
			}
		}
		if key == "" || t == nil || t.Kind != KUnknown {
			return nil
		}
		if len(t.Members) == 0 {
			// typeof item.id === "string" of an unknown property.
			var to *Type
			switch lit.Value {
			case "string":
				to = String
			case "number":
				to = Number
			case "boolean":
				to = Bool
			default:
				return nil
			}
			orig := &Symbol{Name: key, Kind: SymLocal, Type: t}
			return &Symbol{Name: key, Kind: SymLocal, Type: to, NarrowedFrom: orig}
		}
		for _, mt := range t.Members {
			if mt.Kind == KString && lit.Value == "string" || mt.Kind == KNumber && lit.Value == "number" || mt.Kind == KBool && lit.Value == "boolean" {
				orig := &Symbol{Name: key, Kind: SymLocal, Type: t}
				return &Symbol{Name: key, Kind: SymLocal, Type: mt, NarrowedFrom: orig}
			}
		}
		return nil
	}
	id, ok := u.X.(*syntax.Ident)
	if !ok {
		return nil
	}
	sym := c.scope.lookup(id.Name)
	if sym != nil && IsMixedUnion(NonNull(sym.Type)) && narrowable(sym) {
		return typeofView(sym, lit.Value, true)
	}
	if sym != nil && sym.Type.Kind == KNullable && isPrimitive(sym.Type.Elem) && typeofName(sym.Type.Elem) == lit.Value && narrowable(sym) {
		// typeof v === "number", of a number | undefined: there.
		if views := c.narrowIdent(id); len(views) == 1 {
			return views[0]
		}
	}
	if sym == nil || sym.Type.Kind != KUnknown || !narrowable(sym) {
		return nil
	}
	var t *Type
	switch lit.Value {
	case "string":
		t = String
	case "number":
		t = Number
	case "boolean":
		t = Bool
	default:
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

// narrowGuard reads a call of a type guard, isString(x) for
// isString(v: unknown): v is string: where it returns true, an unknown x
// is a string, number or boolean, and a nullable x is not null; where
// isNil(x) returns false, x is not null.
func (c *Checker) narrowGuard(e *syntax.CallExpr, want bool) []*Symbol {
	ci := c.Info.Calls[e]
	if ci == nil || ci.Func == nil || ci.Func.Type == nil || ci.Func.Type.Guard == nil {
		return nil
	}
	g := ci.Func.Type.Guard
	if g.Param >= len(e.Args) {
		return nil
	}
	if m, ok := e.Args[g.Param].(*syntax.MemberExpr); ok {
		// isNamedInject(provider.inject), of a union: the members the
		// guard takes, or the others.
		if key, mt := PathKey(m), c.Info.Types[m]; key != "" && mt != nil && IsMixedUnion(mt) {
			if t := guardSplit(mt, g.Type, want); t != nil {
				orig := &Symbol{Name: key, Kind: SymLocal, Type: mt}
				return []*Symbol{{Name: key, Kind: SymLocal, Type: t, NarrowedFrom: orig}}
			}
			return nil
		}
	}
	if m, ok := e.Args[g.Param].(*syntax.MemberExpr); ok && want {
		// isRecord(value.data): the property, as the guard says.
		return c.narrowUnknownPath(m, g.Type)
	}
	id, ok := e.Args[g.Param].(*syntax.Ident)
	if !ok {
		return nil
	}
	sym := c.scope.lookup(id.Name)
	if sym == nil {
		return nil
	}
	view := func(t *Type) []*Symbol {
		v := *sym
		v.Type = t
		v.NarrowedFrom = sym
		if sym.NarrowedFrom != nil {
			v.NarrowedFrom = sym.NarrowedFrom
		}
		return []*Symbol{&v}
	}
	gt, t := g.Type, sym.Type
	if IsMixedUnion(t) && narrowable(sym) {
		// isTypedToken(token), of string | symbol | TypedToken: the
		// members the guard's type takes where it holds, the others
		// where it does not.
		if n := guardSplit(t, gt, want); n != nil {
			return view(n)
		}
		return nil
	}
	switch {
	case t.Kind == KUnknown && want && narrowable(sym):
		// Go asserts the value's type: only the primitives, which an
		// unknown always holds as string, float64 or bool.
		if gt.Kind == KString || gt.Kind == KNumber || gt.Kind == KBool || AsFromUnknown(gt) {
			return view(gt)
		}
		if gt.Kind == KError || classOf(gt) != nil && gt.Kind == KStruct {
			// isZentraError(cause): cause is ZentraError, an instance
			// of the class (or of one under it), as instanceof tells.
			return view(gt)
		}
		if gt.Kind != KUnknown && gt.Kind != KInvalid && gt.Kind != KNull && !c.guardErrs[e] {
			c.guardErrs[e] = true
			c.errorf(e.Pos, "GODE_SUBSET_001", "a type guard narrows unknown only to string, number, boolean, a Record, an array or a plain object type, not %s", gt)
		}
	case t.Kind == KError && want && narrowable(sym) && classOf(gt) != nil && gt.Kind == KStruct && classOf(gt).Root().ErrorBase:
		// catch (err) { if (isAppError(err)) ... }: err is the class's.
		return view(gt)
	case t.Kind == KNullable && want && gt.Kind != KNull && gt.Kind != KNullable && Assignable(gt, t.Elem):
		return c.narrowIdent(id)
	case t.Kind == KNullable && !want && gt.Kind == KNull:
		return c.narrowIdent(id)
	}
	return nil
}

// guardSplit is the union u where a guard of type gt holds (want) or
// does not: the members gt takes, or the others; nil when that is all or
// none of them.
func guardSplit(u, gt *Type, want bool) *Type {
	var in, out []*Type
	for _, m := range u.Members {
		if Assignable(m, gt) {
			in = append(in, m)
		} else {
			out = append(out, m)
		}
	}
	if len(in) == 0 || len(out) == 0 {
		return nil
	}
	if want {
		return unionOf(in)
	}
	return unionOf(out)
}

// AsFromUnknown reports a type an unknown can be narrowed to besides the
// primitives, which Go reads with godeAs: a Record, an array or a plain
// object type, as isRecord(value): value is Record<string, unknown> says.
func AsFromUnknown(t *Type) bool {
	switch t.Kind {
	case KRecord, KArray:
		return true
	case KCtor:
		// isRenderable(value): a class, as a class type that names its
		// static methods.
		return t.Func == nil || t.Abstract
	case KStruct:
		return t.Struct.Class == nil && !t.Struct.External
	}
	return false
}

// narrowUnknownPath narrows the unknown property m to t where a check
// holds.
func (c *Checker) narrowUnknownPath(m *syntax.MemberExpr, t *Type) []*Symbol {
	key, mt := PathKey(m), c.Info.Types[m]
	if key == "" || mt == nil || mt.Kind != KUnknown || len(mt.Members) > 0 || !AsFromUnknown(t) && !isPrimitive(t) {
		return nil
	}
	orig := &Symbol{Name: key, Kind: SymLocal, Type: mt}
	return []*Symbol{{Name: key, Kind: SymLocal, Type: t, NarrowedFrom: orig}}
}

// narrowIsArrayUnion narrows x, a name or property of a union with an
// array member, as readonly Token[] | Record<string, Token>: to the
// array where Array.isArray(x) holds (want), to the others where not.
func (c *Checker) narrowIsArrayUnion(x syntax.Expr, want bool) []*Symbol {
	split1 := func(t *Type, want bool) *Type {
		if !IsMixedUnion(t) {
			return nil
		}
		var in, out []*Type
		for _, m := range t.Members {
			if m.Kind == KArray {
				in = append(in, m)
			} else {
				out = append(out, m)
			}
		}
		if len(in) == 0 || len(out) == 0 {
			return nil
		}
		if want {
			return unionOf(in)
		}
		return unionOf(out)
	}
	split := func(t *Type) *Type {
		if t.Kind == KNullable && IsMixedUnion(t.Elem) {
			// Of (string | string[]) | undefined: the array where it
			// holds, the others or nothing where not.
			if want {
				return split1(t.Elem, true)
			}
			if rest := split1(t.Elem, false); rest != nil {
				n := *t
				n.Elem = rest
				return &n
			}
			return nil
		}
		return split1(t, want)
	}

	switch x := x.(type) {
	case *syntax.Ident:
		sym := c.scope.lookup(x.Name)
		if sym == nil || !narrowable(sym) {
			return nil
		}
		t := split(sym.Type)
		if t == nil {
			return nil
		}
		view := *sym
		view.Type = t
		view.NarrowedFrom = sym
		if sym.NarrowedFrom != nil {
			view.NarrowedFrom = sym.NarrowedFrom
		}
		return []*Symbol{&view}
	case *syntax.MemberExpr:
		key, mt := PathKey(x), c.Info.Types[x]
		if key == "" || mt == nil {
			return nil
		}
		if t := split(mt); t != nil {
			orig := &Symbol{Name: key, Kind: SymLocal, Type: mt}
			return []*Symbol{{Name: key, Kind: SymLocal, Type: t, NarrowedFrom: orig}}
		}
	}
	return nil
}

// narrowIsArray narrows an unknown x, or property, to unknown[] where
// Array.isArray(x) holds.
func (c *Checker) narrowIsArray(x syntax.Expr) []*Symbol {
	arr := &Type{Kind: KArray, Elem: Unknown}
	if m, ok := x.(*syntax.MemberExpr); ok {
		return c.narrowUnknownPath(m, arr)
	}
	id, ok := x.(*syntax.Ident)
	if !ok {
		return nil
	}
	sym := c.scope.lookup(id.Name)
	if sym == nil || sym.Type.Kind != KUnknown || len(sym.Type.Members) > 0 || !narrowable(sym) {
		return nil
	}
	v := *sym
	v.Type = arr
	v.NarrowedFrom = sym
	if sym.NarrowedFrom != nil {
		v.NarrowedFrom = sym.NarrowedFrom
	}
	return []*Symbol{&v}
}

// narrowLiteralEq narrows x where x === lit holds, of a literal: a
// string or one of strings is that string, and a value that may be null
// is not.
func (c *Checker) narrowLiteralEq(x, lit syntax.Expr) []*Symbol {
	if l, ok := lit.(*syntax.StringLit); ok {
		// candidate.mode === "local", of an unknown: that string.
		if m, ok := x.(*syntax.MemberExpr); ok {
			key, t := PathKey(m), c.Info.Types[m]
			if key == "" || t == nil || t.Kind != KUnknown || len(t.Members) != 0 {
				return nil
			}
			orig := &Symbol{Name: key, Kind: SymLocal, Type: t}
			return []*Symbol{{Name: key, Kind: SymLocal, Type: KeysOf(l.Value), NarrowedFrom: orig}}
		}
		if id, ok := x.(*syntax.Ident); ok {
			if sym := c.scope.lookup(id.Name); sym != nil && narrowable(sym) && sym.Type.Kind == KUnknown && len(sym.Type.Members) == 0 {
				view := *sym
				view.Type = KeysOf(l.Value)
				view.NarrowedFrom = sym
				if sym.NarrowedFrom != nil {
					view.NarrowedFrom = sym.NarrowedFrom
				}
				return []*Symbol{&view}
			}
		}
	}
	id, ok := x.(*syntax.Ident)
	if !ok {
		return nil
	}
	sym := c.scope.lookup(id.Name)
	if sym == nil || !narrowable(sym) {
		return nil
	}
	nn := NonNull(sym.Type)
	view := *sym
	if IsMixedUnion(nn) {
		// entry === "driver", of string | File: the string.
		var prim *Type
		switch lit.(type) {
		case *syntax.StringLit:
			prim = String
		case *syntax.NumberLit:
			prim = Number
		case *syntax.BoolLit:
			prim = Bool
		default:
			return nil
		}
		if !slices.ContainsFunc(nn.Members, func(m *Type) bool { return m.Kind == prim.Kind }) {
			return nil
		}
		nn = prim
	}
	switch l := lit.(type) {
	case *syntax.StringLit:
		if nn.Kind != KString || IsHTML(nn) {
			return nil
		}
		if nn.Keys != nil && !slices.Contains(nn.Keys, l.Value) {
			return nil
		}
		view.Type = KeysOf(l.Value)
	case *syntax.NumberLit, *syntax.BoolLit:
		if !IsMixedUnion(NonNull(sym.Type)) && sym.Type.Kind != KNullable || (nn.Kind != KNumber && nn.Kind != KBool) {
			return nil
		}
		view.Type = nn
	default:
		return nil
	}
	if Identical(view.Type, sym.Type) {
		return nil
	}
	view.NarrowedFrom = sym
	if sym.NarrowedFrom != nil {
		view.NarrowedFrom = sym.NarrowedFrom
	}
	return []*Symbol{&view}
}

// joinNarrowings is what a || b proves where it holds: the names both
// narrow, each of either type, when one type holds both.
func joinNarrowings(a, b []*Symbol) []*Symbol {
	var out []*Symbol
	for _, x := range a {
		for _, y := range b {
			if x.Name != y.Name {
				continue
			}
			switch {
			case Identical(x.Type, y.Type):
				out = append(out, x)
			case x.Type.Kind == KString && y.Type.Kind == KString && x.Type.Keys != nil && y.Type.Keys != nil:
				view := *x
				keys := slices.Clone(x.Type.Keys)
				for _, k := range y.Type.Keys {
					if !slices.Contains(keys, k) {
						keys = append(keys, k)
					}
				}
				view.Type = KeysOf(keys...)
				out = append(out, &view)
			}
		}
	}
	return out
}

func (c *Checker) narrowIdent(id *syntax.Ident) []*Symbol {
	sym := c.scope.lookup(id.Name)
	if sym == nil || sym.Type.Kind != KNullable {
		return nil
	}
	view := *sym
	view.Type = sym.Type.Elem
	view.NarrowedFrom = sym
	if sym.NarrowedFrom != nil {
		view.NarrowedFrom = sym.NarrowedFrom
	}
	return []*Symbol{&view}
}

// constRoot reports whether the path key a.b starts at a const.
func constRoot(c *Checker, key string) bool {
	root, _, _ := strings.Cut(key, ".")
	sym := c.scope.lookup(root)
	return sym != nil && sym.Const
}

// PathKey names a.b.c, a property reached through names only: "" for
// anything else.
func PathKey(e syntax.Expr) string {
	switch e := e.(type) {
	case *syntax.Ident:
		return e.Name
	case *syntax.MemberExpr:
		if e.Optional {
			return ""
		}
		if k := PathKey(e.X); k != "" {
			return k + "." + e.Name
		}
	}
	return ""
}

// chainKey is PathKey of an optional chain that holds, a?.b?.c or
// a?.b.c: once it is there, so is each part, read as a.b.c.
func chainKey(e syntax.Expr) string {
	if m, ok := e.(*syntax.MemberExpr); ok && (m.Optional || inChain(m.X)) {
		if k := chainKey(m.X); k != "" {
			return k + "." + m.Name
		}
		return ""
	}
	return PathKey(e)
}

// chainOperand is the optional chain x?.y of x?.y === lit, compared
// with a literal that is not null, a string, a number or a boolean, on
// either side; or nil.
func chainOperand(e *syntax.BinaryExpr) syntax.Expr {
	lit := func(x syntax.Expr) bool {
		switch x.(type) {
		case *syntax.StringLit, *syntax.NumberLit, *syntax.BoolLit:
			return true
		}
		return false
	}
	switch {
	case inChain(e.X) && lit(e.Y):
		return e.X
	case inChain(e.Y) && lit(e.X):
		return e.Y
	}
	return nil
}

// inChain reports a member read of an optional chain: a?.b, or a?.b.c.
func inChain(e syntax.Expr) bool {
	m, ok := e.(*syntax.MemberExpr)
	return ok && (m.Optional || inChain(m.X))
}

// narrowPath narrows a.b, a property, as narrowIdent narrows a name:
// the view, named by the path, says it is not null until something
// assigns the path or a name it starts with.
func (c *Checker) narrowPath(m *syntax.MemberExpr) []*Symbol {
	key := PathKey(m)
	t := c.Info.Types[m]
	info := c.Info.Members[m]
	if key == "" || t == nil || t.Kind != KNullable {
		return nil
	}
	if (info == nil || info.Field == nil) && !t.Elem.IsReference() {
		// m.groups, of a match: Go holds it as a pointer, nil when
		// it is not there, so a narrowed one is the same value.
		return nil
	}
	orig := &Symbol{Name: key, Kind: SymLocal, Type: t}
	return []*Symbol{{Name: key, Kind: SymLocal, Type: t.Elem, NarrowedFrom: orig}}
}

// narrowedMember reads a.b where a check narrowed it.
func (c *Checker) narrowedMember(e *syntax.MemberExpr, t *Type) *Type {
	if t == nil {
		// A property of a type being read when it is read, as one a
		// function's result reads through typeof.
		c.errorf(e.Pos, "GODE_TYPE_001", "the type of %s is not known here (a type that reads itself, through typeof or a function's result)", describe(e))
		return Invalid
	}
	if t.Kind == KUnknown {
		if key := PathKey(e); key != "" {
			if sym := c.scope.lookup(key); sym != nil && sym.NarrowedFrom != nil && (isPrimitive(sym.Type) || len(t.Members) == 0 && AsFromUnknown(sym.Type)) && Identical(sym.NarrowedFrom.Type, t) {
				if info := c.Info.Members[e]; info != nil {
					info.NarrowedTo = sym.Type
					return sym.Type
				}
			}
		}
		return t
	}
	if IsObjectUnion(t) {
		// profile.api, of a union a test narrowed (unionSubject): the
		// member, which Go asserts the any as, or the members.
		if key := PathKey(e); key != "" {
			if sym := c.scope.lookup(key); sym != nil && sym.NarrowedFrom != nil && Identical(sym.NarrowedFrom.Type, t) && sym.Type != t {
				if info := c.Info.Members[e]; info != nil && info.Field != nil {
					if sym.Type.Kind == KStruct {
						info.NarrowedTo = sym.Type
					}
					return sym.Type
				}
			}
		}
		return t
	}
	if t.Kind != KNullable {
		return t
	}
	key := PathKey(e)
	if key == "" {
		return t
	}
	sym := c.scope.lookup(key)
	info := c.Info.Members[e]
	if sym == nil || sym.NarrowedFrom == nil {
		return t
	}
	if info != nil && info.Absent {
		// claims.iat, a property it has not, where a typeof says it is
		// there: code that does not run.
		return sym.Type
	}
	if info == nil || info.Field == nil {
		if sym.Type.IsReference() && Identical(sym.Type, t.Elem) {
			return sym.Type
		}
		return t
	}
	if u := NonNull(t); IsMixedUnion(u) && !Identical(NonNull(sym.Type), u) {
		// typeof a.b narrowed string | Record | undefined: Go reads the
		// any as the member.
		info.NarrowedTo = sym.Type
		return sym.Type
	}
	info.Narrowed = true
	return sym.Type
}

// assignedIdent is x for x and for (x = v).
func assignedIdent(e syntax.Expr) (*syntax.Ident, bool) {
	if a, ok := e.(*syntax.AssignExpr); ok && a.Assign.Op == "=" {
		e = a.Assign.Target
	}
	id, ok := e.(*syntax.Ident)
	return id, ok
}

func isNullLit(e syntax.Expr) bool {
	_, ok := e.(*syntax.NullLit)
	return ok
}

// ---- names ----

var goReserved = map[string]bool{
	"break": true, "case": true, "chan": true, "const": true, "continue": true, "default": true,
	"defer": true, "else": true, "fallthrough": true, "for": true, "func": true, "go": true,
	"goto": true, "if": true, "import": true, "interface": true, "map": true, "package": true,
	"range": true, "return": true, "select": true, "struct": true, "switch": true, "type": true,
	"var": true, "nil": true, "true": true, "false": true, "iota": true, "len": true, "cap": true,
	"make": true, "new": true, "append": true, "copy": true, "delete": true, "panic": true,
	"recover": true, "print": true, "println": true, "close": true, "error": true, "string": true,
	"bool": true, "int": true, "float64": true, "any": true, "byte": true, "rune": true,
	"min": true, "max": true, "clear": true, "complex": true, "real": true, "imag": true,
	// packages and helpers the generated code imports or declares
	"context": true, "errgroup": true, "errors": true, "fmt": true, "json": true, "math": true,
	"strconv": true, "strings": true, "sync": true, "time": true, "utf16": true, "sort": true,
	"gopress": true, "http": true, "err": true, "ctx": true, "g": true, "gctx": true,
	"req": false, "res": false,
}

// goLocal turns a TypeScript identifier into a Go local name.
func goLocal(name string) string {
	if name == syntax.IteratorMethod {
		return "godeIterator"
	}
	out := make([]byte, 0, len(name))
	for i := 0; i < len(name); i++ {
		if name[i] == '$' {
			out = append(out, "_S"...)
			continue
		}
		if name[i] == '#' {
			// A #private static member of a class.
			out = append(out, "priv_"...)
			continue
		}
		out = append(out, name[i])
	}
	s := string(out)
	if s == "ctx" {
		// async functions take the Go context as ctx
		return "godeCtx"
	}
	if s == "_" {
		// const { ok: _, ...rest } = x: a name, which Go's _ is not.
		return "godeUnderscore"
	}
	if goReserved[s] {
		return s + "_"
	}
	return s
}

func goModuleVar(name string) string { return "mod" + names.Exported(goLocal(name)) }

// nilUndefined reports whether a written result type is T | undefined,
// without null.
func nilUndefined(te *syntax.TypeExpr) bool {
	if te == nil || te.Kind != syntax.TypeUnion {
		return false
	}
	undefined := false
	for _, m := range te.Members {
		if m.Kind == syntax.TypeName && m.Name == "null" {
			return false
		}
		undefined = undefined || m.Kind == syntax.TypeName && m.Name == "undefined"
	}
	return undefined
}

// keyType resolves keyof X, Pick<X, K> and Omit<X, K> in the declarations
// of a package, which are left for each call to resolve once it infers X
// and K. Before then, while X or K is unknown, they are unknown too.
func (c *Checker) keyType(te *syntax.TypeExpr) *Type {
	x := NonNull(c.resolveType(te.Args[0]))
	if te.Name == "keyof" {
		if x.Kind != KStruct {
			return String // any key of a record, or of an unknown type
		}
		keys := make([]string, len(x.Struct.Fields))
		for i, f := range x.Struct.Fields {
			keys[i] = f.Name
		}
		return KeysOf(keys...)
	}
	k := c.resolveType(te.Args[1])
	if x.Kind != KStruct || k.Kind != KString || k.Keys == nil {
		return Unknown
	}
	var fields []*Field
	for _, f := range x.Struct.Fields {
		if slices.Contains(k.Keys, f.Name) == (te.Name == "Pick") {
			fields = append(fields, f)
		}
	}
	return &Type{Kind: KStruct, Struct: &Struct{Fields: fields, Incomplete: x.Struct.Incomplete}}
}

// indexType resolves X[K] in the declarations of a package, as keyType
// does: the type of the property K names, or of the element of an array or
// record. Properties of different types are unknown.
func (c *Checker) indexType(te *syntax.TypeExpr) *Type {
	x := NonNull(c.resolveType(te.Elem))
	k := c.resolveType(te.Args[0])
	if lit := te.Args[0]; lit.Kind == syntax.TypeLiteral && strings.HasPrefix(lit.Name, `"`) {
		// T["start"]: the property named.
		if name, err := strconv.Unquote(lit.Name); err == nil {
			k = KeysOf(name)
		}
	}
	switch x.Kind {
	case KArray, KRecord:
		return x.Elem
	case KTuple:
		// Parameters<typeof f>[1]: the element at a literal index.
		if lit := te.Args[0]; lit.Kind == syntax.TypeLiteral {
			if i, err := strconv.Atoi(lit.Name); err == nil && i >= 0 && i < len(x.Members) {
				return x.Members[i]
			}
		}
		return Unknown
	case KStruct:
		if k.Kind == KString && k.Keys == nil {
			return Invalid // not a property name, which the call reports
		}
		if k.Kind != KString {
			return Unknown
		}
		var t *Type
		for _, key := range k.Keys {
			var ft *Type
			for _, f := range x.Struct.Fields {
				if f.Name == key {
					ft = f.Type
					if f.Optional {
						// T | undefined, as TypeScript reads it.
						ft = UndefOf(ft)
					}
				}
			}
			if ft == nil && x.Struct.Class != nil {
				// Client["ride"]["count"]: the method's function type.
				if args := c.prismaMethodArgs(x.Struct.Class); args != nil && slices.Contains(prisma.Actions, key) {
					// Parameters<Client["ride"]["count"]>[0]: the
					// arguments, whose where and data are the model's.
					// ReturnType<Client["ride"]["upsert"]>: the row it
					// gives, of no select, as Prisma's own types read it.
					result := Unknown
					if ps, model, suffix := prismaDelegate(x.Struct.Class); ps != nil && key != "aggregate" && key != "groupBy" {
						if te := parseTypeText(ps.Payload(model, key, nil, suffix)); te != nil {
							if rt := c.resolveType(te); rt.Kind != KInvalid {
								result = rt
							}
						}
					}
					ft = &Type{Kind: KFunc, Func: &Func{Params: []*Type{UndefOf(args)}, Result: result, Async: true}}
				} else if fi := x.Struct.Class.Method(key); fi != nil && fi.Type != nil {
					ft = &Type{Kind: KFunc, Func: fi.Type}
				} else {
					// Read before the class's members are declared: the
					// property's type or the method's signature, as written.
					for k := x.Struct.Class; k != nil && ft == nil; k = k.Parent {
						if k.Decl == nil {
							continue
						}
						for _, f := range k.Decl.Fields {
							if f.Name != key || f.Static || f.Private {
								continue
							}
							switch {
							case f.Type != nil:
								ft = c.resolveType(f.Type)
							case f.Value != nil:
								ft = c.literalType(f.Value)
							}
							if ft != nil && f.Optional {
								ft = UndefOf(ft)
							}
							break
						}
						for _, m := range k.Decl.Methods {
							if ft != nil {
								break
							}
							if m.Name == key && !m.Static && m.Kind == "method" && len(m.TypeParams) == 0 {
								ft = &Type{Kind: KFunc, Func: c.signature(m.Pos, m.Name, m.Params, m.Result, m.Async, false)}
								break
							}
						}
					}
				}
			}
			if ft == nil {
				return Invalid // not a property, which the call reports
			}
			if t != nil && !Identical(t, ft) {
				return Unknown
			}
			t = ft
		}
		if t != nil {
			return t
		}
	}
	return Unknown
}

// never is the type of a branch of a conditional type that gode cannot
// represent, as object in lodash's PartialShallow<T>: a mapped type leaves
// out the properties of that type.
var never = &Type{Kind: KInvalid}

// mappedType resolves { [P in keyof T]?: ... } in the declarations of a
// package, a property per key, once a call infers T. A property whose type
// is never is left out.
func (c *Checker) mappedType(te *syntax.TypeExpr) *Type {
	if e := te.Elem; e.Kind == syntax.TypeName && e.Name == "keyof" && len(e.Args) == 1 {
		// Mapped over the keys of a string, number or boolean, as
		// PartialShallow<number>, it is that type.
		if x := c.resolveType(e.Args[0]); isPrimitive(x) {
			return x
		}
	}
	keys := c.resolveType(te.Elem)
	if keys.Kind != KString || keys.Keys == nil {
		return Unknown // T is not inferred yet
	}
	// Over keyof X, each property keeps X's optionality.
	var from *Struct
	if e := te.Elem; e.Kind == syntax.TypeName && e.Name == "keyof" && len(e.Args) == 1 {
		if x := NonNull(c.resolveType(e.Args[0])); x.Kind == KStruct {
			from = x.Struct
		}
	}
	saved := c.typeArgs
	defer func() { c.typeArgs = saved }()
	c.inMapped++
	defer func() { c.inMapped-- }()
	var fields []*Field
	for _, key := range keys.Keys {
		args := map[string]*Type{}
		for k, v := range saved {
			args[k] = v
		}
		args[te.Name] = KeysOf(key)
		c.typeArgs = args
		t := c.resolveType(te.Result)
		if t == never {
			continue
		}
		optional := te.MapOptional == 1
		if te.MapOptional == 0 && from != nil {
			for _, f := range from.Fields {
				optional = optional || f.Name == key && f.Optional
			}
		}
		fields = append(fields, &Field{Name: key, GoName: names.Exported(key), Type: t, Optional: optional})
	}
	return &Type{Kind: KStruct, Struct: &Struct{Fields: fields}}
}

// conditionalType resolves C extends E ? A : B in the declarations of a
// package, once C is known.
func (c *Checker) conditionalType(te *syntax.TypeExpr) *Type {
	t := c.resolveType(te.Elem)
	switch t.Kind {
	case KUnknown:
		return Unknown // C is not inferred yet
	case KInvalid:
		return Invalid
	}
	if te.Name == "distribute" {
		return c.distribute(te, t)
	}
	if t.Kind == KNullable && te.Elem.TypeVar {
		// T extends ... over T = X | null is distributed, as in
		// TypeScript: the branch for X, and for null, joined when one
		// of them is never or null.
		// In a branch, T is the member it took.
		x, xs := c.pickBranch(te, t.Elem)
		n, ns := c.pickBranch(te, Null)
		xs, ns = withVar(xs, te.Elem.Name, t.Elem), withVar(ns, te.Elem.Name, Null)
		switch {
		case isNever(n):
			return c.resolveBranch(te, x, xs, t.Elem)
		case isNever(x):
			return c.resolveBranch(te, n, ns, Null)
		}
		xt, nt := c.resolveBranch(te, x, xs, t.Elem), c.resolveBranch(te, n, ns, Null)
		switch {
		case nt.Kind == KNull && xt.Kind != KInvalid:
			return NullableOf(xt)
		case Identical(xt, nt):
			return xt
		}
	}
	branch, bind := c.pickBranch(te, t)
	return c.resolveBranch(te, branch, bind, t)
}

// programConditional is the conditional type te of the program as the
// checker reads one of a declaration file: each infer X in its extends
// type a variable X of it.
func programConditional(te *syntax.TypeExpr) *syntax.TypeExpr {
	out := *te
	var names []string
	var lower func(t *syntax.TypeExpr) *syntax.TypeExpr
	lower = func(t *syntax.TypeExpr) *syntax.TypeExpr {
		if t == nil {
			return nil
		}
		if t.Kind == syntax.TypeName && t.Name == "infer" && len(t.Args) == 1 {
			names = append(names, t.Args[0].Name)
			return &syntax.TypeExpr{Pos: t.Pos, Kind: syntax.TypeName, Name: t.Args[0].Name, TypeVar: true}
		}
		cp := *t
		cp.Elem, cp.Result = lower(t.Elem), lower(t.Result)
		cp.Args = lowerList(t.Args, lower)
		cp.Members = lowerList(t.Members, lower)
		if len(t.Params) > 0 {
			cp.Params = make([]*syntax.Param, len(t.Params))
			for i, p := range t.Params {
				pc := *p
				pc.Type = lower(p.Type)
				cp.Params[i] = &pc
			}
		}
		if len(t.Fields) > 0 {
			cp.Fields = make([]*syntax.Field, len(t.Fields))
			for i, f := range t.Fields {
				fc := *f
				fc.Type = lower(f.Type)
				cp.Fields[i] = &fc
			}
		}
		return &cp
	}
	out.Args = []*syntax.TypeExpr{lower(te.Args[0])}
	if len(names) > 0 && len(te.TypeParams) == 0 {
		out.TypeParams = make([]*syntax.TypeParam, len(names))
		for i, n := range names {
			out.TypeParams[i] = &syntax.TypeParam{Name: n}
		}
	}
	return &out
}

func lowerList(ts []*syntax.TypeExpr, lower func(*syntax.TypeExpr) *syntax.TypeExpr) []*syntax.TypeExpr {
	if len(ts) == 0 {
		return ts
	}
	out := make([]*syntax.TypeExpr, len(ts))
	for i, t := range ts {
		out[i] = lower(t)
	}
	return out
}

// pickBranch returns the branch of a conditional type that t takes, and
// what its infer variables bind.
func (c *Checker) pickBranch(te *syntax.TypeExpr, t *Type) (*syntax.TypeExpr, map[string]*Type) {
	if len(te.TypeParams) == 0 {
		if c.extends(t, te.Args[0]) {
			return te.Members[0], nil
		}
		return te.Members[1], nil
	}
	vars := map[string]bool{}
	for _, tp := range te.TypeParams {
		vars[tp.Name] = true
	}
	bind := map[string]*Type{}
	if c.match(t, te.Args[0], vars, bind) {
		for _, tp := range te.TypeParams {
			if bind[tp.Name] == nil {
				// infer D extends Date that nothing binds is its
				// constraint, as in TypeScript.
				bind[tp.Name] = Unknown
				if tp.Constraint != nil {
					if ct := c.resolveType(tp.Constraint); ct.Kind != KInvalid {
						bind[tp.Name] = ct
					}
				}
			}
		}
		return te.Members[0], bind
	}
	return te.Members[1], nil
}

// distribute resolves Exclude<T, U> or Extract<T, U> over t, a member at a
// time: gode_member in the branches is the member.
func (c *Checker) distribute(te *syntax.TypeExpr, t *Type) *Type {
	members := []*Type{t}
	if t.Kind == KNullable {
		members = []*Type{t.Elem, Null}
	}
	var out []*Type
	c.inDistribute++
	for _, m := range members {
		b, bind := c.pickBranch(te, m)
		if isNever(b) {
			continue
		}
		// A never deeper down drops the member.
		if r := c.resolveBranch(te, b, withVar(bind, "gode_member", m), m); r != never {
			out = append(out, r)
		}
	}
	c.inDistribute--
	switch {
	case len(out) == 0:
		return c.resolveBranch(te, named0("never"), nil, t)
	case len(out) == 1, Identical(out[0], out[1]):
		return out[0]
	case out[1].Kind == KNull:
		return NullableOf(out[0])
	}
	c.errorf(te.Pos, "GODE_TYPE_001", "this conditional type is %s | %s here, which gode cannot represent", out[0], out[1])
	return Invalid
}

// undefOnly reports whether a union names undefined and not null.
func undefOnly(te *syntax.TypeExpr) bool {
	undef := false
	for _, m := range te.Members {
		if m.Kind == syntax.TypeName && m.Name == "null" {
			return false
		}
		undef = undef || m.Kind == syntax.TypeName && m.Name == "undefined"
	}
	return undef
}

// nullOnly reports whether the union te has null and not undefined (nor
// void): T | null as written.
func nullOnly(te *syntax.TypeExpr) bool {
	null := false
	for _, m := range te.Members {
		if m.Kind == syntax.TypeName && (m.Name == "undefined" || m.Name == "void") {
			return false
		}
		null = null || m.Kind == syntax.TypeName && m.Name == "null"
	}
	return null
}

func named0(name string) *syntax.TypeExpr { return &syntax.TypeExpr{Kind: syntax.TypeName, Name: name} }

// withVar returns bind with name bound to t as well.
func withVar(bind map[string]*Type, name string, t *Type) map[string]*Type {
	out := map[string]*Type{name: t}
	for k, v := range bind {
		out[k] = v
	}
	return out
}

func isNever(b *syntax.TypeExpr) bool {
	return b.Kind == syntax.TypeName && b.Name == "never" && len(b.Args) == 0
}

// resolveBranch resolves the branch of a conditional type that t took,
// with its infer variables bound.
func (c *Checker) resolveBranch(te, branch *syntax.TypeExpr, bind map[string]*Type, t *Type) *Type {
	if isNever(branch) {
		if c.inMapped > 0 || c.inDistribute > 0 {
			return never
		}
		c.errorf(te.Pos, "GODE_TYPE_001", "this conditional type is %s here, which gode cannot represent", t)
		return Invalid
	}
	if len(bind) == 0 {
		return c.resolveType(branch)
	}
	saved := c.typeArgs
	args := map[string]*Type{}
	for k, v := range saved {
		args[k] = v
	}
	for k, v := range bind {
		args[k] = v
	}
	c.typeArgs = args
	defer func() { c.typeArgs = saved }()
	return c.resolveType(branch)
}

// match reports whether t has the shape of the written type p, binding
// the infer variables vars in it: T extends (infer U)[] matches string[]
// with U = string.
func (c *Checker) match(t *Type, p *syntax.TypeExpr, vars map[string]bool, bind map[string]*Type) bool {
	if !mentionsVar(p, vars) {
		return c.extends(t, p)
	}
	switch p.Kind {
	case syntax.TypeName:
		switch {
		case vars[p.Name] && len(p.Args) == 0:
			if prev := bind[p.Name]; prev != nil && !Identical(prev, t) {
				return false
			}
			bind[p.Name] = t
			return true
		case p.Name == "Array" && len(p.Args) == 1:
			return t.Kind == KArray && c.match(t.Elem, p.Args[0], vars, bind)
		case p.Name == "Record" && len(p.Args) == 2:
			return t.Kind == KRecord && c.match(t.Elem, p.Args[1], vars, bind)
		case c.typeModule == "" && p.Name == "Promise" && len(p.Args) == 1:
			// Promise<infer U> of a promise's type, which gode reads as
			// what it resolves to.
			return c.match(t, p.Args[0], vars, bind)
		case c.typeModule == "" && c.resultTypes[p.Name] != "" && len(p.Args) == 2:
			// ResultAsync<infer V, E> of a ResultAsync, Result<V, E> of a
			// Result.
			if !IsResultLike(t) || IsResultAsync(t) != (c.resultTypes[p.Name] == "ResultAsync") {
				return false
			}
			return c.match(t.Members[0], p.Args[0], vars, bind) && c.match(t.Members[1], p.Args[1], vars, bind)
		}
		// Box<infer U> against an instance of Box.
		nt := c.named[npmTypeKey(c.typeModule, p.Name)]
		if nt == nil || len(nt.decl.TypeParams) == 0 {
			return false
		}
		var of *namedType
		var args []*Type
		switch t.Kind {
		case KStruct:
			of, args = t.Struct.Of, t.Struct.Args
		case KHandle:
			of, args = t.Class.Of, t.Class.Args
		}
		if of != nt {
			return false
		}
		for i, a := range p.Args {
			if i >= len(args) || !c.match(args[i], a, vars, bind) {
				return false
			}
		}
		return true
	case syntax.TypeArray:
		return t.Kind == KArray && c.match(t.Elem, p.Elem, vars, bind)
	case syntax.TypeTuple:
		if t.Kind != KTuple || len(t.Members) != len(p.Params) {
			return false
		}
		for i, pp := range p.Params {
			if !c.match(NonNullIf(t.Members[i], pp.Optional), pp.Type, vars, bind) {
				return false
			}
		}
		return true
	case syntax.TypeObject:
		if t.Kind != KStruct {
			return false
		}
		for _, pf := range p.Fields {
			var sf *Field
			for _, f := range t.Struct.Fields {
				if f.Name == pf.Name {
					sf = f
				}
			}
			if sf == nil {
				if pf.Optional {
					continue
				}
				return false
			}
			ft := sf.Type
			if sf.Optional && !pf.Optional {
				return false
			}
			if !c.match(ft, pf.Type, vars, bind) {
				return false
			}
		}
		return true
	case syntax.TypeFunc:
		if t.Kind != KFunc {
			return false
		}
		for i, pp := range p.Params {
			if i < len(t.Func.Params) && !c.match(t.Func.Params[i], pp.Type, vars, bind) {
				return false
			}
		}
		if p.Result != nil && t.Func.Result != nil {
			return c.match(t.Func.Result, p.Result, vars, bind)
		}
		return true
	case syntax.TypeUnion:
		// infer U | null: U is what is left of t without null.
		var rest []*syntax.TypeExpr
		for _, m := range p.Members {
			if !(m.Kind == syntax.TypeName && (m.Name == "null" || m.Name == "undefined")) {
				rest = append(rest, m)
			}
		}
		return len(rest) == 1 && c.match(NonNull(t), rest[0], vars, bind)
	}
	return false
}

// extends reports whether t extends the written type target, as a
// conditional type asks.
func (c *Checker) extends(t *Type, target *syntax.TypeExpr) bool {
	if target.Kind == syntax.TypeName && len(target.Args) == 0 {
		switch target.Name {
		case "object":
			switch t.Kind {
			case KStruct, KArray, KRecord, KHandle, KFunc, KError, KDate, KMap, KSet:
				return true
			}
			return false
		case "Function":
			return t.Kind == KFunc
		case "unknown", "any":
			return true
		case "never":
			return false
		case "null", "undefined":
			return t.Kind == KNull
		}
	}
	if target.Kind == syntax.TypeTuple {
		// [T] extends [never]: element by element.
		if t.Kind != KTuple || len(t.Members) != len(target.Params) {
			return false
		}
		for i, p := range target.Params {
			if !c.extends(t.Members[i], p.Type) {
				return false
			}
		}
		return true
	}
	want := c.resolveType(target)
	return want.Kind != KInvalid && Assignable(t, want)
}

// nonNullAssign tells whether a leaves its target not null: x = v with v
// not null, or x += v.
func nonNullAssign(c *Checker, a *syntax.AssignStmt) bool {
	if a.Op != "=" {
		return true
	}
	t := c.Info.Types[a.Value]
	return t != nil && t.Kind != KNullable && t.Kind != KNull && t.Kind != KInvalid && t.Kind != KUnknown
}

// funcGoNames gives the functions of files their Go names: exported, and
// apart when two would be the same, as quickAdd and QuickAdd: the one
// written as Go writes it keeps it, the others have Fn added.
func funcGoNames(files []*syntax.File) (map[string]bool, map[string]string) {
	byGo := map[string][]string{}
	seen := map[string]bool{}
	for _, f := range files {
		for _, fd := range f.Funcs {
			if fd.Name == "" || seen[fd.Name] {
				continue
			}
			seen[fd.Name] = true
			g := names.Exported(fd.Name)
			byGo[g] = append(byGo[g], fd.Name)
		}
	}
	taken := map[string]bool{}
	for g := range byGo {
		taken[g] = true
	}
	goNames := map[string]string{}
	for g, ts := range byGo {
		if len(ts) == 1 {
			goNames[ts[0]] = g
			continue
		}
		sort.Slice(ts, func(i, j int) bool {
			if (ts[i] == g) != (ts[j] == g) {
				return ts[i] == g
			}
			return ts[i] < ts[j]
		})
		goNames[ts[0]] = g
		for _, t := range ts[1:] {
			n := g + "Fn"
			for i := 2; taken[n]; i++ {
				n = g + "Fn" + itoa(i)
			}
			taken[n] = true
			goNames[t] = n
		}
	}
	return taken, goNames
}

// funcGoName is the Go name of the program's function name.
func (c *Checker) funcGoName(name string) string {
	if g, ok := c.funcGo[name]; ok {
		return g
	}
	return names.Exported(name)
}

// typeGoName is the Go name of a type or class of the program: T added
// when a function has its name.
func (c *Checker) typeGoName(name string) string {
	goName := names.Exported(goLocal(name))
	if c.funcGoNames[goName] {
		goName += "T"
	}
	return goName
}

// loopLabel is a labeled loop being checked: depth is the loop depth in
// it, do marks a do...while.
type loopLabel struct {
	stmt  *syntax.LabeledStmt
	depth int
	do    bool
}

// labeledJump checks break label and continue label, which Go writes as
// they are, or as goto to a do...while's condition.
func (c *Checker) labeledJump(s syntax.Stmt, label string, isContinue bool) {
	if c.fn == nil {
		c.errorf(s.StmtPos(), "GODE_BIND_002", "unknown label %q", label)
		return
	}
	for i := len(c.fn.labels) - 1; i >= 0; i-- {
		l := c.fn.labels[i]
		if l.stmt.Label != label {
			continue
		}
		for _, d := range append(append([]int{}, c.fn.loopAtTry...), c.fn.loopAtFinally...) {
			if d >= l.depth {
				c.errorf(s.StmtPos(), "GODE_SUBSET_001", "break and continue to a label cannot leave a try block yet")
				return
			}
		}
		use := c.Info.Labels[l.stmt]
		if isContinue {
			use.Continue = true
		} else {
			use.Break = true
		}
		use.Do = l.do
		c.Info.Labels[l.stmt] = use
		return
	}
	c.errorf(s.StmtPos(), "GODE_BIND_002", "unknown label %q", label)
}

// LabelUse tells whether a label is broken out of or continued, and of a
// do...while, whose continue Go writes as goto to its condition.
type LabelUse struct{ Break, Continue, Do bool }

// yield checks yield x, or yield* xs, in a generator: a statement of its
// own, outside try blocks.
func (c *Checker) yield(y *syntax.YieldExpr) {
	if c.fn == nil || c.fn.yields == nil {
		c.errorf(y.Pos, "GODE_SUBSET_001", "yield is only supported in a function* declaration")
		if y.X != nil {
			c.expr(y.X, nil)
		}
		return
	}
	if c.fn.tryDepth > 0 || c.fn.finallyDepth > 0 {
		c.errorf(y.Pos, "GODE_SUBSET_001", "yield inside try is not supported yet")
	}
	want := c.fn.yields
	if y.X == nil {
		if want.Kind != KNullable && want.Kind != KInvalid {
			c.errorf(y.Pos, "GODE_TYPE_002", "yield needs a %s", want)
		}
		return
	}
	if y.Delegate {
		t := c.expr(y.X, nil)
		y.X, t = c.iterable(y.X, t)
		switch t.Kind {
		case KArray, KSet, KIter:
			if !Assignable(t.Elem, want) {
				c.errorf(y.X.ExprPos(), "GODE_TYPE_002", "yield* needs values of type %s, got %s", want, t)
			}
		case KInvalid:
		default:
			c.errorf(y.X.ExprPos(), "GODE_SUBSET_001", "yield* needs an array, a Set or an iterator, got %s", t)
		}
		return
	}
	c.want(y.X, c.expr(y.X, want), want)
}

// nullCheckedNames are the names compared with null or undefined (===,
// !==, ==, !=), tested with typeof x === "undefined", or the left side
// of ??, anywhere in the files.
func nullCheckedNames(files []*syntax.File) (map[string]bool, map[string]bool) {
	out, truth := map[string]bool{}, map[string]bool{}
	name := func(e syntax.Expr) string {
		if u, ok := e.(*syntax.UnaryExpr); ok && u.Op == "typeof" {
			e = u.X
		}
		if id, ok := e.(*syntax.Ident); ok {
			return id.Name
		}
		return ""
	}
	nullish := func(e syntax.Expr) bool {
		if s, ok := e.(*syntax.StringLit); ok {
			return s.Value == "undefined"
		}
		_, ok := e.(*syntax.NullLit)
		return ok
	}
	for _, f := range files {
		syntax.Walk(f, func(n any) bool {
			switch n := n.(type) {
			case *syntax.UnaryExpr:
				if id, ok := n.X.(*syntax.Ident); ok && n.Op == "!" {
					truth[id.Name] = true
				}
			case *syntax.IfStmt:
				if id, ok := n.Cond.(*syntax.Ident); ok {
					truth[id.Name] = true
				}
			}
			b, ok := n.(*syntax.BinaryExpr)
			if !ok {
				return true
			}
			switch b.Op {
			case "===", "!==", "==", "!=":
				if nullish(b.Y) && name(b.X) != "" {
					out[name(b.X)] = true
				}
				if nullish(b.X) && name(b.Y) != "" {
					out[name(b.Y)] = true
				}
			case "??":
				if id, ok := b.X.(*syntax.Ident); ok {
					out[id.Name] = true
				}
			}
			return true
		})
	}
	return out, truth
}

// Hoist is a value computed once into a variable of its own.
type Hoist struct {
	Sym   *Symbol
	Value syntax.Expr
}

// extendFields gives the properties of an interface that extends
// others: theirs, in order, then its own, which may declare one of theirs
// again.
func (c *Checker) extendFields(st *Struct, td *syntax.TypeDecl, own []*Field) []*Field {
	if len(td.Extends) == 0 {
		return own
	}
	var fields []*Field
	var first *Struct
	for _, te := range td.Extends {
		if te.Kind == syntax.TypeName && len(te.Args) == 0 {
			if nt := c.named[te.Name]; nt != nil && nt.busy && nt.resolved != nil && nt.resolved.Kind == KStruct {
				// It is being resolved, and names this interface: its
				// properties come once it is.
				if c.lateExtends == nil {
					c.lateExtends = map[string][]lateExtend{}
				}
				c.lateExtends[te.Name] = append(c.lateExtends[te.Name], lateExtend{st, td, own})
			}
		}
	}
	for i, te := range td.Extends {
		t := c.resolveType(te)
		if i == 0 && t.Kind == KStruct && t.Struct.Name != "" && t.Struct.GoName != "" && !t.Struct.Variant && !t.Struct.External && t.Struct.Class == nil && len(t.Struct.Fields) > 0 {
			first = t.Struct
		}
		if t.Kind == KInvalid {
			continue
		}
		if t.Kind == KRecord && t.Elem.Kind == KUnknown && len(t.Elem.Members) == 0 {
			// interface Payload extends Record<string, unknown> { ... }:
			// the object of its properties, as an index signature of
			// unknown beside them is.
			continue
		}
		if t.Kind != KStruct || t.Struct.External || t.Struct.Class != nil && t.Struct.Class.Hierarchy() {
			c.errorf(te.Pos, "GODE_TYPE_001", "an interface can only extend object types, not %s", t)
			continue
		}
		fields = mergeFields(fields, t.Struct.Fields)
	}
	out := mergeFields(fields, own)
	if first != nil {
		// Embedded when its properties lead, as it has them.
		st.Embeds = first
		for i, f := range first.Fields {
			g := out[i]
			if g.Name != f.Name || g.Optional != f.Optional || !Identical(g.Type, f.Type) || f.Private {
				st.Embeds = nil
				break
			}
		}
	}
	return out
}

// lateExtend is an interface whose fields wait for those of an interface
// it extends (Checker.lateExtends).
type lateExtend struct {
	st  *Struct
	td  *syntax.TypeDecl
	own []*Field
}

// mergeFields adds the properties more to base: a property base has
// takes its place.
// uniqueGoNames gives each property of an object type a Go name of its
// own: _count and count, of Prisma's where input of a model with a count,
// are both Count, so the later is Count_.
func uniqueGoNames(fields []*Field) {
	seen := make(map[string]bool, len(fields))
	for _, f := range fields {
		if f.GoName == "" {
			continue
		}
		for seen[f.GoName] {
			f.GoName += "_"
		}
		seen[f.GoName] = true
	}
}

func mergeFields(base, more []*Field) []*Field {
	out := slices.Clone(base)
	for _, f := range more {
		if f.Private {
			continue
		}
		g := *f
		if i := slices.IndexFunc(out, func(o *Field) bool { return o.Name == f.Name }); i >= 0 {
			out[i] = &g
		} else {
			out = append(out, &g)
		}
	}
	return out
}

// literalKeys reads the property names "a" | "b" (or a type naming them,
// or keyof X) as written, nil when te is not such names.
func (c *Checker) literalKeys(te *syntax.TypeExpr) []string {
	switch te.Kind {
	case syntax.TypeLiteral:
		if s, err := strconv.Unquote(te.Name); err == nil && len(te.Name) > 0 && te.Name[0] == '"' {
			return []string{s}
		}
		if len(te.Name) > 0 && te.Name[0] == '\'' {
			return []string{te.Name[1 : len(te.Name)-1]}
		}
	case syntax.TypeUnion:
		var out []string
		for _, m := range te.Members {
			ks := c.literalKeys(m)
			if ks == nil {
				return nil
			}
			out = append(out, ks...)
		}
		return out
	case syntax.TypeName:
		if t := c.resolveType(te); t.Kind == KString && t.Keys != nil {
			return t.Keys
		}
		if nt := c.named[te.Name]; nt != nil && len(te.Args) == 0 && len(nt.decl.TypeParams) == 0 && nt.decl.Type != nil {
			return c.literalKeys(nt.decl.Type)
		}
	}
	return nil
}

// markNoReturn marks the calls, as statements, of the functions that
// return never.
func markNoReturn(files []*syntax.File) {
	never := map[string]bool{}
	for _, f := range files {
		for _, fd := range f.Funcs {
			if r := fd.Result; r != nil && r.Kind == syntax.TypeName && r.Name == "never" && len(fd.TypeParams) == 0 {
				never[fd.Name] = true
			}
		}
	}
	if len(never) == 0 {
		return
	}
	for _, f := range files {
		syntax.Walk(f, func(n any) bool {
			if s, ok := n.(*syntax.ExprStmt); ok {
				x := s.X
				if a, ok := x.(*syntax.AwaitExpr); ok {
					x = a.X
				}
				if call, ok := x.(*syntax.CallExpr); ok {
					if id, ok := call.Fn.(*syntax.Ident); ok && never[id.Name] {
						s.NoReturn = true
					}
				}
			}
			return true
		})
	}
}

// goBasic0 reports whether t is a string, a number or a boolean.
func goBasic0(t *Type) bool {
	return t.Kind == KString || t.Kind == KNumber || t.Kind == KBool
}

// clientProps is the type of the props of a client component as the
// server holds them: a function prop holds a server action, which crosses
// as a reference (Field.Action), as in Next.js. It reports the props the
// server cannot send, which the browser gets as JSON.
func (c *Checker) clientProps(pos syntax.Pos, name string, props *Type) *Type {
	t := NonNull(props)
	if t.Kind != KStruct {
		return props
	}
	var fields []*Field
	actions := false
	for _, f := range t.Struct.Fields {
		ft := NonNull(f.Type)
		switch ft.Kind {
		case KFunc:
			switch r := NonNull(ft.Func.Result); {
			case r.Kind == KVoid || r.Kind == KUnknown:
			case !ft.Func.Async:
				c.errorf(pos, "GODE_SUBSET_001", "the prop %s of the client component %s is a function returning %s; a function prop holds a server action, an async function", f.Name, name, r)
			case r.Kind == KFunc || r.Kind == KGo || r.Kind == KLib || r.Kind == KHandle || r.Kind == KDate || r.Kind == KMap || r.Kind == KSet || r.Kind == KRegExp:
				c.errorf(pos, "GODE_SUBSET_001", "the prop %s of the client component %s is a server action returning %s, which the browser gets only as JSON", f.Name, name, r)
			}
			nf := *f
			nf.Type, nf.Action = String, true
			if f.Optional || f.Type.Kind == KNullable {
				nf.Type = NullableOf(String)
			}
			fields = append(fields, &nf)
			actions = true
			continue
		case KGo, KLib, KHandle, KError, KDate, KMap, KSet, KRegExp:
			c.errorf(pos, "GODE_SUBSET_001", "the prop %s of the client component %s is %s, which gonext sends to the browser only as JSON: pass it as strings, numbers, arrays or objects", f.Name, name, ft)
		}
		fields = append(fields, f)
	}
	if !actions {
		return props
	}
	out := &Type{Kind: KStruct, Struct: &Struct{Fields: fields}}
	if props.Kind == KNullable {
		return NullableOf(out)
	}
	return out
}

// unwrittenValue reports whether a value of type t, reached from a module
// constant only read, never changes: strings, numbers and booleans, and
// arrays, tuples, unions and plain objects of them whose fields (and
// arrays) the program never assigns or changes, of any object.
func (c *Checker) unwrittenValue(t *Type) bool { return c.unwritten(t, false, 0) }

// unwrittenFields is unwrittenValue for the fields of a module constant
// only read, which nothing reaches to assign but through it.
func (c *Checker) unwrittenFields(st *Struct) bool {
	return c.unwritten(&Type{Kind: KStruct, Struct: st}, true, 0)
}

func (c *Checker) unwritten(t *Type, top bool, depth int) bool {
	t = NonNull(t)
	if depth > 8 {
		return false
	}
	switch t.Kind {
	case KString, KNumber, KBool:
		return true
	case KArray:
		if !top && c.writtenFields["[]"] {
			return false
		}
		return c.unwritten(t.Elem, false, depth+1)
	case KTuple, KOneOf:
		for _, m := range t.Members {
			if !c.unwritten(m, false, depth+1) {
				return false
			}
		}
		return true
	case KStruct:
		if t.Struct.Class != nil || t.Struct.External || !top && c.writtenFields["*"] {
			return false
		}
		for _, f := range t.Struct.Fields {
			if !top && c.writtenFields[f.Name] || !c.unwritten(f.Type, false, depth+1) {
				return false
			}
		}
		return true
	}
	return false
}

// topFunc is a function declared at the top level, and its file.
type topFunc struct {
	decl *syntax.FuncDecl
	path string
}

// declareEarly declares the top-level function name before the others,
// as typeof name in a type that is resolved first asks; false if there
// is none.
func (c *Checker) declareEarly(name string) bool {
	tf, ok := c.topFuncs[name]
	if !ok || c.module.syms[name] != nil || tf.decl.Declare {
		return false
	}
	if c.earlyFuncs == nil {
		c.earlyFuncs = map[*syntax.FuncDecl]bool{}
	}
	c.earlyFuncs[tf.decl] = true
	saved := c.path
	c.path = tf.path
	c.declareFunc(tf.decl)
	c.path = saved
	return true
}

type topVar struct {
	stmt *syntax.VarStmt
	path string
	busy bool
	done bool
}

// libSet is the libraries a program imports, as gopress and zod: each
// serves what it knows.
type libSet []Library

func addLib(used Library, lib Library) Library {
	switch u := used.(type) {
	case nil:
		return lib
	case libSet:
		for _, l := range u {
			if l == lib {
				return u
			}
		}
		return append(u, lib)
	}
	if used == lib {
		return used
	}
	return libSet{used, lib}
}

func (s libSet) Bind(c *Checker, imp *syntax.Import) bool { return false }

func (s libSet) TypeNamed(name string) (*Type, bool) {
	for _, l := range s {
		if t, ok := l.TypeNamed(name); ok {
			return t, true
		}
	}
	return nil, false
}

func (s libSet) Member(c *Checker, e *syntax.MemberExpr, recv *Type) (*Type, bool) {
	for _, l := range s {
		if t, ok := l.Member(c, e, recv); ok {
			return t, true
		}
	}
	return nil, false
}

func (s libSet) Call(c *Checker, call *syntax.CallExpr, recv *Type, method string) (*Type, bool) {
	for _, l := range s {
		if t, ok := l.Call(c, call, recv, method); ok {
			return t, true
		}
	}
	return nil, false
}

func (s libSet) Index(c *Checker, e *syntax.IndexExpr, recv *Type) (*Type, bool) {
	for _, l := range s {
		if ix, ok := l.(interface {
			Index(*Checker, *syntax.IndexExpr, *Type) (*Type, bool)
		}); ok {
			if t, ok := ix.Index(c, e, recv); ok {
				return t, true
			}
		}
	}
	return nil, false
}

func (s libSet) TopLevel(c *Checker, stmt syntax.Stmt) bool {
	for _, l := range s {
		if l.TopLevel(c, stmt) {
			return true
		}
	}
	return false
}

func (s libSet) Finish(c *Checker) {
	for _, l := range s {
		l.Finish(c)
	}
}

// readsVarType reports whether te has typeof a module variable of no
// annotation whose type its value gives, other than a schema or literal:
// Parameters<typeof originalPost>, read once the variable is.
func (c *Checker) readsVarType(te *syntax.TypeExpr) bool {
	if te == nil {
		return false
	}
	if te.Kind == syntax.TypeQuery && len(te.Args) == 0 && !strings.Contains(te.Name, ".") {
		if top := c.topVars[te.Name]; top != nil && top.stmt.Type == nil && top.stmt.Value != nil && !c.isZodExpr(top.stmt.Value) && c.literalType(top.stmt.Value) == nil && !pureLiteral(top.stmt.Value, 0) {
			if _, isFunc := c.topFuncs[te.Name]; !isFunc {
				return true
			}
		}
	}
	if c.readsVarType(te.Elem) || c.readsVarType(te.Result) {
		return true
	}
	for _, list := range [][]*syntax.TypeExpr{te.Args, te.Members} {
		for _, t := range list {
			if c.readsVarType(t) {
				return true
			}
		}
	}
	for _, p := range te.Params {
		if c.readsVarType(p.Type) {
			return true
		}
	}
	for _, f := range te.Fields {
		if c.readsVarType(f.Type) {
			return true
		}
	}
	return false
}

// isZodLazy reports a call z.lazy(...).
func isZodLazy(e syntax.Expr) bool {
	call, ok := e.(*syntax.CallExpr)
	if !ok {
		return false
	}
	m, ok := call.Fn.(*syntax.MemberExpr)
	return ok && m.Name == "lazy"
}

// ctorParameters is ConstructorParameters<typeof C> of a class C of the
// program, its members declared or not yet: the tuple of its
// constructor's parameters, or nil.
func (c *Checker) ctorParameters(te *syntax.TypeExpr) *Type {
	q := te.Args[0]
	var ci *ClassInfo
	if q.Kind == syntax.TypeQuery && len(q.Args) == 0 {
		ci = c.classes[q.Name]
	}
	if ci == nil {
		mark := len(c.diags)
		x := NonNull(c.resolveType(q))
		c.diags = c.diags[:mark]
		if x.Kind != KClassRef || x.Ref == nil {
			return nil
		}
		ci = x.Ref.Class
		if ci == nil {
			ci = c.classes[x.Ref.Name]
		}
	}
	for k := ci; k != nil; {
		var params []*Type
		switch {
		case k.Ctor != nil && k.Ctor.Type != nil:
			params = k.Ctor.Type.Params
		case k.Decl != nil && k.Decl.Ctor != nil:
			m := k.Decl.Ctor
			params = c.signature(m.Pos, m.Name, m.Params, nil, false, false).Params
		default:
			// The class it extends, linked or not yet.
			next := k.Parent
			if next == nil && k.Decl != nil && k.Decl.Extends != "" {
				next = c.classes[k.Decl.Extends]
			}
			k = next
			continue
		}
		if len(params) == 0 || len(params) > MaxTuple {
			return nil
		}
		return TupleOf(params...)
	}
	return nil
}

// overloadIntersection is the type of an intersection of function types,
// overloads written as ((key: K) => T[K]) & ((key: string) => T |
// undefined): its last signature that is not generic, the one every call
// fits, which Go calls. nil of other intersections.
func (c *Checker) overloadIntersection(te *syntax.TypeExpr) *Type {
	var last *syntax.TypeExpr
	for _, m := range te.Members {
		if m.Kind != syntax.TypeFunc {
			return nil
		}
		if len(m.TypeParams) == 0 {
			last = m
		}
	}
	if last == nil {
		return nil
	}
	return c.resolveType(last)
}
