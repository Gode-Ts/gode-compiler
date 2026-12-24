package check

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/names"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// universe holds the JavaScript globals the subset supports.
func universe() *scope {
	s := &scope{syms: map[string]*Symbol{}}
	for _, ns := range []string{"Math", "JSON", "console", "Object", "Date", "Promise", "performance", "Array", "Map", "Reflect"} {
		s.syms[ns] = &Symbol{Name: ns, Kind: SymNamespace, Type: Invalid, Const: true}
	}
	for _, fn := range []string{"String", "Number", "Boolean", "Symbol", "BigInt", "parseInt", "parseFloat", "isNaN", "isFinite",
		"encodeURIComponent", "encodeURI", "decodeURIComponent", "decodeURI", "structuredClone",
		"__godeSqliteOpen", "__godeSqliteExec", "__godeSqliteRun", "__godeSqliteRows",
		"__godePinoBase", "__godePinoBindings", "__godePinoWrite", "__godePinoRedaction",
		"__godePrismaOpen", "__godePrismaQuery", "__godePrismaRaw", "__godePrismaBegin", "__godePrismaEnd", "__godePrismaHook", "__godePrismaAs", "__godePrismaArgs",
		"__godeProcessEnviron", "__godeProcessArgv", "__godeProcessInfo", "__godeProcessExit", "__godeProcessUptime", "__godeProcessWrite", "__godeProcessSignal",
		"__godeAlsNew", "__godeAlsEnter", "__godeAlsExit", "__godeAlsGet"} {
		s.syms[fn] = &Symbol{Name: fn, Kind: SymGlobalFunc, Type: Invalid, Const: true}
	}
	for fn := range nextIntrinsics {
		s.syms[fn] = &Symbol{Name: fn, Kind: SymGlobalFunc, Type: Invalid, Const: true}
	}
	for fn := range authIntrinsics {
		s.syms[fn] = &Symbol{Name: fn, Kind: SymGlobalFunc, Type: Invalid, Const: true}
	}
	for fn := range pubsubIntrinsics {
		s.syms[fn] = &Symbol{Name: fn, Kind: SymGlobalFunc, Type: Invalid, Const: true}
	}
	for _, fn := range timerFuncs {
		s.syms[fn] = &Symbol{Name: fn, Kind: SymGlobalFunc, Type: TimerType(fn), Const: true}
	}
	s.syms["NaN"] = &Symbol{Name: "NaN", GoName: "math.NaN()", Kind: SymGlobalConst, Type: Number, Const: true}
	s.syms["Infinity"] = &Symbol{Name: "Infinity", GoName: "math.Inf(1)", Kind: SymGlobalConst, Type: Number, Const: true}
	return s
}

// isNamespace reports whether sym, named name, is used as name.member:
// Math, JSON, ... and Number, also a function.
func isNamespace(sym *Symbol, name string) bool {
	return sym != nil && (sym.Kind == SymNamespace || sym.Kind == SymGlobalFunc && (name == "Number" || name == "String" || name == "Symbol"))
}

// mathFuncs are the Math functions of one number besides those with a
// case of their own.
var mathFuncs = map[string]string{
	"cbrt": "Cbrt", "log2": "Log2", "log10": "Log10", "log1p": "Log1p", "expm1": "Expm1",
	"sin": "Sin", "cos": "Cos", "tan": "Tan", "asin": "Asin", "acos": "Acos", "atan": "Atan",
	"sinh": "Sinh", "cosh": "Cosh", "tanh": "Tanh", "asinh": "Asinh", "acosh": "Acosh", "atanh": "Atanh",
}

func exportedField(name string) string { return names.Exported(name) }

var namespaceProps = map[string]*Type{
	"Math.PI": Number, "Math.E": Number, "Math.LN2": Number, "Math.LN10": Number,
	"Math.LOG2E": Number, "Math.LOG10E": Number, "Math.SQRT2": Number, "Math.SQRT1_2": Number,
	"Number.MAX_SAFE_INTEGER": Number, "Number.MIN_SAFE_INTEGER": Number, "Number.EPSILON": Number,
	"Number.MAX_VALUE": Number, "Number.MIN_VALUE": Number, "Number.POSITIVE_INFINITY": Number,
	"Number.NEGATIVE_INFINITY": Number, "Number.NaN": Number,
	// Date.now taken as a value, as a clock a class defaults to.
	"Date.now": {Kind: KFunc, Func: &Func{Result: Number}},
	// Object.prototype, what Object.getPrototypeOf gives of a plain object.
	"Object.prototype": Unknown,
}

type methodSig struct {
	params   []*Type
	required int
	result   *Type
}

var stringMethods = map[string]methodSig{
	"toUpperCase": {nil, 0, String},
	"toLowerCase": {nil, 0, String},
	// toLocaleLowerCase(locale): toLowerCase but for the locales whose
	// rules differ (tr, az, lt), which are not supported.
	"toLocaleLowerCase": {[]*Type{String}, 0, String},
	"toLocaleUpperCase": {[]*Type{String}, 0, String},
	"trim":              {nil, 0, String},
	"trimStart":         {nil, 0, String},
	"trimEnd":           {nil, 0, String},
	"normalize":         {[]*Type{String}, 0, String},
	"includes":          {[]*Type{String}, 1, Bool},
	"startsWith":        {[]*Type{String}, 1, Bool},
	"endsWith":          {[]*Type{String}, 1, Bool},
	"indexOf":           {[]*Type{String}, 1, Number},
	"lastIndexOf":       {[]*Type{String}, 1, Number},
	"slice":             {[]*Type{Number, Number}, 1, String},
	"substring":         {[]*Type{Number, Number}, 1, String},
	"split":             {[]*Type{String, Number}, 1, ArrayOf(String)},
	"replace":           {[]*Type{String, String}, 2, String},
	"replaceAll":        {[]*Type{String, String}, 2, String},
	"repeat":            {[]*Type{Number}, 1, String},
	"padStart":          {[]*Type{Number, String}, 1, String},
	"padEnd":            {[]*Type{Number, String}, 1, String},
	"charAt":            {[]*Type{Number}, 1, String},
	"charCodeAt":        {[]*Type{Number}, 1, Number},
}

var arrayMethods = map[string]bool{
	"push": true, "pop": true, "includes": true, "indexOf": true, "join": true, "slice": true,
	"map": true, "filter": true, "find": true, "findIndex": true, "some": true, "every": true,
	"findLast": true, "findLastIndex": true, "with": true,
	"forEach": true, "reduce": true, "concat": true, "sort": true, "toSorted": true,
	"reverse": true, "toReversed": true, "at": true, "flat": true, "flatMap": true,
}

func (c *Checker) fixedArgs(e *syntax.CallExpr, name string, sig methodSig) *Type {
	if len(e.Args) < sig.required || len(e.Args) > len(sig.params) {
		c.errorf(e.Pos, "GODE_TYPE_002", "%s expects %d to %d argument(s), got %d", name, sig.required, len(sig.params), len(e.Args))
	}
	for i, a := range e.Args {
		if i < len(sig.params) {
			c.want(a, c.expr(a, sig.params[i]), sig.params[i])
		} else {
			c.expr(a, nil)
		}
	}
	return sig.result
}

