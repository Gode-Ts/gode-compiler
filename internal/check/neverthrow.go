package check

import (
	"slices"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// Neverthrow types the neverthrow package, import { ok, err, Result } from
// "neverthrow": a Result<T, E> is a value of the library, ok or not, that
// holds a T or an E. Go keeps every Result as one struct whose value and
// error are any, so a Result<T, never> is a Result<T, E> as it is, and
// each read gives the type the program reads it as.
type Neverthrow struct{}

// The library types of neverthrow.
const (
	LibResult = "neverthrow.Result"
	// LibResultAsync is a ResultAsync<T, E>: a promise of a Result. gode
	// runs async code in order, so it holds the Result it settles to, as
	// a Result does; await reads it as that Result.
	LibResultAsync = "neverthrow.ResultAsync"
	LibNever       = "never"
	libResultFn    = "neverthrow.fn"  // ok and err, called bare
	libResultMod   = "neverthrow.mod" // import * as nt
)

// Never is the type of a value there never is: the error of ok(v), the
// value of err(e). It is assignable to every type.
var Never = &Type{Kind: KLib, Lib: LibNever}

// LibPromise is a promise the program holds and awaits later: of new
// Promise(executor), of Elem. A promise the program is given (a
// parameter of Promise<T>) is T, already settled.
const LibPromise = "Promise"

// PromiseOf is a promise of t.
func PromiseOf(t *Type) *Type { return &Type{Kind: KLib, Lib: LibPromise, Elem: t} }

// IsPromiseValue reports whether t is a promise the program holds.
func IsPromiseValue(t *Type) bool { return t != nil && t.Kind == KLib && t.Lib == LibPromise }

// ResultOf is Result<t, e>.
func ResultOf(t, e *Type) *Type {
	return &Type{Kind: KLib, Lib: LibResult, Members: []*Type{t, e}}
}

// IsResult reports whether t is a Result of neverthrow.
func IsResult(t *Type) bool { return t != nil && t.Kind == KLib && t.Lib == LibResult }

// ResultAsyncOf is ResultAsync<t, e>.
func ResultAsyncOf(t, e *Type) *Type {
	return &Type{Kind: KLib, Lib: LibResultAsync, Members: []*Type{t, e}}
}

// IsResultAsync reports whether t is a ResultAsync of neverthrow.
func IsResultAsync(t *Type) bool { return t != nil && t.Kind == KLib && t.Lib == LibResultAsync }

// IsResultLike reports whether t is a Result or a ResultAsync, which Go
// holds alike.
func IsResultLike(t *Type) bool { return IsResult(t) || IsResultAsync(t) }

// resultLike is a Result, or a ResultAsync when async, of t and e.
func resultLike(async bool, t, e *Type) *Type {
	if async {
		return ResultAsyncOf(t, e)
	}
	return ResultOf(t, e)
}

// ResultValue and ResultError are the T and the E of a Result<T, E>.
func ResultValue(t *Type) *Type { return t.Members[0] }
func ResultError(t *Type) *Type { return t.Members[1] }

func isNeverT(t *Type) bool { return t != nil && t.Kind == KLib && t.Lib == LibNever }

func (Neverthrow) Bind(c *Checker, imp *syntax.Import) bool {
	if imp.Source != "neverthrow" {
		return false
	}
	if c.resultTypes == nil {
		c.resultTypes = map[string]string{}
	}
	fn := func(local, name string) {
		c.Declare(&Symbol{Name: local, GoName: "godeResult_" + name, Kind: SymLib, Type: &Type{Kind: KLib, Lib: libResultFn + "." + name}, Const: true})
	}
	if imp.Namespace != "" {
		c.errorf(imp.Pos, "GODE_BIND_003", "gode supports neverthrow through its names, as import { ok, err, Result } from \"neverthrow\"")
	}
	for i, name := range imp.Names {
		local := name
		if i < len(imp.Locals) {
			local = imp.Locals[i]
		}
		switch name {
		case "ok", "err", "okAsync", "errAsync":
			fn(local, name)
		case "Result", "Ok", "Err":
			c.resultTypes[local] = "Result"
		case "ResultAsync", "fromThrowable", "fromPromise", "fromSafePromise", "fromAsyncThrowable", "safeTry", "combine", "combineWithAllErrors":
			// Bound so that a file that imports them compiles; using
			// them is an error. ResultAsync is a type too.
			if name == "ResultAsync" {
				// The type, and its static fromPromise and fromSafePromise.
				c.resultTypes[local] = "ResultAsync"
				c.Declare(&Symbol{Name: local, GoName: "godeResult_ResultAsync", Kind: SymLib, Type: &Type{Kind: KLib, Lib: libResultFn + ".ResultAsync"}, Const: true})
				continue
			}
			c.Declare(&Symbol{Name: local, GoName: "godeResult_" + name, Kind: SymLib, Type: &Type{Kind: KLib, Lib: libResultFn + ".unsupported." + name}, Const: true})
		default:
			c.errorf(imp.Pos, "GODE_BIND_003", "neverthrow's %q is not supported; gode supports Result, ok and err", name)
		}
	}
	return true
}

func (Neverthrow) TypeNamed(name string) (*Type, bool) { return nil, false }

// resultTypeRef resolves Result<T, E> written with the name local, or
// false if local is not one of neverthrow's types.
func (c *Checker) resultTypeRef(te *syntax.TypeExpr) (*Type, bool) {
	kind, ok := c.resultTypes[te.Name]
	if !ok {
		return nil, false
	}
	if len(te.Args) != 2 {
		c.errorf(te.Pos, "GODE_TYPE_001", "%s needs the type of its value and of its error, as %s<User, Error>", kind, kind)
		return Invalid, true
	}
	arg := func(a *syntax.TypeExpr) *Type {
		if a.Kind == syntax.TypeName && a.Name == "never" && len(a.Args) == 0 {
			// Result<never, E> of a helper that only fails: of no value,
			// which passes as a Result of any, as err(e) does.
			return Never
		}
		return c.resolveType(a)
	}
	return resultLike(kind == "ResultAsync", arg(te.Args[0]), arg(te.Args[1])), true
}

func (Neverthrow) Member(c *Checker, e *syntax.MemberExpr, recv *Type) (*Type, bool) {
	if !IsResult(recv) {
		return nil, false
	}
	switch e.Name {
	case "value":
		// r.value, read where r.isOk() holds: the value, and T's zero
		// value where it does not.
		info := &MemberInfo{Lib: "neverthrow.value"}
		c.Info.Members[e] = info
		v := ResultValue(recv)
		if key := PathKey(e); key != "" && IsObjectUnion(v) {
			// r.value.version === 2 narrowed the union r.value is: the
			// members it may be, or the one, which Go asserts the any as.
			if sym := c.scope.lookup(key); sym != nil && sym.NarrowedFrom != nil && Identical(sym.NarrowedFrom.Type, v) && sym.Type != v {
				if sym.Type.Kind == KStruct {
					info.NarrowedTo = sym.Type
				}
				return sym.Type, true
			}
		}
		return v, true
	case "error":
		c.Info.Members[e] = &MemberInfo{Lib: "neverthrow.error"}
		return ResultError(recv), true
	}
	return nil, false
}

func (Neverthrow) Index(c *Checker, e *syntax.IndexExpr, recv *Type) (*Type, bool) {
	return nil, false
}

func (Neverthrow) TopLevel(c *Checker, stmt syntax.Stmt) bool { return false }

func (Neverthrow) Finish(c *Checker) {}

func (Neverthrow) Call(c *Checker, e *syntax.CallExpr, recv *Type, method string) (*Type, bool) {
	if method != "" && recv.Kind == KLib && recv.Lib == libResultFn+".ResultAsync" {
		return c.resultAsyncStatic(e, method), true
	}
	if method == "" && recv.Kind == KLib && len(recv.Lib) > len(libResultFn) && recv.Lib[:len(libResultFn)] == libResultFn {
		return c.resultFn(e, recv.Lib[len(libResultFn)+1:]), true
	}
	if !IsResultLike(recv) {
		return nil, false
	}
	return c.resultMethod(e, recv, method), true
}

// resultFn checks ok(v) and err(e). Where a Result<T, E> is expected, it
// is one: v is checked as a T.
func (c *Checker) resultFn(e *syntax.CallExpr, name string) *Type {
	expected := c.callExpected
	async := name == "okAsync" || name == "errAsync"
	if async {
		// okAsync(v) is ok(v), as a ResultAsync.
		name = name[:len(name)-len("Async")]
	}
	if name != "ok" && name != "err" {
		c.errorf(e.Pos, "GODE_SUBSET_001", "neverthrow's %s is not supported yet; gode supports Result, ResultAsync, ok, err, okAsync and errAsync", name[len("unsupported."):])
		c.args(e.Args)
		return Invalid
	}
	if len(e.Args) != 1 {
		c.errorf(e.Pos, "GODE_TYPE_002", "%s takes one value", name)
		c.args(e.Args)
		return Invalid
	}
	c.Info.Calls[e] = &CallInfo{Kind: CallLib, Builtin: "neverthrow." + name}
	if len(e.TypeArgs) == 2 {
		// ok<T, E>(v): the Result written.
		expected = ResultOf(c.resolveType(e.TypeArgs[0]), c.resolveType(e.TypeArgs[1]))
	}
	if expected != nil && IsMixedUnion(NonNull(expected)) {
		// string | Result<string, Error>: the Result.
		for _, m := range NonNull(expected).Members {
			if IsResultLike(m) {
				expected = m
			}
		}
	}
	if expected != nil && IsResultLike(expected) {
		// ok gives a Result, okAsync a ResultAsync, of the types expected.
		expected = resultLike(async, ResultValue(expected), ResultError(expected))
		want := ResultValue(expected)
		if name == "err" {
			want = ResultError(expected)
		}
		if want.Kind == KVoid {
			// ok(undefined) of a Result<void, E>.
			if t := c.expr(e.Args[0], nil); t.Kind != KNull && t.Kind != KVoid && t.Kind != KInvalid {
				c.errorf(e.Args[0].ExprPos(), "GODE_TYPE_002", "expected undefined, got %s", t)
			}
			return expected
		}
		if !isNeverT(want) {
			c.want(e.Args[0], c.expr(e.Args[0], want), want)
			return expected
		}
	}
	t := c.expr(e.Args[0], nil)
	if u, ok := e.Args[0].(*syntax.NullLit); ok && u.Undefined && name == "ok" {
		// ok(undefined): a Result of nothing, Result<void, never>, which
		// a Result<void, E> takes.
		return resultLike(async, Void, Never)
	}
	if t.Kind == KNull || t.Kind == KVoid {
		c.errorf(e.Args[0].ExprPos(), "GODE_TYPE_001", "cannot infer the type of %s(...); give the Result a type", name)
		return Invalid
	}
	if name == "ok" {
		return resultLike(async, t, Never)
	}
	return resultLike(async, Never, t)
}

// resultMethod checks the methods of a Result<T, E> and of a
// ResultAsync<T, E>, whose map, mapErr, andThen and orElse give a
// ResultAsync, and whose match and unwrapOr are awaited.
func (c *Checker) resultMethod(e *syntax.CallExpr, recv *Type, method string) *Type {
	t, er := ResultValue(recv), ResultError(recv)
	async := IsResultAsync(recv)
	builtin := method
	if method == "asyncAndThen" && !async {
		// result.asyncAndThen(f): andThen with f giving a ResultAsync.
		builtin = "andThen"
	}
	info := func(res *Type) *Type {
		c.Info.Calls[e] = &CallInfo{Kind: CallLib, Builtin: "neverthrow.result." + builtin, Recv: recv}
		if async && (method == "match" || method == "unwrapOr") {
			c.awaitable[e] = true
		}
		return res
	}
	switch method {
	case "isOk", "isErr", "_unsafeUnwrap", "_unsafeUnwrapErr":
		if async {
			c.errorf(e.Pos, "GODE_TYPE_002", "ResultAsync has no %s: await it for its Result", method)
			c.args(e.Args)
			return Invalid
		}
	}
	argc := func(n int) bool {
		if len(e.Args) != n {
			c.errorf(e.Pos, "GODE_TYPE_002", "%s takes %d argument(s)", method, n)
			c.args(e.Args)
			return false
		}
		return true
	}
	// callback checks a function of one parameter of type p, and returns
	// what it returns.
	callback := func(arg syntax.Expr, p *Type) *Type {
		// Called as a function value is: where one may throw, the call
		// raises what it throws.
		c.noteCall(e.Pos, c.valueCallee)
		want := &Type{Kind: KFunc, Func: &Func{Params: []*Type{p}, Names: []string{"v"}}}
		if exp := c.resultExpected[e]; method == "map" && exp != nil && IsResultLike(exp) {
			// return r.map(() => ({ ... })) of a function returning a
			// ResultAsync<Summary, E>: the callback returns a Summary.
			if v := ResultValue(exp); v != nil && v.Kind != KInvalid && v.Kind != KUnknown && !isNeverT(v) && v.Kind != KVoid {
				want.Func.Result = v
			}
		}
		if exp := c.resultExpected[e]; method == "andThen" && async && exp != nil && IsResultLike(exp) {
			// return r.andThen((user) => user ? okAsync({ ... }) : ...) of a
			// function returning a ResultAsync<Record, E>: the callback
			// returns a Result or a ResultAsync of a Record.
			if v, x := ResultValue(exp), ResultError(exp); v != nil && v.Kind != KInvalid && v.Kind != KUnknown && !isNeverT(v) && v.Kind != KVoid && x != nil && x.Kind != KInvalid {
				r := ResultAsyncOf(v, x)
				r.Either = true
				want.Func.Result = r
			}
		}
		if exp := c.resultExpected[e]; method == "orElse" && exp != nil && IsResultLike(exp) {
			// return r.orElse(() => okAsync([])) of a function returning a
			// ResultAsync<string[], E>: the callback returns a Result of
			// the value expected, the empty list of its type.
			if v, x := ResultValue(exp), ResultError(exp); v != nil && v.Kind != KInvalid && v.Kind != KUnknown && !isNeverT(v) && v.Kind != KVoid && x != nil && x.Kind != KInvalid {
				r := resultLike(async, v, x)
				r.Either = true
				want.Func.Result = r
			}
		}
		if a, ok := arg.(*syntax.ArrowFunc); ok && method == "orElse" && want.Func.Result == nil && t != nil && t.Kind == KArray && a.Expr != nil && emptyResultValue(a.Expr) {
			// r.orElse(() => okAsync([])) of a Result of a list, of no
			// type expected: the empty list of its elements, as
			// TypeScript joins the values.
			r := resultLike(async, t, Never)
			r.Either = true
			want.Func.Result = r
		}
		ft := c.expr(arg, want)
		if ft.Kind == KFunc && ft.Func.Result != nil && ft.Func.Result.Kind == KNull && ft.Func.Result.Undef && !ft.Func.Result.Null && method == "map" {
			// map(() => { push(v); return undefined }): a Result of
			// nothing.
			ft = &Type{Kind: KFunc, Func: &Func{Params: ft.Func.Params, Names: ft.Func.Names, Result: Void, Async: ft.Func.Async}}
		}
		if ft.Kind == KFunc && ft.Func.Result != nil && ft.Func.Result.Kind == KVoid && (method == "map" || method == "match") {
			// map(() => { log() }): a Result of nothing, as of a
			// Result<void> read by (value) => value.
			if ft.Func.Async {
				c.errorf(arg.ExprPos(), "GODE_SUBSET_001", "async callbacks of %s are not supported", method)
				return Invalid
			}
			return Void
		}
		if ft.Kind != KFunc || ft.Func.Result == nil || ft.Func.Result.Kind == KVoid {
			if ft.Kind != KInvalid {
				c.errorf(arg.ExprPos(), "GODE_TYPE_002", "%s needs a function that returns a value", method)
			}
			return Invalid
		}
		if ft.Func.Async {
			c.errorf(arg.ExprPos(), "GODE_SUBSET_001", "async callbacks of %s are not supported", method)
			return Invalid
		}
		if len(ft.Func.Params) > 0 && !Assignable(p, ft.Func.Params[0]) {
			c.errorf(arg.ExprPos(), "GODE_TYPE_002", "%s needs a function of %s, got %s", method, p, ft)
			return Invalid
		}
		return ft.Func.Result
	}
	switch method {
	case "isOk", "isErr":
		if !argc(0) {
			return Invalid
		}
		return info(Bool)
	case "_unsafeUnwrap":
		if !argc(0) {
			return Invalid
		}
		return info(t)
	case "_unsafeUnwrapErr":
		if !argc(0) {
			return Invalid
		}
		return info(er)
	case "unwrapOr":
		if !argc(1) {
			return Invalid
		}
		if isNeverT(t) {
			return info(c.expr(e.Args[0], nil))
		}
		c.want(e.Args[0], c.expr(e.Args[0], t), t)
		return info(t)
	case "map":
		if !argc(1) {
			return Invalid
		}
		u := callback(e.Args[0], t)
		if u.Kind == KInvalid {
			return Invalid
		}
		return info(resultLike(async, u, er))
	case "mapErr":
		if !argc(1) {
			return Invalid
		}
		f := callback(e.Args[0], er)
		if f.Kind == KInvalid {
			return Invalid
		}
		return info(resultLike(async, t, f))
	case "andThen", "orElse", "asyncAndThen":
		if method == "asyncAndThen" && async {
			break
		}
		if !argc(1) {
			return Invalid
		}
		p := t
		if method == "orElse" {
			p = er
		}
		r := callback(e.Args[0], p)
		if r.Kind == KInvalid {
			return Invalid
		}
		switch {
		case method == "asyncAndThen" && !IsResultAsync(r):
			c.errorf(e.Args[0].ExprPos(), "GODE_TYPE_002", "asyncAndThen needs a function that returns a ResultAsync, got %s", r)
			return Invalid
		case !async && method != "asyncAndThen" && IsResultAsync(r):
			c.errorf(e.Args[0].ExprPos(), "GODE_TYPE_002", "%s of a Result needs a function that returns a Result, got %s; use asyncAndThen", method, r)
			return Invalid
		case !IsResultLike(r):
			c.errorf(e.Args[0].ExprPos(), "GODE_TYPE_002", "%s needs a function that returns a Result, got %s", method, r)
			return Invalid
		}
		out := async || IsResultAsync(r)
		if method == "orElse" {
			v, ok := joinResultTypes(t, ResultValue(r))
			if !ok {
				c.errorf(e.Pos, "GODE_TYPE_002", "orElse: the values %s and %s have no type in common", t, ResultValue(r))
				return Invalid
			}
			return info(resultLike(out, v, ResultError(r)))
		}
		joined, ok := joinResultTypes(er, ResultError(r))
		if !ok {
			c.errorf(e.Pos, "GODE_TYPE_002", "andThen: the errors %s and %s have no type in common", er, ResultError(r))
			return Invalid
		}
		return info(resultLike(out, ResultValue(r), joined))
	case "match":
		if !argc(2) {
			return Invalid
		}
		a := callback(e.Args[0], t)
		b := callback(e.Args[1], er)
		if a.Kind == KInvalid || b.Kind == KInvalid {
			return Invalid
		}
		joined, ok := joinResultTypes(a, b)
		if !ok {
			c.errorf(e.Pos, "GODE_TYPE_002", "match: the functions return %s and %s, which have no type in common", a, b)
			return Invalid
		}
		return info(joined)
	}
	if async {
		c.errorf(e.Pos, "GODE_SUBSET_001", "ResultAsync.%s is not supported; gode supports map, mapErr, andThen, orElse, match and unwrapOr", method)
	} else {
		c.errorf(e.Pos, "GODE_SUBSET_001", "Result.%s is not supported; gode supports isOk, isErr, map, mapErr, andThen, asyncAndThen, orElse, match, unwrapOr, value and error", method)
	}
	c.args(e.Args)
	return Invalid
}

// joinedResults is the Result the returns rs of a callback give, all
// Results that join; nil when they are not.
func joinedResults(rs []*Type) *Type {
	var out *Type
	for _, r := range rs {
		if r.Kind == KInvalid {
			continue
		}
		if !IsResultLike(r) {
			return nil
		}
		if out == nil {
			out = r
			continue
		}
		j, ok := joinResultTypes(out, r)
		if !ok {
			return nil
		}
		out = j
	}
	return out
}

// joinResultTypes is the type of a value that is an a or a b: never
// gives way, one assignable to the other gives the other, and two errors
// are an Error.
func joinResultTypes(a, b *Type) (*Type, bool) {
	switch {
	case isNeverT(a):
		return b, true
	case isNeverT(b):
		return a, true
	case Identical(a, b):
		return a, true
	case IsResultLike(a) && IsResultLike(b):
		v, ok := joinResultTypes(ResultValue(a), ResultValue(b))
		if !ok {
			return nil, false
		}
		e, ok := joinResultTypes(ResultError(a), ResultError(b))
		if !ok {
			return nil, false
		}
		return resultLike(IsResultAsync(a) || IsResultAsync(b), v, e), true
	case Assignable(a, b):
		return b, true
	case Assignable(b, a):
		return a, true
	case isErrorish(a) && isErrorish(b):
		return ErrorT, true
	case a.Kind == KNull && b.Kind != KNull && b.Kind != KVoid:
		// match((user) => user, () => null): the user, or null.
		return nullJoin(b, a), true
	case b.Kind == KNull && a.Kind != KNull && a.Kind != KVoid:
		return nullJoin(a, b), true
	}
	return nil, false
}

// nullJoin is t or n, null or undefined.
func nullJoin(t, n *Type) *Type {
	if n.Undef {
		return UndefOf(t)
	}
	return NullableOf(t)
}

func isErrorish(t *Type) bool {
	if t.Kind == KError {
		return true
	}
	ci := classOf(t)
	return ci != nil && t.Kind == KStruct && ci.Root().ErrorBase
}

// resultAssignable reports whether a Result<T, E> passes as a Result<U,
// F>: Go holds both alike, and reads the value as a U.
func resultAssignable(src, dst *Type) bool {
	for i := range 2 {
		s, d := src.Members[i], dst.Members[i]
		if isNeverT(s) || Identical(s, d) || d.Kind == KUnknown {
			continue
		}
		if isErrorish(s) && d.Kind == KError {
			continue
		}
		if sc, dc := classOf(s), classOf(d); sc != nil && dc != nil && s.Kind == KStruct && d.Kind == KStruct && sc.IsA(dc) && dc.Hierarchy() {
			continue
		}
		if d.Kind == KNullable && (Identical(s, d.Elem) || s.Kind == KNull) {
			// Result<null> as Result<T | null>: the value, which is none.
			continue
		}
		if i == 0 {
			if _, ok := ResultValueAs(s, d, IsResultAsync(src) || IsResultAsync(dst) || src.Lib != dst.Lib); ok {
				continue
			}
		}
		return false
	}
	return true
}

// ResultValueAs is the type the value of a Result of s is read as where
// one of d is wanted, as TypeScript allows: the member of the union of
// objects d that s is, which Go's Result holds as it is, or, of a plain
// object s (and not identical only when copy is allowed, of a Result, not
// a ResultAsync), d or the member of d that it is copied as:
// Result<ClaimsV1> as Result<ClaimsV2 | (ClaimsV1 & { version?: 1 })>.
func ResultValueAs(s, d *Type, async bool) (*Type, bool) {
	if Identical(s, d) {
		return d, true
	}
	if IsObjectUnion(d) {
		for _, m := range d.Members {
			if Identical(s, m) {
				return m, true
			}
		}
	}
	if async || s.Kind != KStruct {
		return nil, false
	}
	if IsObjectUnion(d) {
		for _, m := range d.Members {
			if dataCovariant(s, m, 0, false) {
				return m, true
			}
		}
		return nil, false
	}
	if d.Kind == KStruct && dataCovariant(s, d, 0, false) {
		return d, true
	}
	if d.Kind == KStruct && classOf(s) != nil && AdaptsTo(s, d) {
		// Result<PrismaClient> as Result<TransactionRunner>: the port's
		// value of the instance.
		return d, true
	}
	return nil, false
}

// ResultValueCopy reports a Result of value s read as one of value d whose
// value Go copies: the type it is copied as.
func ResultValueCopy(src, dst *Type) (*Type, bool) {
	if !IsResultLike(src) || !IsResultLike(dst) || IsResultAsync(src) || IsResultAsync(dst) || len(src.Members) < 1 || len(dst.Members) < 1 {
		return nil, false
	}
	s, d := src.Members[0], dst.Members[0]
	if Identical(s, d) || s.Kind != KStruct {
		return nil, false
	}
	t, ok := ResultValueAs(s, d, false)
	if !ok || Identical(s, t) {
		return nil, false
	}
	return t, true
}

// resultAsyncStatic checks ResultAsync.fromPromise(p, f), a ResultAsync of
// what p resolves to, or of f of the error p raises, and
// ResultAsync.fromSafePromise(p), of a p that raises none.
func (c *Checker) resultAsyncStatic(e *syntax.CallExpr, method string) *Type {
	if method == "combine" {
		return c.resultCombine(e)
	}
	want := 2
	if method == "fromSafePromise" {
		want = 1
	} else if method != "fromPromise" {
		c.errorf(e.Pos, "GODE_SUBSET_001", "ResultAsync.%s is not supported; gode supports fromPromise, fromSafePromise and combine", method)
		c.args(e.Args)
		return Invalid
	}
	if len(e.Args) != want {
		c.errorf(e.Pos, "GODE_TYPE_002", "ResultAsync.%s takes %d argument(s)", method, want)
		c.args(e.Args)
		return Invalid
	}
	var vt, et *Type
	if len(e.TypeArgs) > 0 {
		vt = c.resolveType(e.TypeArgs[0])
		if len(e.TypeArgs) > 1 {
			et = c.resolveType(e.TypeArgs[1])
		}
	}
	var t *Type
	if call, ok := e.Args[0].(*syntax.CallExpr); ok && isPromiseAll(call.Fn) {
		// fromPromise(Promise.all([a(), b()]), f): the calls run as an
		// awaited Promise.all runs them, the first error raised.
		t = c.promiseAllAs(call, true)
		c.Info.Types[call] = t
	} else {
		if cond, ok := e.Args[0].(*syntax.CondExpr); ok && c.asyncBranches(cond) {
			// fromPromise(v === 0 ? insert(r) : update(r, v), f): the
			// promise of the branch taken, as an async arrow called in
			// place returns it.
			pos := cond.Pos
			e.Args[0] = &syntax.CallExpr{Pos: pos, Fn: &syntax.ArrowFunc{Pos: pos, Async: true, Body: &syntax.Block{Pos: pos, Stmts: []syntax.Stmt{
				&syntax.ReturnStmt{Pos: pos, Value: c.awaitBranches(cond)},
			}}}}
		}
		if call, ok := e.Args[0].(*syntax.CallExpr); ok {
			c.promiseOK[call] = true
		}
		for x := e.Args[0]; ; {
			// p.then(f).catch(async (e) => ...): the promise fromPromise
			// reads, run as the function returning the ResultAsync is
			// called, which may await in its callbacks.
			call, ok := x.(*syntax.CallExpr)
			if !ok {
				break
			}
			m, ok := call.Fn.(*syntax.MemberExpr)
			if !ok || m.Name != "then" && m.Name != "catch" && m.Name != "finally" {
				break
			}
			if c.fromPromiseArgs == nil {
				c.fromPromiseArgs = map[*syntax.CallExpr]bool{}
			}
			c.fromPromiseArgs[call] = true
			x = m.X
		}
		hint := vt
		if x := c.resultExpected[e]; hint == nil && x != nil && IsResultLike(x) && len(x.Members) == 2 {
			// return ResultAsync.fromPromise((async () => { ... })(), f)
			// of a function returning ResultAsync<T, E>: the promise is
			// of a T, which the arrow's returns are read as.
			hint = x.Members[0]
		}
		t = c.expr(e.Args[0], hint)
		if hint != nil && hint.Kind == KVoid && t.Kind == KNull && t.Undef {
			// p.then(() => undefined) where a ResultAsync<void, E> is
			// returned: a promise of nothing.
			t = Void
		}
	}
	if vt != nil {
		c.want(e.Args[0], t, vt)
	} else {
		vt = t
	}
	c.Info.Calls[e] = &CallInfo{Kind: CallLib, Builtin: "neverthrow.ResultAsync." + method}
	// The promise may raise its error, which the ResultAsync holds.
	c.markThrow(e.Pos)
	if method == "fromSafePromise" {
		return ResultAsyncOf(vt, Never)
	}
	fwant := &Type{Kind: KFunc, Func: &Func{Params: []*Type{Unknown}, Names: []string{"e"}}}
	ft := c.expr(e.Args[1], fwant)
	if ft.Kind != KFunc || ft.Func.Result == nil || ft.Func.Result.Kind == KVoid {
		if ft.Kind != KInvalid {
			c.errorf(e.Args[1].ExprPos(), "GODE_TYPE_002", "fromPromise needs a function of the error that returns a value")
		}
		return Invalid
	}
	if len(ft.Func.Params) > 0 && ft.Func.Params[0].Kind != KUnknown {
		c.errorf(e.Args[1].ExprPos(), "GODE_TYPE_002", "fromPromise needs a function of unknown, got %s", ft)
		return Invalid
	}
	if et == nil {
		et = ft.Func.Result
	} else if !Assignable(ft.Func.Result, et) {
		c.errorf(e.Args[1].ExprPos(), "GODE_TYPE_002", "fromPromise: %s is not assignable to %s", ft.Func.Result, et)
	}
	return ResultAsyncOf(vt, et)
}

// resultCombine checks ResultAsync.combine([a, b]) (as const or not), a
// ResultAsync of the tuple of their values, and ResultAsync.combine(rs) of
// an array, of the array of them: the first error, in their order.
func (c *Checker) resultCombine(e *syntax.CallExpr) *Type {
	if len(e.Args) != 1 {
		c.errorf(e.Pos, "GODE_TYPE_002", "ResultAsync.combine takes an array of Results")
		c.args(e.Args)
		return Invalid
	}
	arg := e.Args[0]
	if a, ok := arg.(*syntax.AssertExpr); ok && a.Op == "const" {
		arg = a.X
	}
	var et *Type
	unify := func(pos syntax.Pos, t *Type) bool {
		switch {
		case t.Kind == KLib && t.Lib == LibNever:
		case et == nil || et.Kind == KLib && et.Lib == LibNever:
			et = t
		case Identical(t, et) || Assignable(t, et):
		case Assignable(et, t):
			et = t
		default:
			c.errorf(pos, "GODE_SUBSET_001", "ResultAsync.combine of Results of different errors, %s and %s, is not supported", et, t)
			return false
		}
		return true
	}
	c.Info.Calls[e] = &CallInfo{Kind: CallLib, Builtin: "neverthrow.ResultAsync.combine"}
	// A ResultAsync's promise may raise, and so the combination.
	c.markThrow(e.Pos)
	if lit, ok := arg.(*syntax.ArrayLit); ok {
		vals := make([]*Type, len(lit.Elems))
		for i, el := range lit.Elems {
			if _, spread := el.(*syntax.SpreadExpr); spread {
				c.errorf(el.ExprPos(), "GODE_SUBSET_001", "ResultAsync.combine of a spread is not supported; name the Results")
				return Invalid
			}
			if call, ok := el.(*syntax.CallExpr); ok {
				c.promiseOK[call] = true
			}
			t := c.expr(el, nil)
			if !IsResultLike(t) {
				if t.Kind != KInvalid {
					c.errorf(el.ExprPos(), "GODE_TYPE_002", "ResultAsync.combine needs Results, got %s", t)
				}
				return Invalid
			}
			vals[i] = ResultValue(t)
			if !unify(el.ExprPos(), ResultError(t)) {
				return Invalid
			}
		}
		if et == nil {
			et = Never
		}
		return ResultAsyncOf(TupleOf(vals...), et)
	}
	t := c.expr(arg, nil)
	if t.Kind != KArray || !IsResultLike(t.Elem) {
		if t.Kind != KInvalid {
			c.errorf(arg.ExprPos(), "GODE_TYPE_002", "ResultAsync.combine needs an array of Results, got %s", t)
		}
		return Invalid
	}
	unify(arg.ExprPos(), ResultError(t.Elem))
	return ResultAsyncOf(&Type{Kind: KArray, Elem: ResultValue(t.Elem)}, et)
}

// resultFuncFits reports whether a function returning a Result passes as
// one returning another: of the same parameters, and a Result that
// passes as the other.
func resultFuncFits(src, dst *Func) bool {
	if len(src.Params) != len(dst.Params) || src.Async != dst.Async || src.Rest != dst.Rest {
		return false
	}
	if src.Result == nil || dst.Result == nil || !IsResultLike(src.Result) || !IsResultLike(dst.Result) {
		return false
	}
	for i := range src.Params {
		if !Identical(src.Params[i], dst.Params[i]) {
			return false
		}
	}
	return src.Result.Lib == dst.Result.Lib && resultAssignable(src.Result, dst.Result)
}

// resultEither is the union of Results and ResultAsyncs of one value and
// error type, Result<T, E> | ResultAsync<T, E>, which Go holds alike: a
// ResultAsync that a Result passes as. Nil when ts are not such.
func resultEither(ts []*Type) *Type {
	for _, t := range ts {
		if !IsResultLike(t) || !Identical(ResultValue(t), ResultValue(ts[0])) || !Identical(ResultError(t), ResultError(ts[0])) {
			return nil
		}
	}
	t := ResultAsyncOf(ResultValue(ts[0]), ResultError(ts[0]))
	t.Either = true
	return t
}

// ResultAsObject reports whether a Result<T, E> passes as the object type
// dst, which reads of it only what a Result has: value?, error?, isOk()
// and isErr(), as a duck-typed "result-like" does. Go copies the Result
// into it.
func ResultAsObject(src, dst *Type) bool {
	if !IsResultLike(src) || IsResultAsync(src) && !src.Either || dst.Kind != KStruct || dst.Struct.Class != nil || dst.Struct.External || len(dst.Struct.Fields) == 0 {
		return false
	}
	for _, f := range dst.Struct.Fields {
		switch f.Name {
		case "value", "error":
			from := ResultValue(src)
			if f.Name == "error" {
				from = ResultError(src)
			}
			to := NonNull(f.Type)
			if !f.Optional && f.Type.Kind != KNullable && f.Type.Kind != KUnknown {
				return false // undefined on one of the two
			}
			if !isNeverT(from) && to.Kind != KUnknown && !Assignable(from, to) && !Assignable(NonNull(from), to) {
				// value?: T of a Result<T | null>: the slot, optional,
				// holds the null as undefined does.
				return false
			}
		case "isOk", "isErr":
			if f.Type.Kind != KFunc || len(f.Type.Func.Params) != 0 || f.Type.Func.Result.Kind != KBool {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// coveredResults drops from a union's members the Results another member,
// an object type a Result passes as, stands for: Result<T> | { isErr():
// boolean; value?: T } is that object type.
func coveredResults(ms []*Type) []*Type {
	out := ms[:0:0]
	for _, m := range ms {
		if IsResultLike(m) && slices.ContainsFunc(ms, func(o *Type) bool { return ResultAsObject(m, o) }) {
			continue
		}
		out = append(out, m)
	}
	return out
}
