package check

import "github.com/Gode-Ts/gode-compiler/internal/syntax"

// dateMethods are the methods of Date the subset supports. toString,
// toTimeString and the toLocale methods are left out: their text depends on
// the name of the time zone and on the locale.
var dateMethods = map[string]methodSig{
	"getTime":            {nil, 0, Number},
	"valueOf":            {nil, 0, Number},
	"getTimezoneOffset":  {nil, 0, Number},
	"getFullYear":        {nil, 0, Number},
	"getMonth":           {nil, 0, Number},
	"getDate":            {nil, 0, Number},
	"getDay":             {nil, 0, Number},
	"getHours":           {nil, 0, Number},
	"getMinutes":         {nil, 0, Number},
	"getSeconds":         {nil, 0, Number},
	"getMilliseconds":    {nil, 0, Number},
	"getUTCFullYear":     {nil, 0, Number},
	"getUTCMonth":        {nil, 0, Number},
	"getUTCDate":         {nil, 0, Number},
	"getUTCDay":          {nil, 0, Number},
	"getUTCHours":        {nil, 0, Number},
	"getUTCMinutes":      {nil, 0, Number},
	"getUTCSeconds":      {nil, 0, Number},
	"getUTCMilliseconds": {nil, 0, Number},
	"setTime":            {[]*Type{Number}, 1, Number},
	"setFullYear":        {[]*Type{Number, Number, Number}, 1, Number},
	"setMonth":           {[]*Type{Number, Number}, 1, Number},
	"setDate":            {[]*Type{Number}, 1, Number},
	"setHours":           {[]*Type{Number, Number, Number, Number}, 1, Number},
	"setMinutes":         {[]*Type{Number, Number, Number}, 1, Number},
	"setSeconds":         {[]*Type{Number, Number}, 1, Number},
	"setMilliseconds":    {[]*Type{Number}, 1, Number},
	"setUTCFullYear":     {[]*Type{Number, Number, Number}, 1, Number},
	"setUTCMonth":        {[]*Type{Number, Number}, 1, Number},
	"setUTCDate":         {[]*Type{Number}, 1, Number},
	"setUTCHours":        {[]*Type{Number, Number, Number, Number}, 1, Number},
	"setUTCMinutes":      {[]*Type{Number, Number, Number}, 1, Number},
	"setUTCSeconds":      {[]*Type{Number, Number}, 1, Number},
	"setUTCMilliseconds": {[]*Type{Number}, 1, Number},
	"toISOString":        {nil, 0, String},
	"toUTCString":        {nil, 0, String},
	"toDateString":       {nil, 0, String},
}

// DateISO stands for toISOString, which throws a RangeError on an invalid
// date: a function that calls it can raise an error.
var DateISO = &FuncInfo{Name: "toISOString", GoName: "toISOString", Type: &Func{Result: String, Throws: true}}

func (c *Checker) dateCall(e *syntax.CallExpr, method string) *Type {
	sig, ok := dateMethods[method]
	if !ok {
		hint := ""
		switch method {
		case "toString", "toTimeString", "toLocaleString", "toLocaleDateString", "toLocaleTimeString", "toJSON":
			hint = "; use toISOString, toUTCString or toDateString, whose text does not depend on the time zone's name or the locale"
		}
		c.errorf(e.Fn.ExprPos(), "GODE_SUBSET_001", "Date method %s() is not supported%s", method, hint)
		c.args(e.Args)
		return Invalid
	}
	c.Info.Calls[e] = &CallInfo{Kind: CallBuiltin, Builtin: "date." + method, Recv: DateT}
	if method == "toISOString" {
		c.noteCall(e.Pos, DateISO)
	}
	return c.fixedArgs(e, method, sig)
}

// newDate checks new Date(), new Date(ms), new Date(text), new Date(date)
// and new Date(year, month, ...).
func (c *Checker) newDate(e *syntax.NewExpr) *Type {
	if len(e.TypeArgs) > 0 {
		c.errorf(e.Pos, "GODE_TYPE_002", "Date takes no type arguments")
	}
	switch len(e.Args) {
	case 0:
	case 1:
		t := c.expr(e.Args[0], nil)
		switch t.Kind {
		case KNumber, KString, KDate, KInvalid:
		default:
			c.errorf(e.Args[0].ExprPos(), "GODE_TYPE_002", "new Date takes a number, a string or a Date, got %s", t)
		}
	default:
		if len(e.Args) > 7 {
			c.errorf(e.Pos, "GODE_TYPE_002", "new Date takes at most 7 numbers, got %d", len(e.Args))
		}
		for _, a := range e.Args {
			c.want(a, c.expr(a, Number), Number)
		}
	}
	return DateT
}