func (c *Checker) stringCall(e *syntax.CallExpr, method string) *Type {
	if method == "localeCompare" {
		return c.localeCompare(e)
	}
	if method == "at" || method == "codePointAt" {
		c.Info.Calls[e] = &CallInfo{Kind: CallBuiltin, Builtin: "string." + method, Recv: String}
		if method == "codePointAt" {
			c.fixedArgs(e, method, methodSig{[]*Type{Number}, 1, Number})
			return UndefOf(Number)
		}
		c.fixedArgs(e, method, methodSig{[]*Type{Number}, 1, String})
		return UndefOf(String)
	}
	switch method {
	case "match", "matchAll", "search", "replace", "replaceAll", "split":
		if t, ok := c.stringRegexCall(e, method); ok {
			return t
		}
	}
	sig, ok := stringMethods[method]
	if !ok {
		c.errorf(e.Fn.ExprPos(), "GODE_SUBSET_001", "string method %s() is not supported", method)
		c.args(e.Args)
		return Invalid
	}
	c.Info.Calls[e] = &CallInfo{Kind: CallBuiltin, Builtin: "string." + method, Recv: String}
	if (method == "toLocaleLowerCase" || method == "toLocaleUpperCase") && len(e.Args) > 0 {
		// Only Turkish, Azerbaijani and Lithuanian case strings other than
		// the default does: a locale written as it is, of none of them.
		lit, ok := e.Args[0].(*syntax.StringLit)
		lang := ""
		if ok {
			lang, _, _ = strings.Cut(strings.ToLower(lit.Value), "-")
		}
		if !ok || lang == "tr" || lang == "az" || lang == "lt" {
			c.errorf(e.Args[0].ExprPos(), "GODE_SUBSET_001", "%s supports a locale written as it is, other than tr, az and lt", method)
		}
	}
	if method == "normalize" && len(e.Args) > 0 {
		// The form is written as it is, so that the compatibility tables
		// are only in the programs that use them.
		if lit, ok := e.Args[0].(*syntax.StringLit); !ok || lit.Value != "NFC" && lit.Value != "NFD" && lit.Value != "NFKC" && lit.Value != "NFKD" {
			c.errorf(e.Args[0].ExprPos(), "GODE_SUBSET_001", "normalize supports the forms \"NFC\", \"NFD\", \"NFKC\" and \"NFKD\", written as they are")
		}
	}
	return c.fixedArgs(e, method, sig)
}

