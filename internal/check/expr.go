package check

import (
	"fmt"
	"github.com/Gode-Ts/gode-compiler/internal/datefmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// Expr types an expression; libraries call it for arguments.
func (c *Checker) Expr(e syntax.Expr, expected *Type) *Type { return c.expr(e, expected) }

// expr types e, using expected as the contextual type for object and array
// literals and arrow functions. The result is recorded in Info.Types.
func (c *Checker) expr(e syntax.Expr, expected *Type) *Type {
	if expected != nil && NonNull(expected).Kind == KOneOf {
		expected = oneOfExpected(e, expected)
	}
	t := c.expr0(e, expected)
	if t == nil {
		t = Invalid
	}
	c.Info.Types[e] = t
	return t
}

func (c *Checker) expr0(e syntax.Expr, expected *Type) *Type {
	switch e := e.(type) {
	case *syntax.JSXElement:
		return c.jsxElement(e)
	case *syntax.JSXText:
		return String
	case *syntax.Ident:
		if c.tdz(e.Pos, e.Name) {
			return Invalid
		}
		sym := c.scope.lookup(e.Name)
		if sym == nil && (c.declarePureConst(e.Name) || c.declareOnDemand(e.Name)) {
			sym = c.scope.lookup(e.Name)
		}
		if sym == nil {
			sym = c.earlyArrow(e.Name)
		}
		if sym == nil {
			sym = c.earlyStatic(e.Name)
		}
		if sym == nil && e.Name == "crypto" {
			// crypto, of none declared: the Web API's.
			if sym = c.scope.lookup("gonextCrypto"); sym != nil {
				e.Name = "gonextCrypto"
			}
		}
		if sym == nil {
			c.unknownName(e.Pos, "name", e.Name)
			return Invalid
		}
		c.useSymbol(e, sym)
		if sym.Key != "" && expected != nil && NonNull(expected).Kind == KString && NonNull(expected).Keys != nil {
			return KeysOf(sym.Key) // const k = "name" names a property
		}
		if sym.Kind == SymLib && sym.Type.Lib == libNodeCrypto+".randomUUID" && expected != nil && NonNull(expected).Kind == KFunc {
			// createId ?? randomUUID: the function, as a value.
			return &Type{Kind: KFunc, Func: &Func{Result: String}}
		}
		switch sym.Kind {
		case SymNamespace, SymGlobalFunc:
			c.errorf(e.Pos, "GODE_SUBSET_001", "%s can only be called or used as %s.member", e.Name, e.Name)
			return Invalid
		case SymGo:
			if sym.Type.Kind == KFunc {
				c.errorf(e.Pos, "GODE_SUBSET_001", "the Go function %s can only be called; wrap it in an arrow function to pass it", e.Name)
				return Invalid
			}
		case SymNPMObject:
			c.errorf(e.Pos, "GODE_SUBSET_001", "%s can only be used to call its methods, as %s.method(...)", e.Name, e.Name)
			return Invalid
		case SymClass:
			// The class as a value.
			return c.classRef(e.Name)
		case SymNPMClass:
			c.errorf(e.Pos, "GODE_SUBSET_001", "class %s can only be used as new %s(...)", e.Name, e.Name)
			return Invalid
		case SymFunc:
			if sym.Func.progGeneric != nil {
				inst := c.genericValueOf(e, sym.Func)
				if inst == nil {
					c.errorf(e.Pos, "GODE_SUBSET_001", "generic function %s can only be called; wrap it in an arrow function to pass it", e.Name)
					return Invalid
				}
				view := *sym
				view.Func, view.GoName, view.Type = inst, inst.GoName, &Type{Kind: KFunc, Func: inst.Type}
				sym = &view
				c.useSymbol(e, sym)
			}
			if sym.Func.Client > 0 && !c.jsxTag {
				// A client component as a value, given to another, as
				// icon={Star}: the browser's component, of no type gode
				// reads.
				c.Info.ClientRefs[e] = sym.Func.Client - 1
				return Unknown
			}
			c.funcResult(sym.Func)
			if sym.Func.Declare {
				c.errorf(e.Pos, "GODE_SUBSET_001", "%s can only be called, not used as a value", e.Name)
			}
			c.funcValues[sym.Func] = true
			// Taken as a value, it may run here, as when a package calls
			// it: what it reads and writes, the function taking it does.
			if c.fn != nil && c.fn.info != nil {
				c.fn.info.calls = append(c.fn.info.calls, sym.Func)
			}
			if c.fn != nil && c.fn.arrow != nil {
				c.fn.arrow.calls = append(c.fn.arrow.calls, sym.Func)
			}
		}
		return sym.Type
	case *syntax.NumberLit:
		if e.BigInt {
			return BigIntT
		}
		return Number
	case *syntax.StringLit:
		if expected != nil && NonNull(expected).Kind == KString && NonNull(expected).Keys != nil {
			return KeysOf(e.Value) // a property name
		}
		return String
	case *syntax.BoolLit:
		return Bool
	case *syntax.ModuleExpr:
		c.errorf(e.Pos, "GODE_SUBSET_001", "import(%q) as a value is supported of a file of the program or of a workspace package", e.Source)
		return Invalid
	case *syntax.NullLit:
		if e.Undefined {
			return Undefined
		}
		return Null
	case *syntax.RegexLit:
		return c.regexType(e.Pos, e.Pattern, e.Flags)
	case *syntax.AssignExpr:
		return c.assignExpr(e)
	case *syntax.AssertExpr:
		return c.assertExpr(e, expected)
	case *syntax.YieldExpr:
		c.errorf(e.Pos, "GODE_SUBSET_001", "the value of yield is not supported; yield as a statement of its own")
		if e.X != nil {
			c.expr(e.X, nil)
		}
		return Invalid
	case *syntax.TemplateLit:
		for _, x := range e.Exprs {
			t := c.expr(x, nil)
			c.noteStringer(x.ExprPos(), t)
			if !isPrintable(t) && !printableOrNull(t) {
				c.errorf(x.ExprPos(), "GODE_TYPE_002", "cannot put a %s in a template string; convert it first", t)
			}
		}
		return String
	case *syntax.BinaryExpr:
		return c.binary(e, expected)
	case *syntax.UnaryExpr:
		if id, ok := e.X.(*syntax.Ident); ok && e.Op == "typeof" {
			if sym := c.scope.lookup(id.Name); sym != nil && sym.Kind == SymFunc && sym.Func.progGeneric != nil {
				// typeof f of a generic function: "function", of no
				// instance of it.
				c.Info.Types[e.X] = &Type{Kind: KFunc, Func: &Func{Result: Unknown}}
				c.Info.TypeofFuncs[e] = true
				return String
			}
		}
		if m, ok := e.X.(*syntax.MemberExpr); ok && e.Op == "typeof" {
			if rt := c.pathType(m.X); rt != nil {
				if ci := classOf(NonNull(rt)); ci != nil && ci.Method(m.Name) != nil && fieldOf(NonNull(rt).Struct, m.Name) == nil {
					// typeof native?.$queryRaw of an instance's method:
					// "function" where the instance is, "undefined" where
					// it may be missing and is.
					if rt.Kind != KNullable {
						c.expr(m.X, nil)
						c.Info.Types[e.X] = &Type{Kind: KFunc, Func: &Func{Result: Unknown}}
						c.Info.TypeofFuncs[e] = true
						return String
					}
					pos := m.Pos
					e.X = &syntax.CondExpr{Pos: pos, Cond: m.X,
						Then: &syntax.ArrowFunc{Pos: pos, Body: &syntax.Block{Pos: pos}},
						Else: &syntax.NullLit{Pos: pos, Undefined: true}}
				}
			}
		}
		x := c.expr(e.X, nil)
		if e.Op == "delete" {
			// delete r[k] of a Record, or delete o.p of an optional
			// property, which is then undefined.
			switch t := e.X.(type) {
			case *syntax.MemberExpr:
				if info := c.Info.Members[t]; info != nil && (info.Builtin == "record.key" || info.Field != nil && info.Field.Optional && info.Union == nil && !t.Optional) {
					return Bool
				}
			case *syntax.IndexExpr:
				if xt := c.Info.Types[t.X]; xt != nil && xt.Kind == KRecord && !t.Optional {
					return Bool
				}
			}
			if x.Kind != KInvalid {
				c.errorf(e.Pos, "GODE_SUBSET_001", "delete is supported on keys of a Record and on optional properties")
			}
			return Invalid
		}
		switch e.Op {
		case "!":
			c.truthyType(e.X.ExprPos(), x)
			return Bool
		case "-", "~":
			if x.Kind == KBigInt {
				return BigIntT
			}
			c.want(e.X, x, Number)
			return Number
		case "+":
			if x.Kind != KNumber && x.Kind != KString && x.Kind != KBool && x.Kind != KDate && x.Kind != KInvalid {
				c.errorf(e.Pos, "GODE_TYPE_002", "unary + needs a number, string or boolean, got %s", x)
			}
			return Number
		case "typeof":
			// Of a value that may be missing: "undefined" when it is
			// T | undefined (an optional property), "object" when it is
			// T | null, as typeof null is.
			return String
		}
		return Invalid
	case *syntax.CondExpr:
		c.truthy(e.Cond)
		branch := func(x syntax.Expr, want bool) *Type {
			// x ? x.total : 0 reads x as not null in the first branch.
			c.push()
			defer c.pop()
			for _, sym := range c.narrowing(e.Cond, want) {
				c.scope.syms[sym.Name] = sym
			}
			return c.expr(x, expected)
		}
		if expected == nil && emptyResultValue(e.Then) != emptyResultValue(e.Else) {
			// cond ? okAsync([]) : repo.list(ids): the empty array is
			// the other branch's Result's.
			other, first := e.Else, false
			if emptyResultValue(e.Else) {
				other, first = e.Then, true
			}
			ot := branch(other, first)
			if IsResultLike(ot) && len(ot.Members) == 2 && ot.Members[0].Kind == KArray {
				expected = ot
				if first {
					return c.unify(e.Pos, ot, branch(e.Else, false), ot)
				}
				return c.unify(e.Pos, branch(e.Then, true), ot, ot)
			}
			if first {
				return c.unify(e.Pos, ot, branch(e.Else, false), nil)
			}
			return c.unify(e.Pos, branch(e.Then, true), ot, nil)
		}
		if expected == nil && nullResultValue(e.Then) != nullResultValue(e.Else) {
			// row ? toRecord(row) : ok(null): the Result of the other
			// branch's, of a value that may be null, as TypeScript joins
			// Result<T, E> and Ok<null, never>.
			other, first := e.Else, false
			if nullResultValue(e.Else) {
				other, first = e.Then, true
			}
			ot := branch(other, first)
			if IsResultLike(ot) && len(ot.Members) == 2 && ResultValue(ot).Kind != KVoid && !isNeverT(ResultValue(ot)) && ResultValue(ot).Kind != KUnknown {
				nt := resultLike(IsResultAsync(ot), NullableOf(ResultValue(ot)), ResultError(ot))
				expected = nt
				if first {
					return c.unify(e.Pos, ot, branch(e.Else, false), nt)
				}
				return c.unify(e.Pos, branch(e.Then, true), ot, nt)
			}
			if first {
				return c.unify(e.Pos, ot, branch(e.Else, false), nil)
			}
			return c.unify(e.Pos, branch(e.Then, true), ot, nil)
		}
		if expected == nil && emptyArrayValue(e.Else) && !emptyArrayValue(e.Then) {
			// cond ? [x] : []: the empty array is the other's, also as
			// await Promise.resolve([]) of a promise of one.
			then := branch(e.Then, true)
			if then.Kind == KArray {
				expected = then
			}
			return c.unify(e.Pos, then, branch(e.Else, false), expected)
		}
		if expected == nil && emptyArrayValue(e.Then) && !emptyArrayValue(e.Else) {
			otherwise := branch(e.Else, false)
			if otherwise.Kind == KArray {
				expected = otherwise
			}
			return c.unify(e.Pos, branch(e.Then, true), otherwise, expected)
		}
		if expected == nil {
			if m := c.mergedDataObjects(condLeaves(e, nil)); m != nil {
				// cond ? { at: null } : { at: "2026-01-01", by }: objects
				// of data of different properties, one type of both.
				expected = m
				return c.unify(e.Pos, branch(e.Then, true), branch(e.Else, false), m)
			}
		}
		then := branch(e.Then, true)
		otherwise := branch(e.Else, false)
		if expected == nil {
			// cond ? { context: s } : record: the object literal is a
			// Record of the other branch's, as TypeScript reads their
			// union when spread.
			if r := NonNull(otherwise); r.Kind == KRecord && then.Kind == KStruct && isObjectLit(e.Then) {
				expected = r
				then = branch(e.Then, true)
			} else if r := NonNull(then); r.Kind == KRecord && otherwise.Kind == KStruct && isObjectLit(e.Else) {
				expected = r
				otherwise = branch(e.Else, false)
			}
		}
		return c.unify(e.Pos, then, otherwise, expected)
	case *syntax.MemberExpr:
		if id := c.globalMember(e.X); id != nil {
			// globalThis.crypto.subtle: crypto's.
			e.X = id
		}
		t := c.member(e)
		if recv := c.Info.Types[e.X]; t.Kind == KFunc && recv != nil && recv.Kind == KStruct && recv.Struct.Class == nil {
			// repo.list taken as a value: the methods of the classes
			// that implement the interface are function values.
			for _, ci := range c.implementations(recv.Struct) {
				if fi := ci.Method(e.Name); fi != nil {
					c.funcValues[fi] = true
				}
			}
		}
		return t
	case *syntax.IndexExpr:
		x := c.expr(e.X, nil)
		if e.Optional || x.Kind == KNullable && InOptChain(e.X) {
			// a?.[i]: undefined when a is not there.
			if x.Kind != KNullable && x.Kind != KInvalid && !x.IsReference() {
				c.errorf(e.Pos, "GODE_TYPE_002", "?. on a %s that is never null", x)
			}
			t := c.indexOf(e, NonNull(x))
			if t.Kind == KInvalid {
				return t
			}
			return UndefOf(t)
		}
		if x.Kind == KNullable {
			c.expr(e.Index, nil)
			c.errorf(e.Pos, "GODE_TYPE_002", "%s may be null; check it first or use ?.[]", describe(e.X))
			return Invalid
		}
		return c.indexOf(e, x)
	case *syntax.CallExpr:
		// JSON.parse reads its result as the type expected of it.
		c.callExpected = expected
		return c.call(e, false)
	case *syntax.NewExpr:
		if t, ok := c.goTypeNames[e.Name]; ok && c.scope.lookup(e.Name) == nil {
			return c.newGo(e, t)
		}
		if sym := c.scope.lookup(e.Name); sym != nil && sym.Kind == SymNPMClass {
			return c.newHandle(e, sym, expected)
		}
		if sym := c.scope.lookup(e.Name); sym != nil && sym.Kind != SymClass && sym.Type != nil && NonNull(sym.Type).Kind == KCtor {
			return c.newCtor(e)
		}
		if dot := strings.IndexByte(e.Name, '.'); dot > 0 {
			first := e.Name[:dot]
			// new config.PrismaClient(...): a class held by a property
			// of a value.
			if sym := c.scope.lookup(first); sym != nil && (sym.Kind == SymLocal || sym.Kind == SymParam || sym.Kind == SymModuleVar) && sym.Type != nil && NonNull(sym.Type).Kind == KStruct {
				return c.newCtor(e)
			}
		}
		if sym := c.scope.lookup(e.Name); sym != nil && sym.Kind == SymClass {
			if gc := c.genericClasses[e.Name]; gc != nil {
				return c.newGeneric(e, gc, expected)
			}
			return c.newClass(e, c.classes[e.Name])
		}
		if e.Name == "Map" || e.Name == "Set" {
			return c.newCollection(e, expected)
		}
		if e.Name == "WeakSet" && c.scope.lookup("WeakSet") == nil {
			return c.newWeakSet(e, expected)
		}
		if e.Name == "Array" && len(e.Args) == 1 {
			// new Array<T>(n): n elements, written with fill(v) or set
			// one by one; Go starts them at T's zero value.
			var elem *Type
			switch {
			case len(e.TypeArgs) == 1:
				elem = c.resolveType(e.TypeArgs[0])
			case expected != nil && NonNull(expected).Kind == KArray:
				elem = NonNull(expected).Elem
			default:
				c.errorf(e.Pos, "GODE_TYPE_001", "new Array(n) needs its element type, as new Array<number>(n)")
				c.args(e.Args)
				return Invalid
			}
			c.want(e.Args[0], c.expr(e.Args[0], Number), Number)
			return ArrayOf(elem)
		}
		if e.Name == "Promise" && c.classes["Promise"] == nil {
			return c.newPromise(e)
		}
		if len(e.TypeArgs) > 0 {
			c.errorf(e.Pos, "GODE_TYPE_002", "type arguments are only supported on generic classes of npm packages")
		}
		if e.Name == "Date" {
			return c.newDate(e)
		}
		if e.Name == "RegExp" {
			return c.newRegExp(e)
		}
		if e.Name == "Intl.NumberFormat" {
			if len(e.Args) > 2 {
				c.errorf(e.Pos, "GODE_TYPE_002", "new Intl.NumberFormat takes locales and options")
			}
			c.numberFormatArgs(e.Args)
			return c.numberFormatType()
		}
		if e.Name == "Intl.DateTimeFormat" {
			c.dateFormatArgs(e, e.Args, datefmt.Format, "new Intl.DateTimeFormat")
			return c.dateFormatType()
		}

		if e.Name == "AggregateError" && c.scope.lookup("AggregateError") == nil {
			// new AggregateError(errors, message): an Error of the name,
			// holding the errors.
			if len(e.Args) != 2 {
				c.errorf(e.Pos, "GODE_TYPE_002", "new AggregateError takes the errors and a message")
				c.args(e.Args)
				return ErrorT
			}
			if t := c.expr(e.Args[0], nil); t.Kind != KArray && t.Kind != KInvalid {
				c.errorf(e.Args[0].ExprPos(), "GODE_TYPE_002", "new AggregateError takes an array of the errors, got %s", t)
			}
			c.want(e.Args[1], c.expr(e.Args[1], String), String)
			return ErrorT
		}
		if e.Name != "Error" && !NativeErrors[e.Name] {
			c.errorf(e.Pos, "GODE_SUBSET_001", "new %s is not supported; only new Error(message) and new Date(...)", e.Name)
			return Invalid
		}
		if len(e.Args) != 1 && len(e.Args) != 2 {
			c.errorf(e.Pos, "GODE_TYPE_002", "new Error needs a message argument, and may take options, as { cause }")
		}
		for i, a := range e.Args {
			if i == 1 {
				// new Error(message, { cause }): ErrorOptions.
				c.want(a, c.expr(a, c.errorOptionsType()), c.errorOptionsType())
				continue
			}
			c.want(a, c.expr(a, String), String)
		}
		return ErrorT
	case *syntax.AwaitExpr:
		if n, ok := e.X.(*syntax.NewExpr); ok && n.Name == "Promise" {
			return c.sleep(e, n)
		}
		call, ok := e.X.(*syntax.CallExpr)
		if ok && isPromiseAll(call.Fn) {
			if c.fn == nil || !c.fn.async {
				c.errorf(e.Pos, "GODE_SUBSET_001", "await is only valid inside async functions")
			}
			return c.promiseAllAs(call, c.tupleAll[call])
		}
		if ok && isPromiseAllSettled(call.Fn) {
			if c.fn == nil || !c.fn.async {
				c.errorf(e.Pos, "GODE_SUBSET_001", "await is only valid inside async functions")
			}
			return c.promiseAllSettled(call)
		}
		if ok && isPromiseRace(call.Fn) {
			if c.fn == nil || !c.fn.async {
				c.errorf(e.Pos, "GODE_SUBSET_001", "await is only valid inside async functions")
			}
			return c.promiseRace(call)
		}
		if ok {
			if m, isMember := call.Fn.(*syntax.MemberExpr); isMember && m.Name == "resolve" {
				if id, isIdent := m.X.(*syntax.Ident); isIdent && id.Name == "Promise" {
					ok = false // await Promise.resolve(v): v
				}
			}
		}
		if !ok {
			// await of a value is the value: a settled promise, such as
			// the params Next.js passes a page, or a plain value; of a
			// ResultAsync, its Result.
			if c.fn == nil || !c.fn.async {
				c.errorf(e.Pos, "GODE_SUBSET_001", "await is only valid inside async functions")
			}
			t := c.expr(e.X, expected)
			if IsResultAsync(t) {
				return ResultOf(ResultValue(t), ResultError(t))
			}
			if IsPromiseValue(t) {
				return c.awaitPromise(e, t)
			}
			return t
		}
		if c.fn == nil || !c.fn.async {
			c.errorf(e.Pos, "GODE_SUBSET_001", "await is only valid inside async functions")
		}
		if expected != nil {
			// return reject(error) of an async function: what reject's
			// promise is expected to resolve to.
			if c.awaitExpected == nil {
				c.awaitExpected = map[*syntax.CallExpr]*Type{}
			}
			c.awaitExpected[call] = expected
			if m, ok := call.Fn.(*syntax.MemberExpr); ok && (m.Name == "catch" || m.Name == "finally") {
				// await request.json().catch(() => ({})) as T: the promise
				// it follows resolves to T too.
				if inner, ok := m.X.(*syntax.CallExpr); ok {
					c.awaitExpected[inner] = expected
				}
			}
		}
		return c.awaitCall(call)
	case *syntax.ObjectLit:
		if t, ok := c.unionSpread(e); ok {
			return t
		}
		return c.object(e, expected)
	case *syntax.ArrayLit:
		return c.array(e, expected)
	case *syntax.ArrowFunc:
		return c.arrow(e, expected, false)
	case *syntax.ObjectRest:
		x := c.expr(e.X, nil)
		if x.Kind != KStruct || x.Struct.Class != nil || x.Struct.External {
			if x.Kind != KInvalid {
				c.errorf(e.Pos, "GODE_SUBSET_001", "...rest is supported on plain objects, not %s", x)
			}
			return Invalid
		}
		st := &Struct{}
		for _, f := range x.Struct.Fields {
			if !slices.Contains(e.Omit, f.Name) && !f.Private {
				st.Fields = append(st.Fields, f)
			}
		}
		return &Type{Kind: KStruct, Struct: st}
	case *syntax.SpreadExpr:
		c.expr(e.X, nil)
		c.errorf(e.Pos, "GODE_SUBSET_001", "spread (...) is supported in array literals and in push, Math.min, Math.max and Math.hypot")
		return Invalid
	}
	c.errorf(e.ExprPos(), "GODE_SUBSET_001", "unsupported expression")
	return Invalid
}

func (c *Checker) useSymbol(id *syntax.Ident, sym *Symbol) {
	c.Info.Uses[id] = sym
	if sym.Kind == SymModuleVar && sym.Mutable && c.fn != nil {
		if c.fn.info != nil {
			c.fn.info.UsesModuleState = true
		}
		if c.fn.arrow != nil {
			c.fn.arrow.UsesModuleState = true
		}
	}
}

func (c *Checker) want(e syntax.Expr, got, want *Type) {
	if !Identical(got, want) {
		c.settleResults(got)
	}
	if !Identical(got, want) {
		c.erasePorted(e.ExprPos(), got, want)
	}
	if !Assignable(got, want) && !(got.Kind != KNullable && AdaptsTo(got, NonNull(want))) {
		c.errorf(e.ExprPos(), "GODE_TYPE_002", "expected %s, got %s", want, got)
	}
}

func isPrintable(t *Type) bool {
	switch t.Kind {
	case KNumber, KString, KBool, KInvalid, KRegExp, KError, KBigInt:
		return true
	case KUnknown:
		return len(t.Members) > 0 // string | number
	}
	if IsMixedUnion(t) {
		// string | File: the string, or the object's toString().
		return true
	}
	if Stringer(t) != nil {
		return true
	}
	// An instance of a class extending Error: "Name: message".
	return classOf(t) != nil && classOf(t).IsError()
}

// printableOrNull is a printable T | null or T | undefined: in a string
// it is "null" or "undefined" when missing.
func printableOrNull(t *Type) bool {
	return t.Kind == KNullable && isPrintable(t.Elem) && t.Elem.Kind != KInvalid
}

// truthy checks a condition.
func (c *Checker) truthy(e syntax.Expr) {
	c.markCond(e)
	c.truthyType(e.ExprPos(), c.expr(e, nil))
}

// markCond marks a && b and a || b, and those within them and within !,
// as conditions, whose operands may have different types.
func (c *Checker) markCond(e syntax.Expr) {
	switch e := e.(type) {
	case *syntax.BinaryExpr:
		if e.Op == "&&" || e.Op == "||" {
			c.condCtx[e] = true
			c.markCond(e.X)
			c.markCond(e.Y)
		}
	case *syntax.UnaryExpr:
		if e.Op == "!" {
			c.markCond(e.X)
		}
	}
}

func (c *Checker) truthyType(pos syntax.Pos, t *Type) {
	switch t.Kind {
	case KVoid:
		c.errorf(pos, "GODE_TYPE_002", "a function that returns nothing cannot be used as a condition")
	case KFunc, KLib:
		c.errorf(pos, "GODE_TYPE_002", "a %s is always truthy", t)
	}
}

func (c *Checker) unify(pos syntax.Pos, a, b, expected *Type) *Type {
	switch {
	case Identical(a, b):
		return a
	case a.Kind == KInvalid:
		return b
	case b.Kind == KInvalid:
		return a
	case a.Kind == KNull:
		return nullOr(b, a)
	case b.Kind == KNull:
		return nullOr(a, b)
	case a.Kind == KNullable && Assignable(b, a):
		return a
	case b.Kind == KNullable && Assignable(a, b):
		return b
	case expected != nil && Assignable(a, expected) && Assignable(b, expected):
		return expected
	case expected != nil && NonNull(expected).Kind == KOneOf:
		// Each branch may be a different member; one is none.
		bad := a
		if Assignable(a, expected) {
			bad = b
		}
		c.errorf(pos, "GODE_TYPE_002", "expected %s, got %s", expected, bad)
		return Invalid
	case isNeverT(a):
		return b
	case isNeverT(b):
		return a
	case a.Kind == KUnknown && len(a.Members) == 0 && b.Kind != KVoid:
		// f ? f(input) : input, of an input of unknown: unknown, which
		// holds the other branch's value too.
		return a
	case b.Kind == KUnknown && len(b.Members) == 0 && a.Kind != KVoid:
		return b
	case a.Kind == KOneOf && Assignable(b, a):
		// c ? token : "-", of a string | symbol: the union.
		return a
	case b.Kind == KOneOf && Assignable(a, b):
		return b
	case IsResultLike(a) && IsResultLike(b):
		// ok ? ok(v) : err(e): a Result of both.
		if t, ok := joinResultTypes(a, b); ok {
			return t
		}
		if e, ok := joinResultTypes(ResultError(a), ResultError(b)); ok {
			// live ? parseMap(x) : parseRequests(x): a Result of either
			// value, the union of the two objects or unknown, which Go
			// holds alike.
			va, vb := ResultValue(a), ResultValue(b)
			v := c.objectsUnion(pos, va, vb)
			if v == nil {
				v = Unknown
			}
			return resultLike(IsResultAsync(a) || IsResultAsync(b), v, e)
		}
	case expected == nil || NonNull(expected).Kind == KUnknown:
		// ok ? n : "none": number | string.
		var ms []*Type
		for _, t := range []*Type{a, b} {
			if isPrimUnion(t) {
				ms = append(ms, t.Members...)
			} else {
				ms = append(ms, t)
			}
		}
		if u := primUnion(ms, false); u != nil {
			return u
		}
	}
	c.errorf(pos, "GODE_TYPE_002", "both branches must have the same type, got %s and %s", a, b)
	return Invalid
}

func (c *Checker) binary(e *syntax.BinaryExpr, expected *Type) *Type {
	switch e.Op {
	case "instanceof":
		return c.instanceOf(e)
	case "in":
		c.inOp(e)
		return Bool
	case "&&", "||":
		x := c.expr(e.X, nil)
		c.truthyType(e.X.ExprPos(), x)
		var narrowed []*Symbol
		narrowed = c.narrowing(e.X, e.Op == "&&")
		c.push()
		for _, sym := range narrowed {
			c.scope.syms[sym.Name] = sym
		}
		y := c.expr(e.Y, NonNull(x))
		c.pop()
		c.truthyType(e.Y.ExprPos(), y)
		if x.Kind == KBool && y.Kind == KBool {
			return Bool
		}
		if c.condCtx[e] && (!Identical(NonNull(x), NonNull(y)) || e.Op == "&&" || x.Kind == KNullable || y.Kind == KNullable) && x.Kind != KInvalid && y.Kind != KInvalid {
			// if (cur && cur.length > 2), row.bucket && row.key ? ... :,
			// if (failed || signal?.aborted): tested, not kept.
			c.Info.CondLogic[e] = true
			return Bool
		}
		if e.Op == "||" && x.Kind == KNullable && y.Kind == KNullable && Identical(NonNull(x), NonNull(y)) && !NonNull(x).IsReference() {
			// user.name?.trim() || user.email?.trim(): the right one
			// where the left is missing or empty, so of its type.
			return y
		}
		if e.Op == "||" && Assignable(y, NonNull(x)) && y.Kind != KNull {
			// name || "anonymous": the result has the right operand's type.
			if y.Kind == KNullable {
				return x
			}
			return NonNull(x)
		}
		if x.Kind == KInvalid || y.Kind == KInvalid {
			return Invalid
		}
		if nx := NonNull(x); e.Op == "||" && y.Kind == KNull && (nx.Kind == KString || nx.Kind == KNumber) {
			// name.trim() || null: null where it is "" (or 0, NaN).
			return orNull(nx)
		}
		c.errorf(e.Pos, "GODE_TYPE_002", "operator %s on %s and %s is not supported; compare explicitly", e.Op, x, y)
		return Invalid
	case "??":
		x := c.expr(e.X, nil)
		if IsRecordLookup(c.Info, e.X) || IsArrayLookup(c.Info, e.X) {
			// A missing key, or an index past the end, reads as
			// undefined, so ?? supplies the default.
			x = NullableOf(x)
		}
		var y *Type
		if lit, ok := e.Y.(*syntax.ArrayLit); ok && len(lit.Elems) == 0 && (NonNull(x).Kind == KSet || NonNull(x).Kind == KMap) {
			// m.get(k) ?? [] of a Set or Map: TypeScript lets the program
			// only iterate the result, and an empty one of the same
			// kind iterates as [] does.
			y = NonNull(x)
			c.Info.Types[e.Y] = y
		} else {
			y = c.expr(e.Y, NonNull(x))
		}
		if x.Kind != KNullable {
			// Never null: as in TypeScript, the default is never used.
			return x
		}
		if !Assignable(y, x) {
			if u := primUnion([]*Type{x.Elem, y}, false); u != nil {
				return u // port ?? "-": a number or a string
			}
			if y.Kind != KNullable && classOf(y) != nil {
				c.eraseMethods(e.Y.ExprPos(), y)
			}
			if y.Kind != KNullable && AdaptsTo(y, NonNull(x)) {
				// input.pubsub ?? new PubSub(): an instance of a class,
				// made the port's value.
				return x.Elem
			}
			if u := c.objectsUnion(e.Pos, x.Elem, NonNull(y)); u != nil {
				// passenger ?? driver, of two object types: either.
				c.Info.Coalesced[e] = u
				if y.Kind == KNullable || y.Kind == KNull {
					return NullableOf(u)
				}
				return u
			}
			c.errorf(e.Y.ExprPos(), "GODE_TYPE_002", "expected %s, got %s", x.Elem, y)
			return Invalid
		}
		if y.Kind == KNullable || y.Kind == KNull {
			// iso(d) ?? null, of a string | undefined: a string | null,
			// whose missing value the default's is, as String() writes it.
			undef, null := y.Undef, y.Null
			if y.Kind == KNull {
				null = !y.Undef
			}
			if x.Undef != undef || x.Null != null {
				cp := *x
				cp.Undef, cp.Null = undef, null
				return &cp
			}
			return x
		}
		return x.Elem
	}
	x := c.expr(e.X, nil)
	y := c.expr(e.Y, nil)
	if x.Kind == KInvalid || y.Kind == KInvalid {
		switch e.Op {
		case "==", "!=", "===", "!==", "<", "<=", ">", ">=":
			return Bool
		}
		return Invalid
	}
	if x.Kind == KBigInt || y.Kind == KBigInt {
		if t, ok := c.bigBinary(e, x, y); ok {
			return t
		}
	}
	switch e.Op {
	case "+":
		if x.Kind == KNumber && y.Kind == KNumber {
			return Number
		}
		if (x.Kind == KString && (isPrintable(y) || printableOrNull(y))) || (y.Kind == KString && (isPrintable(x) || printableOrNull(x))) {
			c.noteStringer(e.X.ExprPos(), x)
			c.noteStringer(e.Y.ExprPos(), y)
			return String
		}
		c.errorf(e.Pos, "GODE_TYPE_002", "operator + needs numbers or a string, got %s and %s", x, y)
		return Invalid
	case "-", "*", "/", "%", "**", "<<", ">>", ">>>", "&", "|", "^":
		c.want(e.X, x, Number)
		c.want(e.Y, y, Number)
		return Number
	case "<", "<=", ">", ">=":
		if isPrimUnion(x) && (isPrimUnion(y) || isPrimitive(y)) || isPrimUnion(y) && isPrimitive(x) {
			// string | number: compared as JavaScript compares them.
			return Bool
		}
		if !(x.Kind == KNumber && y.Kind == KNumber) && !(x.Kind == KString && y.Kind == KString) && !(x.Kind == KDate && y.Kind == KDate) {
			c.errorf(e.Pos, "GODE_TYPE_002", "operator %s needs two numbers or two strings, got %s and %s", e.Op, x, y)
		}
		return Bool
	case "==", "!=", "===", "!==":
		switch {
		case x.Kind == KNull || y.Kind == KNull:
			other, otherExpr := x, e.X
			if x.Kind == KNull {
				other, otherExpr = y, e.Y
			}
			if other.Kind != KNullable && other.Kind != KNull && !other.IsReference() {
				if c.narrowedFromNullable(otherExpr) {
					// value === null || value === undefined, of a value of
					// T | null | undefined: null and undefined are one
					// missing value here, already ruled out.
					c.Info.NeverNull[e] = true
					break
				}
				c.errorf(e.Pos, "GODE_TYPE_002", "a %s is never null", other)
			}
		case x.Kind == KUnknown && isPrimitive(y), y.Kind == KUnknown && isPrimitive(x):
			// value === "a": an unknown value is compared with a string,
			// number or boolean as JavaScript does.
		case mixedHolds(x, y), mixedHolds(y, x):
			// entry === "driver", of string | File: the union holds a
			// string, compared as an unknown value is.
		case IsClassValue(NonNull(x)) && IsClassValue(NonNull(y)):
			// Classes, of a class type or not: the same class.
		case Identical(NonNull(x), NonNull(y)):
			switch NonNull(x).Kind {
			case KArray, KRecord:
				c.errorf(e.Pos, "GODE_SUBSET_001", "comparing %s values by reference is not supported", x)
			case KStruct:
				if NonNull(x).Struct.External {
					c.errorf(e.Pos, "GODE_SUBSET_001", "comparing %s values is not supported", x)
				}
			}
		default:
			c.errorf(e.Pos, "GODE_TYPE_002", "comparing %s and %s is always false", x, y)
		}
		return Bool
	}
	c.errorf(e.Pos, "GODE_SUBSET_001", "unsupported operator %s", e.Op)
	return Invalid
}

// mixedHolds reports whether x is a mixed union, maybe null, with a member
// of y's primitive kind.
func mixedHolds(x, y *Type) bool {
	u := NonNull(x)
	if !IsMixedUnion(u) || !isPrimitive(y) {
		return false
	}
	return slices.ContainsFunc(u.Members, func(m *Type) bool { return m.Kind == NonNull(y).Kind })
}

func (c *Checker) member(e *syntax.MemberExpr) *Type {
	if ctor, ok := e.X.(*syntax.MemberExpr); ok && ctor.Name == "constructor" && e.Name == "name" && !ctor.Optional && !e.Optional {
		// x.constructor.name: the class x was made of.
		if t := c.expr(ctor.X, nil); classOf(t) != nil && t.Kind != KNullable {
			c.Info.Members[e] = &MemberInfo{Builtin: "class.name"}
			return String
		} else if t.Kind != KInvalid {
			c.errorf(ctor.Pos, "GODE_SUBSET_001", "constructor.name is supported on class instances, not %s", t)
		}
		return Invalid
	}
	if id, ok := e.X.(*syntax.Ident); ok {
		if sym := c.scope.lookup(id.Name); isNamespace(sym, id.Name) {
			c.Info.Uses[id] = sym
			key := id.Name + "." + e.Name
			if t, ok := namespaceProps[key]; ok {
				c.Info.Members[e] = &MemberInfo{Builtin: key}
				return t
			}
			c.errorf(e.Pos, "GODE_SUBSET_001", "%s is not supported", key)
			return Invalid
		}
		if sym := c.scope.lookup(id.Name); sym != nil && sym.Kind == SymNPMObject {
			c.Info.Uses[id] = sym
			c.errorf(e.Pos, "GODE_SUBSET_001", "%s.%s: only methods of npm objects can be used yet", id.Name, e.Name)
			return Invalid
		}
	}
	x := c.expr(e.X, nil)
	if e.Optional || x.Kind == KNullable && InOptChain(e.X) {
		if x.Kind != KNullable {
			if x.Kind != KInvalid && !x.IsReference() {
				c.errorf(e.Pos, "GODE_TYPE_002", "?. on a %s that is never null", x)
			}
		}
		t := c.memberOf(e, NonNull(x))
		if t.Kind == KInvalid {
			return t
		}
		return UndefOf(t)
	}
	if x.Kind == KNullable {
		c.errorf(e.Pos, "GODE_TYPE_002", "%s may be null; check it first or use ?.", describe(e.X))
		return Invalid
	}
	return c.narrowedMember(e, c.memberOf(e, x))
}

func (c *Checker) memberOf(e *syntax.MemberExpr, x *Type) *Type {
	if x.Kind == KUnknown || x.Kind == KError && !errorBuiltin(e.Name) {
		if key := PathKey(e); key != "" {
			if sym := c.scope.lookup(key); sym != nil && sym.InKey {
				// value.execute where "execute" in value held.
				c.Info.Members[e] = &MemberInfo{Builtin: "unknown.prop"}
				return Unknown
			}
		}
	}
	switch x.Kind {
	case KHandle:
		return c.handleProperty(e, x.Class)
	case KGo:
		return c.goField(e, x)
	case KOneOf:
		if f := resultUnionMethod(x, e.Name); f != nil {
			// value.isErr, of a ResultLike object or a Result: the
			// method either has.
			c.Info.Members[e] = &MemberInfo{Field: f, Union: x}
			return f.Type
		}
		if IsObjectUnion(x) {
			if f, t := commonField(x, e.Name); f != nil {
				c.Info.Members[e] = &MemberInfo{Field: f, Union: x}
				return t
			}
			if f, t := primField(x, e.Name); f != nil {
				// a.name, a string in one member and a number in another:
				// string | number.
				c.Info.Members[e] = &MemberInfo{Field: f, Union: x}
				return t
			}
			if has, _ := presenceOf(x, e.Name); has != nil {
				// r.issues, there on one member: undefined on the other.
				f := fieldOf(has.Struct, e.Name)
				c.Info.Members[e] = &MemberInfo{Field: &Field{Name: f.Name, GoName: f.GoName, Type: f.Type, Optional: true}, Union: x}
				return UndefOf(f.Type)
			}
			if disc := Discriminant(x); disc != "" {
				c.errorf(e.Pos, "GODE_TYPE_002", "property %q is not on every member of %s; check %s.%s first", e.Name, x, describe(e.X), disc)
				return Invalid
			}
		}
		c.errorf(e.Pos, "GODE_TYPE_002", "property %q does not exist on %s", e.Name, x)
	case KStruct:
		for _, f := range x.Struct.Fields {
			if f.Name == e.Name {
				c.Info.Members[e] = &MemberInfo{Field: f}
				if SetOnly(f.Type) {
					c.errorf(e.Pos, "GODE_SUBSET_001", "property %q is a callback for an npm package: it can be set, not read", e.Name)
				}
				// Optional fields of external (Go-defined) types are plain
				// values that default to their zero value.
				if f.Optional && !x.Struct.External {
					return UndefOf(f.Type)
				}
				return f.Type
			}
		}
		if ci := classOf(x); ci != nil {
			if t, ok := c.classMember(e, ci); ok {
				return t
			}
			if e.Name == "stack" && ci.Root().ErrorBase {
				// The stack of an instance of an Error class: its first
				// line, of its name and message as they are now.
				c.Info.Members[e] = &MemberInfo{Builtin: "error.stack"}
				return String
			}
			if key := PathKey(e); key != "" {
				if sym := c.scope.lookup(key); sym != nil && sym.InKey {
					c.Info.Members[e] = &MemberInfo{Builtin: "class.subfield", Class: ci}
					return Unknown
				}
			}
		}
		if f := c.constraintOptional(x, e.Name); f != nil {
			// claims.iat, of a claims: T extends { iat?: number } whose T
			// has no iat: undefined.
			c.Info.Members[e] = &MemberInfo{Absent: true}
			return UndefOf(optionalCore(f.Type))
		}
		c.errorf(e.Pos, "GODE_TYPE_002", "property %q does not exist on %s", e.Name, x)
	case KString:
		if e.Name == "length" {
			c.Info.Members[e] = &MemberInfo{Builtin: "string.length"}
			return Number
		}
		c.notCalled(e, stringMethods[e.Name].result != nil)
	case KArray:
		if e.Name == "length" {
			c.Info.Members[e] = &MemberInfo{Builtin: "array.length"}
			return Number
		}
		if x.Match && x != SplitArray {
			if t, ok := c.matchMember(e); ok {
				return t
			}
		}
		c.notCalled(e, arrayMethods[e.Name])
	case KRegExp:
		return c.regexpMember(e)
	case KCtor:
		return c.ctorMember(e, x)
	case KClassRef:
		if e.Name == "name" {
			c.Info.Members[e] = &MemberInfo{Builtin: "classref.name"}
			return String
		}
		c.errorf(e.Pos, "GODE_SUBSET_001", "%s.%s is not supported: a class used as a value has its name; call its static members on the class itself", x.Ref.Name, e.Name)
		return Invalid
	case KSymbol:
		if e.Name == "description" {
			c.Info.Members[e] = &MemberInfo{Builtin: "symbol.description"}
			return UndefOf(String)
		}
		c.errorf(e.Pos, "GODE_SUBSET_001", "symbol.%s is not supported: a symbol has its description, and String(symbol) writes it", e.Name)
		return Invalid
	case KTuple:
		if e.Name == "length" {
			c.Info.Members[e] = &MemberInfo{Builtin: "tuple.length"}
			return Number
		}
	case KRecord:
		c.Info.Members[e] = &MemberInfo{Builtin: "record.key"}
		return x.Elem
	case KMap, KSet:
		if e.Name == "size" && !x.Weak {
			c.Info.Members[e] = &MemberInfo{Builtin: "collection.size"}
			return Number
		}
		c.notCalled(e, true)
		return Invalid
	case KDate:
		c.notCalled(e, dateMethods[e.Name].result != nil)
	case KError:
		if e.Name == "message" {
			c.Info.Members[e] = &MemberInfo{Builtin: "error.message"}
			return String
		}
		if e.Name == "name" {
			c.Info.Members[e] = &MemberInfo{Builtin: "error.name"}
			return String
		}
		if e.Name == "cause" {
			// new Error(message, { cause }): unknown, undefined if none.
			c.Info.Members[e] = &MemberInfo{Builtin: "error.cause"}
			return Unknown
		}
		if e.Name == "stack" {
			c.Info.Members[e] = &MemberInfo{Builtin: "error.stack"}
			return String
		}
		c.errorf(e.Pos, "GODE_SUBSET_001", "only .message, .name, .cause and .stack are supported on errors")
	case KLib:
		if x.Lib == LibNodeBuffer && e.Name == "length" {
			// buf.length: its bytes.
			c.Info.Members[e] = &MemberInfo{Builtin: "node:buffer.length"}
			return Number
		}
		if c.usedLib != nil {
			if t, ok := c.usedLib.Member(c, e, x); ok {
				return t
			}
		}
		c.errorf(e.Pos, "GODE_SUBSET_001", "%s.%s is not supported", x, e.Name)
	case KInvalid:
	default:
		c.errorf(e.Pos, "GODE_TYPE_002", "property %q does not exist on %s", e.Name, x)
	}
	return Invalid
}

func (c *Checker) notCalled(e *syntax.MemberExpr, isMethod bool) {
	if isMethod {
		c.errorf(e.Pos, "GODE_SUBSET_001", "method %s must be called", e.Name)
		return
	}
	c.errorf(e.Pos, "GODE_SUBSET_001", "%s is not supported", e.Name)
}

func describe(e syntax.Expr) string {
	switch e := e.(type) {
	case *syntax.Ident:
		return e.Name
	case *syntax.MemberExpr:
		return describe(e.X) + "." + e.Name
	}
	return "the value"
}

// ---- calls ----

func (c *Checker) call(e *syntax.CallExpr, awaited bool) *Type {
	if c.callExpected != nil {
		if c.resultExpected == nil {
			c.resultExpected = map[*syntax.CallExpr]*Type{}
		}
		c.resultExpected[e] = c.callExpected
	}
	t := c.call0(e, awaited)
	c.Info.Types[e] = t
	return t
}

func (c *Checker) call0(e *syntax.CallExpr, awaited bool) *Type {
	if id := c.globalMember(e.Fn); id != nil {
		// globalThis.btoa(text): btoa's call.
		e.Fn = id
	} else if m, ok := e.Fn.(*syntax.MemberExpr); ok {
		if id := c.globalMember(m.X); id != nil {
			// globalThis.crypto.getRandomValues(bytes): crypto's.
			m.X = id
		}
	}
	if t, ok := c.symbolIterator(e); ok {
		return t
	}
	c.spreadTuples(e)
	if ix, ok := e.Fn.(*syntax.IndexExpr); ok {
		if t, ok := c.dynCall(e, ix, awaited); ok {
			return t
		}
	}
	switch fn := e.Fn.(type) {
	case *syntax.Ident:
		if fn.Name == "super" {
			return c.superCall(e)
		}
		if fn.Name == StartFunc && len(e.Args) == 1 {
			ft := c.expr(e.Args[0], nil)
			if ft.Kind != KFunc {
				return Invalid
			}
			return PromiseOf(ft.Func.Result)
		}
		if c.tdz(fn.Pos, fn.Name) {
			c.args(e.Args)
			return Invalid
		}
		sym := c.scope.lookup(fn.Name)
		if sym == nil && (c.declareEarly(fn.Name) || c.declareOnDemand(fn.Name)) {
			// A top-level function called before the functions are
			// declared, as by the refine of a schema a type reads first.
			sym = c.scope.lookup(fn.Name)
		}
		if sym == nil {
			sym = c.earlyArrow(fn.Name)
		}
		if sym == nil {
			sym = c.earlyStatic(fn.Name)
		}
		if sym == nil {
			c.unknownName(fn.Pos, "function", fn.Name)
			c.args(e.Args)
			return Invalid
		}
		c.useSymbol(fn, sym)
		if sym.Kind == SymModuleVar && sym.Type.Kind == KInvalid {
			c.args(e.Args) // already reported
			return Invalid
		}
		switch sym.Kind {
		case SymFunc:
			if len(sym.Overloads) > 1 {
				fi := c.pickOverload(e.Pos, sym.Name, e.Args, sym.Overloads)
				if fi == nil {
					c.args(e.Args)
					return Invalid
				}
				return c.userCall(e, fi, awaited)
			}
			return c.userCall(e, sym.Func, awaited)
		case SymGlobalFunc:
			c.Info.Calls[e] = &CallInfo{Kind: CallBuiltin, Builtin: fn.Name}
			c.noAwait(e, awaited)
			return c.globalCall(e, fn.Name)
		case SymGo:
			if sym.Type.Kind != KFunc {
				break
			}
			c.noAwait(e, awaited)
			return c.goCall(e, sym)
		case SymLib:
			if c.usedLib != nil {
				if t, ok := c.usedLib.Call(c, e, sym.Type, ""); ok {
					return t
				}
			}
		default:
			if sym.Type.Kind == KLib && c.usedLib != nil {
				if t, ok := c.usedLib.Call(c, e, sym.Type, ""); ok {
					c.noAwait(e, awaited)
					return t
				}
			}
			if sym.Type.Kind == KFunc {
				c.Info.Types[fn] = sym.Type
				return c.valueCall(e, sym.Type, awaited)
			}
		}
		c.errorf(fn.Pos, "GODE_TYPE_002", "%s is not a function", fn.Name)
		c.args(e.Args)
		return Invalid
	case *syntax.MemberExpr:
		if c.globalBuffer(fn.X) {
			// Buffer.from(text, "base64url"): Node's Buffer.
			c.noAwait(e, awaited)
			return c.bufferStatic(e, fn.Name)
		}
		if fn.Name == "randomUUID" && c.webCrypto(fn.X) {
			// globalThis.crypto.randomUUID(), crypto.randomUUID(): Web
			// Crypto's, which node:crypto's randomUUID is.
			if len(e.Args) != 0 {
				c.errorf(e.Pos, "GODE_TYPE_002", "randomUUID takes no arguments")
				c.args(e.Args)
			}
			c.noAwait(e, awaited)
			c.Info.Calls[e] = &CallInfo{Kind: CallLib, Builtin: "node:crypto.randomUUID"}
			return String
		}
		if id, ok := fn.X.(*syntax.Ident); ok {
			if sym := c.scope.lookup(id.Name); isNamespace(sym, id.Name) {
				c.Info.Uses[id] = sym
				c.noAwait(e, awaited)
				if id.Name == "JSON" && fn.Name == "parse" {
					return c.jsonParse(e)
				}
				return c.namespaceCall(e, id.Name, fn.Name)
			}
			if sym := c.scope.lookup(id.Name); sym != nil && sym.Type.Kind == KInvalid && sym.Kind == SymModuleVar {
				c.Info.Uses[id] = sym
				c.args(e.Args) // already reported
				return Invalid
			}
			if sym := c.scope.lookup(id.Name); sym != nil && (sym.Kind == SymNPMObject || (sym.Kind == SymFunc || sym.Kind == SymNPMClass) && sym.NPMObject != nil) {
				c.Info.Uses[id] = sym
				return c.npmMethod(e, sym.NPMObject, fn.Name, awaited)
			}
		}
		px, promised := fn.X.(*syntax.CallExpr)
		promised = promised && (fn.Name == "then" || fn.Name == "catch" || fn.Name == "finally")
		if promised {
			c.promiseOK[px] = true
		}
		recv := c.expr(fn.X, nil)
		if promised && c.promiseCalls[px] {
			return c.promiseMethod(e, fn, recv)
		}
		if recv.Kind == KNullable && (fn.Optional || InOptChain(fn.X)) {
			// x?.method(): called when x is there; otherwise undefined.
			if recv.Elem.Kind == KArray && (fn.Name == "push" || fn.Name == "pop") {
				c.errorf(fn.Pos, "GODE_SUBSET_001", "%s?.%s() is not supported; check %s first", describe(fn.X), fn.Name, describe(fn.X))
				c.args(e.Args)
				return Invalid
			}
			t := c.methodCall(e, fn, recv.Elem, awaited)
			if ci := c.Info.Calls[e]; ci != nil {
				ci.OptRecv, ci.Inner = recv, t
			}
			if t.Kind == KVoid || t.Kind == KInvalid {
				return t
			}
			return UndefOf(t)
		}
		if recv.Kind == KNullable {
			c.errorf(fn.Pos, "GODE_TYPE_002", "%s may be null; check it first or use ?.", describe(fn.X))
			c.args(e.Args)
			return Invalid
		}
		return c.methodCall(e, fn, recv, awaited)
	}
	switch e.Fn.(type) {
	case *syntax.CallExpr, *syntax.AssertExpr, *syntax.IndexExpr, *syntax.ArrowFunc, *syntax.BinaryExpr:
		// handlers.get(k)!(x), makers[i](x), f(a)(b), (async () => {
		// ... })(), (custom ?? fallback)(x): a function value.
		var want *Type
		if a, ok := e.Fn.(*syntax.ArrowFunc); ok && len(a.Params) == 0 && a.Result == nil && len(e.Args) == 0 {
			if x := c.resultExpected[e]; x != nil && x.Kind != KUnknown && x.Kind != KInvalid {
				// (async () => { ... })() where a T is expected: an arrow
				// returning T, whose returns are read as one, as a
				// callback's are.
				want = &Type{Kind: KFunc, Func: &Func{Result: x, Async: a.Async}}
			}
		}
		if a, ok := e.Fn.(*syntax.ArrowFunc); ok && want == nil {
			want = c.iifeParams(a, e.Args)
		}
		t := c.expr(e.Fn, want)
		switch {
		case t.Kind == KFunc:
			return c.valueCall(e, t, awaited)
		case t.Kind == KInvalid:
		case NonNull(t).Kind == KFunc:
			c.errorf(e.Pos, "GODE_TYPE_002", "%s may be null; check it first", describe(e.Fn))
		default:
			c.errorf(e.Pos, "GODE_TYPE_002", "%s is not a function", t)
		}
		c.args(e.Args)
		return Invalid
	}
	c.errorf(e.Pos, "GODE_SUBSET_001", "only named functions and methods can be called")
	c.args(e.Args)
	return Invalid
}

// iifeParams is the function type an arrow called where it is written,
// ((o) => o.name)(state()), takes its parameters without a type from:
// each its argument's, as TypeScript reads them, a literal widened (a
// number of 3). nil when every parameter has a type, or an argument that
// stands for one is a function or an object, which the arrow's
// parameter would type in turn.
func (c *Checker) iifeParams(a *syntax.ArrowFunc, args []syntax.Expr) *Type {
	untyped := false
	for _, p := range a.Params {
		if p.Rest || len(args) > 32 {
			return nil
		}
		untyped = untyped || p.Type == nil
	}
	if !untyped || len(args) > len(a.Params) {
		return nil
	}
	params := make([]*Type, len(a.Params))
	for i, p := range a.Params {
		if p.Type != nil {
			params[i] = c.resolveType(p.Type)
			continue
		}
		if i >= len(args) {
			params[i] = Undefined
			continue
		}
		switch args[i].(type) {
		case *syntax.ArrowFunc, *syntax.ObjectLit, *syntax.ArrayLit, *syntax.SpreadExpr:
			return nil
		}
		// The argument is checked again, against the parameter, as the
		// call's: what this reading reports is dropped.
		n := len(c.diags)
		t := c.expr(args[i], nil)
		c.diags = c.diags[:n]
		if t.Kind == KInvalid {
			return nil
		}
		if t.Kind == KNumber && t.NumLit != "" {
			t = Number
		}
		params[i] = widen(t)
	}
	// The result is the arrow's own: Invalid, which arrow reads as none
	// expected.
	return &Type{Kind: KFunc, Func: &Func{Params: params, Result: Invalid, Async: a.Async}}
}

// indexOf types x[i] on an x that is not null.
func (c *Checker) indexOf(e *syntax.IndexExpr, x *Type) *Type {
	switch x.Kind {
	case KCtor:
		return c.ctorIndex(e, x)
	case KArray:
		c.want(e.Index, c.expr(e.Index, Number), Number)
		return x.Elem
	case KTuple:
		// t[1]: the index must be a literal, whose element has a type
		// of its own.
		n, ok := e.Index.(*syntax.NumberLit)
		if !ok || n.Value != float64(int(n.Value)) || n.Value < 0 || int(n.Value) >= len(x.Members) {
			c.expr(e.Index, nil)
			c.errorf(e.Index.ExprPos(), "GODE_TYPE_002", "a tuple %s is indexed by a number literal from 0 to %d", x, len(x.Members)-1)
			return Invalid
		}
		c.Info.Types[e.Index] = Number
		return x.Members[int(n.Value)]
	case KRecord:
		if IsSymbolRecord(x) {
			// metadata[key]: what the object holds under the symbol,
			// undefined if nothing.
			c.want(e.Index, c.expr(e.Index, SymbolT), SymbolT)
			return x.Elem
		}
		c.want(e.Index, c.expr(e.Index, String), String)
		return x.Elem
	case KString:
		c.want(e.Index, c.expr(e.Index, Number), Number)
		return String
	case KInvalid:
		c.expr(e.Index, nil)
		return Invalid
	case KStruct:
		if ci := x.Struct.Class; ci != nil && (ci.Name == "Uint8Array" || ci.Name == "Uint32Array") && ci.Method("gonextAt") != nil {
			// bytes[i] of a Uint8Array: the byte, undefined past the end;
			// of a Uint32Array the number.
			call := &syntax.CallExpr{Pos: e.Pos, Fn: &syntax.MemberExpr{Pos: e.Pos, X: e.X, Name: "gonextAt"}, Args: []syntax.Expr{e.Index}}
			c.Info.IndexCalls[e] = call
			return c.expr(call, nil)
		}
		// obj[key] with key a property's name, as K extends keyof T
		// bound to "size": that property.
		if id, ok := e.Index.(*syntax.Ident); ok && c.symbolConst(id.Name) && c.scope.lookup(id.Name) == c.module.syms[id.Name] && fieldOf(x.Struct, SymbolKey(id.Name)) != nil {
			// registry[KEY] of an object type of [KEY]?: Registry.
			c.expr(e.Index, nil)
			m := &syntax.MemberExpr{Pos: e.Pos, X: e.X, Name: SymbolKey(id.Name)}
			c.Info.IndexMembers[e] = m
			return c.expr(m, nil)
		}
		k := c.expr(e.Index, nil)
		if lit, ok := e.Index.(*syntax.StringLit); ok {
			k = KeysOf(lit.Value)
		}
		if k.Kind == KString && len(k.Keys) == 1 {
			m := &syntax.MemberExpr{Pos: e.Pos, X: e.X, Name: k.Keys[0]}
			c.Info.IndexMembers[e] = m
			return c.expr(m, nil)
		}
		if t, keys := keyedField(x, k); t != nil {
			// sizes[size] with size "sm" | "md": the property it names,
			// all of one type.
			c.Info.IndexKeys[e] = keys
			return t
		}
	case KLib:
		if ix, ok := c.usedLib.(interface {
			Index(*Checker, *syntax.IndexExpr, *Type) (*Type, bool)
		}); ok {
			if t, ok := ix.Index(c, e, x); ok {
				return t
			}
		}
	}
	c.errorf(e.Pos, "GODE_TYPE_002", "cannot index a %s", x)
	return Invalid
}

// keyedField is the type of the property of the plain object x that a key
// of type k names, and the names it may be: the literals of k, or, for a
// string TypeScript lets index x (a literal union, which gode reads as
// string), every property. nil unless each is a required field and all
// are of one type.
func keyedField(x, k *Type) (*Type, []string) {
	if k.Kind != KString || len(k.Keys) == 1 || k.HTML || classOf(x) != nil || x.Struct == nil || len(x.Struct.Fields) < 2 {
		return nil, nil
	}
	keys := k.Keys
	if keys == nil {
		for _, f := range x.Struct.Fields {
			keys = append(keys, f.Name)
		}
	}
	var t *Type
	for _, key := range keys {
		f := fieldOf(x.Struct, key)
		if f == nil || f.Optional || f.GoName == "" || f.Private || f.Type.Kind == KFunc {
			return nil, nil
		}
		if t == nil {
			t = f.Type
		} else if !Identical(t, f.Type) {
			return nil, nil
		}
	}
	return t, keys
}

// inOptChain reports whether x ends a chain with ?. in it, as
// a?.b().c, whose rest is skipped with it when a is not there.
func InOptChain(x syntax.Expr) bool {
	for {
		switch e := x.(type) {
		case *syntax.MemberExpr:
			if e.Optional {
				return true
			}
			x = e.X
		case *syntax.IndexExpr:
			if e.Optional {
				return true
			}
			x = e.X
		case *syntax.CallExpr:
			x = e.Fn
		default:
			return false
		}
	}
}

// methodCall checks recv.method(...) on a receiver that is not null.
func (c *Checker) methodCall(e *syntax.CallExpr, fn *syntax.MemberExpr, recv *Type, awaited bool) *Type {
	{
		switch recv.Kind {
		case KString:
			c.noAwait(e, awaited)
			return c.stringCall(e, fn.Name)
		case KArray:
			c.noAwait(e, awaited)
			return c.arrayCall(e, recv, fn.Name)
		case KDate:
			c.noAwait(e, awaited)
			return c.dateCall(e, fn.Name)
		case KRegExp:
			c.noAwait(e, awaited)
			return c.regexpCall(e, recv, fn.Name)
		case KMap, KSet:
			c.noAwait(e, awaited)
			return c.collectionCall(e, recv, fn.Name)
		case KNumber:
			c.noAwait(e, awaited)
			return c.numberCall(e, fn.Name)
		case KLib:
			if recv.Lib == LibNodeBuffer {
				c.noAwait(e, awaited)
				return c.bufferMethod(e, fn.Name)
			}
			if c.usedLib != nil {
				if t, ok := c.usedLib.Call(c, e, recv, fn.Name); ok {
					return t
				}
			}
			c.errorf(fn.Pos, "GODE_SUBSET_001", "%s.%s() is not supported", recv, fn.Name)
		case KHandle:
			return c.handleMethod(e, recv.Class, fn.Name, awaited)
		case KGo:
			c.noAwait(e, awaited)
			return c.goMethodCall(e, fn, recv)
		case KBigInt:
			if (fn.Name == "toString" || fn.Name == "toLocaleString") && len(e.Args) == 0 {
				// b.toString(): its digits.
				c.Info.Calls[e] = &CallInfo{Kind: CallBuiltin, Builtin: "bigint.toString", Recv: recv}
				return String
			}
			c.errorf(fn.Pos, "GODE_SUBSET_001", "method %s() on %s is not supported", fn.Name, recv)
		case KSymbol:
			if fn.Name == "toString" && len(e.Args) == 0 {
				// symbol.toString(): Symbol(description).
				c.Info.Calls[e] = &CallInfo{Kind: CallBuiltin, Builtin: "symbol.toString", Recv: recv}
				return String
			}
			c.errorf(fn.Pos, "GODE_SUBSET_001", "method %s() on %s is not supported", fn.Name, recv)
		case KIter:
			if fn.Name == "next" && len(e.Args) == 0 {
				// it.next(): { value, done }; value is the element.
				c.Info.Calls[e] = &CallInfo{Kind: CallBuiltin, Builtin: "iter.next", Recv: recv}
				return IterResultOf(recv.Elem)
			}
			c.errorf(fn.Pos, "GODE_SUBSET_001", "method %s() on %s is not supported", fn.Name, recv)
		case KStruct:
			if ci := classOf(recv); ci != nil {
				c.prismaTypeArgs(e, fn, ci)
				if t, ok := c.classMethodCall(e, fn, ci, awaited); ok {
					return t
				}
			}
			for _, f := range recv.Struct.Fields {
				if f.Name == fn.Name && f.Type.Kind == KFunc && !f.Optional {
					// r.check(v): a function kept in a property.
					c.Info.Types[fn] = c.memberOf(fn, recv)
					return c.valueCall(e, f.Type, awaited)
				}
				if f.Name == fn.Name && NonNull(f.Type).Kind == KFunc && (f.Optional || f.Type.Kind == KNullable) {
					// r.onDone() where r.onDone != null holds.
					t := c.narrowedMember(fn, c.memberOf(fn, recv))
					c.Info.Types[fn] = t
					if t.Kind == KFunc {
						return c.valueCall(e, t, awaited)
					}
					c.errorf(fn.Pos, "GODE_TYPE_002", "%s may be undefined; check it first or call it with ?.()", describe(fn))
					c.args(e.Args)
					return Invalid
				}
			}
			c.errorf(fn.Pos, "GODE_SUBSET_001", "method %s() on %s is not supported", fn.Name, recv)
		case KCtor:
			if f := fieldOf(recv.Struct, fn.Name); f != nil && NonNull(f.Type).Kind == KFunc {
				// page.render(props): the static method of the class a
				// class type names.
				t := c.narrowedMember(fn, c.memberOf(fn, recv))
				c.Info.Types[fn] = t
				if t.Kind == KFunc {
					return c.valueCall(e, t, awaited)
				}
				c.errorf(fn.Pos, "GODE_TYPE_002", "%s may be undefined; check it first or call it with ?.()", describe(fn))
				c.args(e.Args)
				return Invalid
			}
			c.errorf(fn.Pos, "GODE_SUBSET_001", "method %s() on %s is not supported", fn.Name, recv)
		case KRecord:
			if recv.Elem.Kind == KFunc {
				// handlers.save(x): a function kept in a Record.
				t := c.memberOf(fn, recv)
				c.Info.Types[fn] = t
				if t := NonNull(t); t.Kind == KFunc {
					return c.valueCall(e, t, awaited)
				}
			}
			c.errorf(fn.Pos, "GODE_SUBSET_001", "method %s() on %s is not supported", fn.Name, recv)
		case KInvalid:
		default:
			c.errorf(fn.Pos, "GODE_SUBSET_001", "method %s() on %s is not supported", fn.Name, recv)
		}
		c.args(e.Args)
		return Invalid
	}
}

// valueCall checks a call of a function value of type ft.
func (c *Checker) valueCall(e *syntax.CallExpr, ft *Type, awaited bool) *Type {
	c.Info.Calls[e] = &CallInfo{Kind: CallValue}
	c.noteCall(e.Pos, c.valueCallee)
	if m, ok := e.Fn.(*syntax.MemberExpr); ok {
		// this.tasks.list(): a method of the port, which the classes that
		// implement it run: the caller reads or writes what they do.
		if recv := c.Info.Types[m.X]; recv != nil && recv.Kind == KStruct && recv.Struct.Class == nil {
			for _, ci := range c.implementations(recv.Struct) {
				if fi := ci.Method(m.Name); fi != nil {
					c.noteCall(e.Pos, fi)
				}
			}
		}
	}
	if ft.Func.Generic != nil {
		erased := ft.Func
		ft = c.genericValueCall(e, ft.Func.Generic)
		if ft.Kind == KFunc && !sameRepr(&Type{Kind: KFunc, Func: erased}, ft) {
			c.Info.Calls[e].Erased, c.Info.Calls[e].Instance = erased, ft.Func
		}
	}
	if ft.Func.Async && !ft.Func.NPMCallback {
		// An async arrow: awaited, it returns its result or its error.
		c.promiseCalls[e] = true
		switch {
		case !awaited && !c.promiseOK[e]:
			c.errorf(e.Pos, "GODE_TYPE_002", "async call %s must be awaited", describe(e.Fn))
		case awaited && (c.fn == nil || !c.fn.async):
			c.errorf(e.Pos, "GODE_SUBSET_001", "async functions can be called only in async functions")
		}
		c.markThrow(e.Pos)
		return c.callArgs(e, ft.Func)
	}
	c.noAwait(e, awaited)
	return c.callArgs(e, ft.Func)
}

// webCrypto reports whether x is the global crypto: crypto, of no name of
// the program, or globalThis.crypto.
// webGlobals are the Web API's globals that globalThis.X names.
var webGlobals = map[string]bool{"crypto": true, "btoa": true, "atob": true, "fetch": true}

// globalMember is globalThis.crypto, globalThis.btoa and the Web API's
// other globals, of no globalThis declared, as the name: nil of another
// expression, and where the Web API is not there.
func (c *Checker) globalMember(x syntax.Expr) *syntax.Ident {
	m, ok := x.(*syntax.MemberExpr)
	if !ok || m.Optional || !webGlobals[m.Name] {
		return nil
	}
	id, ok := m.X.(*syntax.Ident)
	if !ok || id.Name != "globalThis" || c.scope.lookup("globalThis") != nil {
		return nil
	}
	name := m.Name
	switch {
	case name == "crypto" && c.scope.lookup("gonextCrypto") != nil:
		name = "gonextCrypto"
	case name == "crypto" && c.scope.lookup("crypto") == nil:
		// globalThis.crypto.randomUUID() of no Web API: Node's.
	case c.scope.lookup(name) == nil:
		return nil
	}
	return &syntax.Ident{Pos: m.Pos, Name: name}
}

func (c *Checker) webCrypto(x syntax.Expr) bool {
	switch x := x.(type) {
	case *syntax.Ident:
		return x.Name == "crypto" && c.scope.lookup("crypto") == nil
	case *syntax.MemberExpr:
		id, ok := x.X.(*syntax.Ident)
		return ok && !x.Optional && x.Name == "crypto" && id.Name == "globalThis" && c.scope.lookup("globalThis") == nil
	}
	return false
}

func (c *Checker) args(args []syntax.Expr) {
	for _, a := range args {
		c.expr(a, nil)
	}
}

func (c *Checker) noAwait(e *syntax.CallExpr, awaited bool) {
	if awaited {
		c.notAwaitable(e, "await target must be a call returning Promise<T>")
	}
}

// notAwaitable reports that await reads e, which returns no Promise:
// later, where the await is e's, as e may give a ResultAsync.
func (c *Checker) notAwaitable(e *syntax.CallExpr, msg string) {
	if e == c.awaitTarget {
		c.awaitPending[e] = msg
		return
	}
	c.errorf(e.Pos, "GODE_TYPE_002", "%s", msg)
}

// awaitCall checks await call: a call of an async function, or one
// giving a ResultAsync, whose Result await reads, or match or unwrapOr of
// one.
func (c *Checker) awaitCall(call *syntax.CallExpr) *Type {
	outer := c.awaitTarget
	c.awaitTarget = call
	// No type is expected of the call here: not that of the call checked
	// before it.
	c.callExpected = nil
	t := c.call(call, true)
	c.awaitTarget = outer
	msg, pending := c.awaitPending[call]
	delete(c.awaitPending, call)
	switch {
	case IsResultAsync(t):
		return ResultOf(ResultValue(t), ResultError(t))
	case c.awaitable[call]:
		return t
	case pending && t.Kind == KUnknown:
		// await of a call that gives an unknown, as Promise<unknown> |
		// unknown: what it gives, as gode settles what it awaits.
		return t
	case pending && filepath.Base(c.path) == GonextAppFile:
		// gonext awaits what a route handler returns, as Next.js does: a
		// Response or a Promise of one.
		return t
	case pending:
		c.errorf(call.Pos, "GODE_TYPE_002", "%s", msg)
	}
	return t
}

func (c *Checker) userCall(e *syntax.CallExpr, fi *FuncInfo, awaited bool) *Type {
	c.settleArgs(e, fi)
	c.awaitPromiseArgs(e, fi)
	if fi.Type != nil {
		for i, p := range fi.Type.Params {
			if p == nil {
				// Its signature reads a type that is being read: the
				// parameter's type is not known here.
				c.errorf(e.Pos, "GODE_TYPE_001", "%s: the type of its parameter %d is not known here (a type that reads itself, through typeof or a function's result)", fi.Name, i+1)
				fi.Type.Params[i] = Invalid
			}
		}
	}
	if fi.progGeneric != nil {
		return c.progGenericCall(e, fi, awaited)
	}
	if fi.generic != nil {
		inst, t := c.genericCall(e.Pos, e.Args, fi, c.explicitArgs(e.Pos, fi.generic, e.TypeArgs))
		if inst == nil {
			return t
		}
		c.Info.Calls[e] = &CallInfo{Kind: CallUser, Func: inst}
		if inst.Type.Async {
			c.promiseCalls[e] = true
		}
		switch {
		case inst.Type.Async && !awaited && !c.promiseOK[e]:
			c.errorf(e.Pos, "GODE_TYPE_002", "async call %q must be awaited", inst.Name)
		case inst.Type.Async && !awaited:
			c.markThrow(e.Pos) // its promise, read where it is
		case !inst.Type.Async && awaited:
			c.notAwaitable(e, fmt.Sprintf("await target %q must return Promise<T>", inst.Name))
		}
		c.noteCall(e.Pos, inst)
		c.sendable(e.Args, inst)
		return t
	}
	if len(e.TypeArgs) > 0 {
		c.errorf(e.Pos, "GODE_TYPE_002", "%s takes no type arguments", fi.Name)
	}
	c.Info.Calls[e] = &CallInfo{Kind: CallUser, Func: fi}
	c.funcResult(fi)
	if fi.Type.Async {
		c.promiseCalls[e] = true
	}
	switch {
	case fi.Type.Async && !awaited && !c.promiseOK[e]:
		c.errorf(e.Pos, "GODE_TYPE_002", "async call %q must be awaited", fi.Name)
	case fi.Type.Async && !awaited:
		c.markThrow(e.Pos) // its promise, read where it is
	case !fi.Type.Async && awaited:
		c.notAwaitable(e, fmt.Sprintf("await target %q must return Promise<T>", fi.Name))
	}
	c.noteCall(e.Pos, fi)
	t := c.callArgs(e, fi.Type)
	c.sendable(e.Args, fi)
	return t
}

// noteCall records a call of fi in the call graph, which tells which
// functions throw and touch module state.
func (c *Checker) noteCall(pos syntax.Pos, fi *FuncInfo) {
	if c.fn != nil {
		if c.fn.info != nil {
			c.fn.info.calls = append(c.fn.info.calls, fi)
			if c.fn.tryDepth == 0 {
				c.fn.info.throwCalls = append(c.fn.info.throwCalls, fi)
			}
		}
		if c.fn.arrow != nil {
			c.fn.arrow.calls = append(c.fn.arrow.calls, fi)
			if c.fn.tryDepth == 0 {
				c.fn.arrow.throwCalls = append(c.fn.arrow.throwCalls, fi)
			}
		}
		f := c.fn
		for f.outer != nil && f.tryDepth == 0 {
			// The callback of a built-in method: the call it is in
			// throws what it throws.
			f = f.outer
			if f.tryDepth == 0 {
				if f.info != nil {
					f.info.throwCalls = append(f.info.throwCalls, fi)
				}
				if f.arrow != nil {
					f.arrow.throwCalls = append(f.arrow.throwCalls, fi)
				}
			}
		}
		if f.tryDepth == 0 && !f.canThrow {
			c.callbackCalls = append(c.callbackCalls, callbackCall{path: c.path, pos: pos, fn: fi})
		}
	} else if fi.Type.Async {
		c.errorf(pos, "GODE_SUBSET_001", "async functions cannot be called at the top level")
	}
}

// oneOf checks a value set as a union of a function and another type,
// typing it as the member its shape asks for.
// oneOfExpected is the type expected of e where one of the members of the
// KOneOf t goes: an arrow is typed as its function, an object literal as
// its object type, and other values by the whole.
func oneOfExpected(e syntax.Expr, t *Type) *Type {
	want := func(k Kind) *Type {
		for _, m := range NonNull(t).Members {
			if m.Kind == k {
				return m
			}
		}
		return t
	}
	switch e := e.(type) {
	case *syntax.ArrowFunc:
		return want(KFunc)
	case *syntax.ArrayLit:
		// ["age", 27] as a tuple member, else an array one.
		if m := want(KTuple); m != t {
			return m
		}
		return want(KArray)
	case *syntax.ObjectLit:
		if u := NonNull(t); ClassOrRecord(u) {
			// { "x-id": id } of Headers | Record<string, string>: never an
			// instance of the class, so the Record.
			return want(KRecord)
		}
		// Of a union of object types, the member the literal's
		// discriminant names.
		if o := ObjectPart(NonNull(t)); o != nil {
			if o.Kind == KStruct {
				return o
			}
			t = o
		}
		if u := NonNull(t); presenceTold(u) {
			// { provide, useClass }: the member only useClass is on.
			for _, m := range u.Members {
				prop := UniqueProp(u, m)
				for _, p := range e.Props {
					if p.Spread || p.KeyExpr != nil {
						return t
					}
					if p.Key == prop {
						return m
					}
				}
			}
			return t
		}
		if prop := PresenceProp(NonNull(t)); prop != "" {
			// { issues } or { value }: the member that has the property
			// the literal has, or the other.
			has, lacks := presenceOf(NonNull(t), prop)
			for _, p := range e.Props {
				if p.Spread || p.KeyExpr != nil {
					return t
				}
				if p.Key == prop {
					return has
				}
			}
			return lacks
		}
		if disc := Discriminant(NonNull(t)); disc != "" {
			for _, p := range e.Props {
				v := p.Value
				if a, ok := v.(*syntax.AssertExpr); ok {
					// kind: "driver-lifecycle" as const, also after a
					// spread ({ ...value, kind: "x" as const }).
					v = a.X
				}
				if lit, ok := v.(*syntax.StringLit); ok && p.Key == disc && !p.Spread {
					if m := unionMembers(NonNull(t), []string{lit.Value}, false); m != nil {
						return m
					}
				}
				if b, ok := v.(*syntax.BoolLit); ok && p.Key == disc && !p.Spread {
					if m := unionMembers(NonNull(t), []string{strconv.FormatBool(b.Value)}, false); m != nil {
						return m
					}
				}
			}
		}
		// Of several object types, the one with the literal's
		// properties, all it requires among them, and whose types take
		// the literals it is written with ({ name: 1 } of { name: string
		// } | { name: number }); else the first with the properties.
		var first *Type
		for _, m := range NonNull(t).Members {
			if m.Kind == KStruct && literalFits(e, m.Struct) {
				if literalKindsFit(e, m.Struct) {
					return m
				}
				if first == nil {
					first = m
				}
			}
		}
		if first != nil {
			return first
		}
		return want(KStruct)
	}
	return t
}

// literalKindsFit reports whether each property of e written as a literal
// (a string, number, boolean or null) is of a type the property of st
// takes, of the literal type it has if one.
func literalKindsFit(e *syntax.ObjectLit, st *Struct) bool {
	for _, p := range e.Props {
		f := fieldOf(st, p.Key)
		if f == nil {
			continue
		}
		ft := f.Type
		switch v := p.Value.(type) {
		case *syntax.StringLit:
			n := NonNull(ft)
			if n.Kind != KString && n.Kind != KUnknown || fieldLit(f) != "" && fieldLit(f) != v.Value {
				return false
			}
		case *syntax.NumberLit:
			if k := NonNull(ft).Kind; k != KNumber && k != KUnknown {
				return false
			}
		case *syntax.BoolLit:
			if k := NonNull(ft).Kind; k != KBool && k != KUnknown || fieldLit(f) != "" && fieldLit(f) != strconv.FormatBool(v.Value) {
				return false
			}
		case *syntax.NullLit:
			if ft.Kind != KNullable && ft.Kind != KNull && ft.Kind != KUnknown && !f.Optional {
				return false
			}
		}
	}
	return true
}

func literalFits(e *syntax.ObjectLit, st *Struct) bool {
	has := map[string]bool{}
	for _, p := range e.Props {
		if p.Spread {
			return false
		}
		has[p.Key] = true
	}
	for _, f := range st.Fields {
		if !f.Optional && !has[f.Name] {
			return false
		}
		delete(has, f.Name)
	}
	return len(has) == 0
}

func (c *Checker) oneOf(e syntax.Expr, t *Type) {
	o := NonNull(t)
	src := c.expr(e, o)
	if src.Kind == KNull && t.Kind == KNullable {
		return
	}
	if src.Kind == KNullable && t.Kind == KNullable && src.Elem.Kind == KOneOf && Assignable(src.Elem, o) {
		// inject: options?.inject, of an optional property: missing
		// where options is.
		return
	}
	if OneOfMember(src, o) == nil && !(src.Kind == KOneOf && Assignable(src, o)) {
		c.errorf(e.ExprPos(), "GODE_TYPE_002", "%s cannot be set as %s", src, o)
	}
}

func (c *Checker) callArgs(e *syntax.CallExpr, fn *Func) *Type {
	if filepath.Base(c.path) == GonextAppFile && !fn.Rest && len(e.Args) > len(fn.Params) {
		// gonext calls a route handler as Next.js does, with the request
		// and the route's params: a handler that takes fewer leaves the
		// rest, as JavaScript does.
		e.Args = e.Args[:len(fn.Params)]
	}
	saved := c.callee
	c.callee = nil
	if id, ok := e.Fn.(*syntax.Ident); ok {
		if sym := c.scope.lookup(id.Name); sym != nil && sym.Kind == SymFunc && sym.Func != nil && sym.Func.Type == fn {
			c.callee = sym.Func
		}
	}
	defer func() { c.callee = saved }()
	return c.argsFor(e.Pos, e.Args, fn)
}

// requiredArgs is the number of arguments a call of fn must pass: optional
// parameters are nullable, and only trailing ones can be left out.
// narrowedFromNullable reports whether e reads a variable a check narrowed
// from a type that may be missing.
func (c *Checker) narrowedFromNullable(e syntax.Expr) bool {
	id, ok := e.(*syntax.Ident)
	if !ok {
		return false
	}
	sym := c.scope.lookup(id.Name)
	return sym != nil && sym.NarrowedFrom != nil && sym.NarrowedFrom.Type != nil && sym.NarrowedFrom.Type.Kind == KNullable
}

func requiredArgs(fn *Func) int {
	required := 0
	for i, p := range fn.Params {
		if p == nil {
			continue
		}
		if fn.Rest && i == len(fn.Params)-1 {
			break
		}
		// unknown takes undefined: an optional unknown, as option?: T of
		// dayjs.extend, may be left out.
		if p.Kind != KNullable && p.Kind != KNull && p.Kind != KUnknown {
			required = i + 1
		}
	}
	return required
}

func (c *Checker) argsFor(pos syntax.Pos, args []syntax.Expr, fn *Func) *Type {
	callee := c.callee
	c.callee = nil
	if fn.Rest {
		// ...xs: T[]: the arguments from there on are the elements of an
		// array literal, spreads included.
		n := len(fn.Params) - 1
		if required := requiredArgs(fn); len(args) < required {
			c.errorf(pos, "GODE_TYPE_002", "expected at least %d argument(s), got %d", required, len(args))
		}
		head := args[:min(n, len(args))]
		c.argsFor(pos, head, &Func{Params: fn.Params[:len(head)], Result: fn.Result})
		if len(args) > n {
			lit := &syntax.ArrayLit{Pos: args[n].ExprPos(), Elems: args[n:]}
			c.want(lit, c.expr(lit, fn.Params[n]), fn.Params[n])
		}
		return fn.Result
	}
	required := requiredArgs(fn)
	if len(args) < required || len(args) > len(fn.Params) {
		c.errorf(pos, "GODE_TYPE_002", "expected %d argument(s), got %d", len(fn.Params), len(args))
	}
	for i, a := range args {
		if i >= len(fn.Params) {
			c.expr(a, nil)
			continue
		}
		if id, ok := a.(*syntax.Ident); ok && NonNull(fn.Params[i]).Kind == KFunc {
			// A function with a rest parameter, passed as a function of
			// fixed parameters: an arrow calling it.
			if sym := c.scope.lookup(id.Name); sym != nil && sym.Kind == SymFunc && sym.Func != nil && sym.Func.Type.Rest {
				a = &syntax.ArrowFunc{Pos: id.Pos, Ref: id}
				args[i] = a
			}
		}
		if f := NonNull(fn.Params[i]); f.Kind == KFunc && f.Func.NPMCallback {
			t := c.expr(a, fn.Params[i])
			if !callbackFits(t, fn.Params[i]) {
				c.errorf(a.ExprPos(), "GODE_TYPE_002", "%s cannot be passed as a callback of type %s", t, f)
			}
			continue
		}
		at := c.expr(a, fn.Params[i])
		if callee != nil && !Assignable(at, fn.Params[i]) && DataNarrows(at, fn.Params[i]) && c.readsParam(callee.Decl, i) {
			// buildLookupKey(input), of an object with more properties,
			// a function that only reads it: a copy of its type's.
			c.Info.NarrowValues[a] = true
			continue
		}
		if callee != nil && NonNull(at).Kind == KStruct && NonNull(fn.Params[i]).Kind == KStruct && !Identical(NonNull(at), NonNull(fn.Params[i])) && DataCovariant(at, fn.Params[i]) && writesParam(callee.Decl, i) {
			// Go passes a copy as the parameter's type, which the writes
			// of the function would not reach.
			c.errorf(a.ExprPos(), "GODE_SUBSET_001", "%s writes to its parameter, of type %s: pass an object of that type, as Go would pass a copy of this %s that the writes do not reach", callee.Name, fn.Params[i], at)
			continue
		}
		c.want(a, at, fn.Params[i])
	}
	return fn.Result
}

// ---- object and array literals, arrows ----

func (c *Checker) object(e *syntax.ObjectLit, expected *Type) *Type {
	expected = jsonArgTarget(expected, false)
	target := expected
	if target != nil {
		target = NonNull(target)
	}
	computed := false
	for _, p := range e.Props {
		computed = computed || p.KeyExpr != nil
	}
	if computed && target != nil && target.Kind == KStruct {
		if t, ok := c.computedStruct(e, target); ok {
			return t
		}
	}
	if computed && target == nil {
		// { active, [field]: version } without a type: a Record of the
		// values' type, or of unknowns when they differ, as TypeScript's
		// index signature reads them.
		if elem := c.computedElem(e); elem != nil {
			return c.object(e, RecordOf(elem))
		}
	}
	if computed && (target == nil || target.Kind != KRecord) {
		c.errorf(e.Pos, "GODE_SUBSET_001", "an object with computed property names, { [k]: v }, needs a Record<string, T> type; annotate it")
		for _, p := range e.Props {
			if p.KeyExpr != nil {
				c.expr(p.KeyExpr, nil)
			}
			c.expr(p.Value, nil)
		}
		return Invalid
	}
	if target != nil && target.Kind == KStruct {
		return c.structLiteral(e, target)
	}
	if target != nil && target.Kind == KRecord {
		for _, p := range e.Props {
			if p.KeyExpr != nil {
				if kt := c.expr(p.KeyExpr, nil); kt.Kind != KString && kt.Kind != KNumber && kt.Kind != KInvalid {
					c.errorf(p.KeyExpr.ExprPos(), "GODE_TYPE_002", "a property name must be a string or a number, not %s", kt)
				}
			}
			if p.Spread {
				t := c.expr(p.Value, target)
				if t.Kind == KNullable && NonNull(t).Kind == KRecord {
					// ...(options.logContext ?? {}), written ...x: nothing
					// of undefined.
					t = NonNull(t)
				}
				if st := NonNull(t); st.Kind == KUnknown && len(st.Members) == 0 && !st.JSONArg && target.Elem.Kind == KUnknown && len(target.Elem.Members) == 0 {
					// { ...(args.where as object | undefined), tenantId }:
					// the properties the value has when it runs.
					c.Info.UnknownSpreads[p.Value] = true
					continue
				}
				if st := NonNull(t); st.Kind == KStruct && !st.Struct.External && st.Struct.Class == nil && target.Elem.Kind == KUnknown && len(target.Elem.Members) == 0 {
					// { ...context, zentra } of a Record<string, unknown>:
					// the object's properties, none of undefined.
					continue
				}
				c.want(p.Value, t, target)
				continue
			}
			c.want(p.Value, c.expr(p.Value, target.Elem), target.Elem)
		}
		return target
	}
	if t, ok := c.spreadObject(e); ok {
		return t
	}
	// No usable contextual type: the literal defines an anonymous struct.
	st := &Struct{}
	seen := map[string]bool{}
	for _, p := range e.Props {
		if p.Spread {
			c.errorf(p.Pos, "GODE_TYPE_001", "spread needs a known object type; annotate the variable")
			c.expr(p.Value, nil)
			continue
		}
		if p.Getter {
			c.errorf(p.Pos, "GODE_SUBSET_001", "the getter %s needs the object's type, an interface with %s readonly; annotate it", p.Key, p.Key)
			c.expr(p.Value, nil)
			continue
		}
		var want *Type
		if v, ok := p.Value.(*syntax.ArrayLit); ok && len(v.Elems) == 0 && (expected == nil || expected.Kind == KUnknown && len(expected.Members) == 0 && !expected.JSONArg) {
			// Response.json({ ok: true, suggestions: [] }): an empty
			// array of unknowns, as TypeScript reads it as never[], to
			// which nothing can be added.
			want = emptyElem
		}
		t := c.expr(p.Value, want)
		switch t.Kind {
		case KNull:
			// { publishedAt: null }: a property of null, as TypeScript
			// reads it, which passes where a T | null is read.
		case KVoid:
			c.errorf(p.Pos, "GODE_TYPE_002", "%q gets a function result that is nothing", p.Key)
			t = Invalid
		}
		if seen[p.Key] {
			c.errorf(p.Pos, "GODE_BIND_001", "duplicate property %q", p.Key)
			continue
		}
		seen[p.Key] = true
		st.Fields = append(st.Fields, litField(p.Key, t))
	}
	return &Type{Kind: KStruct, Struct: st}
}

// computedStruct checks { tab, [pageParam]: page } where an object type is
// expected whose optional properties of one type the key, of a union of
// string literals ("tripsPage" | "ratingsPage"), names (of a string, those
// of the value's type): the object of the other properties, and the
// property the key names set where it runs.
func (c *Checker) computedStruct(e *syntax.ObjectLit, target *Type) (*Type, bool) {
	base := &syntax.ObjectLit{Pos: e.Pos}
	var keys []*ComputedProp
	for _, p := range e.Props {
		if p.KeyExpr == nil {
			base.Props = append(base.Props, p)
			continue
		}
		mark := len(c.diags)
		kt := c.expr(p.KeyExpr, nil)
		if kt.Kind != KString || len(c.diags) > mark {
			c.diags = c.diags[:mark]
			return nil, false
		}
		var fields []*Field
		for _, k := range kt.Keys {
			f := fieldOf(target.Struct, k)
			if f == nil || !f.Optional || len(fields) > 0 && !Identical(optionalCore(f.Type), optionalCore(fields[0].Type)) {
				return nil, false
			}
			fields = append(fields, f)
		}
		if len(kt.Keys) == 0 {
			// A key of a union of literals the program declares, which
			// gode reads as a string: the optional properties of the
			// value's type it may name.
			mark := len(c.diags)
			vt := c.expr(p.Value, nil)
			if len(c.diags) > mark {
				c.diags = c.diags[:mark]
				return nil, false
			}
			for _, f := range target.Struct.Fields {
				if f.Optional && Identical(optionalCore(f.Type), NonNull(vt)) {
					fields = append(fields, f)
				}
			}
		}
		if len(fields) == 0 {
			return nil, false
		}
		keys = append(keys, &ComputedProp{Key: p.KeyExpr, Value: p.Value, Fields: fields})
	}
	for _, k := range keys {
		ft := optionalCore(k.Fields[0].Type)
		c.want(k.Value, c.expr(k.Value, ft), ft)
	}
	t := c.structLiteral(base, target)
	c.Info.Types[base] = t
	c.Info.Computed[e] = &ComputedObject{Base: base, Props: keys}
	return t, true
}

func (c *Checker) structLiteral(e *syntax.ObjectLit, target *Type) *Type {
	if target.Struct.Incomplete {
		c.errorf(e.Pos, "GODE_SUBSET_001", "%s has properties gode cannot represent: its values come from the package, and cannot be built", target)
	}
	set := map[string]bool{}
	spread := false
	for i, p := range e.Props {
		if p.Spread && c.litSpread(p.Value, target) {
			spread = true
			continue
		}
		if p.Spread {
			// The keys written after it replace its: { ...settings,
			// qrImage: { ...qrImage, url } } takes settings' qrImage not.
			later := map[string]bool{}
			for _, q := range e.Props[i+1:] {
				if !q.Spread && q.KeyExpr == nil {
					later[q.Key] = true
				}
			}
			if t := c.expr(p.Value, target); !Assignable(t, target) && !spreadFitsBut(t, target, later) {
				c.want(p.Value, t, target)
			}
			spread = true
			continue
		}
		var field *Field
		for _, f := range target.Struct.Fields {
			if f.Name == p.Key {
				field = f
			}
		}
		if field == nil {
			c.errorf(p.Pos, "GODE_TYPE_002", "property %q does not exist on %s", p.Key, target)
			c.expr(p.Value, nil)
			continue
		}
		set[p.Key] = true
		ft := field.Type
		if ft == nil {
			// A type being read when the literal is checked, as one a
			// function's result reads through typeof.
			c.errorf(p.Pos, "GODE_TYPE_001", "the type of the property %q is not known here (a type that reads itself, through typeof or a function's result)", p.Key)
			c.expr(p.Value, nil)
			continue
		}
		if field.Optional && !target.Struct.External {
			ft = NullableOf(ft)
		}
		if p.Getter {
			c.getterProp(p, target, field, ft)
			continue
		}
		if f := NonNull(ft); f.Kind == KFunc && f.Func.NPMCallback {
			t := c.expr(p.Value, ft)
			if !callbackFits(t, ft) {
				c.errorf(p.Value.ExprPos(), "GODE_TYPE_002", "%s cannot be set as a callback of type %s", t, f)
			}
			continue
		}
		if f := NonNull(ft); f.Kind == KOneOf {
			c.oneOf(p.Value, ft)
			continue
		}
		vt := c.expr(p.Value, ft)
		if c.jsxProps[e] && !Assignable(vt, ft) && DataNarrows(vt, ft) {
			// <PlanList plans={plans} /> of records with more properties:
			// a copy, which the render reads at once.
			c.Info.NarrowValues[p.Value] = true
			continue
		}
		c.want(p.Value, vt, ft)
	}
	if !spread && !c.asLits[e] {
		for _, f := range target.Struct.Fields {
			if !f.Optional && !set[f.Name] {
				c.errorf(e.Pos, "GODE_TYPE_002", "property %q is missing in %s", f.Name, target)
			}
		}
	}
	return target
}

// AnyClass is the type of a class of the program, whatever its instances
// and statics: a class type of no properties.
var AnyClass = &Type{Kind: KCtor, Struct: &Struct{}}

// classList reports whether es are two or more classes of the program,
// not all the same, as a module lists its handlers.
func (c *Checker) classList(es []syntax.Expr) bool {
	if len(es) < 2 {
		return false
	}
	seen := map[string]bool{}
	for _, x := range es {
		id, ok := x.(*syntax.Ident)
		if !ok {
			return false
		}
		sym := c.scope.lookup(id.Name)
		if sym == nil || sym.Kind != SymClass || c.genericClasses[id.Name] != nil {
			return false
		}
		seen[id.Name] = true
	}
	return len(seen) > 1
}

func (c *Checker) array(e *syntax.ArrayLit, expected *Type) *Type {
	expected = jsonArgTarget(expected, true)
	if expected == pairHint && len(e.Elems) == 2 && !slices.ContainsFunc(e.Elems, isSpread) {
		// [k, v] where entries are expected: a pair.
		return TupleOf(c.expr(e.Elems[0], nil), c.expr(e.Elems[1], nil))
	}
	var elemHint *Type
	if expected == pairHint {
		expected = nil
	} else if expected != nil && expected.Kind == KArray && expected.Elem == pairHint {
		expected, elemHint = nil, pairHint
	}
	if slices.ContainsFunc(e.Elems, isSpread) {
		return c.spreadArray(e, expected)
	}
	if expected != nil && NonNull(expected).Kind == KTuple {
		// ["a", 1] where [string, number] is expected.
		target := NonNull(expected)
		required := len(target.Members)
		for required > 0 && target.Members[required-1].Kind == KNullable {
			required--
		}
		if len(e.Elems) < required || len(e.Elems) > len(target.Members) {
			c.errorf(e.Pos, "GODE_TYPE_002", "expected %s, got %d element(s)", target, len(e.Elems))
		}
		for i, x := range e.Elems {
			if i < len(target.Members) {
				c.want(x, c.expr(x, target.Members[i]), target.Members[i])
			} else {
				c.expr(x, nil)
			}
		}
		return target
	}
	if expected != nil && NonNull(expected).Kind == KArray {
		target := NonNull(expected)
		for _, x := range e.Elems {
			c.want(x, c.expr(x, target.Elem), target.Elem)
		}
		return target
	}
	if len(e.Elems) == 0 && expected == emptyElem {
		// [] of a property of an object of no type: of nothing, which
		// infers no type parameter.
		return ArrayOf(emptyElem)
	}
	if len(e.Elems) == 0 && expected != nil && expected.Kind == KUnknown && len(expected.Members) == 0 && !expected.JSONArg {
		// [] where any value is: an empty array of unknowns.
		return ArrayOf(Unknown)
	}
	if len(e.Elems) == 0 {
		c.errorf(e.Pos, "GODE_TYPE_001", "cannot infer the element type of []; annotate it, as in const xs: string[] = []")
		return Invalid
	}
	if expected != nil && expected.Kind == KUnknown && len(expected.Members) == 0 && !expected.JSONArg && c.differentData(e.Elems) {
		// OR: [{ lockedUntil: null }, { lockedUntil: { lte: now } }] in a
		// Record<string, unknown>: unknowns, each of its own type.
		for _, x := range e.Elems {
			c.want(x, c.expr(x, nil), Unknown)
		}
		return ArrayOf(Unknown)
	}
	if expected == nil && elemHint == nil && len(e.Elems) > 1 {
		if m := c.mergedDataObjects(e.Elems); m != nil {
			// Objects of data of different properties, as a catalog's
			// fields: one type of them all.
			for _, x := range e.Elems {
				c.want(x, c.expr(x, m), m)
			}
			return ArrayOf(m)
		}
	}
	if expected == nil && elemHint == nil && len(e.Elems) > 1 {
		if u := c.shapeUnion(e.Elems); u != nil {
			// Objects of different shapes, as a module's providers: of
			// the union of their shapes, each object its own.
			for _, x := range e.Elems {
				c.want(x, c.expr(x, u), u)
			}
			return ArrayOf(u)
		}
	}
	if expected == nil && elemHint == nil && c.classList(e.Elems) {
		// [AcceptApi, RejectApi], classes a module lists: an array of
		// classes, each read as its class type, which passes as a class
		// type each of them passes as.
		elem := &Type{Kind: KCtor, Struct: &Struct{}}
		for _, x := range e.Elems {
			if t := c.expr(x, nil); t.Kind == KClassRef && !slices.Contains(elem.Classes, t.Ref) {
				elem.Classes = append(elem.Classes, t.Ref)
			}
		}
		for _, x := range e.Elems {
			c.want(x, c.expr(x, elem), elem)
		}
		return ArrayOf(elem)
	}
	if expected == nil && elemHint == nil && len(e.Elems) > 1 {
		if j := c.joinedElems(e.Elems); j != nil {
			// ["Content-Type", auth ? "Authorization" : null] or [id,
			// size]: of one type of them all, string | null, string |
			// number.
			for _, x := range e.Elems {
				c.want(x, c.expr(x, j), j)
			}
			return ArrayOf(j)
		}
	}
	first := c.expr(e.Elems[0], elemHint)
	for _, x := range e.Elems[1:] {
		t := c.expr(x, first)
		if !Identical(t, first) && t.Kind != KInvalid && first.Kind != KInvalid {
			c.errorf(x.ExprPos(), "GODE_TYPE_002", "array elements must have one type, got %s and %s", first, t)
		}
	}
	if first.Kind == KNull {
		c.errorf(e.Pos, "GODE_TYPE_001", "cannot infer the element type from null; annotate the array")
		return Invalid
	}
	return ArrayOf(first)
}

// joinedElems is the type elements of different types join in, of
// primitives and null: string | null, string | number. nil when they are
// all of one type, or of types that do not join.
func (c *Checker) joinedElems(elems []syntax.Expr) *Type {
	mark := len(c.diags)
	defer func() { c.diags = c.diags[:mark] }()
	var j *Type
	mixed := false
	for _, x := range elems {
		t := c.expr(x, nil)
		if t.Kind == KString && len(t.Keys) > 0 {
			t = String // the type, not the literal
		}
		switch base := NonNull(t); {
		case t.Kind == KNull, base.Kind == KString, base.Kind == KNumber, base.Kind == KBool, isPrimUnion(base):
		default:
			return nil
		}
		if j == nil {
			j = t
			continue
		}
		if Identical(j, t) {
			continue
		}
		mixed = true
		before := len(c.diags)
		j = c.unify(x.ExprPos(), j, t, nil)
		if len(c.diags) > before || j.Kind == KInvalid {
			return nil
		}
	}
	if !mixed || j == nil || j.Kind == KNull {
		return nil
	}
	return j
}

func isSpread(x syntax.Expr) bool {
	_, ok := x.(*syntax.SpreadExpr)
	return ok
}

// spreadArray types [a, ...xs, b]: an array whose elements are a, those of
// xs and b.
func (c *Checker) spreadArray(e *syntax.ArrayLit, expected *Type) *Type {
	var elem *Type
	if expected != nil {
		switch t := NonNull(expected); t.Kind {
		case KArray:
			elem = t.Elem
		case KTuple:
			c.errorf(e.Pos, "GODE_SUBSET_001", "spread (...) into a tuple is not supported; build the tuple element by element")
			return Invalid
		}
	}
	if elem == nil {
		// [{ provide, useClass }, ...(ok ? [{ provide, useFactory }] :
		// [])]: of the union of the objects' shapes, when they differ.
		elem = c.shapeUnion(e.Elems)
	}
	for _, x := range e.Elems {
		t := c.elemOf(x, elem)
		if elem == nil && t.Kind != KInvalid {
			elem = t
		}
	}
	if elem == nil {
		return Invalid
	}
	if elem.Kind == KNull {
		c.errorf(e.Pos, "GODE_TYPE_001", "cannot infer the element type from null; annotate the array")
		return Invalid
	}
	return ArrayOf(elem)
}

// elemOf types an element of an array literal or a spread argument, which
// gives elements of type elem when elem is known: x itself, or the
// elements of ...x. It returns their type.
func (c *Checker) elemOf(x syntax.Expr, elem *Type) *Type {
	sp, ok := x.(*syntax.SpreadExpr)
	if !ok {
		t := c.expr(x, elem)
		if elem != nil {
			c.want(x, t, elem)
		} else if t.Kind == KInvalid {
			return t
		}
		return t
	}
	var want *Type
	if elem != nil {
		want = ArrayOf(elem)
	}
	t := c.expr(sp.X, want)
	sp.X, t = c.iterable(sp.X, t)
	c.Info.Types[sp] = t
	var got *Type
	switch t.Kind {
	case KArray, KSet, KIter:
		got = t.Elem
	case KMap:
		got = TupleOf(t.Key, t.Elem)
	case KString:
		got = String // its characters
	case KInvalid:
		return Invalid
	default:
		c.errorf(sp.Pos, "GODE_TYPE_002", "spread (...) needs an array or a string, got %s", t)
		return Invalid
	}
	if elem != nil && !Identical(got, elem) && !Assignable(got, elem) {
		c.errorf(sp.Pos, "GODE_TYPE_002", "spread gives %s elements where %s is expected", got, elem)
	}
	return got
}

// arrow types an arrow function. Callback arrows (handler false) cannot
// await or throw. The expected type, when known, supplies parameter types.
// inlineArrow types the callback of a built-in method, which runs within
// the call.
func (c *Checker) inlineArrow(e *syntax.ArrowFunc, expected *Type) *Type {
	c.inline = true
	return c.arrow(e, expected, false)
}

func (c *Checker) arrow(e *syntax.ArrowFunc, expected *Type, handler bool) *Type {
	if as, ok := e.Expr.(*syntax.AssertExpr); ok && as.Op == "as" && as.Type != nil && as.Type.Kind == syntax.TypeName && as.Type.Name == "void" {
		// () => void emit(): the statement void emit(), which starts an
		// async emit without waiting for it.
		e.Body = &syntax.Block{Pos: as.Pos, Stmts: []syntax.Stmt{&syntax.ExprStmt{Pos: as.Pos, X: as}}}
		e.Expr = nil
	}
	if len(e.TypeParams) > 0 {
		// run<T>(...) { ... } of an object literal: one function, its type
		// parameters unknown, as the generic method it implements is.
		bind := map[string]*Type{}
		for name, t := range c.typeArgs {
			bind[name] = t
		}
		for _, tp := range e.TypeParams {
			bind[tp.Name] = Unknown
		}
		saved := c.typeArgs
		c.typeArgs = bind
		defer func() { c.typeArgs = saved }()
	}
	inline := c.inline
	c.inline = false
	var want *Func
	if expected != nil && NonNull(expected).Kind == KFunc {
		want = NonNull(expected).Func
	}
	if aw, ok := e.Expr.(*syntax.AwaitExpr); ok && e.Async && e.Result == nil && (want == nil || want.Result == nil || want.Result.Kind == KUnknown || want.Result.Kind == KInvalid) {
		if call, ok := aw.X.(*syntax.CallExpr); ok && isPromiseAll(call.Fn) {
			// read(() => Promise.all([a(), b()])) of read<T>(work: () =>
			// Promise<T>): T is the tuple of their results, as
			// TypeScript reads it, also when they are of one type.
			if c.tupleAll == nil {
				c.tupleAll = map[*syntax.CallExpr]bool{}
			}
			c.tupleAll[call] = true
		}
	}
	if e.Ref != nil {
		own, ok := c.refArrow(e, want)
		if !ok {
			t := c.expr(e.Ref, expected)
			c.Info.Types[e.Ref] = t
			return t
		}
		if own == nil && e.Expr == nil {
			// Reported: a function of no known shape, so that callers
			// reading its result do not cascade.
			return &Type{Kind: KFunc, Func: &Func{Result: Invalid}}
		}
		if want == nil {
			want = own
		}
	}
	// () => f() of an async f, in an async function or where an async
	// function is expected: an async arrow, which returns what f
	// resolves to. Elsewhere, as p.then(() => f()), f's promise is read
	// where the arrow is called.
	// Its parameters are known to awaitBody, which reads (db) =>
	// db.findMany() as the async call it is.
	outer := c.scope
	c.scope = &scope{parent: outer, syms: map[string]*Symbol{}, fn: true}
	for i, p := range e.Params {
		var pt *Type
		switch {
		case p.Type != nil:
			mark := len(c.diags)
			pt = c.resolveType(p.Type)
			c.diags = c.diags[:mark]
		case want != nil && i < len(want.Params) && !p.Rest:
			pt = want.Params[i]
		}
		if pt != nil && p.Name != "" {
			c.scope.syms[p.Name] = &Symbol{Name: p.Name, GoName: goLocal(p.Name), Kind: SymParam, Type: pt}
		}
	}
	// const read = (db: Tx) => db.row.findUnique(...), of no type
	// expected, in any function: it returns the promise, as an async
	// arrow does.
	c.awaitBody(e, c.awaitsBody || want != nil && want.Async || !inline && c.fn != nil && (c.fn.async || want == nil))
	c.scope = outer
	c.awaitsBody = false
	fn := &Func{Async: e.Async}
	info := &ArrowInfo{Type: fn, Handler: handler}
	// A callback given to an npm package may throw: the error crosses
	// JavaScript as an exception. So may an arrow kept as a value, as a
	// panic that its callers recover.
	// An async arrow returns its error, as async functions do.
	npm := want != nil && want.NPMCallback
	info.Value = !handler && !npm && !inline && !e.Async
	canThrow := handler || npm || info.Value || e.Async && !inline
	c.Info.Arrows[e] = info
	saved := c.scope
	c.scope = &scope{parent: c.scope, syms: map[string]*Symbol{}, fn: true}
	defer func() { c.scope = saved }()
	// restAt is where the expected function's rest parameter is,
	// (...xs: number[]) => number: a rest parameter there is its array,
	// and plain ones there and after are its elements (RestPicks).
	restAt := -1
	if want != nil && want.Rest && len(want.Params) > 0 {
		restAt = len(want.Params) - 1
	}
	for i, p := range e.Params {
		// (input = fallback) where the caller may leave it out: the
		// expected parameter is optional, or unknown.
		wantDefault := p.Default != nil && want != nil && i < len(want.Params) && !p.Rest &&
			(want.Params[i].Kind == KNullable && want.Params[i].Undef || want.Params[i].Kind == KUnknown)
		if p.Default != nil && want != nil && !wantDefault {
			c.errorf(p.Pos, "GODE_SUBSET_001", "default values of callback parameters are supported where the parameter is optional")
		}
		var t *Type
		switch {
		case p.Rest && restAt == i && i == len(e.Params)-1:
			fn.Rest = true
			t = want.Params[i]
			if p.Type != nil {
				if t = c.resolveType(p.Type); !Identical(t, want.Params[i]) {
					c.errorf(p.Pos, "GODE_TYPE_002", "parameter %q should be %s", p.Name, want.Params[i])
				}
			}
		case restAt >= 0 && i >= restAt && !p.Rest:
			elem := want.Params[restAt].Elem
			t = elem
			if p.Type != nil {
				if t = c.resolveType(p.Type); !Identical(t, elem) {
					c.errorf(p.Pos, "GODE_TYPE_002", "parameter %q should be %s", p.Name, elem)
				}
			}
			info.RestPicks = true
		case p.Rest && i == len(e.Params)-1 && p.Type != nil && c.resolveType(p.Type).Kind == KTuple:
			// (...args: [A, B]) => ...: an arrow of two parameters, whose
			// tuple args is.
			tt := c.resolveType(p.Type)
			for k, m := range tt.Members {
				name := fmt.Sprintf("gode_%s%d", p.Name, k)
				fn.Params = append(fn.Params, m)
				fn.Names = append(fn.Names, name)
				sym := &Symbol{Name: name, GoName: goLocal(name), Kind: SymParam, Type: m}
				info.Params = append(info.Params, sym)
			}
			if want != nil && !Identical(&Type{Kind: KFunc, Func: &Func{Params: fn.Params}}, &Type{Kind: KFunc, Func: &Func{Params: want.Params}}) {
				c.errorf(p.Pos, "GODE_TYPE_002", "parameter %q should be %s", p.Name, TupleOf(want.Params[i:]...))
			}
			info.RestTuple = &Symbol{Name: p.Name, GoName: goLocal(p.Name), Kind: SymLocal, Type: tt, Const: true}
			c.scope.syms[p.Name] = info.RestTuple
			continue
		case p.Rest:
			// (...xs: T[]) => ...: only as a value of its own type.
			if want != nil || i != len(e.Params)-1 {
				c.errorf(p.Pos, "GODE_SUBSET_001", "a rest parameter is supported last, in an arrow kept as a value, as const f = (...xs: T[]) => ...")
			}
			fn.Rest = true
			if p.Type == nil {
				c.errorf(p.Pos, "GODE_TYPE_001", "parameter %q needs a type annotation", p.Name)
				t = Invalid
			} else if t = c.resolveType(p.Type); t.Kind != KArray && t.Kind != KInvalid {
				c.errorf(p.Type.Pos, "GODE_SUBSET_001", "a rest parameter must be an array, T[], got %s", t)
				t = Invalid
			}
		case wantDefault:
			t = want.Params[i]
			if p.Type != nil {
				if pt := UndefOf(c.resolveType(p.Type)); !Identical(pt, t) && !(t.Kind == KUnknown && pt.Kind == KUnknown) {
					c.errorf(p.Pos, "GODE_TYPE_002", "parameter %q should be %s", p.Name, t)
				}
			}
		case p.Default != nil && want == nil:
			// (x = 1) or (x: T = v): optional, the value or the default.
			if p.Type != nil {
				t = c.resolveType(p.Type)
			} else if t = c.literalType(p.Default); t == nil {
				c.errorf(p.Pos, "GODE_TYPE_001", "parameter %q needs a type annotation", p.Name)
				t = Invalid
			}
			if t.Kind == KNullable {
				c.errorf(p.Pos, "GODE_SUBSET_001", "a default value for parameter %q, which may be null, is not supported", p.Name)
			}
			t = UndefOf(t)
		case p.Type != nil:
			t = c.resolveType(p.Type)
			if p.Optional {
				t = UndefOf(t)
			}
			if want != nil && i < len(want.Params) && !Identical(t, want.Params[i]) {
				c.errorf(p.Pos, "GODE_TYPE_002", "parameter %q should be %s", p.Name, want.Params[i])
			}
		case want != nil && i < len(want.Params):
			t = want.Params[i]
		default:
			c.errorf(p.Pos, "GODE_TYPE_001", "parameter %q needs a type annotation", p.Name)
			t = Invalid
		}
		fn.Params = append(fn.Params, t)
		fn.Names = append(fn.Names, p.Name)
		sym := &Symbol{Name: p.Name, GoName: goLocal(p.Name), Kind: SymParam, Type: t, Rest: p.Rest}
		c.scope.syms[p.Name] = sym
		info.Params = append(info.Params, sym)
		if p.Default != nil && (want == nil || wantDefault) {
			sym.GoName += "_"
			local := &Symbol{Name: p.Name, GoName: goLocal(p.Name), Kind: SymParam, Type: NonNull(t)}
			info.Defaults = append(info.Defaults, &ParamDefault{Param: sym, Local: local, Value: p.Default})
		}
	}
	if want != nil && len(e.Params) > len(want.Params) && restAt < 0 && info.RestTuple == nil {
		c.errorf(e.Pos, "GODE_TYPE_002", "the callback takes at most %d parameter(s)", len(want.Params))
	}
	if info.RestPicks {
		// Its type is the expected one: Go calls it with the rest.
		fn.Params, fn.Names, fn.Rest = slices.Clone(want.Params), slices.Clone(want.Names), true
		for len(fn.Names) < len(fn.Params) {
			fn.Names = append(fn.Names, "_")
		}
	}
	if want != nil && info.Value && len(e.Params) < len(want.Params) && !info.RestPicks && info.RestTuple == nil {
		// (req) => ... where (req, params) => ... is expected: it is
		// one, which leaves the rest unused.
		for _, p := range want.Params[len(e.Params):] {
			fn.Params = append(fn.Params, p)
			fn.Names = append(fn.Names, "_")
		}
		// () => x where (...deps) => x is expected: the rest, unused.
		fn.Rest = want.Rest
	}
	var result *Type
	switch {
	case e.Result != nil && e.Async && e.Result.Kind == syntax.TypeName && e.Result.Name == "Promise" && len(e.Result.Args) == 1:
		result = c.resolveType(e.Result.Args[0])
	case e.Result != nil && e.Async && maybePromise(e.Result, nil) != nil:
		result = c.resolveType(maybePromise(e.Result, nil))
	case e.Result != nil:
		result = c.resolveType(e.Result)
		fn.Guard = c.guard(fn.Names, e.Result)
	case want != nil && want.Result != nil && want.Result.Kind != KInvalid:
		result = want.Result
	}
	if e.Async && !handler && (inline || npm && !want.Async) {
		c.errorf(e.Pos, "GODE_SUBSET_001", "async callbacks are not supported; use a for...of loop with await")
	}
	savedFn := c.fn
	c.fn = &funcCtx{result: result, async: e.Async, canThrow: canThrow, arrow: info}
	if inline && savedFn != nil {
		info.Inline = true
		c.fn.outer = savedFn
	}
	if (inline || npm) && savedFn != nil {
		// It runs within the call it is passed to, as does a callback a
		// package calls.
		info.inFunc, info.inArrow = savedFn.info, savedFn.arrow
	}
	for _, d := range info.Defaults {
		c.want(d.Value, c.expr(d.Value, d.Local.Type), d.Local.Type)
		c.scope.syms[d.Local.Name] = d.Local
	}
	hint := result
	if result == pairHint {
		// A pair is expected, of types the callback's tells.
		result, c.fn.result, c.fn.hint = nil, nil, pairHint
	}
	if e.Expr != nil {
		t := c.expr(e.Expr, hint)
		if result == nil {
			result = t
		} else if result.Kind != KVoid {
			c.want(e.Expr, t, result)
		}
	} else {
		c.block(e.Body, false)
		c.settleEmptyReturns()
		if result == nil {
			result = Void
			for _, r := range c.fn.inferred {
				if r.Kind != KVoid && (!isNeverT(r) || result.Kind == KVoid) {
					// return z.NEVER gives way to the other returns.
					result = r
				}
			}
			if joined := joinedResults(c.fn.inferred); joined != nil {
				// return errAsync(e) beside return r.map(...): the
				// Result of both, as neverthrow's types join them.
				result = joined
			} else if tj := joinedTuples(c.fn.inferred); tj != nil {
				// return [key, entry.toUpperCase()] beside return [key,
				// entry] of an unknown entry: pairs whose differing
				// elements are unknown, as Object.fromEntries reads them.
				result = tj
				for i := range c.fn.inferred {
					c.fn.inferred[i] = tj
				}
			} else if orNull := nullOrOne(c.fn.inferred); orNull != nil {
				// return null beside return record: record | null.
				result = orNull
				for i, r := range c.fn.inferred {
					if r.Kind == KNull || Identical(r, NonNull(orNull)) {
						c.fn.inferred[i] = orNull
					}
				}
			}
			for _, r := range c.fn.inferred {
				if !Identical(r, result) && r.Kind != KInvalid && !isNeverT(r) && !(IsResultLike(r) && IsResultLike(result)) {
					c.errorf(e.Pos, "GODE_TYPE_002", "all returns of a callback must have one type")
					break
				}
			}
		}
	}
	c.fn = savedFn
	fn.Result = result
	if ref, ok := e.Expr.(*syntax.CallExpr); ok && e.Ref != nil {
		// The guard of the function called carries over: its parameters
		// are the arrow's.
		if call := c.Info.Calls[ref]; call != nil && call.Func != nil && call.Func.Type.Guard != nil && call.Func.Type.Guard.Param < len(fn.Params) && call.Func.Type.Guard.Type.Kind != KNull {
			fn.Guard = call.Func.Type.Guard
		}
	}
	return &Type{Kind: KFunc, Func: fn}
}

// Arrow types an arrow function used as a library handler.
func (c *Checker) Arrow(e *syntax.ArrowFunc, expected *Type) *Type {
	t := c.arrow(e, expected, true)
	c.Info.Types[e] = t
	return t
}

// IsRecordLookup reports whether e reads a key of a Record, which yields
// undefined in JavaScript when the key is missing.
// IsArrayLookup reports whether e is xs[i] of an array, undefined when i
// is past its end.
func IsArrayLookup(info *Info, e syntax.Expr) bool {
	ix, ok := e.(*syntax.IndexExpr)
	if !ok || ix.Optional {
		return false
	}
	t := info.Types[ix.X]
	return t != nil && t.Kind == KArray
}

func IsRecordLookup(info *Info, e syntax.Expr) bool {
	switch e := e.(type) {
	case *syntax.IndexExpr:
		t := info.Types[e.X]
		// rec?.[k] of a Record that may be undefined too: Go's Lookup
		// reads none of a nil one.
		return t != nil && (t.Kind == KRecord || e.Optional && t.Kind == KNullable && t.Elem.Kind == KRecord)
	case *syntax.MemberExpr:
		m := info.Members[e]
		return m != nil && m.Builtin == "record.key"
	}
	return false
}

// isObjectLit reports an object literal.
func isObjectLit(e syntax.Expr) bool {
	_, ok := e.(*syntax.ObjectLit)
	return ok
}

// litSpread checks ...{ a: 1 } and ...(ok ? { a: 1 } : {}) into an
// object of type target: each property one of target's, of its type.
// false if x is no such literal.
func (c *Checker) litSpread(x syntax.Expr, target *Type) bool {
	plain := func(x syntax.Expr) bool {
		lit, ok := x.(*syntax.ObjectLit)
		if !ok {
			return false
		}
		for _, p := range lit.Props {
			if p.Spread || p.KeyExpr != nil {
				return false
			}
		}
		return true
	}
	props := func(x syntax.Expr) {
		for _, p := range x.(*syntax.ObjectLit).Props {
			f := fieldNamed(target.Struct, p.Key)
			if f == nil {
				c.errorf(p.Pos, "GODE_TYPE_002", "property %q does not exist on %s", p.Key, target)
				c.expr(p.Value, nil)
				continue
			}
			ft := f.Type
			if f.Optional && !target.Struct.External {
				ft = NullableOf(ft)
			}
			if NonNull(ft).Kind == KOneOf {
				c.oneOf(p.Value, ft)
				continue
			}
			c.want(p.Value, c.expr(p.Value, ft), ft)
		}
		c.Info.Types[x] = target
	}
	if target.Struct.External {
		return false
	}
	switch e := x.(type) {
	case *syntax.ObjectLit:
		if !plain(e) {
			return false
		}
		props(e)
	case *syntax.CondExpr:
		if !plain(e.Then) || !plain(e.Else) {
			return false
		}
		c.truthy(e.Cond)
		for i, branch := range []syntax.Expr{e.Then, e.Else} {
			c.push()
			for _, sym := range c.narrowing(e.Cond, i == 0) {
				c.scope.syms[sym.Name] = sym
			}
			props(branch)
			c.pop()
		}
		c.Info.Types[e] = target
	default:
		return false
	}
	c.Info.LitSpreads[x] = true
	return true
}

// spreadObject types an object literal with spreads and no contextual
// type. {...base, key: value} keeps the type of base when base has every
// key; otherwise the literal gets a new type with the fields of every
// spread and property, later ones replacing earlier ones.
func (c *Checker) spreadObject(e *syntax.ObjectLit) (*Type, bool) {
	var spreads []*syntax.Prop
	for _, p := range e.Props {
		if p.Spread {
			spreads = append(spreads, p)
		}
	}
	if len(spreads) == 0 {
		return nil, false
	}
	if len(spreads) == 1 && !isLiteralChoice(spreads[0].Value) {
		base := c.expr(spreads[0].Value, nil)
		if base.Kind == KNullable && (base.Elem.Kind == KRecord || base.Elem.Kind == KStruct) {
			// ...(input.context ?? {}), written ...input.context: of
			// undefined, nothing.
			base = base.Elem
		}
		switch base.Kind {
		case KInvalid:
			return Invalid, true
		case KRecord:
			return c.object(e, base), true
		case KUnknown:
			if len(base.Members) == 0 {
				// { ...(x as object), key }: a Record of what x has
				// and the keys.
				return c.object(e, RecordOf(Unknown)), true
			}
			c.errorf(spreads[0].Pos, "GODE_TYPE_002", "cannot spread a %s into an object", base)
			return Invalid, true
		case KStruct:
			all := true
			for _, p := range e.Props {
				if p.Spread {
					continue
				}
				f := fieldNamed(base.Struct, p.Key)
				if f == nil || c.overrides(p.Value, f.Type) {
					all = false
				}
			}
			if all {
				return c.structLiteral(e, base), true
			}
		default:
			c.errorf(spreads[0].Pos, "GODE_TYPE_002", "cannot spread a %s into an object", base)
			return Invalid, true
		}
	}
	if t := c.condSpreadType(e); t != nil {
		// { id, ...(source ? { source } : {}) }: an object type of its
		// properties, those of a branch optional.
		return c.structLiteral(e, t), true
	}
	// {...context, ...logContext} with a Record among the spreads: a
	// Record of what they hold.
	mark := len(c.diags)
	var record *Type
	for _, p := range spreads {
		if base := NonNull(c.expr(p.Value, nil)); base.Kind == KRecord {
			if record == nil || Identical(record.Elem, base.Elem) {
				record = base
			} else {
				record = RecordOf(Unknown)
			}
		}
	}
	c.diags = c.diags[:mark]
	if record != nil {
		return c.object(e, record), true
	}
	st := &Struct{}
	set := func(f *Field) {
		for i, old := range st.Fields {
			if old.Name == f.Name {
				st.Fields[i] = f
				return
			}
		}
		st.Fields = append(st.Fields, f)
	}
	for _, p := range e.Props {
		if p.Spread {
			base := c.expr(p.Value, nil)
			if base.Kind != KStruct {
				if base.Kind != KInvalid {
					c.errorf(p.Pos, "GODE_TYPE_002", "cannot spread a %s into an object without a type annotation", base)
				}
				continue
			}
			for _, f := range base.Struct.Fields {
				if old := fieldNamed(st, f.Name); old != nil && f.Optional && !old.Optional && Assignable(f.Type, old.Type) {
					continue // {...base, ...partial}: still there
				}
				copied := *f
				set(&copied)
			}
			continue
		}
		t := c.expr(p.Value, nil)
		if t.Kind == KNull || t.Kind == KVoid {
			c.errorf(p.Pos, "GODE_TYPE_001", "cannot infer the type of %q; annotate the object", p.Key)
			t = Invalid
		}
		set(litField(p.Key, t))
	}
	return &Type{Kind: KStruct, Struct: st}, true
}

// nullOrOne is T | null of returns of null and of one type T besides,
// nil when they are not.
func nullOrOne(returns []*Type) *Type {
	var one *Type
	null := false
	for _, r := range returns {
		switch {
		case r.Kind == KNull:
			null = true
		case r.Kind == KInvalid || isNeverT(r):
		case r.Kind == KVoid || r.Kind == KNullable:
			return nil
		case one == nil:
			one = r
		case !Identical(r, one):
			return nil
		}
	}
	if !null || one == nil {
		return nil
	}
	return NullableOf(one)
}

// condSpreadType is the object type of a literal of properties and
// spreads of object literals, one at least a choice of two, as
// ...(cond ? { a } : {}): a property of a branch is optional, unless
// both set it. nil when the literal is not one.
func (c *Checker) condSpreadType(e *syntax.ObjectLit) *Type {
	plain := func(x syntax.Expr) *syntax.ObjectLit {
		lit, ok := x.(*syntax.ObjectLit)
		if !ok {
			return nil
		}
		for _, p := range lit.Props {
			if p.Spread || p.KeyExpr != nil || hasFunc(p.Value) {
				return nil
			}
		}
		return lit
	}
	choice := false
	for _, p := range e.Props {
		switch {
		case p.KeyExpr != nil:
			return nil
		case !p.Spread:
			if hasFunc(p.Value) {
				return nil
			}
		case plain(p.Value) != nil:
		default:
			ce, ok := p.Value.(*syntax.CondExpr)
			if !ok || plain(ce.Then) == nil || plain(ce.Else) == nil {
				return nil
			}
			choice = true
		}
	}
	if !choice {
		return nil
	}
	// The types of the values, checked again as the literal's.
	mark := len(c.diags)
	defer func() { c.diags = c.diags[:mark] }()
	st := &Struct{}
	set := func(f *Field) {
		for i, old := range st.Fields {
			if old.Name == f.Name {
				st.Fields[i] = f
				return
			}
		}
		st.Fields = append(st.Fields, f)
	}
	typeOf := func(x syntax.Expr) *Type {
		t := c.expr(x, nil)
		if t.Kind == KNull || t.Kind == KVoid || t.Kind == KInvalid {
			return nil
		}
		return t
	}
	for _, p := range e.Props {
		switch {
		case !p.Spread:
			t := typeOf(p.Value)
			if t == nil {
				return nil
			}
			set(litField(p.Key, t))
		case plain(p.Value) != nil:
			for _, q := range plain(p.Value).Props {
				t := typeOf(q.Value)
				if t == nil {
					return nil
				}
				set(litField(q.Key, t))
			}
		default:
			ce := p.Value.(*syntax.CondExpr)
			c.truthy(ce.Cond)
			then, els := plain(ce.Then), plain(ce.Else)
			for i, lit := range []*syntax.ObjectLit{then, els} {
				other := els
				if i == 1 {
					other = then
				}
				c.push()
				for _, sym := range c.narrowing(ce.Cond, i == 0) {
					c.scope.syms[sym.Name] = sym
				}
				for _, q := range lit.Props {
					t := typeOf(q.Value)
					if t == nil {
						c.pop()
						return nil
					}
					f := litField(q.Key, t)
					inBoth := slices.ContainsFunc(other.Props, func(o *syntax.Prop) bool { return o.Key == q.Key })
					if !inBoth {
						f.Type, f.Optional = NonNull(f.Type), true
					}
					if i == 1 && inBoth {
						continue
					}
					set(f)
				}
				c.pop()
			}
		}
	}
	return &Type{Kind: KStruct, Struct: st}
}

// overrides reports whether x, a property's value in { ...base, key: x },
// is an object of another type than base's property, as { ...qrImage,
// url } of a qrImage with no url: the literal is of a new type then.
func (c *Checker) overrides(x syntax.Expr, field *Type) bool {
	if !hasObjectLit(x) {
		if field.Kind != KNull || hasFunc(x) {
			return false
		}
		// { ...tab, content: message(label) } of a tab whose content is
		// null: the property of the value's type, as TypeScript reads it.
		mark := len(c.diags)
		defer func() { c.diags = c.diags[:mark] }()
		t := c.expr(x, nil)
		return len(c.diags) == mark && t.Kind != KInvalid && t.Kind != KNull && t.Kind != KVoid
	}
	mark := len(c.diags)
	defer func() { c.diags = c.diags[:mark] }()
	t := c.expr(x, nil)
	if len(c.diags) != mark || t.Kind == KInvalid {
		return false
	}
	if !Assignable(t, field) {
		return true
	}
	// Of more properties than the field's object: kept, not left out.
	src, dst := NonNull(t), NonNull(field)
	if src.Kind != KStruct || dst.Kind != KStruct {
		return false
	}
	for _, f := range src.Struct.Fields {
		if fieldNamed(dst.Struct, f.Name) == nil {
			return true
		}
	}
	return false
}

// hasObjectLit reports whether x is an object literal, or a choice of
// values one of which is.
func hasObjectLit(x syntax.Expr) bool {
	switch x := x.(type) {
	case *syntax.ObjectLit:
		return true
	case *syntax.CondExpr:
		return hasObjectLit(x.Then) || hasObjectLit(x.Else)
	}
	return false
}

// isLiteralChoice reports whether x is c ? { ... } : { ... }, a choice of
// two object literals, which condSpreadType reads when spread.
func isLiteralChoice(x syntax.Expr) bool {
	ce, ok := x.(*syntax.CondExpr)
	if !ok {
		return false
	}
	_, a := ce.Then.(*syntax.ObjectLit)
	_, b := ce.Else.(*syntax.ObjectLit)
	return a && b
}

// isEmptyArray reports whether x is the literal [].
func isEmptyArray(x syntax.Expr) bool {
	lit, ok := x.(*syntax.ArrayLit)
	return ok && len(lit.Elems) == 0
}

// hasFunc reports whether x holds a function literal, which is checked
// once.
func hasFunc(x syntax.Expr) bool {
	found := false
	syntax.Walk(x, func(n any) bool {
		switch n.(type) {
		case *syntax.ArrowFunc:
			found = true
		}
		return !found
	})
	return found
}

func fieldNamed(st *Struct, name string) *Field {
	for _, f := range st.Fields {
		if f.Name == name {
			return f
		}
	}
	return nil
}

func isPrimitive(t *Type) bool {
	return t.Kind == KString || t.Kind == KNumber || t.Kind == KBool
}

// inOp checks key in obj: a key of a Record, or a property named by a
// string literal of an object, there when it is required or set.
func (c *Checker) inOp(e *syntax.BinaryExpr) {
	k := c.expr(e.X, nil)
	o := c.expr(e.Y, nil)
	if k.Kind != KString && k.Kind != KNumber && k.Kind != KInvalid {
		c.errorf(e.X.ExprPos(), "GODE_TYPE_002", "the key of in must be a string or a number, got %s", k)
	}
	if _, ok := e.X.(*syntax.StringLit); ok && (IsObjectUnion(o) || IsMixedUnion(o) || o.Kind == KUnknown) {
		// "isErr" in value, of a union: whether value is a member with
		// it; of an unknown, an object with the property.
		return
	}
	switch o.Kind {
	case KRecord, KInvalid:
		return
	case KError:
		if _, ok := e.X.(*syntax.StringLit); ok {
			// "status" in error: whether the error's class has it.
			return
		}
	case KStruct:
		if _, ok := e.X.(*syntax.StringLit); ok && !o.Struct.External {
			return
		}
		c.errorf(e.Pos, "GODE_SUBSET_001", "in on an object needs a property name written as a string")
		return
	}
	c.errorf(e.Pos, "GODE_SUBSET_001", "in is supported on Records and objects, not %s", o)
}

// Stringer is the toString() of a class instance that has one, taking
// nothing and returning a string: what JavaScript calls to make a string
// of it. nil for anything else.
func Stringer(t *Type) *FuncInfo {
	ci := classOf(t)
	if ci == nil || t.Kind != KStruct || ci.IsError() {
		return nil
	}
	fi := ci.Method("toString")
	if fi == nil || fi.Type == nil || len(fi.Type.Params) != 0 || fi.Type.Async || fi.Type.Result == nil || fi.Type.Result.Kind != KString {
		return nil
	}
	return fi
}

// JSONer returns the toJSON() of a class instance of type t, which
// JSON.stringify writes in its place, or nil.
func JSONer(t *Type) *FuncInfo {
	ci := classOf(t)
	if ci == nil || t.Kind != KStruct {
		return nil
	}
	fi := ci.Method("toJSON")
	if fi == nil || fi.Type == nil || len(fi.Type.Params) != 0 || fi.Type.Async || fi.Type.Throws || fi.Type.Result == nil {
		return nil
	}
	return fi
}

// noteJSONers notes the calls of toJSON() that JSON.stringify of a value
// of type t may make: those of its classes and the classes under them.
func (c *Checker) noteJSONers(pos syntax.Pos, t *Type, seen map[*Type]bool) {
	if t == nil || seen[t] {
		return
	}
	seen[t] = true
	switch t.Kind {
	case KArray, KRecord, KNullable:
		c.noteJSONers(pos, t.Elem, seen)
	case KTuple:
		for _, m := range t.Members {
			c.noteJSONers(pos, m, seen)
		}
	case KStruct:
		if fi := JSONer(t); fi != nil {
			c.noteCall(pos, fi)
		}
		if ci := classOf(t); ci != nil {
			for _, d := range ci.Children {
				c.noteJSONers(pos, d.Type, seen)
			}
		}
		for _, f := range t.Struct.Fields {
			c.noteJSONers(pos, f.Type, seen)
		}
	}
}

// noteStringer notes the call of toString() making a string of t.
func (c *Checker) noteStringer(pos syntax.Pos, t *Type) {
	if fi := Stringer(t); fi != nil {
		c.noteCall(pos, fi)
	}
}

// numberFormatType is Intl.NumberFormat: an object whose format writes a
// number as the locales and options it was made with say.
func (c *Checker) numberFormatType() *Type {
	if c.numberFormat == nil {
		format := &Type{Kind: KFunc, Func: &Func{Params: []*Type{Number}, Names: []string{"n"}, Result: String}}
		st := &Struct{Name: "NumberFormat", GoName: "GodeIntlNumberFormat", Fields: []*Field{{Name: "format", GoName: "Format", Type: format}}}
		c.numberFormat = &Type{Kind: KStruct, Struct: st}
		c.Info.Structs = append(c.Info.Structs, st)
	}
	return c.numberFormat
}

// errorOptionsType is ErrorOptions, the options of new Error and of
// super(message, options): { cause?: unknown }.
func (c *Checker) errorOptionsType() *Type {
	if c.errorOptions == nil {
		st := &Struct{Name: "ErrorOptions", GoName: "GodeErrorOptions", Fields: []*Field{{Name: "cause", GoName: "Cause", Type: Unknown, Optional: true}}}
		c.errorOptions = &Type{Kind: KStruct, Struct: st}
		c.Info.Structs = append(c.Info.Structs, st)
	}
	return c.errorOptions
}

// NativeErrors are JavaScript's errors other than Error, made with new
// and told apart with instanceof by their name.
var NativeErrors = map[string]bool{
	"RangeError": true, "TypeError": true, "SyntaxError": true, "ReferenceError": true, "EvalError": true, "URIError": true,
}

// spreadFits reports whether ...src may be spread into an object of type
// dst: an object whose properties dst has, of their types, as a
// Partial<T> of it.
func spreadFits(src, dst *Type) bool {
	return spreadFitsBut(src, dst, nil)
}

// spreadFitsBut is spreadFits of the properties of src other than those
// of later, which the literal writes after the spread.
func spreadFitsBut(src, dst *Type, later map[string]bool) bool {
	src = NonNull(src)
	if src.Kind != KStruct || dst.Kind != KStruct {
		return false
	}
	for _, f := range src.Struct.Fields {
		if later[f.Name] {
			continue
		}
		var to *Field
		for _, g := range dst.Struct.Fields {
			if g.Name == f.Name {
				to = g
			}
		}
		if to == nil {
			// A property the type does not keep: the copy leaves it out.
			continue
		}
		if !Assignable(f.Type, to.Type) {
			return false
		}
	}
	return true
}

// isPrimUnion reports whether t is a union of string, number and boolean.
func isPrimUnion(t *Type) bool { return t.Kind == KUnknown && len(t.Members) > 0 }

// IterResultOf is the type of it.next() for an iterator of elem.
func IterResultOf(elem *Type) *Type {
	return &Type{Kind: KStruct, Struct: &Struct{Fields: []*Field{
		{Name: "value", GoName: "Value", Type: elem},
		{Name: "done", GoName: "Done", Type: Bool},
	}}}
}

// symbolIterator checks xs[Symbol.iterator](): an iterator over an
// array, Set or Map, as xs.values() (a Map's entries()), or the iterator
// itself.
func (c *Checker) symbolIterator(e *syntax.CallExpr) (*Type, bool) {
	ix, ok := e.Fn.(*syntax.IndexExpr)
	if !ok || len(e.Args) != 0 {
		return nil, false
	}
	m, ok := ix.Index.(*syntax.MemberExpr)
	if !ok || m.Name != "iterator" {
		return nil, false
	}
	if id, ok := m.X.(*syntax.Ident); !ok || id.Name != "Symbol" || !c.globalSymbol() {
		return nil, false
	}
	t := c.expr(ix.X, nil)
	switch NonNull(t).Kind {
	case KArray, KSet:
		e.Fn = &syntax.MemberExpr{Pos: ix.Pos, X: ix.X, Name: "values"}
	case KMap:
		e.Fn = &syntax.MemberExpr{Pos: ix.Pos, X: ix.X, Name: "entries"}
	case KIter:
		c.Info.Calls[e] = &CallInfo{Kind: CallBuiltin, Builtin: "iter.self", Recv: t}
		return t, true
	case KStruct:
		if ci := classOf(NonNull(t)); ci != nil && ci.Method(syntax.IteratorMethod) != nil {
			e.Fn = &syntax.MemberExpr{Pos: ix.Pos, X: ix.X, Name: syntax.IteratorMethod}
			break
		}
		c.errorf(ix.Pos, "GODE_SUBSET_001", "[Symbol.iterator]() is supported on arrays, Sets, Maps, iterators and iterable classes, got %s", t)
		return Invalid, true
	case KInvalid:
		return Invalid, true
	default:
		c.errorf(ix.Pos, "GODE_SUBSET_001", "[Symbol.iterator]() is supported on arrays, Sets, Maps and iterators, got %s", t)
		return Invalid, true
	}
	return c.methodCall(e, e.Fn.(*syntax.MemberExpr), NonNull(t), false), true
}

// pairHint is expected of entries whose types are not known, as the
// argument of new Map(...) or Object.fromEntries(...): an array literal
// [k, v] there is a pair, [K, V], and xs.map(x => [k, v]) pairs.
var pairHint = &Type{Kind: KTuple}

// iterable turns x, of type t, an instance of a class with a method
// [Symbol.iterator], into the call of that method, for for...of, a
// spread and Array.from; other values stay as they are.
func (c *Checker) iterable(x syntax.Expr, t *Type) (syntax.Expr, *Type) {
	ci := classOf(t)
	if t.Kind == KStruct && ci != nil && (ci.Name == "Uint8Array" || ci.Name == "Uint32Array") && ci.Method("gonextValues") != nil {
		// for (const byte of bytes): their numbers.
		call := &syntax.CallExpr{Pos: x.ExprPos(), Fn: &syntax.MemberExpr{Pos: x.ExprPos(), X: x, Name: "gonextValues"}}
		return call, c.expr(call, nil)
	}
	if t.Kind != KStruct || ci == nil || ci.Method(syntax.IteratorMethod) == nil {
		return x, t
	}
	call := &syntax.CallExpr{Pos: x.ExprPos(), Fn: &syntax.MemberExpr{Pos: x.ExprPos(), X: x, Name: syntax.IteratorMethod}}
	it := c.expr(call, nil)
	if it.Kind != KIter && it.Kind != KInvalid {
		c.errorf(x.ExprPos(), "GODE_SUBSET_001", "[Symbol.iterator]() of %s must be a generator method", t)
		return x, Invalid
	}
	return call, it
}

// unionSpread checks { ...s, x: v } where s is an object union: the copy
// of the member s holds, with properties every member has, of one type,
// set. It is of s's type.
func (c *Checker) unionSpread(e *syntax.ObjectLit) (*Type, bool) {
	if len(e.Props) < 2 || !e.Props[0].Spread || !isPathName(e.Props[0].Value) {
		return nil, false
	}
	for _, p := range e.Props[1:] {
		if p.Spread || p.KeyExpr != nil {
			return nil, false
		}
	}
	t := c.expr(e.Props[0].Value, nil)
	if !IsObjectUnion(t) {
		return nil, false
	}
	disc := Discriminant(t)
	for _, p := range e.Props[1:] {
		var ft *Type
		for _, m := range t.Members {
			f := fieldNamed(m.Struct, p.Key)
			switch {
			case f == nil || f.Optional || p.Key == disc:
				c.errorf(p.Pos, "GODE_SUBSET_001", "{ ...x, %s } of the union %s: every member must have %s, required, and it cannot be the discriminant", p.Key, t, p.Key)
				c.expr(p.Value, nil)
				return Invalid, true
			case ft == nil:
				ft = f.Type
			case !Identical(ft, f.Type):
				c.errorf(p.Pos, "GODE_SUBSET_001", "{ ...x, %s } of the union %s: %s has different types in its members", p.Key, t, p.Key)
				c.expr(p.Value, nil)
				return Invalid, true
			}
		}
		c.want(p.Value, c.expr(p.Value, ft), ft)
	}
	return t, true
}

// isPathName reports a name or a chain of properties of a name, which
// checking twice is harmless.
func isPathName(e syntax.Expr) bool {
	switch e := e.(type) {
	case *syntax.Ident:
		return true
	case *syntax.MemberExpr:
		return !e.Optional && isPathName(e.X)
	case *syntax.IndexExpr:
		return !e.Optional && isPathName(e.X) && isPlainValue(e.Index)
	}
	return false
}

// litField is the property key: t of an object literal. One that may be
// undefined is left out of JSON, as JSON.stringify does; one written
// T | null is there, null.
// emptyArrayShape is the shape of [] in an object of data, which the
// other objects' arrays give a type.
var emptyArrayShape = &Type{Kind: KArray}

// mergedDataObjects is the type of an array literal of objects of data
// (literals, names, and arrays and objects of them) whose properties
// differ, as TypeScript reads them: each property of any of them, of
// the type they agree on, optional where one leaves it out; null with
// another type is that type or null, and [] the other arrays' type. Nil
// when they are of one type already, or do not agree (as a property null
// in one and left out in another: gode holds one missing value).
func (c *Checker) mergedDataObjects(elems []syntax.Expr) *Type {
	for _, x := range elems {
		if o, ok := x.(*syntax.ObjectLit); !ok || !isDataExpr(o) {
			return nil
		}
	}
	mark := len(c.diags)
	defer func() { c.diags = c.diags[:mark] }()
	var merged *Type
	differ := false
	for i, x := range elems {
		s := c.dataShape(x)
		if s == nil {
			return nil
		}
		if i == 0 {
			merged = s
			continue
		}
		if !sameShape(s, merged) {
			differ = true
		}
		if merged = mergeShapes(merged, s); merged == nil {
			return nil
		}
	}
	if !differ {
		return nil
	}
	return settleShape(merged)
}

// computedElem is the element type of a Record an object literal of
// computed keys without a type is: its values', or unknown when they are
// not of one type; nil of one with spreads, getters or methods.
func (c *Checker) computedElem(e *syntax.ObjectLit) *Type {
	mark := len(c.diags)
	defer func() { c.diags = c.diags[:mark] }()
	var elem *Type
	for _, p := range e.Props {
		if p.Spread || p.Getter || p.Value == nil || hasFunc(p.Value) {
			return nil
		}
		if p.KeyExpr != nil {
			if kt := c.expr(p.KeyExpr, nil); kt.Kind != KString && kt.Kind != KNumber {
				return nil
			}
		}
		t := c.expr(p.Value, nil)
		switch {
		case t.Kind == KInvalid:
			return nil
		case elem == nil:
			elem = t
		case !Identical(elem, t):
			elem = Unknown
		}
	}
	if elem != nil && (elem.Kind == KNull || elem.Kind == KVoid) {
		elem = Unknown
	}
	return elem
}

// differentData reports two or more data elements, as isDataExpr, not all
// of one type.
func (c *Checker) differentData(elems []syntax.Expr) bool {
	if len(elems) < 2 {
		return false
	}
	for _, x := range elems {
		if !isDataExpr(x) {
			return false
		}
	}
	mark := len(c.diags)
	defer func() { c.diags = c.diags[:mark] }()
	first := c.dataShape(elems[0])
	for _, x := range elems[1:] {
		s := c.dataShape(x)
		if first == nil || s == nil || !Identical(first, s) {
			return true
		}
	}
	return false
}

// condLeaves adds to out the branches of a ? x : b ? y : z, those of the
// conditions a branch is, in order.
func condLeaves(e *syntax.CondExpr, out []syntax.Expr) []syntax.Expr {
	for _, x := range []syntax.Expr{e.Then, e.Else} {
		if inner, ok := x.(*syntax.CondExpr); ok {
			out = condLeaves(inner, out)
		} else {
			out = append(out, x)
		}
	}
	return out
}

// isDataExpr reports whether e is data: a literal, a name, a property of
// one, or an array or object of them, which checking twice changes
// nothing of.
func isDataExpr(e syntax.Expr) bool {
	switch x := e.(type) {
	case *syntax.StringLit, *syntax.NumberLit, *syntax.BoolLit, *syntax.Ident:
		return true
	case *syntax.NullLit:
		return !x.Undefined
	case *syntax.TemplateLit:
		return len(x.Exprs) == 0
	case *syntax.MemberExpr:
		return !x.Optional && isDataExpr(x.X)
	case *syntax.UnaryExpr:
		return x.Op == "-" && isDataExpr(x.X)
	case *syntax.ArrayLit:
		for _, el := range x.Elems {
			if !isDataExpr(el) {
				return false
			}
		}
		return true
	case *syntax.ObjectLit:
		for _, p := range x.Props {
			if p.Spread || p.KeyExpr != nil || !isDataExpr(p.Value) {
				return false
			}
		}
		return true
	}
	return false
}

// dataShape is the type of data, its objects' and arrays' read from
// their parts; nil where they do not agree.
func (c *Checker) dataShape(e syntax.Expr) *Type {
	switch x := e.(type) {
	case *syntax.NullLit:
		return Null
	case *syntax.ArrayLit:
		if len(x.Elems) == 0 {
			return emptyArrayShape
		}
		var elem *Type
		for i, el := range x.Elems {
			s := c.dataShape(el)
			if s == nil {
				return nil
			}
			if i == 0 {
				elem = s
			} else if elem = mergeShapes(elem, s); elem == nil {
				return nil
			}
		}
		return ArrayOf(elem)
	case *syntax.ObjectLit:
		st := &Struct{}
		seen := map[string]bool{}
		for _, p := range x.Props {
			if seen[p.Key] {
				return nil
			}
			seen[p.Key] = true
			s := c.dataShape(p.Value)
			if s == nil {
				return nil
			}
			st.Fields = append(st.Fields, &Field{Name: p.Key, GoName: exportedField(p.Key), Type: s})
		}
		return &Type{Kind: KStruct, Struct: st}
	}
	t := c.expr(e, nil)
	if t.Kind == KInvalid || t.Kind == KVoid {
		return nil
	}
	return t
}

// anonStruct reports whether t is the type of an object literal.
func anonStruct(t *Type) bool {
	return t.Kind == KStruct && t.Struct != nil && t.Struct.Name == "" && t.Struct.Class == nil && !t.Struct.External
}

// mergeShapes is the shape of data of shape a or b, or nil.
func mergeShapes(a, b *Type) *Type {
	switch {
	case a == nil || b == nil:
		return nil
	case a == emptyArrayShape && b.Kind == KArray:
		return b
	case b == emptyArrayShape && a.Kind == KArray:
		return a
	case sameShape(a, b):
		return a
	case a.Kind == KNull:
		return orNull(b)
	case b.Kind == KNull:
		return orNull(a)
	case a.Kind == KNullable || b.Kind == KNullable:
		m := mergeShapes(NonNull(a), NonNull(b))
		if m == nil {
			return nil
		}
		return orNull(m)
	case a.Kind == KArray && b.Kind == KArray:
		if m := mergeShapes(a.Elem, b.Elem); m != nil {
			return ArrayOf(m)
		}
		return nil
	case anonStruct(a) && anonStruct(b):
		st := &Struct{}
		byName := map[string]*Field{}
		for _, f := range a.Struct.Fields {
			g := *f
			st.Fields = append(st.Fields, &g)
			byName[f.Name] = &g
		}
		for _, f := range b.Struct.Fields {
			if g := byName[f.Name]; g != nil {
				if g.Type = mergeShapes(g.Type, f.Type); g.Type == nil {
					return nil
				}
				g.Optional = g.Optional || f.Optional
				continue
			}
			g := *f
			g.Optional = true
			st.Fields = append(st.Fields, &g)
			byName[f.Name] = &g
		}
		for _, g := range st.Fields {
			if fieldNamed(b.Struct, g.Name) == nil {
				g.Optional = true
			}
			if g.Optional && (g.Type.Kind == KNull || g.Type.Kind == KNullable && g.Type.Null) {
				// null in one and left out in another: gode holds one
				// missing value of a property.
				return nil
			}
		}
		return &Type{Kind: KStruct, Struct: st}
	}
	return nil
}

// sameShape reports whether shapes a and b are the same.
func sameShape(a, b *Type) bool {
	switch {
	case a == emptyArrayShape || b == emptyArrayShape:
		return a == b
	case a.Kind == KArray && b.Kind == KArray:
		return sameShape(a.Elem, b.Elem)
	case a.Kind == KNullable && b.Kind == KNullable:
		return sameShape(a.Elem, b.Elem)
	case anonStruct(a) && anonStruct(b):
		if len(a.Struct.Fields) != len(b.Struct.Fields) {
			return false
		}
		for i, f := range a.Struct.Fields {
			g := b.Struct.Fields[i]
			if f.Name != g.Name || f.Optional != g.Optional || !sameShape(f.Type, g.Type) {
				return false
			}
		}
		return true
	}
	return Identical(a, b)
}

// nullOr is t or the null n, of the other branch of a condition: null
// written out (cond ? x : null) is a value JSON keeps, undefined is not.
func nullOr(t, n *Type) *Type {
	if !n.Undef {
		if u := orNull(t); u != nil {
			return u
		}
	}
	return NullableOf(t)
}

// orNull is t or null.
func orNull(t *Type) *Type {
	if t.Kind == KNullable {
		return t
	}
	if t.Kind == KNull || t == emptyArrayShape {
		return nil
	}
	return &Type{Kind: KNullable, Elem: t, Null: true}
}

// settleShape is the type of a shape: [] that no other array gave a type
// is unknown[], and a property only ever null is unknown.
func settleShape(t *Type) *Type {
	switch {
	case t == emptyArrayShape:
		return ArrayOf(Unknown)
	case t.Kind == KNull:
		return Unknown
	case t.Kind == KNullable:
		return &Type{Kind: KNullable, Elem: settleShape(t.Elem), Null: t.Null, Undef: t.Undef}
	case t.Kind == KArray:
		return ArrayOf(settleShape(t.Elem))
	case anonStruct(t):
		for _, f := range t.Struct.Fields {
			f.Type = settleShape(f.Type)
		}
	}
	return t
}

func litField(key string, t *Type) *Field {
	if t.Kind == KNullable && t.Null && !t.Undef {
		return &Field{Name: key, GoName: exportedField(key), Type: t}
	}
	return &Field{Name: key, GoName: exportedField(key), Type: NonNull(t), Optional: t.Kind == KNullable}
}

// errorBuiltin reports whether name is a property every error has.
func errorBuiltin(name string) bool {
	switch name {
	case "message", "name", "cause", "stack":
		return true
	}
	return false
}

// emptyElem is the element type of [] as a property of an object of no
// type, TypeScript's never[]: an unknown that infers nothing.
var emptyElem = &Type{Kind: KUnknown}

// EmptyArray reports the type of [] of nothing (emptyElem's), which
// passes as an array of any type.
func EmptyArray(t *Type) bool {
	return t.Kind == KArray && t.Elem == emptyElem
}

// getterProp checks get key() { ... } of an object literal of the type
// target: a function of no parameters returning the property's type, for
// a readonly property of an interface of the program, which Go keeps the
// getter for.
func (c *Checker) getterProp(p *syntax.Prop, target *Type, field *Field, ft *Type) {
	st := target.Struct
	ok := st.Name != "" && st.Class == nil && !st.External && !st.Incomplete && st.Of == nil && field.Readonly
	for e := st.Embeds; e != nil && ok; e = e.Embeds {
		ok = FieldOf(e, field.Name) == nil
	}
	want := &Type{Kind: KFunc, Func: &Func{Result: ft}}
	t := c.expr(p.Value, want)
	if !ok {
		c.errorf(p.Pos, "GODE_SUBSET_001", "the getter %s needs a readonly property of an interface of the program, its own and not of one it extends; %s is not", p.Key, target)
		return
	}
	if f := NonNull(t); f.Kind == KFunc && (f.Func.Async || f.Func.Throws) {
		c.errorf(p.Pos, "GODE_SUBSET_001", "the getter %s must not be async or throw", p.Key)
		return
	}
	c.want(p.Value, t, want)
	if st.Getters == nil {
		st.Getters = map[string]bool{}
	}
	st.Getters[field.Name] = true
}

// emptyArrayValue reports [], or Promise.resolve([]) and its await: what
// takes its type from the other branch of a conditional.
// emptyResultValue reports ok([]) or okAsync([]), of no type arguments.
// joinedTuples is, of returns that are tuples of one length that differ
// in some elements, one of which is unknown there, the tuple of those
// elements unknown; nil for others.
func joinedTuples(rs []*Type) *Type {
	var n int
	var tuples []*Type
	for _, r := range rs {
		if r.Kind == KInvalid || isNeverT(r) {
			continue
		}
		if r.Kind != KTuple || len(tuples) > 0 && len(r.Members) != n {
			return nil
		}
		n = len(r.Members)
		tuples = append(tuples, r)
	}
	if len(tuples) < 2 {
		return nil
	}
	members := make([]*Type, n)
	differ := false
	for i := range n {
		first := tuples[0].Members[i]
		same, unknown := true, false
		for _, t := range tuples {
			m := t.Members[i]
			same = same && Identical(m, first)
			unknown = unknown || m.Kind == KUnknown && len(m.Members) == 0
		}
		switch {
		case same:
			members[i] = first
		case unknown:
			members[i], differ = Unknown, true
		default:
			return nil
		}
	}
	if !differ {
		return nil
	}
	return &Type{Kind: KTuple, Members: members}
}

func emptyResultValue(e syntax.Expr) bool {
	call, ok := e.(*syntax.CallExpr)
	if !ok || len(call.Args) != 1 || len(call.TypeArgs) > 0 || !isEmptyArray(call.Args[0]) {
		return false
	}
	id, ok := call.Fn.(*syntax.Ident)
	return ok && (id.Name == "ok" || id.Name == "okAsync")
}

// nullResultValue reports ok(null) or okAsync(null), also of undefined,
// of no type arguments.
func nullResultValue(e syntax.Expr) bool {
	call, ok := e.(*syntax.CallExpr)
	if !ok || len(call.Args) != 1 || len(call.TypeArgs) > 0 {
		return false
	}
	if _, isNull := call.Args[0].(*syntax.NullLit); !isNull {
		return false
	}
	id, ok := call.Fn.(*syntax.Ident)
	return ok && (id.Name == "ok" || id.Name == "okAsync")
}

func emptyArrayValue(e syntax.Expr) bool {
	if aw, ok := e.(*syntax.AwaitExpr); ok {
		e = aw.X
	}
	if call, ok := e.(*syntax.CallExpr); ok && isPromiseResolve(call.Fn) && len(call.Args) == 1 && len(call.TypeArgs) == 0 {
		e = call.Args[0]
	}
	return isEmptyArray(e)
}
