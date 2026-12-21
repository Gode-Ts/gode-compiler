package gen

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/datefmt"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// Dates as a locale writes them, toLocaleDateString and its kin and
// Intl.DateTimeFormat: each call's options name a row of the tables of
// datefmt, which the program carries for the locales the call may use.

func init() {
	helperDefs["godeDateParts"] = helperDef{deps: []string{"godeDateFormat"}}
	helperDefs["godeDateFormat"] = helperDef{imports: []string{"math", "os", "strconv", "strings", "sync", "time"}, deps: []string{"godeDate"}, code: `
// godeDateTable is how locales write dates with one set of options: a
// template by locale, whose fields are between \x01 marks, and the lists
// of names the templates read.
type godeDateTable struct {
	tmpl  map[string]string
	names map[int][]string
}

// godeDateLocale is the default locale, as Node's ICU finds it: LC_ALL,
// then LC_MESSAGES, then LANG.
var godeDateLocale = sync.OnceValue(func() string {
	for _, v := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if tag := os.Getenv(v); tag != "" {
			if tag == "C" || tag == "POSIX" || strings.HasPrefix(tag, "C.") {
				return "en-US"
			}
			return tag
		}
	}
	return "en-US"
})

// find is the locale of the table a tag names: itself or its language.
func (t *godeDateTable) find(tag string) (string, bool) {
	if i := strings.IndexAny(tag, ".@"); i >= 0 {
		tag = tag[:i]
	}
	parts := strings.Split(strings.ReplaceAll(tag, "_", "-"), "-")
	lang := strings.ToLower(parts[0])
	if len(parts) > 1 {
		region := parts[1]
		if len(region) == 2 {
			region = strings.ToUpper(region)
		}
		if _, ok := t.tmpl[lang+"-"+region]; ok {
			return lang + "-" + region, true
		}
	}
	_, ok := t.tmpl[lang]
	return lang, ok
}

var godeZones sync.Map

// godeZone is the time zone of a name, loaded once.
func godeZone(name string) *time.Location {
	if z, ok := godeZones.Load(name); ok {
		return z.(*time.Location)
	}
	z, err := time.LoadLocation(name)
	if err != nil {
		z = time.UTC
	}
	godeZones.Store(name, z)
	return z
}

// godeDateFormat writes d as the first of locales the table knows, else
// the default locale, says, in the time zone zone ("" for the local one).
func godeDateFormat(d *godeDate, locales []string, t *godeDateTable, zone string) string {
	if math.IsNaN(d.ms) {
		return "Invalid Date"
	}
	var b strings.Builder
	for _, p := range godeDateParts(d, locales, t, zone) {
		b.WriteString(p[1])
	}
	return b.String()
}

// godeDateParts are the parts of a date's text, as formatToParts gives
// them: each a type (year, month, literal...) and its text.
func godeDateParts(d *godeDate, locales []string, t *godeDateTable, zone string) [][2]string {
	if math.IsNaN(d.ms) {
		return [][2]string{{"literal", "Invalid Date"}}
	}
	tmpl := ""
	for _, tag := range append(locales, godeDateLocale(), "en-US") {
		if loc, ok := t.find(tag); ok {
			tmpl = t.tmpl[loc]
			break
		}
	}
	ms := d.ms
	switch zone {
	case "":
		ms += godeOffset(ms)
	case "UTC":
	default:
		_, off := time.UnixMilli(int64(ms)).In(godeZone(zone)).Zone()
		ms += float64(off) * 1000
	}
	f := godeDateFields(ms, true)
	y, mo, day, h, wd := int(f[0]), int(f[1]), int(f[2]), int(f[3]), int(f[7])
	two := func(n int) string {
		if n < 10 {
			return "0" + strconv.Itoa(n)
		}
		return strconv.Itoa(n)
	}
	var parts [][2]string
	add := func(typ, text string) {
		if typ == "literal" && len(parts) > 0 && parts[len(parts)-1][0] == "literal" {
			parts[len(parts)-1][1] += text
			return
		}
		parts = append(parts, [2]string{typ, text})
	}
	for i, s := range strings.Split(tmpl, "\x01") {
		if i%2 == 0 {
			if s != "" {
				add("literal", s)
			}
			continue
		}
		v, typ := -1, ""
		switch s[0] {
		case 'Y':
			add("year", strconv.Itoa(y))
		case 'y':
			add("year", two(((y%100)+100)%100))
		case 'M':
			v, typ = mo+1, "month"
		case 'd':
			v, typ = day, "day"
		case 'N':
			n, _ := strconv.Atoi(s[1:])
			add("month", t.names[n][mo])
		case 'W':
			n, _ := strconv.Atoi(s[1:])
			add("weekday", t.names[n][wd])
		case 'A':
			n, _ := strconv.Atoi(s[1:])
			add("dayPeriod", t.names[n][h/12])
		case 'H':
			v, typ = h, "hour"
		case 'k':
			v, typ = h, "hour"
			if v == 0 {
				v = 24
			}
		case 'h':
			v, typ = h%12, "hour"
			if v == 0 {
				v = 12
			}
		case 'K':
			v, typ = h%12, "hour"
		case 'm':
			v, typ = int(f[4]), "minute"
		case 's':
			v, typ = int(f[5]), "second"
		}
		if v >= 0 {
			if len(s) == 2 {
				add(typ, two(v))
			} else {
				add(typ, strconv.Itoa(v))
			}
		}
	}
	return parts
}
`}
}