func (c *Checker) arrayCall(e *syntax.CallExpr, recv *Type, method string) *Type {
	if c.pending[recv] && method == "push" && len(e.Args) == 1 && !isSpread(e.Args[0]) && !hasFunc(e.Args[0]) {
		// acc.push(x) of const acc = []: the array is of x's type.
		mark := len(c.diags)
		t := c.expr(e.Args[0], nil)
		c.diags = c.diags[:mark]
		if t.Kind != KInvalid && t.Kind != KNull && t.Kind != KVoid {
			recv.Elem = widenLiteral(t)
			delete(c.pending, recv)
		}
	}
	elem := recv.Elem
	c.Info.Calls[e] = &CallInfo{Kind: CallBuiltin, Builtin: "array." + method, Recv: recv}
	callback := func(result *Type, withIndex bool) *Type {
		params := []*Type{elem}
		if withIndex {
			params = append(params, Number)
		}
		return &Type{Kind: KFunc, Func: &Func{Params: params, Result: result}}
	}
	cb := func(i int, result *Type) *Type {
		if len(e.Args) <= i {
			c.errorf(e.Pos, "GODE_TYPE_002", "%s needs a callback", method)
			return Invalid
		}
		if id, ok := e.Args[i].(*syntax.Ident); ok {
			// xs.map(double): the function, called with the arguments it
			// takes.
			if sym := c.lookupDeclaring(id.Name); sym != nil && sym.Kind == SymFunc && sym.Func != nil {
				e.Args[i] = &syntax.ArrowFunc{Pos: id.Pos, Ref: id}
			}
		}
		c.wrapCallback(e, i, 2)
		arrow, ok := e.Args[i].(*syntax.ArrowFunc)
		if !ok {
			c.errorf(e.Args[i].ExprPos(), "GODE_SUBSET_001", "%s needs an inline arrow function", method)
			c.expr(e.Args[i], nil)
			return Invalid
		}
		want := callback(result, true)
		if len(arrow.Params) == 3 && withArray[method] && !arrow.Params[2].Rest {
			// (value, index, array): the array the method is called on.
			want.Func.Params = append(want.Func.Params, recv)
		}
		t := c.inlineArrow(arrow, want)
		c.Info.Types[arrow] = t
		if result != nil && result.Kind != KInvalid && result != pairHint {
			c.want(arrow, t.Func.Result, result)
		}
		return t.Func.Result
	}
	extra := func(n int) {
		if len(e.Args) > n {
			c.errorf(e.Pos, "GODE_TYPE_002", "%s takes %d argument(s)", method, n)
		}
	}
	switch method {
	case "push":
		if len(e.Args) == 0 {
			c.errorf(e.Pos, "GODE_TYPE_002", "push needs a value")
		}
		for _, a := range e.Args {
			c.elemOf(a, elem)
		}
		c.checkPushTarget(e)
		return Number
	case "pop", "shift":
		extra(0)
		c.checkPushTarget(e)
		return UndefOf(elem)
	case "unshift":
		for _, a := range e.Args {
			if _, ok := a.(*syntax.SpreadExpr); ok {
				c.errorf(a.ExprPos(), "GODE_SUBSET_001", "unshift(...xs) is not supported")
				c.expr(a, nil)
				continue
			}
			c.elemOf(a, elem)
		}
		c.checkPushTarget(e)
		return Number
	case "splice":
		// splice(start, deleteCount?, ...items): the removed elements.
		if len(e.Args) == 0 {
			c.errorf(e.Pos, "GODE_TYPE_002", "splice needs a start index")
		}
		for i, a := range e.Args {
			if _, ok := a.(*syntax.SpreadExpr); ok {
				c.errorf(a.ExprPos(), "GODE_SUBSET_001", "splice(...xs) is not supported")
				c.expr(a, nil)
				continue
			}
			if i < 2 {
				c.want(a, c.expr(a, Number), Number)
			} else {
				c.elemOf(a, elem)
			}
		}
		c.checkPushTarget(e)
		return recv
	case "includes", "indexOf":
		extra(1)
		if len(e.Args) == 0 {
			c.errorf(e.Pos, "GODE_TYPE_002", "%s needs a value", method)
			return Invalid
		}
		if elem.Kind == KStruct && elem.Struct.External {
			c.errorf(e.Pos, "GODE_SUBSET_001", "%s on arrays of %s is not supported", method, elem)
		}
		if k := NonNull(elem).Kind; k == KOneOf && slices.ContainsFunc(NonNull(elem).Members, func(m *Type) bool { return m.Kind == KFunc }) {
			c.errorf(e.Pos, "GODE_SUBSET_001", "%s on an array of functions is not supported: Go cannot compare functions; keep an id with each, or remove it by its index", method)
		}
		c.want(e.Args[0], c.expr(e.Args[0], elem), elem)
		if method == "includes" {
			return Bool
		}
		return Number
	case "join":
		extra(1)
		if p := elem; !isPrintable(p) && !(p.Kind == KNullable && !p.Elem.IsReference() && isPrintable(p.Elem)) {
			// (string | null)[]: null and undefined are written as "".
			c.errorf(e.Pos, "GODE_TYPE_002", "join needs an array of strings, numbers or booleans")
		}
		if len(e.Args) == 1 {
			c.want(e.Args[0], c.expr(e.Args[0], String), String)
		}
		return String
	case "slice":
		extra(2)
		for _, a := range e.Args {
			c.want(a, c.expr(a, Number), Number)
		}
		return recv
	case "concat":
		extra(1)
		if len(e.Args) != 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "concat needs one array")
			return recv
		}
		c.want(e.Args[0], c.expr(e.Args[0], recv), recv)
		return recv
	case "map":
		extra(1)
		var want *Type
		if exp := c.resultExpected[e]; exp != nil && exp.Kind == KArray && exp.Elem == pairHint {
			want = pairHint
		} else if exp := c.resultExpected[e]; exp != nil && NonNull(exp).Kind == KArray && isContextual(NonNull(exp).Elem) {
			// xs.map(x => ({...})) where a T[] is expected: the objects
			// are Ts.
			want = NonNull(exp).Elem
		}
		result := cb(0, want)
		if result.Kind == KVoid {
			c.errorf(e.Pos, "GODE_TYPE_002", "map callback must return a value")
			return Invalid
		}
		return ArrayOf(result)
	case "flatMap":
		extra(1)
		var want *Type
		if exp := c.resultExpected[e]; exp != nil && NonNull(exp).Kind == KArray && isContextual(NonNull(exp).Elem) {
			// xs.flatMap(x => [{...}]) where a T[] is expected: the
			// callback's arrays are T[].
			want = ArrayOf(NonNull(exp).Elem)
		}
		result := cb(0, want)
		switch result.Kind {
		case KVoid:
			c.errorf(e.Pos, "GODE_TYPE_002", "flatMap callback must return a value")
			return Invalid
		case KArray:
			return ArrayOf(result.Elem)
		}
		return ArrayOf(result)
	case "flat":
		if len(e.Args) > 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "flat takes at most a depth")
		}
		depth := 1.0
		if len(e.Args) == 1 {
			n, ok := e.Args[0].(*syntax.NumberLit)
			if !ok || n.Value != math.Trunc(n.Value) || n.Value < 0 {
				c.errorf(e.Args[0].ExprPos(), "GODE_SUBSET_001", "the depth of flat must be a whole number written out")
				c.expr(e.Args[0], Number)
				return Invalid
			}
			c.expr(e.Args[0], Number)
			depth = n.Value
		}
		t := recv
		for ; depth > 0 && t.Elem.Kind == KArray; depth-- {
			t = t.Elem
		}
		if depth > 0 && t == recv && t.Elem.Kind == KTuple {
			// [a, b][] flattened: the elements of the pairs, of one
			// type, or of primitive ones.
			var ms []*Type
			for _, m := range t.Elem.Members {
				if m.Kind == KNullable {
					c.errorf(e.Pos, "GODE_SUBSET_001", "flat of tuples with optional elements is not supported")
					return Invalid
				}
				ms = append(ms, m)
			}
			if !slices.ContainsFunc(ms[1:], func(m *Type) bool { return !Identical(m, ms[0]) }) {
				return ArrayOf(ms[0])
			}
			if u := primUnion(ms, false); u != nil {
				return ArrayOf(u)
			}
			c.errorf(e.Pos, "GODE_SUBSET_001", "flat of tuples whose elements have different types (%s) is not supported", t.Elem)
			return Invalid
		}
		return t
	case "filter":
		extra(1)
		cb(0, Bool)
		if t := c.guardedElem(e, elem); t != nil {
			return ArrayOf(t)
		}
		return recv
	case "find", "findLast":
		extra(1)
		cb(0, Bool)
		if t := c.guardedElem(e, elem); t != nil {
			return UndefOf(t)
		}
		return UndefOf(elem)
	case "with":
		// xs.with(i, v): a copy with element i set.
		if len(e.Args) != 2 {
			c.errorf(e.Pos, "GODE_TYPE_002", "with takes an index and a value")
			c.args(e.Args)
			return recv
		}
		c.want(e.Args[0], c.expr(e.Args[0], Number), Number)
		c.want(e.Args[1], c.expr(e.Args[1], elem), elem)
		return recv
	case "findIndex", "findLastIndex":
		extra(1)
		cb(0, Bool)
		return Number
	case "some", "every":
		extra(1)
		cb(0, Bool)
		return Bool
	case "forEach":
		extra(1)
		cb(0, nil)
		return Void
	case "entries":
		extra(0)
		return IterOf(TupleOf(Number, elem))
	case "keys":
		extra(0)
		return IterOf(Number)
	case "values":
		extra(0)
		return IterOf(elem)
	case "at":
		extra(1)
		if len(e.Args) != 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "at needs an index")
			return Invalid
		}
		c.want(e.Args[0], c.expr(e.Args[0], Number), Number)
		return UndefOf(elem)
	case "sort", "toSorted":
		extra(1)
		if len(e.Args) == 0 {
			switch elem.Kind {
			case KString, KNumber, KBool, KInvalid:
			default:
				c.errorf(e.Pos, "GODE_SUBSET_001", "%s() without a compare function needs an array of strings, numbers or booleans; pass (a, b) => ...", method)
			}
			return recv
		}
		if id, ok := e.Args[0].(*syntax.Ident); ok {
			if sym := c.lookupDeclaring(id.Name); sym != nil && sym.Kind == SymFunc && sym.Func != nil {
				e.Args[0] = &syntax.ArrowFunc{Pos: id.Pos, Ref: id}
			}
		}
		c.wrapCallback(e, 0, 2)
		arrow, ok := e.Args[0].(*syntax.ArrowFunc)
		if !ok {
			c.errorf(e.Args[0].ExprPos(), "GODE_SUBSET_001", "%s needs an inline arrow function", method)
			c.expr(e.Args[0], nil)
			return recv
		}
		t := c.inlineArrow(arrow, &Type{Kind: KFunc, Func: &Func{Params: []*Type{elem, elem}, Result: Number}})
		c.Info.Types[arrow] = t
		c.want(arrow, t.Func.Result, Number)
		return recv
	case "reverse", "toReversed":
		extra(0)
		return recv
	case "fill":
		// xs.fill(v, start?, end?): in place; the array itself.
		extra(3)
		if len(e.Args) == 0 {
			c.errorf(e.Pos, "GODE_TYPE_002", "fill needs a value")
			return recv
		}
		c.want(e.Args[0], c.expr(e.Args[0], elem), elem)
		for _, a := range e.Args[1:] {
			c.want(a, c.expr(a, Number), Number)
		}
		return recv
	case "reduce":
		if len(e.Args) != 1 && len(e.Args) != 2 {
			c.errorf(e.Pos, "GODE_TYPE_002", "reduce needs a callback and maybe an initial value")
			c.args(e.Args)
			return Invalid
		}
		// Without an initial value the first element is one.
		init := elem
		var acc *Type // reduce<T>(...), or a T expected of the call
		switch {
		case len(e.TypeArgs) == 1:
			acc = c.resolveType(e.TypeArgs[0])
		case len(e.TypeArgs) > 1:
			c.errorf(e.Pos, "GODE_TYPE_002", "reduce takes one type argument")
		case c.resultExpected[e] != nil && len(e.Args) == 2:
			if exp := c.resultExpected[e]; exp.Kind != KInvalid && !Identical(exp, Number) && !Identical(exp, String) && !Identical(exp, Bool) {
				acc = exp
			}
		}
		if len(e.Args) == 2 {
			init = c.expr(e.Args[1], acc)
			if acc != nil {
				c.want(e.Args[1], init, acc)
				init = acc
			}
		}
		arrow, ok := e.Args[0].(*syntax.ArrowFunc)
		if !ok {
			c.errorf(e.Args[0].ExprPos(), "GODE_SUBSET_001", "reduce needs an inline arrow function")
			return Invalid
		}
		t := c.inlineArrow(arrow, &Type{Kind: KFunc, Func: &Func{Params: []*Type{init, elem, Number}, Result: init}})
		c.Info.Types[arrow] = t
		c.want(arrow, t.Func.Result, init)
		return init
	}
	c.errorf(e.Fn.ExprPos(), "GODE_SUBSET_001", "array method %s() is not supported", method)
	c.args(e.Args)
	return Invalid
}

