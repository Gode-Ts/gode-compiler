package check

import (
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/jsregex"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// RxInfo is what the compiler knows of a RegExp value made from a literal:
// its groups and whether it is global. Values of the type RegExp written
// out have none.
type RxInfo struct {
	Groups int      // capturing groups
	Names  []string // the name of each group, "" when unnamed; [0] is the match
	Named  bool
	Global bool
}

// RegExpT is a RegExp of unknown pattern.
var RegExpT = &Type{Kind: KRegExp}

// SymbolT is a symbol.
var SymbolT = &Type{Kind: KSymbol}

// BigIntT is the type bigint.
var BigIntT = &Type{Kind: KBigInt}

// MatchArray is RegExpExecArray: the strings of a match, with index,
// input and groups.
var MatchArray = &Type{Kind: KArray, Elem: String, Match: true}

// SplitArray is the result of split with a RegExp, whose strings from
// groups that did not take part are undefined.
var SplitArray = &Type{Kind: KArray, Elem: String, Match: true}

// MatchGroups is the groups of a match, whose groups that did not take
// part are undefined.
var MatchGroups = &Type{Kind: KRecord, Elem: String, Match: true}

// RegExpThrows stands for the RegExp operations that throw: new RegExp of
// a pattern that is not valid, and matchAll and replaceAll of a RegExp
// that is not global.
var RegExpThrows = &FuncInfo{Name: "RegExp", GoName: "RegExp", Type: &Func{Result: Unknown, Throws: true}}

// regexType checks a pattern and its flags, known when the program is
// compiled, and returns the type of a RegExp of them.
func (c *Checker) regexType(pos syntax.Pos, pattern, flags string) *Type {
	groups, names, err := jsregex.Compile(pattern, flags)
	if err != nil {
		c.errorf(pos, "GODE_SUBSET_001", "regular expression /%s/%s: %v", pattern, flags, err)
		return RegExpT
	}
	rx := &RxInfo{Groups: groups, Names: names}
	for _, f := range flags {
		rx.Global = rx.Global || f == 'g'
	}
	for _, n := range rx.Names {
		rx.Named = rx.Named || n != ""
	}
	return &Type{Kind: KRegExp, Rx: rx}
}

// StaticRegExp returns the pattern and flags of new RegExp(pattern,
// flags) when both are string literals.
func StaticRegExp(e *syntax.NewExpr) (pattern, flags string, ok bool) {
	if len(e.Args) == 0 || len(e.Args) > 2 {
		return "", "", false
	}
	p, ok := e.Args[0].(*syntax.StringLit)
	if !ok {
		return "", "", false
	}
	if len(e.Args) == 2 {
		f, ok := e.Args[1].(*syntax.StringLit)
		if !ok {
			return "", "", false
		}
		flags = f.Value
	}
	return p.Value, flags, true
}

// newRegExp checks new RegExp(pattern, flags?).
func (c *Checker) newRegExp(e *syntax.NewExpr) *Type {
	if len(e.Args) == 0 || len(e.Args) > 2 {
		c.errorf(e.Pos, "GODE_TYPE_002", "new RegExp takes a pattern and flags")
		c.args(e.Args)
		return RegExpT
	}
	for _, a := range e.Args {
		c.want(a, c.expr(a, String), String)
	}
	if p, f, ok := StaticRegExp(e); ok {
		// One that is not valid throws its SyntaxError when it runs.
		_, _, err := jsregex.Compile(p, f)
		if err == nil || strings.Contains(err.Error(), "not supported") {
			return c.regexType(e.Pos, p, f)
		}
	}
	c.noteCall(e.Pos, RegExpThrows)
	return RegExpT
}

var regexpProps = map[string]*Type{
	"source": String, "flags": String,
	"global": Bool, "ignoreCase": Bool, "multiline": Bool, "dotAll": Bool,
	"unicode": Bool, "unicodeSets": Bool, "sticky": Bool, "hasIndices": Bool,
}

// LastIndex is the lastIndex of a RegExp, which a program can set.
var LastIndex = &Field{Name: "lastIndex", GoName: "LastIndex", Type: Number}

func (c *Checker) regexpMember(e *syntax.MemberExpr) *Type {
	if e.Name == "lastIndex" {
		c.Info.Members[e] = &MemberInfo{Field: LastIndex}
		return Number
	}
	if t := regexpProps[e.Name]; t != nil {
		c.Info.Members[e] = &MemberInfo{Builtin: "regexp." + e.Name}
		return t
	}
	c.notCalled(e, e.Name == "test" || e.Name == "exec" || e.Name == "toString")
	return Invalid
}

// matchMember checks index, input and groups of a match array.
func (c *Checker) matchMember(e *syntax.MemberExpr) (*Type, bool) {
	switch e.Name {
	case "index":
		c.Info.Members[e] = &MemberInfo{Builtin: "match.index"}
		return Number, true
	case "input":
		c.Info.Members[e] = &MemberInfo{Builtin: "match.input"}
		return String, true
	case "groups":
		c.Info.Members[e] = &MemberInfo{Builtin: "match.groups"}
		return UndefOf(MatchGroups), true
	}
	return nil, false
}

func (c *Checker) regexpCall(e *syntax.CallExpr, recv *Type, method string) *Type {
	c.Info.Calls[e] = &CallInfo{Kind: CallBuiltin, Builtin: "regexp." + method, Recv: recv}
	switch method {
	case "test":
		return c.fixedArgs(e, method, methodSig{[]*Type{String}, 1, Bool})
	case "exec":
		c.fixedArgs(e, method, methodSig{[]*Type{String}, 1, Bool})
		return NullableOf(MatchArray)
	case "toString":
		return c.fixedArgs(e, method, methodSig{nil, 0, String})
	}
	c.errorf(e.Fn.ExprPos(), "GODE_SUBSET_001", "RegExp method %s() is not supported", method)
	c.args(e.Args)
	return Invalid
}

// stringRegexCall checks the string methods that take a RegExp: match,
// matchAll, search, and replace, replaceAll and split, which also take a
// string. ok is false for those given a string.
func (c *Checker) stringRegexCall(e *syntax.CallExpr, method string) (*Type, bool) {
	if len(e.Args) == 0 {
		return nil, false
	}
	first := c.expr(e.Args[0], nil)
	c.Info.Types[e.Args[0]] = first
	if first.Kind != KRegExp {
		switch method {
		case "match", "matchAll", "search":
			if first.Kind != KInvalid {
				c.errorf(e.Args[0].ExprPos(), "GODE_SUBSET_001", "%s takes a RegExp, got %s", method, first)
			}
			c.args(e.Args[1:])
			return Invalid, true
		case "replace", "replaceAll":
			c.want(e.Args[0], first, String)
			if len(e.Args) == 2 {
				if _, ok := e.Args[1].(*syntax.ArrowFunc); ok {
					c.Info.Calls[e] = &CallInfo{Kind: CallBuiltin, Builtin: "string." + method + "Fn", Recv: String}
					c.replaceCallback(e, method, &Type{Kind: KFunc, Func: &Func{Params: []*Type{String, Number, String}, Result: String}})
					return String, true
				}
			}
		}
		c.Info.Calls[e] = &CallInfo{Kind: CallBuiltin, Builtin: "string." + method, Recv: String}
		sig := stringMethods[method]
		if len(e.Args) > len(sig.params) || len(e.Args) < sig.required {
			c.errorf(e.Pos, "GODE_TYPE_002", "%s expects %d to %d argument(s), got %d", method, sig.required, len(sig.params), len(e.Args))
		}
		c.want(e.Args[0], first, sig.params[0])
		for i, a := range e.Args[1:] {
			if i+1 < len(sig.params) {
				c.want(a, c.expr(a, sig.params[i+1]), sig.params[i+1])
			} else {
				c.expr(a, nil)
			}
		}
		return sig.result, true
	}
	rx := first.Rx
	c.Info.Calls[e] = &CallInfo{Kind: CallBuiltin, Builtin: "rx." + method, Recv: first}
	extra := func(n int) {
		if len(e.Args) > n {
			c.errorf(e.Pos, "GODE_TYPE_002", "%s takes %d argument(s)", method, n)
			c.args(e.Args[n:])
		}
	}
	needGlobal := func() {
		switch {
		case rx == nil:
			c.noteCall(e.Pos, RegExpThrows)
		case !rx.Global:
			c.errorf(e.Args[0].ExprPos(), "GODE_TYPE_002", "%s needs a global RegExp (the g flag)", method)
		}
	}
	switch method {
	case "match":
		extra(1)
		if rx != nil && rx.Global {
			return NullableOf(ArrayOf(String)), true
		}
		return NullableOf(MatchArray), true
	case "matchAll":
		extra(1)
		needGlobal()
		return IterOf(MatchArray), true
	case "search":
		extra(1)
		return Number, true
	case "split":
		extra(2)
		if len(e.Args) == 2 {
			c.want(e.Args[1], c.expr(e.Args[1], Number), Number)
		}
		return SplitArray, true
	}
	// replace and replaceAll
	if method == "replaceAll" {
		needGlobal()
	}
	if len(e.Args) != 2 {
		c.errorf(e.Pos, "GODE_TYPE_002", "%s takes a pattern and a replacement", method)
		c.args(e.Args[1:])
		return String, true
	}
	arrow, ok := e.Args[1].(*syntax.ArrowFunc)
	if !ok {
		c.want(e.Args[1], c.expr(e.Args[1], String), String)
		return String, true
	}
	params := []*Type{String}
	switch {
	case rx == nil:
		for len(params) < max(len(arrow.Params), 1) {
			params = append(params, String)
		}
	default:
		for i := 1; i <= rx.Groups; i++ {
			if i < len(arrow.Params) && arrow.Params[i].Optional {
				// (m, name, filter?: string): undefined when the group
				// does not take part in the match.
				params = append(params, UndefOf(String))
				continue
			}
			params = append(params, String)
		}
		params = append(params, Number, String)
		if rx.Named {
			params = append(params, RecordOf(String))
		}
	}
	c.Info.Calls[e].Builtin = "rx." + method + "Fn"
	c.replaceCallback(e, method, &Type{Kind: KFunc, Func: &Func{Params: params, Result: String}})
	return String, true
}

// replaceCallback checks the function that gives replace its replacements.
func (c *Checker) replaceCallback(e *syntax.CallExpr, method string, want *Type) {
	arrow := e.Args[1].(*syntax.ArrowFunc)
	t := c.inlineArrow(arrow, want)
	c.Info.Types[arrow] = t
	if t.Kind != KFunc {
		return
	}
	if t.Func.Throws || t.Func.Async {
		c.errorf(arrow.Pos, "GODE_SUBSET_001", "the function given to %s cannot throw or be async", method)
	}
	if len(arrow.Params) > len(want.Func.Params) {
		c.errorf(arrow.Pos, "GODE_TYPE_002", "the function given to %s takes at most %d parameters", method, len(want.Func.Params))
	}
	c.want(arrow, t.Func.Result, String)
}
