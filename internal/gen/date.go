package gen

import (
	"fmt"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

func init() {
	helperDefs["godeDate"] = helperDef{imports: []string{"errors", "fmt", "math", "strconv", "strings", "time"}, deps: []string{"godeNamedError"}, code: godeDateSrc}
	helperDefs["godeJSDate"] = helperDef{deps: []string{"godeJS", "godeDate"}, imports: []string{"fmt", "math", "github.com/dop251/goja"}, code: `
// JSValue makes a Date passed as unknown a JavaScript Date.
func (d *godeDate) JSValue(godeJS *godeJSRT) goja.Value { return godeJSDate(godeJS, d) }

// godeJSDate is a JavaScript Date for d.
func godeJSDate(godeJS *godeJSRT, d *godeDate) goja.Value {
	v, err := godeJS.vm.New(godeJS.vm.Get("Date"), godeJS.vm.ToValue(d.ms))
	if err != nil {
		return goja.Undefined()
	}
	return v
}

// godeJSDateOf reads a JavaScript Date.
func godeJSDateOf(v goja.Value, what string) (*godeDate, error) {
	if obj, ok := v.(*goja.Object); ok && obj.ClassName() == "Date" {
		if get, ok := goja.AssertFunction(obj.Get("getTime")); ok {
			if t, err := get(obj); err == nil {
				return &godeDate{t.ToFloat()}, nil
			}
		}
	}
	if v != nil && !goja.IsUndefined(v) && !goja.IsNull(v) {
		if _, ok := v.Export().(float64); ok && math.IsNaN(v.ToFloat()) {
			return &godeDate{math.NaN()}, nil
		}
	}
	return nil, fmt.Errorf("%s returned %s; its declaration says Date", what, godeJSTypeOf(v))
}`}
}

// dateFields maps a Date getter or setter, without get/set and UTC, to
// its field in godeDateFields.
var dateFields = map[string]string{
	"FullYear": "0", "Month": "1", "Date": "2", "Hours": "3", "Minutes": "4",
	"Seconds": "5", "Milliseconds": "6", "Day": "7",
}

// newDate writes new Date(...).
func (g *gen) newDate(e *syntax.NewExpr) string {
	g.helper("godeDate")
	args := g.seq(len(e.Args), func(i int) string { return g.expr(e.Args[i]) })
	switch len(args) {
	case 0:
		return "godeDateNow()"
	case 1:
		switch g.typeOf(e.Args[0]).Kind {
		case check.KString:
			return "godeDateStr(" + args[0] + ")"
		case check.KDate:
			return "godeDateCopy(" + args[0] + ")"
		}
		return "godeDateMs(" + args[0] + ")"
	}
	return "godeDateLocal(" + strings.Join(args, ", ") + ")"
}

func (g *gen) dateMethod(e *syntax.CallExpr, method string) string {
	g.helper("godeDate")
	if strings.HasPrefix(method, "toLocale") {
		d := g.expr(e.Fn.(*syntax.MemberExpr).X)
		if !isSimple(d) {
			tmp := g.temp()
			g.line("%s := %s", tmp, d)
			d = tmp
		}
		locales, table, zone := g.dateFormat(e, e.Args)
		return fmt.Sprintf("godeDateFormat(%s, %s, %s, %s)", d, locales, table, zone)
	}
	all := append([]syntax.Expr{e.Fn.(*syntax.MemberExpr).X}, e.Args...)
	v := g.seq(len(all), func(i int) string { return g.expr(all[i]) })
	recv, args := paren(v[0]), v[1:]
	switch method {
	case "getTime", "valueOf":
		return recv + ".ms"
	case "getTimezoneOffset":
		return recv + ".Offset()"
	case "setTime":
		return recv + ".SetTime(" + args[0] + ")"
	case "toISOString":
		return g.checkErr(recv+".ISO()", check.DateISO.Type)
	case "toUTCString":
		return recv + ".UTCString()"
	case "toDateString":
		return recv + ".DateString()"
	}
	utc := "false"
	name := method[3:]
	if rest, ok := strings.CutPrefix(name, "UTC"); ok {
		utc, name = "true", rest
	}
	field := dateFields[name]
	if strings.HasPrefix(method, "get") {
		return recv + ".Get(" + field + ", " + utc + ")"
	}
	return recv + ".Set(" + field + ", " + utc + ", " + strings.Join(args, ", ") + ")"
}

const godeDateSrc = `
// godeDate is a JavaScript Date: milliseconds since the epoch, NaN for an
// invalid date. Local time follows the process's time zone, as Node's does.
type godeDate struct{ ms float64 }

const godeMsDay = 86400000.0

func godeTimeClip(t float64) float64 {
	if math.IsNaN(t) || math.Abs(t) > 8.64e15 {
		return math.NaN()
	}
	return math.Trunc(t) + 0
}

func godeDateNow() *godeDate         { return &godeDate{float64(time.Now().UnixMilli())} }
func godeDateMs(t float64) *godeDate { return &godeDate{godeTimeClip(t)} }
func godeDateCopy(d *godeDate) *godeDate { return &godeDate{d.ms} }
func godeDateStr(s string) *godeDate { return &godeDate{godeDateparse(s)} }

// godeDateMake reads the arguments of new Date(y, m, ...) and Date.UTC into
// the time they name, in the time zone they are read in.
func godeDateMake(f []float64) float64 {
	v := [7]float64{math.NaN(), 0, 1, 0, 0, 0, 0}
	copy(v[:], f)
	if y := math.Trunc(v[0]); y >= 0 && y <= 99 {
		v[0] = 1900 + y
	}
	return godeMakeDate(v)
}

func godeDateLocal(f ...float64) *godeDate {
	return &godeDate{godeTimeClip(godeUTCOf(godeDateMake(f)))}
}

func godeDateUTC(f ...float64) float64 { return godeTimeClip(godeDateMake(f)) }

// godeMakeDate is MakeDate(MakeDay(y, m, d), MakeTime(h, min, s, ms)).
func godeMakeDate(v [7]float64) float64 {
	for i := range v {
		if math.IsNaN(v[i]) || math.IsInf(v[i], 0) {
			return math.NaN()
		}
		v[i] = math.Trunc(v[i])
	}
	y := v[0] + math.Floor(v[1]/12)
	m := math.Mod(v[1], 12)
	if m < 0 {
		m += 12
	}
	if math.Abs(y) > 400000 {
		return math.NaN()
	}
	day := godeDaysFromCivil(int64(y), int64(m)+1, 1) + v[2] - 1
	return day*godeMsDay + v[3]*3600000 + v[4]*60000 + v[5]*1000 + v[6]
}

func godeDaysFromCivil(y, m, d int64) float64 {
	if m <= 2 {
		y--
	}
	era := y
	if era < 0 {
		era -= 399
	}
	era /= 400
	yoe := y - era*400
	doy := (153*((m+9)%12)+2)/5 + d - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return float64(era*146097 + doe - 719468)
}

func godeCivil(z int64) (y, m, d int64) {
	z += 719468
	era := z
	if era < 0 {
		era -= 146096
	}
	era /= 146097
	doe := z - era*146097
	yoe := (doe - doe/1460 + doe/36524 - doe/146096) / 365
	y = yoe + era*400
	doy := doe - (365*yoe + yoe/4 - yoe/100)
	mp := (5*doy + 2) / 153
	d = doy - (153*mp+2)/5 + 1
	m = mp + 3
	if mp >= 10 {
		m = mp - 9
	}
	if m <= 2 {
		y++
	}
	return
}

// godeOffset is what local time adds to UTC at the instant t.
func godeOffset(t float64) float64 {
	_, off := time.UnixMilli(int64(t)).In(time.Local).Zone()
	return float64(off) * 1000
}

// godeUTCOf turns a local time into UTC: a time that repeats when clocks go
// back is the earlier one, and one skipped when they go forward moves on, as
// in JavaScript.
func godeUTCOf(local float64) float64 {
	if math.IsNaN(local) || math.Abs(local) > 8.64e15+2*godeMsDay {
		return math.NaN()
	}
	best := math.NaN()
	for _, o := range [3]float64{godeOffset(local - godeMsDay), godeOffset(local), godeOffset(local + godeMsDay)} {
		if u := local - o; godeOffset(u) == o && !(u >= best) {
			best = u
		}
	}
	if math.IsNaN(best) {
		best = local - godeOffset(local-godeMsDay)
	}
	return best
}

// godeDateFields splits t, in local time unless utc, into year, month,
// day, hours, minutes, seconds, milliseconds and weekday.
func godeDateFields(t float64, utc bool) [8]float64 {
	if !utc {
		t += godeOffset(t)
	}
	day := math.Floor(t / godeMsDay)
	in := t - day*godeMsDay
	y, m, d := godeCivil(int64(day))
	wd := math.Mod(day+4, 7)
	if wd < 0 {
		wd += 7
	}
	return [8]float64{float64(y), float64(m - 1), float64(d), math.Floor(in / 3600000), math.Mod(math.Floor(in/60000), 60), math.Mod(math.Floor(in/1000), 60), math.Mod(in, 1000), wd}
}

func (d *godeDate) Get(i int, utc bool) float64 {
	if math.IsNaN(d.ms) {
		return d.ms
	}
	return godeDateFields(d.ms, utc)[i] + 0
}

// Set changes the fields from i on, as setFullYear(y, m, d) and its kin do,
// and returns the new time.
func (d *godeDate) Set(i int, utc bool, vals ...float64) float64 {
	var f [8]float64
	switch {
	case !math.IsNaN(d.ms):
		f = godeDateFields(d.ms, utc)
	case i == 0:
		// setFullYear on an invalid date starts from 1970-01-01.
		f = godeDateFields(0, true)
	default:
		return d.ms
	}
	var v [7]float64
	copy(v[:], f[:7])
	copy(v[i:], vals)
	t := godeMakeDate(v)
	if !utc {
		t = godeUTCOf(t)
	}
	d.ms = godeTimeClip(t)
	return d.ms
}

func (d *godeDate) SetTime(t float64) float64 {
	d.ms = godeTimeClip(t)
	return d.ms
}

func (d *godeDate) Offset() float64 {
	if math.IsNaN(d.ms) {
		return d.ms
	}
	return -godeOffset(d.ms)/60000 + 0
}

var godeDayNames = [...]string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}
var godeMonthNames = [...]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}

func godeYearStr(y float64, iso bool) string {
	switch {
	case y < 0:
		return fmt.Sprintf("-%06d", int64(-y))
	case iso && y > 9999:
		return fmt.Sprintf("+%06d", int64(y))
	}
	return fmt.Sprintf("%04d", int64(y))
}

func (d *godeDate) ISO() (string, error) {
	if math.IsNaN(d.ms) {
		return "", &godeNamedError{"RangeError", "Invalid time value"}
	}
	f := godeDateFields(d.ms, true)
	return fmt.Sprintf("%s-%02d-%02dT%02d:%02d:%02d.%03dZ", godeYearStr(f[0], true), int(f[1])+1, int(f[2]), int(f[3]), int(f[4]), int(f[5]), int(f[6])), nil
}

// String is how console.log shows a date.
func (d *godeDate) String() string {
	s, err := d.ISO()
	if err != nil {
		return "Invalid Date"
	}
	return s
}

func (d *godeDate) UTCString() string {
	if math.IsNaN(d.ms) {
		return "Invalid Date"
	}
	f := godeDateFields(d.ms, true)
	return fmt.Sprintf("%s, %02d %s %s %02d:%02d:%02d GMT", godeDayNames[int(f[7])], int(f[2]), godeMonthNames[int(f[1])], godeYearStr(f[0], false), int(f[3]), int(f[4]), int(f[5]))
}

func (d *godeDate) DateString() string {
	if math.IsNaN(d.ms) {
		return "Invalid Date"
	}
	f := godeDateFields(d.ms, false)
	return fmt.Sprintf("%s %s %02d %s", godeDayNames[int(f[7])], godeMonthNames[int(f[1])], int(f[2]), godeYearStr(f[0], false))
}

// AppendJSON appends what JSON.stringify writes for the date: its ISO
// text, or null.
func (d *godeDate) AppendJSON(b []byte) []byte {
	if d == nil || math.IsNaN(d.ms) {
		return append(b, "null"...)
	}
	s, _ := d.ISO()
	return strconv.AppendQuote(b, s)
}

func (d *godeDate) MarshalJSON() ([]byte, error) { return d.AppendJSON(nil), nil }

// UnmarshalJSON reads the ISO text JSON.stringify writes for a Date, as
// dates inside values an npm package returns arrive.
func (d *godeDate) UnmarshalJSON(b []byte) error {
	s, err := strconv.Unquote(string(b))
	if err != nil {
		return errors.New("a Date is read from JSON only as text")
	}
	d.ms = godeDateparse(s)
	return nil
}

// godeDateparse is Date.parse: the ISO format, a date alone in UTC and a
// time without a zone in local time, and the common forms Node accepts
// besides ("2024/03/10 12:00", "Mar 10 2024", "Sun, 10 Mar 2024 12:00:00 GMT").
func godeDateparse(s string) float64 {
	if t, ok := godeParseISO(s); ok {
		return t
	}
	if t, ok := godeParseLoose(s); ok {
		return t
	}
	return math.NaN()
}

func godeDigits(s string, i, n int) (int, bool) {
	if i+n > len(s) {
		return 0, false
	}
	v := 0
	for _, c := range s[i : i+n] {
		if c < '0' || c > '9' {
			return 0, false
		}
		v = v*10 + int(c-'0')
	}
	return v, true
}

func godeParseISO(s string) (float64, bool) {
	i := 0
	var y int
	var ok bool
	if len(s) > 0 && (s[0] == '+' || s[0] == '-') {
		if y, ok = godeDigits(s, 1, 6); !ok || (s[0] == '-' && y == 0) {
			return 0, false
		}
		if s[0] == '-' {
			y = -y
		}
		i = 7
	} else if y, ok = godeDigits(s, 0, 4); ok {
		i = 4
	} else {
		return 0, false
	}
	v := [7]float64{float64(y), 0, 1, 0, 0, 0, 0}
	if i < len(s) && s[i] == '-' {
		m, ok := godeDigits(s, i+1, 2)
		if !ok || m < 1 || m > 12 {
			return 0, false
		}
		v[1] = float64(m - 1)
		i += 3
		if i < len(s) && s[i] == '-' {
			d, ok := godeDigits(s, i+1, 2)
			if !ok || d < 1 || d > 31 {
				return 0, false
			}
			v[2] = float64(d)
			i += 3
		}
	}
	if i == len(s) {
		return godeTimeClip(godeMakeDate(v)), true
	}
	if s[i] != 'T' && s[i] != 't' && s[i] != ' ' {
		return 0, false
	}
	h, ok1 := godeDigits(s, i+1, 2)
	mi, ok2 := godeDigits(s, i+4, 2)
	if !ok1 || !ok2 || s[i+3] != ':' || h > 24 || mi > 59 {
		return 0, false
	}
	v[3], v[4] = float64(h), float64(mi)
	i += 6
	if i < len(s) && s[i] == ':' {
		sec, ok := godeDigits(s, i+1, 2)
		if !ok || sec > 59 {
			return 0, false
		}
		v[5] = float64(sec)
		i += 3
		if i < len(s) && (s[i] == '.' || s[i] == ',') {
			j := i + 1
			for j < len(s) && s[j] >= '0' && s[j] <= '9' {
				j++
			}
			if j == i+1 {
				return 0, false
			}
			frac := (s[i+1:j] + "00")[:3]
			ms, _ := godeDigits(frac, 0, 3)
			v[6] = float64(ms)
			i = j
		}
	}
	if h == 24 && (v[4] != 0 || v[5] != 0 || v[6] != 0) {
		return 0, false
	}
	t := godeMakeDate(v)
	switch {
	case i == len(s):
		return godeTimeClip(godeUTCOf(t)), true
	case s[i] == 'Z' || s[i] == 'z':
		if i+1 != len(s) {
			return 0, false
		}
	case s[i] == '+' || s[i] == '-':
		oh, ok1 := godeDigits(s, i+1, 2)
		j := i + 3
		if j < len(s) && s[j] == ':' {
			j++
		}
		om, ok2 := godeDigits(s, j, 2)
		if !ok1 || !ok2 || j+2 != len(s) || oh > 23 || om > 59 {
			return 0, false
		}
		off := float64(oh*3600000 + om*60000)
		if s[i] == '+' {
			off = -off
		}
		t += off
	default:
		return 0, false
	}
	return godeTimeClip(t), true
}

// godeParseLoose reads the forms outside the ISO format: words for months
// and weekdays, numbers in day-month-year or year/month/day order, a time,
// AM or PM, and GMT, UTC, Z or an offset as +hhmm; without a zone the time
// is local.
func godeParseLoose(s string) (float64, bool) {
	month, ampm := -1, ""
	var nums []int
	var clock []int
	zone, hasZone := 0.0, false
	fields := strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == ',' || r == '\t' })
	for _, f := range fields {
		lower := strings.ToLower(f)
		switch {
		case lower == "am" || lower == "pm":
			ampm = lower
		case lower == "gmt" || lower == "utc" || lower == "z" || lower == "ut":
			hasZone = true
		case strings.HasPrefix(lower, "gmt") || strings.HasPrefix(lower, "utc"):
			f = f[3:]
			hasZone = true
			fallthrough
		case len(f) == 5 && (f[0] == '+' || f[0] == '-'):
			hh, ok1 := godeDigits(f, 1, 2)
			mm, ok2 := godeDigits(f, 3, 2)
			if !ok1 || !ok2 {
				return 0, false
			}
			zone = float64(hh*3600000 + mm*60000)
			if f[0] == '+' {
				zone = -zone
			}
			hasZone = true
		case strings.Contains(f, ":"):
			if clock != nil {
				return 0, false
			}
			for _, p := range strings.Split(f, ":") {
				n, err := strconv.Atoi(p)
				if err != nil || n < 0 {
					return 0, false
				}
				clock = append(clock, n)
			}
			if len(clock) > 3 {
				return 0, false
			}
		case strings.ContainsAny(f, "/-") && f[0] >= '0' && f[0] <= '9':
			for _, p := range strings.FieldsFunc(f, func(r rune) bool { return r == '/' || r == '-' }) {
				n, err := strconv.Atoi(p)
				if err != nil {
					return 0, false
				}
				nums = append(nums, n)
			}
		case f[0] >= '0' && f[0] <= '9':
			n, err := strconv.Atoi(f)
			if err != nil {
				return 0, false
			}
			nums = append(nums, n)
		default:
			if len(lower) < 3 {
				return 0, false
			}
			found := false
			for i, name := range godeMonthNames {
				if strings.HasPrefix(lower, strings.ToLower(name)) {
					month, found = i, true
				}
			}
			for _, name := range godeDayNames {
				if strings.HasPrefix(lower, strings.ToLower(name)) {
					found = true
				}
			}
			if !found {
				return 0, false
			}
		}
	}
	var y, m, d int
	switch {
	case month >= 0 && len(nums) == 2:
		m = month
		if nums[0] > 31 {
			y, d = nums[0], nums[1]
		} else {
			d, y = nums[0], nums[1]
		}
	case month >= 0 && len(nums) == 1:
		m, d, y = month, 1, nums[0]
	case month < 0 && len(nums) == 3 && nums[0] > 31:
		y, m, d = nums[0], nums[1]-1, nums[2]
	case month < 0 && len(nums) == 3:
		m, d, y = nums[0]-1, nums[1], nums[2]
	default:
		return 0, false
	}
	if y >= 0 && y <= 49 {
		y += 2000
	} else if y >= 50 && y <= 99 {
		y += 1900
	}
	if m < 0 || m > 11 || d < 1 || d > 31 {
		return 0, false
	}
	v := [7]float64{float64(y), float64(m), float64(d), 0, 0, 0, 0}
	for i, n := range clock {
		v[3+i] = float64(n)
	}
	switch {
	case ampm == "pm" && v[3] < 12:
		v[3] += 12
	case ampm == "am" && v[3] == 12:
		v[3] = 0
	}
	t := godeMakeDate(v)
	if !hasZone {
		return godeTimeClip(godeUTCOf(t)), true
	}
	return godeTimeClip(t + zone), true
}
`