// checkPushTarget rejects mutating an array received as a parameter: Go
// slices would not show the change to the caller, unlike JavaScript arrays.
func (c *Checker) checkPushTarget(e *syntax.CallExpr) {
	m := e.Fn.(*syntax.MemberExpr)
	if id, ok := m.X.(*syntax.Ident); ok {
		if sym := c.Info.Uses[id]; sym != nil && sym.Kind == SymParam && !sym.Rest {
			c.errorf(e.Pos, "GODE_SUBSET_001", "cannot push to or pop from parameter %q: the caller would not see the change; return a new array instead", id.Name)
		}
		return
	}
	if !c.arrayPlace(m.X) {
		c.errorf(e.Pos, "GODE_SUBSET_001", "push and pop need an array kept in a variable, a property, an element or a Map entry")
	}
}

func (c *Checker) globalCall(e *syntax.CallExpr, name string) *Type {
	one := func() *Type {
		if len(e.Args) != 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "%s takes one argument", name)
			c.args(e.Args)
			return Invalid
		}
		return c.expr(e.Args[0], nil)
	}
	if IsNextIntrinsic(name) {
		return c.nextCall(e, name)
	}
	if IsPubSubIntrinsic(name) {
		return c.pubsubCall(e, name)
	}
	if IsAuthIntrinsic(name) {
		return c.authCall(e, name)
	}
	if IsTimerFunc(name) {
		return c.timerCall(e, name)
	}
	switch name {
	case "__godeSqliteOpen", "__godeSqliteExec", "__godeSqliteRun", "__godeSqliteRows":
		return c.sqliteCall(e, name)
	case "__godePinoBase", "__godePinoBindings", "__godePinoWrite", "__godePinoRedaction":
		return c.pinoCall(e, name)
	case "__godePrismaOpen", "__godePrismaQuery", "__godePrismaRaw", "__godePrismaBegin", "__godePrismaEnd", "__godePrismaHook", "__godePrismaAs", "__godePrismaArgs":
		return c.prismaCall(e, name)
	case "__godeProcessEnviron", "__godeProcessArgv", "__godeProcessInfo", "__godeProcessExit", "__godeProcessUptime", "__godeProcessWrite", "__godeProcessSignal":
		return c.processCall(e, name)
	case "__godeAlsNew", "__godeAlsEnter", "__godeAlsExit", "__godeAlsGet":
		return c.asyncHooksCall(e, name)
	case "renderToStaticMarkup":
		// react-dom/server: the HTML of a node, which gode has already.
		if t := one(); !IsHTML(NonNull(t)) && t.Kind != KInvalid {
			c.errorf(e.Pos, "GODE_TYPE_002", "renderToStaticMarkup takes a React node, got %s", t)
		}
		return String
	case "structuredClone":
		// A deep copy of data: objects, arrays, Maps, Sets, Dates. The
		// copy is what the call is expected to give, as the value is:
		// structuredClone({ ...r, lockToken: null }) where a record is.
		var t *Type
		if exp := c.resultExpected[e]; exp != nil && len(e.Args) == 1 && exp.Kind != KInvalid {
			t = c.expr(e.Args[0], exp)
			c.want(e.Args[0], t, exp)
			t = exp
		} else {
			t = one()
		}
		if !cloneable(t, map[*Struct]bool{}) {
			c.errorf(e.Pos, "GODE_SUBSET_001", "structuredClone of %s is not supported: it copies data, not functions or class instances", t)
		}
		return t
	case "Symbol":
		// Symbol() or Symbol(description): a new symbol.
		if len(e.Args) > 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "Symbol takes at most one argument")
		}
		for _, a := range e.Args {
			c.want(a, c.expr(a, String), String)
		}
		return SymbolT
	case "BigInt":
		// BigInt(n), BigInt("12"): RangeError or SyntaxError where it
		// is not an integer.
		t := one()
		if t.Kind != KNumber && t.Kind != KString && t.Kind != KBigInt && t.Kind != KBool && t.Kind != KInvalid {
			c.errorf(e.Pos, "GODE_TYPE_002", "BigInt() needs a number, string, boolean or bigint, got %s", t)
		}
		if t.Kind != KBigInt {
			c.markThrow(e.Pos)
		}
		return BigIntT
	case "String":
		t := one()
		c.noteStringer(e.Pos, t)
		if !isPrintable(t) && t.Kind != KError && t.Kind != KSymbol && t.Kind != KUnknown && !IsMixedUnion(NonNull(t)) && NonNull(t).Kind != KNumber && NonNull(t).Kind != KString && NonNull(t).Kind != KBool {
			c.errorf(e.Pos, "GODE_TYPE_002", "String() of a %s is not supported", t)
		}
		return String
	case "Number":
		t := one()
		if u := NonNull(t); t.Kind == KNullable && (u.Kind == KString || u.Kind == KNumber || u.Kind == KBool) {
			// Number(match[1]): NaN where it is undefined, 0 where null.
			return Number
		}
		if u := NonNull(t); u.Kind == KBigInt {
			// Number(b), Number(b ?? 0n): its value, the nearest number.
			return Number
		}
		if t.Kind == KUnknown {
			// Number(body.vehicleYear) of a JSON body: of what it holds.
			return Number
		}
		if ci := classOf(t); ci != nil && len(e.Args) == 1 {
			if m := ci.Method("valueOf"); m != nil && m.Type != nil && len(m.Type.Params) == 0 && !m.Type.Async {
				// Number(row.quantity) of a Decimal: of what its valueOf
				// gives, as JavaScript reads it.
				pos := e.Args[0].ExprPos()
				e.Args[0] = &syntax.CallExpr{Pos: pos, Fn: &syntax.MemberExpr{Pos: pos, X: e.Args[0], Name: "valueOf"}}
				t = c.expr(e.Args[0], nil)
			}
		}
		if t.Kind != KString && t.Kind != KNumber && t.Kind != KBool && t.Kind != KInvalid {
			c.errorf(e.Pos, "GODE_TYPE_002", "Number() needs a string, number or boolean, got %s", t)
		}
		return Number
	case "Boolean":
		c.truthyType(e.Pos, one())
		return Bool
	case "parseFloat":
		c.want(e, one(), String)
		return Number
	case "isNaN", "isFinite":
		c.want(e, one(), Number)
		return Bool
	case "encodeURIComponent", "encodeURI", "decodeURIComponent", "decodeURI":
		if len(e.Args) != 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "%s takes one string", name)
			c.args(e.Args)
			return String
		}
		c.want(e.Args[0], c.expr(e.Args[0], String), String)
		if strings.HasPrefix(name, "decode") {
			c.noteCall(e.Pos, URIDecode)
		}
		return String
	case "parseInt":
		if len(e.Args) < 1 || len(e.Args) > 2 {
			c.errorf(e.Pos, "GODE_TYPE_002", "parseInt takes a string and an optional radix")
			c.args(e.Args)
			return Number
		}
		c.want(e.Args[0], c.expr(e.Args[0], String), String)
		if len(e.Args) == 2 {
			c.want(e.Args[1], c.expr(e.Args[1], Number), Number)
		}
		return Number
	}
	return Invalid
}