// dateTable is the name of the table of a format, written once.
func (g *gen) dateTable(f *check.DateFormat) string {
	locs := f.Locales
	if len(locs) == 0 {
		locs = datefmt.Locales()
	}
	id := f.Key + "|" + f.HourCycle + "|" + strings.Join(locs, ",")
	if name, ok := g.dateTables[id]; ok {
		return name
	}
	name := fmt.Sprintf("godeDateTable%d", len(g.dateTables)+1)
	g.dateTables[id] = name
	var b strings.Builder
	fmt.Fprintf(&b, "// %s writes dates with %s.\nvar %s = &godeDateTable{\n\ttmpl: map[string]string{\n", name, f.Key, name)
	names := map[int]bool{}
	seen := map[string]bool{}
	for _, loc := range locs {
		tmpl, ok := datefmt.Template(loc, f.Key)
		if !ok || seen[loc] {
			continue
		}
		tmpl = hourCycle(tmpl, f.HourCycle)
		seen[loc] = true
		fmt.Fprintf(&b, "\t\t%q: %s,\n", loc, strconv.Quote(tmpl))
		for _, n := range datefmt.NameRefs(tmpl) {
			names[n] = true
		}
	}
	b.WriteString("\t},\n\tnames: map[int][]string{\n")
	var ns []int
	for n := range names {
		ns = append(ns, n)
	}
	sort.Ints(ns)
	for _, n := range ns {
		var q []string
		for _, s := range datefmt.Names(n) {
			q = append(q, strconv.Quote(s))
		}
		fmt.Fprintf(&b, "\t\t%d: {%s},\n", n, strings.Join(q, ", "))
	}
	b.WriteString("\t},\n}\n")
	g.unionCode = append(g.unionCode, b.String())
	return name
}

// hourCycle counts a template's hour as the hourCycle option says: h23
// from 0 to 23 (H), h24 from 1 to 24 (k), h12 from 1 to 12 (h), h11
// from 0 to 11 (K). The template is hour12's, which has the day period
// the cycles of 12 hours need.
func hourCycle(tmpl, cycle string) string {
	c := map[string]string{"h23": "H", "h24": "k", "h12": "h", "h11": "K"}[cycle]
	if c == "" {
		return tmpl
	}
	fields := strings.Split(tmpl, "\x01")
	for i := 1; i < len(fields); i += 2 {
		switch fields[i] {
		case "H", "k", "h", "K":
			fields[i] = c
		case "HH", "kk", "hh", "KK":
			fields[i] = c + c
		}
	}
	return strings.Join(fields, "\x01")
}

// dateFormat is the Go of a date format's call: a function of the date,
// with the locales as they are now.
func (g *gen) dateFormat(at syntax.Expr, args []syntax.Expr) (locales, table, zone string) {
	g.helper("godeDateFormat")
	f := g.info.DateFormats[at]
	locales = "nil"
	if len(args) > 0 {
		switch t := g.typeOf(args[0]); t.Kind {
		case check.KString:
			locales = "[]string{" + g.expr(args[0]) + "}"
		case check.KArray:
			locales = g.expr(args[0])
		default:
			if v := g.expr(args[0]); !isSimple(v) && v != "nil" {
				g.line("_ = %s", v)
			}
		}
	}
	if f.TimeZone != "" && f.TimeZone != "UTC" || f.Zone != nil {
		g.use("_ time/tzdata")
	}
	if f.Zone != nil {
		// A time zone known as the program runs, read where the format
		// is made.
		zone = g.expr(f.Zone)
		if !isSimple(zone) {
			tmp := g.temp()
			g.line("%s := %s", tmp, zone)
			zone = tmp
		}
		return locales, g.dateTable(f), zone
	}
	return locales, g.dateTable(f), strconv.Quote(f.TimeZone)
}
