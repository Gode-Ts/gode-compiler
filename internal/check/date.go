package check

import (
	"fmt"
	"strings"
	"time"

	"github.com/Gode-Ts/gode-compiler/internal/datefmt"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// dateMethods are the methods of Date the subset supports, with the
// toLocale methods in dateCall. toString and toTimeString are left out:
// their text names the time zone.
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
	if kind, ok := localeKinds[method]; ok {
		c.Info.Calls[e] = &CallInfo{Kind: CallBuiltin, Builtin: "date." + method, Recv: DateT}
		c.dateFormatArgs(e, e.Args, kind, method)
		return String
	}
	sig, ok := dateMethods[method]
	if !ok {
		hint := ""
		switch method {
		case "toString", "toTimeString", "toJSON":
			hint = "; use toISOString, toUTCString, toDateString or toLocaleString, whose text does not name the time zone"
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

var localeKinds = map[string]int{
	"toLocaleDateString": datefmt.DateString,
	"toLocaleTimeString": datefmt.TimeString,
	"toLocaleString":     datefmt.String,
}

// A DateFormat is how a call writes dates: the key of its options in the
// tables of datefmt, its time zone ("" for the local one), and the locales
// its text may take: those a literal names, or all of them when they are
// known only as the program runs.
type DateFormat struct {
	Key, TimeZone string
	Locales       []string
	// Zone is a time zone known as the program runs: timeZone of a
	// string, as { timeZone } of a variable.
	Zone syntax.Expr
	// HourCycle is the hourCycle option, h11, h12, h23 or h24, which sets
	// how the hour is counted when hour12 is not given.
	HourCycle string
}

// dateFormatArgs checks (locales?, options?) of a Date's toLocale methods
// and of new Intl.DateTimeFormat: locales a string, an array of strings or
// undefined; options an object literal of literal values, whose formats
// gode knows for its locales.
func (c *Checker) dateFormatArgs(at syntax.Expr, args []syntax.Expr, kind int, what string) {
	if len(args) > 2 {
		c.errorf(at.ExprPos(), "GODE_TYPE_002", "%s takes locales and options", what)
	}
	f := &DateFormat{}
	if len(args) > 0 {
		t := c.expr(args[0], nil)
		if t.Kind != KString && t.Kind != KNull && !(t.Kind == KArray && t.Elem.Kind == KString) && t.Kind != KInvalid {
			c.errorf(args[0].ExprPos(), "GODE_TYPE_002", "locales must be a string, an array of strings or undefined, got %s", t)
		}
		var tags []syntax.Expr
		switch x := args[0].(type) {
		case *syntax.StringLit:
			tags = []syntax.Expr{x}
		case *syntax.ArrayLit:
			tags = x.Elems
		}
		for _, tag := range tags {
			s, ok := tag.(*syntax.StringLit)
			if !ok {
				f.Locales = nil
				break
			}
			loc, ok := datefmt.Resolve(s.Value)
			if !ok {
				c.errorf(s.Pos, "GODE_SUBSET_001", "gode does not know how locale %q writes dates; it knows %s", s.Value, strings.Join(datefmt.Locales(), ", "))
				continue
			}
			f.Locales = append(f.Locales, loc)
		}
	}
	opts := map[string]string{}
	if len(args) > 1 {
		lit, ok := args[1].(*syntax.ObjectLit)
		if !ok {
			c.errorf(args[1].ExprPos(), "GODE_SUBSET_001", "date format options must be an object literal")
			c.expr(args[1], nil)
			return
		}
		for _, p := range lit.Props {
			if p.Spread {
				c.errorf(p.Pos, "GODE_SUBSET_001", "date format options are written out, not spread")
				continue
			}
			switch v := p.Value.(type) {
			case *syntax.StringLit:
				if p.Key == "timeZone" {
					if _, err := time.LoadLocation(v.Value); err != nil || v.Value == "" || v.Value == "Local" {
						c.errorf(v.Pos, "GODE_TYPE_002", "invalid time zone %q", v.Value)
					} else if v.Value != "UTC" {
						f.TimeZone = v.Value
					} else {
						f.TimeZone = "UTC"
					}
					continue
				}
				opts[p.Key] = v.Value
			case *syntax.BoolLit:
				opts[p.Key] = fmt.Sprint(v.Value)
			default:
				t := c.expr(p.Value, nil)
				if p.Key == "timeZone" && t.Kind == KString {
					// { timeZone } of a variable: loaded as the program
					// runs.
					f.Zone = p.Value
					continue
				}
				c.errorf(p.Value.ExprPos(), "GODE_SUBSET_001", "date format option %s must be written as a literal", p.Key)
			}
		}
	}
	if hc, ok := opts["hourCycle"]; ok {
		// hourCycle: "h23" is hour12: false, as the table has it, with
		// its hour counted so; hour12, if given, is what counts.
		delete(opts, "hourCycle")
		switch hc {
		case "h11", "h12", "h23", "h24":
		default:
			c.errorf(at.ExprPos(), "GODE_SUBSET_001", "%s: hourCycle %q is not supported; use h11, h12, h23 or h24", what, hc)
			return
		}
		if _, set := opts["hour12"]; !set {
			opts["hour12"] = fmt.Sprint(hc == "h11" || hc == "h12")
			f.HourCycle = hc
		}
	}
	key, err := datefmt.Key(kind, opts)
	if err != nil {
		c.errorf(at.ExprPos(), "GODE_SUBSET_001", "%s: %v", what, err)
		return
	}
	f.Key = key
	c.Info.DateFormats[at] = f
}

// DateTimeFormatPartTypes are the types of the parts formatToParts
// gives.
var DateTimeFormatPartTypes = KeysOf("day", "dayPeriod", "era", "fractionalSecond", "hour", "literal", "minute", "month", "relatedYear", "second", "timeZoneName", "weekday", "year", "yearName", "unknown")

// dateFormatType is Intl.DateTimeFormat: an object whose format writes a
// date as the locales and options it was made with say, and whose
// formatToParts gives the parts of that text.
func (c *Checker) dateFormatType() *Type {
	if c.dateFormat == nil {
		part := c.dateFormatPartType()
		format := &Type{Kind: KFunc, Func: &Func{Params: []*Type{DateT}, Names: []string{"date"}, Result: String}}
		parts := &Type{Kind: KFunc, Func: &Func{Params: []*Type{DateT}, Names: []string{"date"}, Result: ArrayOf(part)}}
		st := &Struct{Name: "DateTimeFormat", GoName: "GodeIntlDateTimeFormat", Fields: []*Field{
			{Name: "format", GoName: "Format", Type: format, Readonly: true},
			{Name: "formatToParts", GoName: "FormatToParts", Type: parts, Readonly: true},
		}}
		c.dateFormat = &Type{Kind: KStruct, Struct: st}
		c.Info.Structs = append(c.Info.Structs, st)
	}
	return c.dateFormat
}

// dateFormatPartType is Intl.DateTimeFormatPart: { type, value }.
func (c *Checker) dateFormatPartType() *Type {
	if c.dateFormatPart == nil {
		st := &Struct{Name: "DateTimeFormatPart", GoName: "GodeIntlDateTimeFormatPart", Fields: []*Field{
			{Name: "type", GoName: "Type", Type: DateTimeFormatPartTypes},
			{Name: "value", GoName: "Value", Type: String},
		}}
		c.dateFormatPart = &Type{Kind: KStruct, Struct: st}
		c.Info.Structs = append(c.Info.Structs, st)
	}
	return c.dateFormatPart
}