func (c *Checker) namespaceCall(e *syntax.CallExpr, ns, method string) *Type {
	key := ns + "." + method
	c.Info.Calls[e] = &CallInfo{Kind: CallBuiltin, Builtin: key}
	numbers := func(min, max int) *Type {
		if len(e.Args) < min || (max >= 0 && len(e.Args) > max) {
			c.errorf(e.Pos, "GODE_TYPE_002", "%s got %d argument(s)", key, len(e.Args))
		}
		for _, a := range e.Args {
			if isSpread(a) && (key == "Math.min" || key == "Math.max" || key == "Math.hypot") {
				c.elemOf(a, Number)
				continue
			}
			c.want(a, c.expr(a, Number), Number)
		}
		return Number
	}
	switch key {
	case "Symbol.for", "Symbol.keyFor":
		// The symbol the registry keeps for a key, and the key of one.
		want, got := String, SymbolT
		if key == "Symbol.keyFor" {
			want, got = SymbolT, UndefOf(String)
		}
		if len(e.Args) != 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "%s takes one argument", key)
			c.args(e.Args)
			return got
		}
		c.want(e.Args[0], c.expr(e.Args[0], want), want)
		return got
	case "Math.floor", "Math.ceil", "Math.round", "Math.trunc", "Math.abs", "Math.sqrt", "Math.sign", "Math.log", "Math.exp":
		return numbers(1, 1)
	case "Math.min", "Math.max", "Math.hypot":
		return numbers(0, -1)
	case "Math.atan2":
		return numbers(2, 2)
	case "Number.isInteger", "Number.isNaN", "Number.isFinite", "Number.isSafeInteger":
		if len(e.Args) == 1 {
			mark := len(c.diags)
			t := c.expr(e.Args[0], nil)
			if t.Kind == KUnknown || t.Kind == KNullable && t.Elem.Kind == KNumber {
				// Number.isFinite(candidate.latitude) of an unknown: false
				// of what is not a number.
				return Bool
			}
			c.diags = c.diags[:mark]
		}
		numbers(1, 1)
		return Bool
	case "Number.parseFloat", "Number.parseInt":
		c.Info.Calls[e].Builtin = strings.TrimPrefix(key, "Number.")
		return c.globalCall(e, strings.TrimPrefix(key, "Number."))
	case "Array.isArray":
		if len(e.Args) != 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "Array.isArray takes one value")
		}
		c.args(e.Args)
		return Bool
	case "Array.from":
		return c.arrayFrom(e)
	case "Object.defineProperty":
		return c.defineProperty(e)
	case "Reflect.construct":
		return c.reflectConstruct(e)
	case "Reflect.apply":
		// Reflect.apply(fn, undefined, [props]) of a function held as
		// unknown: called with the arguments, each read as its
		// parameter's type; what it gives is unknown, and it may throw.
		if len(e.Args) != 3 {
			c.errorf(e.Pos, "GODE_TYPE_002", "Reflect.apply takes the function, this and the arguments")
			c.args(e.Args)
			return Invalid
		}
		if ft := c.expr(e.Args[0], nil); ft.Kind != KUnknown && ft.Kind != KFunc && ft.Kind != KInvalid {
			c.errorf(e.Args[0].ExprPos(), "GODE_TYPE_002", "Reflect.apply calls a function, not %s", ft)
		}
		c.expr(e.Args[1], nil)
		lit, ok := e.Args[2].(*syntax.ArrayLit)
		if !ok || slices.ContainsFunc(lit.Elems, isSpread) {
			c.errorf(e.Args[2].ExprPos(), "GODE_SUBSET_001", "Reflect.apply takes its arguments as an array literal, as [props]")
			c.expr(e.Args[2], nil)
			return Invalid
		}
		for _, el := range lit.Elems {
			c.expr(el, nil)
		}
		c.markThrow(e.Pos)
		return Unknown
	case "Object.is":
		// Object.is(a, b): a === b, but NaN is NaN and -0 is not 0.
		if len(e.Args) != 2 {
			c.errorf(e.Pos, "GODE_TYPE_002", "Object.is takes two values")
			c.args(e.Args)
			return Invalid
		}
		c.expr(e.Args[0], nil)
		c.expr(e.Args[1], nil)
		return Bool
	case "Object.getPrototypeOf":
		// What tells values apart by kind: Object.prototype of a plain
		// object, and one of each class, of arrays, of dates, of errors.
		if len(e.Args) != 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "Object.getPrototypeOf takes one value")
			c.args(e.Args)
			return Invalid
		}
		c.expr(e.Args[0], nil)
		return Unknown
	case "Object.hasOwn":
		// Object.hasOwn(record, key): whether it has the key.
		if len(e.Args) != 2 {
			c.errorf(e.Pos, "GODE_TYPE_002", "Object.hasOwn takes an object and a key")
			c.args(e.Args)
			return Invalid
		}
		c.expr(e.Args[0], nil)
		c.want(e.Args[1], c.expr(e.Args[1], String), String)
		return Bool
	case "Object.freeze":
		// The object, as it is: gode does not stop later changes.
		if len(e.Args) != 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "Object.freeze takes one object")
			c.args(e.Args)
			return Invalid
		}
		return c.expr(e.Args[0], c.callExpected)
	case "Object.groupBy", "Map.groupBy":
		if len(e.Args) != 2 {
			c.errorf(e.Pos, "GODE_TYPE_002", "%s takes the items and a function", key)
			c.args(e.Args)
			return Invalid
		}
		xs := c.expr(e.Args[0], nil)
		if xs.Kind != KArray {
			if xs.Kind != KInvalid {
				c.errorf(e.Args[0].ExprPos(), "GODE_SUBSET_001", "%s needs an array, got %s", key, xs)
			}
			c.expr(e.Args[1], nil)
			return Invalid
		}
		arrow, ok := e.Args[1].(*syntax.ArrowFunc)
		if !ok {
			c.errorf(e.Args[1].ExprPos(), "GODE_SUBSET_001", "%s needs an inline arrow function", key)
			c.expr(e.Args[1], nil)
			return Invalid
		}
		ft := c.inlineArrow(arrow, &Type{Kind: KFunc, Func: &Func{Params: []*Type{xs.Elem, Number}}})
		c.Info.Types[arrow] = ft
		k := ft.Func.Result
		if key == "Object.groupBy" {
			if k.Kind != KString && k.Kind != KNumber && k.Kind != KInvalid {
				c.errorf(arrow.Pos, "GODE_TYPE_002", "the function of Object.groupBy must return a string or a number, not %s", k)
			}
			return RecordOf(ArrayOf(xs.Elem))
		}
		if k.Kind != KString && k.Kind != KNumber && k.Kind != KBool && k.Kind != KInvalid {
			c.errorf(arrow.Pos, "GODE_SUBSET_001", "the keys of Map.groupBy must be strings, numbers or booleans, not %s", k)
		}
		return MapOf(k, ArrayOf(xs.Elem))
	case "Object.fromEntries":
		if len(e.Args) != 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "Object.fromEntries takes the entries")
			c.args(e.Args)
			return Invalid
		}
		t := c.expr(e.Args[0], ArrayOf(pairHint))
		if ci := ClassOf(t); ci != nil && t.Kind != KMap {
			if fi := ci.Method("entries"); fi != nil && len(fi.Type.Params) == 0 && !fi.Type.Async {
				// Object.fromEntries(headers), of a class that iterates its
				// entries: those entries() gives.
				e.Args[0] = &syntax.CallExpr{Pos: e.Args[0].ExprPos(), Fn: &syntax.MemberExpr{Pos: e.Args[0].ExprPos(), X: e.Args[0], Name: "entries"}}
				t = c.expr(e.Args[0], nil)
			}
		}
		var key, val *Type
		switch {
		case t.Kind == KMap:
			key, val = t.Key, t.Elem
		case (t.Kind == KArray || t.Kind == KIter) && t.Elem.Kind == KTuple && len(t.Elem.Members) == 2:
			key, val = t.Elem.Members[0], t.Elem.Members[1]
		case t.Kind == KArray && t.Elem.Kind == KArray && (t.Elem.Elem.Kind == KString || t.Elem.Elem.Kind == KNumber):
			// [[k, v], ...] typed string[][], as TypeScript types
			// xs.map(([k, v]) => [v, k]).
			key, val = t.Elem.Elem, t.Elem.Elem
		}
		if key == nil || key.Kind != KString && key.Kind != KNumber {
			if t.Kind != KInvalid {
				c.errorf(e.Args[0].ExprPos(), "GODE_SUBSET_001", "Object.fromEntries needs a Map or [key, value] pairs with string or number keys, got %s", t)
			}
			return Invalid
		}
		return RecordOf(val)
	case "Object.entries":
		if len(e.Args) != 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "Object.entries takes one object")
			c.args(e.Args)
			return Invalid
		}
		t := c.expr(e.Args[0], nil)
		if v := fieldsType(t); v != nil {
			return ArrayOf(TupleOf(String, v))
		}
		if t.Kind == KUnknown && len(t.Members) == 0 {
			// Of an unknown value typeof told is an object: the
			// properties it has, of unknown values.
			return ArrayOf(TupleOf(String, Unknown))
		}
		if t.Kind != KRecord {
			if t.Kind != KInvalid {
				c.errorf(e.Pos, "GODE_SUBSET_001", "Object.entries is only supported on Record<string, T> and on objects whose properties have one type")
			}
			return Invalid
		}
		return ArrayOf(TupleOf(String, t.Elem))
	case "Math.pow":
		return numbers(2, 2)
	case "Math.random":
		return numbers(0, 0)
	case "Date.now", "performance.now":
		return numbers(0, 0)
	case "Date.UTC":
		return numbers(1, 7)
	case "Date.parse":
		if len(e.Args) != 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "Date.parse takes one string")
			c.args(e.Args)
			return Number
		}
		c.want(e.Args[0], c.expr(e.Args[0], String), String)
		return Number
	case "JSON.stringify":
		if len(e.Args) < 1 || len(e.Args) > 3 {
			c.errorf(e.Pos, "GODE_TYPE_002", "JSON.stringify takes a value, null and the indentation")
			c.args(e.Args)
			return String
		}
		if len(e.Args) > 1 {
			// JSON.stringify(v, null, space): no replacer, the
			// indentation a number of spaces or a string.
			if r := c.expr(e.Args[1], nil); r.Kind != KNull && r.Kind != KInvalid {
				c.errorf(e.Args[1].ExprPos(), "GODE_SUBSET_001", "a replacer of JSON.stringify is not supported; pass null")
			}
			if len(e.Args) > 2 {
				if s := c.expr(e.Args[2], nil); s.Kind != KNumber && s.Kind != KString && s.Kind != KInvalid {
					c.errorf(e.Args[2].ExprPos(), "GODE_TYPE_002", "the indentation of JSON.stringify must be a number or a string, got %s", s)
				}
			}
		}
		t := c.expr(e.Args[0], nil)
		if t.Kind == KFunc || t.Kind == KVoid || t.Kind == KLib {
			c.errorf(e.Pos, "GODE_TYPE_002", "JSON.stringify of a %s is not supported", t)
		}
		c.noteJSONers(e.Pos, t, map[*Type]bool{})
		return String
	case "console.log", "console.info", "console.warn", "console.error":
		for _, a := range e.Args {
			t := c.expr(a, nil)
			if t.Kind == KVoid || t.Kind == KFunc {
				c.errorf(a.ExprPos(), "GODE_TYPE_002", "cannot log a %s", t)
			}
		}
		return Void
	case "String.fromCharCode", "String.fromCodePoint":
		for _, a := range e.Args {
			if isSpread(a) {
				c.elemOf(a, Number)
				continue
			}
			c.want(a, c.expr(a, Number), Number)
		}
		return String
	case "Object.keys", "Object.values":
		if len(e.Args) != 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "%s takes one object", key)
			c.args(e.Args)
			return Invalid
		}
		t := c.expr(e.Args[0], nil)
		if method == "keys" && t.Kind == KStruct && !t.Struct.External {
			// The properties of an object: those it has, in order.
			return ArrayOf(String)
		}
		if v := fieldsType(t); method == "values" && v != nil {
			return ArrayOf(v)
		}
		if t.Kind == KUnknown && len(t.Members) == 0 {
			// Of an unknown value typeof told is an object.
			if method == "keys" {
				return ArrayOf(String)
			}
			return ArrayOf(Unknown)
		}
		if t.Kind != KRecord {
			if t.Kind != KInvalid {
				c.errorf(e.Pos, "GODE_SUBSET_001", "%s is only supported on Record<string, T>, and Object.keys on objects", key)
			}
			return Invalid
		}
		if method == "keys" {
			return ArrayOf(String)
		}
		return ArrayOf(t.Elem)
	case "Promise.resolve":
		// A settled promise is its value: Promise.resolve() of nothing,
		// Promise.resolve(p) of a promise what p resolves to.
		c.promiseCalls[e] = true
		switch len(e.Args) {
		case 0:
			return Void
		case 1:
			if call, ok := e.Args[0].(*syntax.CallExpr); ok {
				c.promiseOK[call] = true
			}
			// Promise.resolve<Row[]>([]), or Promise.resolve([]) where a
			// Row[] is expected: the value read as that type.
			var want *Type
			if len(e.TypeArgs) == 1 {
				want = c.resolveType(e.TypeArgs[0])
			} else if x := c.resultExpected[e]; x != nil && x.Kind != KUnknown && x.Kind != KInvalid && !IsPromiseValue(x) && isEmptyArray(e.Args[0]) {
				want = x
			}
			t := c.expr(e.Args[0], want)
			if IsResultAsync(t) {
				// A ResultAsync is a promise of its Result.
				return ResultOf(ResultValue(t), ResultError(t))
			}
			if want != nil && want.Kind != KInvalid && len(e.TypeArgs) == 1 {
				c.want(e.Args[0], t, want)
				return want
			}
			return t
		}
		c.errorf(e.Pos, "GODE_TYPE_002", "Promise.resolve takes one argument")
		c.args(e.Args)
		return Invalid
	case "Promise.reject":
		// A promise that rejects is an error raised where it is made: gode
		// runs async code in order, and nothing reads the promise first.
		c.promiseCalls[e] = true
		if len(e.Args) != 1 {
			c.errorf(e.Pos, "GODE_TYPE_002", "Promise.reject takes one error")
			c.args(e.Args)
			return Never
		}
		t := c.expr(e.Args[0], nil)
		if ci := classOf(t); ci != nil && ci.IsError() {
			t = ErrorT
		}
		if t.Kind != KError && t.Kind != KInvalid {
			c.errorf(e.Pos, "GODE_TYPE_002", "only Error values can be rejected with, as in Promise.reject(new Error(\"message\"))")
		}
		c.markThrow(e.Pos)
		return Never
	case "Promise.all":
		c.errorf(e.Pos, "GODE_SUBSET_001", "Promise.all is only supported as const [a, b] = await Promise.all([...])")
		c.args(e.Args)
		return Invalid
	}
	if _, ok := mathFuncs[method]; ok && ns == "Math" {
		return numbers(1, 1)
	}
	c.errorf(e.Pos, "GODE_SUBSET_001", "%s() is not supported", key)
	c.args(e.Args)
	return Invalid
}

// guardedElem returns the type a type guard callback, as in
// xs.filter(isString) or xs.filter((x): x is Pet => x !== null), narrows
// the elements to, or nil: unknown to a primitive, which Go asserts, or a
// nullable to its type.
func (c *Checker) guardedElem(e *syntax.CallExpr, elem *Type) *Type {
	if len(e.Args) == 0 {
		return nil
	}
	ft := c.Info.Types[e.Args[0]]
	if ft != nil && ft.Kind == KFunc && ft.Func.Guard == nil && elem.Kind == KUnknown {
		// (x) => typeof x === "string": a type predicate, as TypeScript
		// infers one.
		if t := typeofPredicate(e.Args[0]); t != nil {
			ft.Func.Guard = &Guard{Param: 0, Type: t}
		}
	}
	if ft == nil || ft.Kind != KFunc || ft.Func.Guard == nil || ft.Func.Guard.Param != 0 {
		return nil
	}
	gt := ft.Func.Guard.Type
	switch {
	case elem.Kind == KUnknown && (gt.Kind == KString || gt.Kind == KNumber || gt.Kind == KBool):
		return gt
	case elem.Kind == KUnknown && len(elem.Members) == 0 && AsFromUnknown(gt) && gt.Kind != KCtor:
		// xs.filter(isDisconnectable), of unknown[]: each read as the
		// guard's type, a Record, an array or an object type.
		return gt
	case elem.Kind == KNullable && gt.Kind != KNull && gt.Kind != KNullable && Assignable(gt, elem.Elem):
		return elem.Elem
	}
	return nil
}

// typeofPredicate is the primitive an arrow (x) => typeof x === "string"
// keeps, nil for other functions.
func typeofPredicate(e syntax.Expr) *Type {
	arrow, ok := e.(*syntax.ArrowFunc)
	if !ok || len(arrow.Params) != 1 || arrow.Expr == nil {
		return nil
	}
	b, ok := arrow.Expr.(*syntax.BinaryExpr)
	if !ok || b.Op != "===" {
		return nil
	}
	u, ok := b.X.(*syntax.UnaryExpr)
	lit, isLit := b.Y.(*syntax.StringLit)
	if !ok || !isLit || u.Op != "typeof" {
		return nil
	}
	if id, ok := u.X.(*syntax.Ident); !ok || id.Name != arrow.Params[0].Name {
		return nil
	}
	switch lit.Value {
	case "string":
		return String
	case "number":
		return Number
	case "boolean":
		return Bool
	}
	return nil
}

// arrayFrom checks Array.from(array), Array.from(text) and
// Array.from({ length: n }, (_, i) => ...).
func (c *Checker) arrayFrom(e *syntax.CallExpr) *Type {
	if obj, ok := e.Args[0].(*syntax.ObjectLit); len(e.Args) == 2 && !(ok && len(obj.Props) == 1 && obj.Props[0].Key == "length") {
		// Array.from(xs, f): Array.from(xs).map(f), which also passes f
		// the element and its index.
		inner := &syntax.CallExpr{Pos: e.Pos, Fn: e.Fn, Args: e.Args[:1]}
		e.Fn = &syntax.MemberExpr{Pos: e.Pos, X: inner, Name: "map"}
		e.Args = e.Args[1:]
		delete(c.Info.Calls, e)
		return c.call(e, false)
	}
	if len(e.Args) == 2 {
		obj, ok := e.Args[0].(*syntax.ObjectLit)
		arrow, ok2 := e.Args[1].(*syntax.ArrowFunc)
		if !ok || !ok2 || len(obj.Props) != 1 || obj.Props[0].Key != "length" {
			c.errorf(e.Pos, "GODE_SUBSET_001", "Array.from with a function is supported as Array.from({ length: n }, (_, i) => ...)")
			c.args(e.Args)
			return Invalid
		}
		c.want(obj.Props[0].Value, c.expr(obj.Props[0].Value, Number), Number)
		t := c.inlineArrow(arrow, &Type{Kind: KFunc, Func: &Func{Params: []*Type{Null, Number}, Result: nil}})
		c.Info.Types[arrow] = t
		if t.Func.Result.Kind == KVoid {
			c.errorf(e.Pos, "GODE_TYPE_002", "the function of Array.from must return a value")
			return Invalid
		}
		return ArrayOf(t.Func.Result)
	}
	if len(e.Args) != 1 {
		c.errorf(e.Pos, "GODE_TYPE_002", "Array.from takes an array or a string")
		c.args(e.Args)
		return Invalid
	}
	t := c.expr(e.Args[0], nil)
	e.Args[0], t = c.iterable(e.Args[0], t)
	switch t.Kind {
	case KArray:
		return t
	case KSet, KIter:
		return ArrayOf(t.Elem)
	case KMap:
		return ArrayOf(TupleOf(t.Key, t.Elem))
	case KString:
		return ArrayOf(String)
	case KInvalid:
		return Invalid
	default:
		c.errorf(e.Pos, "GODE_SUBSET_001", "Array.from of a %s is not supported", t)
		return Invalid
	}
}

// numberCall checks toFixed and toString on a number.
func (c *Checker) numberCall(e *syntax.CallExpr, method string) *Type {
	switch method {
	case "toFixed", "toString", "toPrecision", "toExponential":
		c.Info.Calls[e] = &CallInfo{Kind: CallBuiltin, Builtin: "number." + method, Recv: Number}
		return c.fixedArgs(e, method, methodSig{[]*Type{Number}, 0, String})
	case "unref", "ref", "refresh", "hasRef":
		// Of a timer's id, a NodeJS.Timeout: TypeScript has them of no
		// other number. unref lets the program end before the timer
		// fires, as Node's; ref undoes it; refresh starts it again.
		c.Info.Calls[e] = &CallInfo{Kind: CallBuiltin, Builtin: "number." + method, Recv: Number}
		if method == "hasRef" {
			return c.fixedArgs(e, method, methodSig{nil, 0, Bool})
		}
		return c.fixedArgs(e, method, methodSig{nil, 0, Number})
	case "toLocaleString":
		c.Info.Calls[e] = &CallInfo{Kind: CallBuiltin, Builtin: "number." + method, Recv: Number}
		if len(e.Args) > 2 {
			c.errorf(e.Pos, "GODE_TYPE_002", "toLocaleString takes locales and options")
		}
		c.numberFormatArgs(e.Args)
		return String
	}
	c.errorf(e.Fn.ExprPos(), "GODE_SUBSET_001", "number method %s() is not supported", method)
	c.args(e.Args)
	return Invalid
}

// localeCompare checks a.localeCompare(b, locales?, options?): the
// locales are taken and not used, the options are numeric and
// sensitivity, written in an object literal.
func (c *Checker) localeCompare(e *syntax.CallExpr) *Type {
	c.Info.Calls[e] = &CallInfo{Kind: CallBuiltin, Builtin: "string.localeCompare", Recv: String}
	if len(e.Args) < 1 || len(e.Args) > 3 {
		c.errorf(e.Pos, "GODE_TYPE_002", "localeCompare expects 1 to 3 argument(s), got %d", len(e.Args))
		c.args(e.Args)
		return Number
	}
	c.want(e.Args[0], c.expr(e.Args[0], String), String)
	if len(e.Args) > 1 {
		if t := c.expr(e.Args[1], nil); t.Kind != KString && t.Kind != KNull && !(t.Kind == KArray && t.Elem.Kind == KString) {
			c.errorf(e.Args[1].ExprPos(), "GODE_TYPE_002", "locales must be a string, an array of strings or undefined, got %s", t)
		}
	}
	if len(e.Args) > 2 {
		lit, ok := e.Args[2].(*syntax.ObjectLit)
		if !ok {
			c.errorf(e.Args[2].ExprPos(), "GODE_SUBSET_001", "localeCompare options must be an object literal")
			return Number
		}
		for _, p := range lit.Props {
			switch p.Key {
			case "numeric":
				c.want(p.Value, c.expr(p.Value, Bool), Bool)
			case "sensitivity":
				c.want(p.Value, c.expr(p.Value, String), String)
			default:
				c.errorf(p.Pos, "GODE_SUBSET_001", "localeCompare option %s is not supported; numeric and sensitivity are", p.Key)
			}
		}
	}
	return Number
}

// URIDecode stands for decodeURIComponent and decodeURI, which throw a
// URIError on a malformed escape.
var URIDecode = &FuncInfo{Name: "decodeURIComponent", GoName: "decodeURIComponent", Type: &Func{Result: String, Throws: true}}

// numberFormatOptions are the options of toLocaleString and
// Intl.NumberFormat supported, with their types.
var numberFormatOptions = map[string]*Type{
	"style": String, "currency": String, "useGrouping": Bool,
	"minimumFractionDigits": Number, "maximumFractionDigits": Number, "minimumIntegerDigits": Number,
	"minimumSignificantDigits": Number, "maximumSignificantDigits": Number,
}

// numberFormatArgs checks (locales?, options?) of a number's
// toLocaleString or of new Intl.NumberFormat: locales a string, an array
// of strings or undefined; options an object literal.
func (c *Checker) numberFormatArgs(args []syntax.Expr) {
	if len(args) > 0 {
		if t := c.expr(args[0], nil); t.Kind != KString && t.Kind != KNull && !(t.Kind == KArray && t.Elem.Kind == KString) && t.Kind != KInvalid {
			c.errorf(args[0].ExprPos(), "GODE_TYPE_002", "locales must be a string, an array of strings or undefined, got %s", t)
		}
	}
	if len(args) > 1 {
		lit, ok := args[1].(*syntax.ObjectLit)
		if !ok {
			c.errorf(args[1].ExprPos(), "GODE_SUBSET_001", "number format options must be an object literal")
			c.expr(args[1], nil)
			return
		}
		for _, p := range lit.Props {
			want := numberFormatOptions[p.Key]
			if want == nil || p.Spread {
				c.errorf(p.Pos, "GODE_SUBSET_001", "number format option %s is not supported", p.Key)
				continue
			}
			t := c.expr(p.Value, want)
			if t.Kind == KNullable && t.Undef && Identical(t.Elem, want) {
				// maximumFractionDigits: opts?.digits: left out when
				// undefined, as Intl reads it.
				continue
			}
			c.want(p.Value, t, want)
			if s, ok := p.Value.(*syntax.StringLit); ok && p.Key == "style" && s.Value != "decimal" && s.Value != "percent" && s.Value != "currency" {
				c.errorf(p.Value.ExprPos(), "GODE_SUBSET_001", "number format style %q is not supported", s.Value)
			}
		}
	}
}

// wrapCallback makes a function value given to a built-in method, as
// xs.map(fmt.format) or xs.map(f) of a variable f, the arrow calling it
// with as many of the method's arguments as it takes (at most most).
// withArray are the methods of an array whose callback may take the
// array as a third parameter, as dedup's xs.filter((x, i, all) => ...).
var withArray = map[string]bool{
	"map": true, "flatMap": true, "filter": true, "find": true, "findLast": true, "findIndex": true,
	"findLastIndex": true, "some": true, "every": true, "forEach": true,
}

func (c *Checker) wrapCallback(e *syntax.CallExpr, i, most int) {
	switch x := e.Args[i].(type) {
	case *syntax.Ident:
		if sym := c.scope.lookup(x.Name); (x.Name == "Boolean" || x.Name == "Number" || x.Name == "String") && (sym == nil || sym.Kind == SymNamespace || sym.Kind == SymGlobalFunc) {
			// xs.filter(Boolean), xs.map(Number): the conversion of each
			// element.
			arg := &syntax.Ident{Pos: x.Pos, Name: "gode_arg0"}
			e.Args[i] = &syntax.ArrowFunc{Pos: x.Pos, Params: []*syntax.Param{{Pos: x.Pos, Name: arg.Name}},
				Expr: &syntax.CallExpr{Pos: x.Pos, Fn: &syntax.Ident{Pos: x.Pos, Name: x.Name}, Args: []syntax.Expr{arg}}}
			return
		}
		if sym := c.scope.lookup(x.Name); sym == nil || sym.Kind == SymFunc {
			return
		}
	case *syntax.MemberExpr:
		if PathKey(x) == "" {
			return
		}
	case *syntax.CallExpr:
		// xs.sort(byKeys(...)): the function the call returns, made once.
		t := c.expr(x, nil)
		if t.Kind != KFunc || t.Func.Async {
			return
		}
		c.hoists++
		sym := &Symbol{Name: fmt.Sprintf("gode_cb%d", c.hoists), GoName: fmt.Sprintf("godeCb%d", c.hoists), Kind: SymLocal, Type: t, Const: true}
		c.scope.syms[sym.Name] = sym
		ref := &syntax.Ident{Pos: x.Pos, Name: sym.Name}
		n := min(len(t.Func.Params), most)
		arrow := &syntax.ArrowFunc{Pos: x.Pos}
		call := &syntax.CallExpr{Pos: x.Pos, Fn: ref}
		for k := 0; k < n; k++ {
			name := fmt.Sprintf("gode_arg%d", k)
			arrow.Params = append(arrow.Params, &syntax.Param{Pos: x.Pos, Name: name})
			call.Args = append(call.Args, &syntax.Ident{Pos: x.Pos, Name: name})
		}
		arrow.Expr = call
		c.Info.Hoists[arrow] = &Hoist{Sym: sym, Value: x}
		e.Args[i] = arrow
		return
	default:
		return
	}
	mark := len(c.diags)
	t := c.expr(e.Args[i], nil)
	c.diags = c.diags[:mark]
	if t.Kind != KFunc || t.Func.Async {
		return
	}
	n := min(len(t.Func.Params), most)
	pos := e.Args[i].ExprPos()
	arrow := &syntax.ArrowFunc{Pos: pos}
	call := &syntax.CallExpr{Pos: pos, Fn: e.Args[i]}
	for k := 0; k < n; k++ {
		name := fmt.Sprintf("gode_arg%d", k)
		arrow.Params = append(arrow.Params, &syntax.Param{Pos: pos, Name: name})
		call.Args = append(call.Args, &syntax.Ident{Pos: pos, Name: name})
	}
	arrow.Expr = call
	e.Args[i] = arrow
}

// isContextual reports whether a callback's result is typed by what is
// expected of it: an object type, which a literal would not name.
func isContextual(t *Type) bool {
	t = NonNull(t)
	return t.Kind == KStruct && t.Struct.Name != "" || t.Kind == KOneOf
}

// fieldsType is the type of every property of an object, as { min:
// number; max: number }, for Object.values and Object.entries; nil when
// they differ or t is not such an object.
func fieldsType(t *Type) *Type {
	if t.Kind != KStruct || t.Struct.External {
		return nil
	}
	var v *Type
	for _, f := range t.Struct.Fields {
		if f.Private {
			continue
		}
		ft := NonNull(f.Type)
		if f.Optional && f.Type.Kind != KNullable {
			ft = f.Type
		}
		if v == nil {
			v = ft
		} else if !Identical(v, ft) {
			return nil
		}
	}
	return v
}

// cloneable reports whether structuredClone can copy a value of type t:
// data without functions or class instances.
func cloneable(t *Type, seen map[*Struct]bool) bool {
	switch t.Kind {
	case KNumber, KString, KBool, KNull, KDate, KInvalid:
		return true
	case KArray, KRecord, KNullable, KSet:
		return cloneable(t.Elem, seen)
	case KMap:
		return cloneable(t.Key, seen) && cloneable(t.Elem, seen)
	case KTuple, KUnknown, KOneOf:
		// unknown, as the values of a Record<string, unknown> read from
		// JSON: copied as they are.
		for _, m := range t.Members {
			if !cloneable(m, seen) {
				return false
			}
		}
		return true
	case KStruct:
		if t.Struct.Class != nil || t.Struct.External {
			return false
		}
		if seen[t.Struct] {
			return true
		}
		seen[t.Struct] = true
		for _, f := range t.Struct.Fields {
			if !cloneable(f.Type, seen) {
				return false
			}
		}
		return true
	}
	return false
}

// globalSymbol reports whether Symbol is JavaScript's, not a name of the
// program's.
func (c *Checker) globalSymbol() bool {
	sym := c.scope.lookup("Symbol")
	return sym == nil || sym.Kind == SymGlobalFunc
}
