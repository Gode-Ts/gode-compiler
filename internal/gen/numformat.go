package gen

// Numbers as a locale writes them, toLocaleString and Intl.NumberFormat:
// the formats of each locale are read from Node's ICU (see the table).

func init() {
	helperDefs["godeNumFormat"] = helperDef{imports: []string{"math", "os", "strconv", "strings", "sync"}, code: `
// godeNumOpts are the options of toLocaleString and Intl.NumberFormat;
// -1 leaves a number unset, Grouping is 0 for the default, 1 for true and
// 2 for false.
type godeNumOpts struct {
	Style, Currency              string
	MinFD, MaxFD, MinInt         int
	MinSig, MaxSig, Grouping     int
}

var godeDefaultLoc = sync.OnceValue(func() godeNumLoc {
	// As Node's ICU: LC_ALL, then LC_MESSAGES, then LANG.
	tag := ""
	for _, v := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if tag = os.Getenv(v); tag != "" {
			break
		}
	}
	if tag == "C" || tag == "POSIX" || strings.HasPrefix(tag, "C.") {
		tag = "en-US"
	}
	if l, ok := godeFindLoc(tag); ok {
		return l
	}
	return godeNumLocs["und"]
})

// godeFindLoc finds a locale by its tag, es-AR or es_AR.UTF-8, or by its
// language.
func godeFindLoc(tag string) (godeNumLoc, bool) {
	if i := strings.IndexAny(tag, ".@"); i >= 0 {
		tag = tag[:i]
	}
	parts := strings.Split(strings.ReplaceAll(tag, "_", "-"), "-")
	if parts[0] == "" {
		return godeNumLoc{}, false
	}
	lang := strings.ToLower(parts[0])
	if len(parts) > 1 {
		region := parts[1]
		if len(region) == 2 {
			region = strings.ToUpper(region)
		}
		if l, ok := godeNumLocs[lang+"-"+region]; ok {
			return l, true
		}
	}
	l, ok := godeNumLocs[lang]
	return l, ok
}

// godeLocOf is the first of the locales known, else the default one.
func godeLocOf(locales []string) godeNumLoc {
	for _, tag := range locales {
		if l, ok := godeFindLoc(tag); ok {
			return l
		}
	}
	return godeDefaultLoc()
}

// godeNumFormat is x.toLocaleString(locales, options): ICU's rounding of
// x's shortest decimal digits, half away from zero, then the locale's
// separators, grouping, signs and patterns.
func godeNumFormat(x float64, locales []string, o godeNumOpts) string {
	loc := godeLocOf(locales)
	minFD, maxFD := 0, 3
	var curPat [2]string
	switch o.Style {
	case "percent":
		maxFD = 0
	case "currency":
		code := strings.ToUpper(o.Currency)
		d, ok := godeCurDigits[code]
		if !ok {
			d = 2
		}
		minFD, maxFD = d, d
		pat, ok := godeNumCurs[loc.cur][code]
		if !ok {
			pat = [2]string{code + " {n}", "-" + code + " {n}"}
		}
		curPat = pat
	}
	if o.MaxFD >= 0 && o.MinFD < 0 && o.MaxFD < minFD {
		minFD = o.MaxFD
	}
	if o.MinFD >= 0 {
		minFD = o.MinFD
		if maxFD < minFD {
			maxFD = minFD
		}
	}
	if o.MaxFD >= 0 {
		maxFD = o.MaxFD
	}
	neg := math.Signbit(x)
	var body string
	switch {
	case math.IsNaN(x):
		body, neg = "NaN", false
	case math.IsInf(x, 0):
		body = "∞"
	default:
		ds, point := godeDecDigits(math.Abs(x))
		if o.Style == "percent" {
			point += 2
		}
		var intPart, frac string
		if o.MaxSig > 0 || o.MinSig > 0 {
			maxSig, minSig := o.MaxSig, o.MinSig
			if maxSig <= 0 {
				maxSig = 21
			}
			if minSig <= 0 {
				minSig = 1
			}
			ds, point = godeRoundAt(ds, point, maxSig)
			intPart, frac = godeSplitDigits(ds, point)
			if sig := len(strings.TrimLeft(intPart+frac, "0")); sig < minSig {
				if intPart == "0" && ds == "" {
					frac += strings.Repeat("0", minSig-1-len(frac))
				} else {
					frac += strings.Repeat("0", minSig-sig)
				}
			}
		} else {
			ds, point = godeRoundAt(ds, point, point+maxFD)
			intPart, frac = godeSplitDigits(ds, point)
			frac = strings.TrimRight(frac, "0")
			for len(frac) < minFD {
				frac += "0"
			}
		}
		if o.MinInt > len(intPart) {
			intPart = strings.Repeat("0", o.MinInt-len(intPart)) + intPart
		}
		if o.Grouping != 2 && len(intPart) >= 3+loc.minGroup {
			intPart = godeGroupDigits(intPart, loc.group, loc.indian)
		}
		body = intPart
		if frac != "" {
			body += loc.decimal + frac
		}
	}
	switch o.Style {
	case "percent":
		if neg {
			return strings.Replace(loc.npct, "{n}", body, 1)
		}
		return strings.Replace(loc.pct, "{n}", body, 1)
	case "currency":
		if neg {
			return strings.Replace(curPat[1], "{n}", body, 1)
		}
		return strings.Replace(curPat[0], "{n}", body, 1)
	}
	if neg {
		return loc.minus + body
	}
	return body
}

// godeDecDigits is x > 0 as its shortest digits, ds, and the place of the
// point: x = 0.ds × 10^point.
func godeDecDigits(x float64) (string, int) {
	if x == 0 {
		return "", 1
	}
	s := strconv.FormatFloat(x, 'e', -1, 64)
	mant, exp, _ := strings.Cut(s, "e")
	e, _ := strconv.Atoi(exp)
	return strings.Replace(mant, ".", "", 1), e + 1
}

// godeRoundAt keeps the first keep digits, rounding half away from zero.
func godeRoundAt(ds string, point, keep int) (string, int) {
	if keep >= len(ds) {
		return ds, point
	}
	if keep < 0 {
		return "", point
	}
	up := ds[keep] >= '5'
	b := []byte(ds[:keep])
	if up {
		i := len(b) - 1
		for ; i >= 0 && b[i] == '9'; i-- {
			b[i] = '0'
		}
		if i < 0 {
			b = append([]byte{'1'}, b...)
			point++
		} else {
			b[i]++
		}
	}
	return strings.TrimRight(string(b), "0"), point
}

// godeSplitDigits writes 0.ds × 10^point as its integer and fraction
// digits.
func godeSplitDigits(ds string, point int) (string, string) {
	switch {
	case ds == "":
		return "0", ""
	case point <= 0:
		return "0", strings.Repeat("0", -point) + ds
	case point >= len(ds):
		return ds + strings.Repeat("0", point-len(ds)), ""
	}
	return ds[:point], ds[point:]
}

// godeGroupDigits puts the separator between groups of 3 digits, or after
// the last 3 between groups of 2.
func godeGroupDigits(s, sep string, indian bool) string {
	var parts []string
	n := 3
	for len(s) > n {
		parts = append([]string{s[len(s)-n:]}, parts...)
		s = s[:len(s)-n]
		if indian {
			n = 2
		}
	}
	return strings.Join(append([]string{s}, parts...), sep)
}

// godeNumLoc is how a locale writes numbers, as Node's ICU does: the
// separators, the minus sign, grouping only from minGroup+3 digits, the
// Indian grouping (3, then 2s), the percent patterns, and which of
// godeNumCurs it writes currencies with.
type godeNumLoc struct {
	group, decimal, minus string
	minGroup              int
	indian                bool
	pct, npct             string
	cur                   int
}

var godeNumLocs = map[string]godeNumLoc{
	"und": {",", ".", "-", 1, false, "{n}%", "-{n}%", 0},
	"en": {",", ".", "-", 1, false, "{n}%", "-{n}%", 1},
	"en-US": {",", ".", "-", 1, false, "{n}%", "-{n}%", 1},
	"en-GB": {",", ".", "-", 1, false, "{n}%", "-{n}%", 2},
	"en-IN": {",", ".", "-", 1, true, "{n}%", "-{n}%", 3},
	"en-CA": {",", ".", "-", 1, false, "{n}%", "-{n}%", 4},
	"en-AU": {",", ".", "-", 1, false, "{n}%", "-{n}%", 5},
	"es": {".", ",", "-", 2, false, "{n}\u00a0%", "-{n}\u00a0%", 6},
	"es-ES": {".", ",", "-", 2, false, "{n}\u00a0%", "-{n}\u00a0%", 6},
	"es-AR": {".", ",", "-", 1, false, "{n}%", "-{n}%", 7},
	"es-MX": {",", ".", "-", 1, false, "{n}%", "-{n}%", 8},
	"es-CL": {".", ",", "-", 1, false, "{n}%", "-{n}%", 9},
	"es-CO": {".", ",", "-", 1, false, "{n}%", "-{n}%", 10},
	"es-US": {",", ".", "-", 1, false, "{n}%", "-{n}%", 11},
	"es-419": {",", ".", "-", 1, false, "{n}%", "-{n}%", 12},
	"es-PE": {",", ".", "-", 1, false, "{n}%", "-{n}%", 12},
	"es-UY": {".", ",", "-", 1, false, "{n}%", "-{n}%", 13},
	"es-VE": {".", ",", "-", 1, false, "{n}%", "-{n}%", 14},
	"es-EC": {".", ",", "-", 1, false, "{n}%", "-{n}%", 15},
	"es-BO": {".", ",", "-", 1, false, "{n}%", "-{n}%", 12},
	"es-PY": {".", ",", "-", 1, false, "{n}%", "-{n}%", 16},
	"es-CR": {"\u00a0", ",", "-", 1, false, "{n}%", "-{n}%", 12},
	"es-DO": {",", ".", "-", 1, false, "{n}%", "-{n}%", 17},
	"es-GT": {",", ".", "-", 1, false, "{n}%", "-{n}%", 12},
	"es-PR": {",", ".", "-", 1, false, "{n}%", "-{n}%", 18},
	"es-SV": {",", ".", "-", 1, false, "{n}%", "-{n}%", 18},
	"es-HN": {",", ".", "-", 1, false, "{n}%", "-{n}%", 12},
	"es-NI": {",", ".", "-", 1, false, "{n}%", "-{n}%", 12},
	"es-PA": {",", ".", "-", 1, false, "{n}%", "-{n}%", 12},
	"es-CU": {",", ".", "-", 1, false, "{n}%", "-{n}%", 17},
	"pt": {".", ",", "-", 1, false, "{n}%", "-{n}%", 19},
	"pt-BR": {".", ",", "-", 1, false, "{n}%", "-{n}%", 19},
	"pt-PT": {"\u00a0", ",", "-", 2, false, "{n}%", "-{n}%", 20},
	"de": {".", ",", "-", 1, false, "{n}\u00a0%", "-{n}\u00a0%", 21},
	"de-DE": {".", ",", "-", 1, false, "{n}\u00a0%", "-{n}\u00a0%", 21},
	"de-AT": {"\u00a0", ",", "-", 1, false, "{n}\u00a0%", "-{n}\u00a0%", 22},
	"de-CH": {"'", ".", "-", 1, false, "{n}%", "-{n}%", 23},
	"fr": {"\u202f", ",", "-", 1, false, "{n}\u00a0%", "-{n}\u00a0%", 24},
	"fr-FR": {"\u202f", ",", "-", 1, false, "{n}\u00a0%", "-{n}\u00a0%", 24},
	"fr-CA": {"\u00a0", ",", "-", 1, false, "{n}\u00a0%", "-{n}\u00a0%", 25},
	"fr-CH": {"'", ",", "-", 1, false, "{n}%", "-{n}%", 26},
	"it": {".", ",", "-", 2, false, "{n}%", "-{n}%", 27},
	"it-IT": {".", ",", "-", 2, false, "{n}%", "-{n}%", 27},
	"nl": {".", ",", "-", 1, false, "{n}%", "-{n}%", 28},
	"nl-NL": {".", ",", "-", 1, false, "{n}%", "-{n}%", 28},
	"ru": {"\u00a0", ",", "-", 1, false, "{n}\u00a0%", "-{n}\u00a0%", 29},
	"uk": {"\u00a0", ",", "-", 1, false, "{n}%", "-{n}%", 30},
	"pl": {"\u00a0", ",", "-", 2, false, "{n}%", "-{n}%", 31},
	"sv": {"\u00a0", ",", "\u2212", 1, false, "{n}\u00a0%", "\u2212{n}\u00a0%", 32},
	"nb": {"\u00a0", ",", "\u2212", 1, false, "{n}\u00a0%", "\u2212{n}\u00a0%", 33},
	"da": {".", ",", "-", 1, false, "{n}\u00a0%", "-{n}\u00a0%", 20},
	"fi": {"\u00a0", ",", "\u2212", 1, false, "{n}\u00a0%", "\u2212{n}\u00a0%", 34},
	"cs": {"\u00a0", ",", "-", 1, false, "{n}\u00a0%", "-{n}\u00a0%", 35},
	"tr": {".", ",", "-", 1, false, "%{n}", "-%{n}", 36},
	"ja": {",", ".", "-", 1, false, "{n}%", "-{n}%", 37},
	"zh": {",", ".", "-", 1, false, "{n}%", "-{n}%", 38},
	"zh-CN": {",", ".", "-", 1, false, "{n}%", "-{n}%", 38},
	"ko": {",", ".", "-", 1, false, "{n}%", "-{n}%", 39},
	"hi": {",", ".", "-", 1, true, "{n}%", "-{n}%", 3},
	"hi-IN": {",", ".", "-", 1, true, "{n}%", "-{n}%", 3},
	"id": {".", ",", "-", 1, false, "{n}%", "-{n}%", 40},
	"ca": {".", ",", "-", 1, false, "{n}\u00a0%", "-{n}\u00a0%", 41},
	"ro": {".", ",", "-", 1, false, "{n}\u00a0%", "-{n}\u00a0%", 42},
	"hu": {"\u00a0", ",", "-", 2, false, "{n}%", "-{n}%", 30},
	"el": {".", ",", "-", 1, false, "{n}%", "-{n}%", 43},
	"he": {",", ".", "\u200e-", 1, false, "{n}%", "\u200e-{n}%", 44},
	"ar": {",", ".", "\u200e-", 1, false, "{n}\u200e%\u200e", "\u200e-{n}\u200e%\u200e", 45},
}

// godeNumCurs are currency patterns, positive and negative, by currency.
var godeNumCurs = []map[string][2]string{
	{"ARS": {"ARS\u00a0{n}", "-ARS\u00a0{n}"}, "AUD": {"A$\u00a0{n}", "-A$\u00a0{n}"}, "BRL": {"R$\u00a0{n}", "-R$\u00a0{n}"}, "CAD": {"CA$\u00a0{n}", "-CA$\u00a0{n}"}, "CHF": {"CHF\u00a0{n}", "-CHF\u00a0{n}"}, "CLP": {"CLP\u00a0{n}", "-CLP\u00a0{n}"}, "CNY": {"CN\u00a5\u00a0{n}", "-CN\u00a5\u00a0{n}"}, "COP": {"COP\u00a0{n}", "-COP\u00a0{n}"}, "EUR": {"\u20ac\u00a0{n}", "-\u20ac\u00a0{n}"}, "GBP": {"\u00a3\u00a0{n}", "-\u00a3\u00a0{n}"}, "INR": {"\u20b9\u00a0{n}", "-\u20b9\u00a0{n}"}, "JPY": {"JP\u00a5\u00a0{n}", "-JP\u00a5\u00a0{n}"}, "MXN": {"MX$\u00a0{n}", "-MX$\u00a0{n}"}, "USD": {"US$\u00a0{n}", "-US$\u00a0{n}"}},
	{"ARS": {"ARS\u00a0{n}", "-ARS\u00a0{n}"}, "AUD": {"A${n}", "-A${n}"}, "BRL": {"R${n}", "-R${n}"}, "CAD": {"CA${n}", "-CA${n}"}, "CHF": {"CHF\u00a0{n}", "-CHF\u00a0{n}"}, "CLP": {"CLP\u00a0{n}", "-CLP\u00a0{n}"}, "CNY": {"CN\u00a5{n}", "-CN\u00a5{n}"}, "COP": {"COP\u00a0{n}", "-COP\u00a0{n}"}, "EUR": {"\u20ac{n}", "-\u20ac{n}"}, "GBP": {"\u00a3{n}", "-\u00a3{n}"}, "INR": {"\u20b9{n}", "-\u20b9{n}"}, "JPY": {"\u00a5{n}", "-\u00a5{n}"}, "MXN": {"MX${n}", "-MX${n}"}, "USD": {"${n}", "-${n}"}},
	{"ARS": {"ARS\u00a0{n}", "-ARS\u00a0{n}"}, "AUD": {"A${n}", "-A${n}"}, "BRL": {"R${n}", "-R${n}"}, "CAD": {"CA${n}", "-CA${n}"}, "CHF": {"CHF\u00a0{n}", "-CHF\u00a0{n}"}, "CLP": {"CLP\u00a0{n}", "-CLP\u00a0{n}"}, "CNY": {"CN\u00a5{n}", "-CN\u00a5{n}"}, "COP": {"COP\u00a0{n}", "-COP\u00a0{n}"}, "EUR": {"\u20ac{n}", "-\u20ac{n}"}, "GBP": {"\u00a3{n}", "-\u00a3{n}"}, "INR": {"\u20b9{n}", "-\u20b9{n}"}, "JPY": {"JP\u00a5{n}", "-JP\u00a5{n}"}, "MXN": {"MX${n}", "-MX${n}"}, "USD": {"US${n}", "-US${n}"}},
	{"ARS": {"ARS\u00a0{n}", "-ARS\u00a0{n}"}, "AUD": {"A${n}", "-A${n}"}, "BRL": {"R${n}", "-R${n}"}, "CAD": {"CA${n}", "-CA${n}"}, "CHF": {"CHF\u00a0{n}", "-CHF\u00a0{n}"}, "CLP": {"CLP\u00a0{n}", "-CLP\u00a0{n}"}, "CNY": {"CN\u00a5{n}", "-CN\u00a5{n}"}, "COP": {"COP\u00a0{n}", "-COP\u00a0{n}"}, "EUR": {"\u20ac{n}", "-\u20ac{n}"}, "GBP": {"\u00a3{n}", "-\u00a3{n}"}, "INR": {"\u20b9{n}", "-\u20b9{n}"}, "JPY": {"JP\u00a5{n}", "-JP\u00a5{n}"}, "MXN": {"MX${n}", "-MX${n}"}, "USD": {"${n}", "-${n}"}},
	{"ARS": {"ARS\u00a0{n}", "-ARS\u00a0{n}"}, "AUD": {"A${n}", "-A${n}"}, "BRL": {"R${n}", "-R${n}"}, "CAD": {"${n}", "-${n}"}, "CHF": {"CHF\u00a0{n}", "-CHF\u00a0{n}"}, "CLP": {"CLP\u00a0{n}", "-CLP\u00a0{n}"}, "CNY": {"CN\u00a5{n}", "-CN\u00a5{n}"}, "COP": {"COP\u00a0{n}", "-COP\u00a0{n}"}, "EUR": {"\u20ac{n}", "-\u20ac{n}"}, "GBP": {"\u00a3{n}", "-\u00a3{n}"}, "INR": {"\u20b9{n}", "-\u20b9{n}"}, "JPY": {"JP\u00a5{n}", "-JP\u00a5{n}"}, "MXN": {"MX${n}", "-MX${n}"}, "USD": {"US${n}", "-US${n}"}},
	{"ARS": {"ARS\u00a0{n}", "-ARS\u00a0{n}"}, "AUD": {"${n}", "-${n}"}, "BRL": {"BRL\u00a0{n}", "-BRL\u00a0{n}"}, "CAD": {"CAD\u00a0{n}", "-CAD\u00a0{n}"}, "CHF": {"CHF\u00a0{n}", "-CHF\u00a0{n}"}, "CLP": {"CLP\u00a0{n}", "-CLP\u00a0{n}"}, "CNY": {"CNY\u00a0{n}", "-CNY\u00a0{n}"}, "COP": {"COP\u00a0{n}", "-COP\u00a0{n}"}, "EUR": {"EUR\u00a0{n}", "-EUR\u00a0{n}"}, "GBP": {"GBP\u00a0{n}", "-GBP\u00a0{n}"}, "INR": {"INR\u00a0{n}", "-INR\u00a0{n}"}, "JPY": {"JPY\u00a0{n}", "-JPY\u00a0{n}"}, "MXN": {"MXN\u00a0{n}", "-MXN\u00a0{n}"}, "USD": {"USD\u00a0{n}", "-USD\u00a0{n}"}},
	{"ARS": {"{n}\u00a0ARS", "-{n}\u00a0ARS"}, "AUD": {"{n}\u00a0AUD", "-{n}\u00a0AUD"}, "BRL": {"{n}\u00a0BRL", "-{n}\u00a0BRL"}, "CAD": {"{n}\u00a0CAD", "-{n}\u00a0CAD"}, "CHF": {"{n}\u00a0CHF", "-{n}\u00a0CHF"}, "CLP": {"{n}\u00a0CLP", "-{n}\u00a0CLP"}, "CNY": {"{n}\u00a0CNY", "-{n}\u00a0CNY"}, "COP": {"{n}\u00a0COP", "-{n}\u00a0COP"}, "EUR": {"{n}\u00a0\u20ac", "-{n}\u00a0\u20ac"}, "GBP": {"{n}\u00a0GBP", "-{n}\u00a0GBP"}, "INR": {"{n}\u00a0INR", "-{n}\u00a0INR"}, "JPY": {"{n}\u00a0JPY", "-{n}\u00a0JPY"}, "MXN": {"{n}\u00a0MXN", "-{n}\u00a0MXN"}, "USD": {"{n}\u00a0US$", "-{n}\u00a0US$"}},
	{"ARS": {"$\u00a0{n}", "-$\u00a0{n}"}, "AUD": {"AUD\u00a0{n}", "-AUD\u00a0{n}"}, "BRL": {"BRL\u00a0{n}", "-BRL\u00a0{n}"}, "CAD": {"CAD\u00a0{n}", "-CAD\u00a0{n}"}, "CHF": {"CHF\u00a0{n}", "-CHF\u00a0{n}"}, "CLP": {"CLP\u00a0{n}", "-CLP\u00a0{n}"}, "CNY": {"CNY\u00a0{n}", "-CNY\u00a0{n}"}, "COP": {"COP\u00a0{n}", "-COP\u00a0{n}"}, "EUR": {"EUR\u00a0{n}", "-EUR\u00a0{n}"}, "GBP": {"GBP\u00a0{n}", "-GBP\u00a0{n}"}, "INR": {"INR\u00a0{n}", "-INR\u00a0{n}"}, "JPY": {"JPY\u00a0{n}", "-JPY\u00a0{n}"}, "MXN": {"MXN\u00a0{n}", "-MXN\u00a0{n}"}, "USD": {"US$\u00a0{n}", "-US$\u00a0{n}"}},
	{"ARS": {"ARS\u00a0{n}", "-ARS\u00a0{n}"}, "AUD": {"AUD\u00a0{n}", "-AUD\u00a0{n}"}, "BRL": {"BRL\u00a0{n}", "-BRL\u00a0{n}"}, "CAD": {"CAD\u00a0{n}", "-CAD\u00a0{n}"}, "CHF": {"CHF\u00a0{n}", "-CHF\u00a0{n}"}, "CLP": {"CLP\u00a0{n}", "-CLP\u00a0{n}"}, "CNY": {"CNY\u00a0{n}", "-CNY\u00a0{n}"}, "COP": {"COP\u00a0{n}", "-COP\u00a0{n}"}, "EUR": {"EUR\u00a0{n}", "-EUR\u00a0{n}"}, "GBP": {"GBP\u00a0{n}", "-GBP\u00a0{n}"}, "INR": {"INR\u00a0{n}", "-INR\u00a0{n}"}, "JPY": {"JPY\u00a0{n}", "-JPY\u00a0{n}"}, "MXN": {"${n}", "-${n}"}, "USD": {"USD\u00a0{n}", "-USD\u00a0{n}"}},
	{"ARS": {"ARS\u00a0{n}", "ARS-{n}"}, "AUD": {"AUD\u00a0{n}", "AUD-{n}"}, "BRL": {"BRL\u00a0{n}", "BRL-{n}"}, "CAD": {"CAD\u00a0{n}", "CAD-{n}"}, "CHF": {"CHF\u00a0{n}", "CHF-{n}"}, "CLP": {"${n}", "$-{n}"}, "CNY": {"CNY\u00a0{n}", "CNY-{n}"}, "COP": {"COP\u00a0{n}", "COP-{n}"}, "EUR": {"EUR\u00a0{n}", "EUR-{n}"}, "GBP": {"GBP\u00a0{n}", "GBP-{n}"}, "INR": {"INR\u00a0{n}", "INR-{n}"}, "JPY": {"JPY\u00a0{n}", "JPY-{n}"}, "MXN": {"MXN\u00a0{n}", "MXN-{n}"}, "USD": {"US${n}", "US$-{n}"}},
	{"ARS": {"ARS\u00a0{n}", "-ARS\u00a0{n}"}, "AUD": {"AUD\u00a0{n}", "-AUD\u00a0{n}"}, "BRL": {"BRL\u00a0{n}", "-BRL\u00a0{n}"}, "CAD": {"CAD\u00a0{n}", "-CAD\u00a0{n}"}, "CHF": {"CHF\u00a0{n}", "-CHF\u00a0{n}"}, "CLP": {"CLP\u00a0{n}", "-CLP\u00a0{n}"}, "CNY": {"CNY\u00a0{n}", "-CNY\u00a0{n}"}, "COP": {"$\u00a0{n}", "-$\u00a0{n}"}, "EUR": {"EUR\u00a0{n}", "-EUR\u00a0{n}"}, "GBP": {"GBP\u00a0{n}", "-GBP\u00a0{n}"}, "INR": {"INR\u00a0{n}", "-INR\u00a0{n}"}, "JPY": {"JPY\u00a0{n}", "-JPY\u00a0{n}"}, "MXN": {"MXN\u00a0{n}", "-MXN\u00a0{n}"}, "USD": {"US$\u00a0{n}", "-US$\u00a0{n}"}},
	{"ARS": {"ARS\u00a0{n}", "-ARS\u00a0{n}"}, "AUD": {"AUD\u00a0{n}", "-AUD\u00a0{n}"}, "BRL": {"BRL\u00a0{n}", "-BRL\u00a0{n}"}, "CAD": {"CAD\u00a0{n}", "-CAD\u00a0{n}"}, "CHF": {"CHF\u00a0{n}", "-CHF\u00a0{n}"}, "CLP": {"CLP\u00a0{n}", "-CLP\u00a0{n}"}, "CNY": {"CNY\u00a0{n}", "-CNY\u00a0{n}"}, "COP": {"COP\u00a0{n}", "-COP\u00a0{n}"}, "EUR": {"EUR\u00a0{n}", "-EUR\u00a0{n}"}, "GBP": {"GBP\u00a0{n}", "-GBP\u00a0{n}"}, "INR": {"INR\u00a0{n}", "-INR\u00a0{n}"}, "JPY": {"\u00a5{n}", "-\u00a5{n}"}, "MXN": {"MXN\u00a0{n}", "-MXN\u00a0{n}"}, "USD": {"${n}", "-${n}"}},
	{"ARS": {"ARS\u00a0{n}", "-ARS\u00a0{n}"}, "AUD": {"AUD\u00a0{n}", "-AUD\u00a0{n}"}, "BRL": {"BRL\u00a0{n}", "-BRL\u00a0{n}"}, "CAD": {"CAD\u00a0{n}", "-CAD\u00a0{n}"}, "CHF": {"CHF\u00a0{n}", "-CHF\u00a0{n}"}, "CLP": {"CLP\u00a0{n}", "-CLP\u00a0{n}"}, "CNY": {"CNY\u00a0{n}", "-CNY\u00a0{n}"}, "COP": {"COP\u00a0{n}", "-COP\u00a0{n}"}, "EUR": {"EUR\u00a0{n}", "-EUR\u00a0{n}"}, "GBP": {"GBP\u00a0{n}", "-GBP\u00a0{n}"}, "INR": {"INR\u00a0{n}", "-INR\u00a0{n}"}, "JPY": {"JPY\u00a0{n}", "-JPY\u00a0{n}"}, "MXN": {"MXN\u00a0{n}", "-MXN\u00a0{n}"}, "USD": {"USD\u00a0{n}", "-USD\u00a0{n}"}},
	{"ARS": {"ARS\u00a0{n}", "-ARS\u00a0{n}"}, "AUD": {"AUD\u00a0{n}", "-AUD\u00a0{n}"}, "BRL": {"BRL\u00a0{n}", "-BRL\u00a0{n}"}, "CAD": {"CAD\u00a0{n}", "-CAD\u00a0{n}"}, "CHF": {"CHF\u00a0{n}", "-CHF\u00a0{n}"}, "CLP": {"CLP\u00a0{n}", "-CLP\u00a0{n}"}, "CNY": {"CNY\u00a0{n}", "-CNY\u00a0{n}"}, "COP": {"COP\u00a0{n}", "-COP\u00a0{n}"}, "EUR": {"EUR\u00a0{n}", "-EUR\u00a0{n}"}, "GBP": {"GBP\u00a0{n}", "-GBP\u00a0{n}"}, "INR": {"INR\u00a0{n}", "-INR\u00a0{n}"}, "JPY": {"JPY\u00a0{n}", "-JPY\u00a0{n}"}, "MXN": {"MXN\u00a0{n}", "-MXN\u00a0{n}"}, "USD": {"US$\u00a0{n}", "-US$\u00a0{n}"}},
	{"ARS": {"ARS\u00a0{n}", "ARS-{n}"}, "AUD": {"AUD\u00a0{n}", "AUD-{n}"}, "BRL": {"BRL\u00a0{n}", "BRL-{n}"}, "CAD": {"CAD\u00a0{n}", "CAD-{n}"}, "CHF": {"CHF\u00a0{n}", "CHF-{n}"}, "CLP": {"CLP\u00a0{n}", "CLP-{n}"}, "CNY": {"CNY\u00a0{n}", "CNY-{n}"}, "COP": {"COP\u00a0{n}", "COP-{n}"}, "EUR": {"EUR\u00a0{n}", "EUR-{n}"}, "GBP": {"GBP\u00a0{n}", "GBP-{n}"}, "INR": {"INR\u00a0{n}", "INR-{n}"}, "JPY": {"JPY\u00a0{n}", "JPY-{n}"}, "MXN": {"MXN\u00a0{n}", "MXN-{n}"}, "USD": {"USD\u00a0{n}", "USD-{n}"}},
	{"ARS": {"ARS\u00a0{n}", "ARS-{n}"}, "AUD": {"AUD\u00a0{n}", "AUD-{n}"}, "BRL": {"BRL\u00a0{n}", "BRL-{n}"}, "CAD": {"CAD\u00a0{n}", "CAD-{n}"}, "CHF": {"CHF\u00a0{n}", "CHF-{n}"}, "CLP": {"CLP\u00a0{n}", "CLP-{n}"}, "CNY": {"CNY\u00a0{n}", "CNY-{n}"}, "COP": {"COP\u00a0{n}", "COP-{n}"}, "EUR": {"EUR\u00a0{n}", "EUR-{n}"}, "GBP": {"GBP\u00a0{n}", "GBP-{n}"}, "INR": {"INR\u00a0{n}", "INR-{n}"}, "JPY": {"JPY\u00a0{n}", "JPY-{n}"}, "MXN": {"MXN\u00a0{n}", "MXN-{n}"}, "USD": {"${n}", "$-{n}"}},
	{"ARS": {"ARS\u00a0{n}", "ARS\u00a0-{n}"}, "AUD": {"AUD\u00a0{n}", "AUD\u00a0-{n}"}, "BRL": {"BRL\u00a0{n}", "BRL\u00a0-{n}"}, "CAD": {"CAD\u00a0{n}", "CAD\u00a0-{n}"}, "CHF": {"CHF\u00a0{n}", "CHF\u00a0-{n}"}, "CLP": {"CLP\u00a0{n}", "CLP\u00a0-{n}"}, "CNY": {"CNY\u00a0{n}", "CNY\u00a0-{n}"}, "COP": {"COP\u00a0{n}", "COP\u00a0-{n}"}, "EUR": {"EUR\u00a0{n}", "EUR\u00a0-{n}"}, "GBP": {"GBP\u00a0{n}", "GBP\u00a0-{n}"}, "INR": {"INR\u00a0{n}", "INR\u00a0-{n}"}, "JPY": {"JPY\u00a0{n}", "JPY\u00a0-{n}"}, "MXN": {"MXN\u00a0{n}", "MXN\u00a0-{n}"}, "USD": {"USD\u00a0{n}", "USD\u00a0-{n}"}},
	{"ARS": {"ARS\u00a0{n}", "-ARS\u00a0{n}"}, "AUD": {"AUD\u00a0{n}", "-AUD\u00a0{n}"}, "BRL": {"BRL\u00a0{n}", "-BRL\u00a0{n}"}, "CAD": {"CAD\u00a0{n}", "-CAD\u00a0{n}"}, "CHF": {"CHF\u00a0{n}", "-CHF\u00a0{n}"}, "CLP": {"CLP\u00a0{n}", "-CLP\u00a0{n}"}, "CNY": {"CNY\u00a0{n}", "-CNY\u00a0{n}"}, "COP": {"COP\u00a0{n}", "-COP\u00a0{n}"}, "EUR": {"EUR\u00a0{n}", "-EUR\u00a0{n}"}, "GBP": {"GBP\u00a0{n}", "-GBP\u00a0{n}"}, "INR": {"INR\u00a0{n}", "-INR\u00a0{n}"}, "JPY": {"JPY\u00a0{n}", "-JPY\u00a0{n}"}, "MXN": {"MXN\u00a0{n}", "-MXN\u00a0{n}"}, "USD": {"US${n}", "-US${n}"}},
	{"ARS": {"ARS\u00a0{n}", "-ARS\u00a0{n}"}, "AUD": {"AUD\u00a0{n}", "-AUD\u00a0{n}"}, "BRL": {"BRL\u00a0{n}", "-BRL\u00a0{n}"}, "CAD": {"CAD\u00a0{n}", "-CAD\u00a0{n}"}, "CHF": {"CHF\u00a0{n}", "-CHF\u00a0{n}"}, "CLP": {"CLP\u00a0{n}", "-CLP\u00a0{n}"}, "CNY": {"CNY\u00a0{n}", "-CNY\u00a0{n}"}, "COP": {"COP\u00a0{n}", "-COP\u00a0{n}"}, "EUR": {"EUR\u00a0{n}", "-EUR\u00a0{n}"}, "GBP": {"GBP\u00a0{n}", "-GBP\u00a0{n}"}, "INR": {"INR\u00a0{n}", "-INR\u00a0{n}"}, "JPY": {"JPY\u00a0{n}", "-JPY\u00a0{n}"}, "MXN": {"MXN\u00a0{n}", "-MXN\u00a0{n}"}, "USD": {"${n}", "-${n}"}},
	{"ARS": {"ARS\u00a0{n}", "-ARS\u00a0{n}"}, "AUD": {"AU$\u00a0{n}", "-AU$\u00a0{n}"}, "BRL": {"R$\u00a0{n}", "-R$\u00a0{n}"}, "CAD": {"CA$\u00a0{n}", "-CA$\u00a0{n}"}, "CHF": {"CHF\u00a0{n}", "-CHF\u00a0{n}"}, "CLP": {"CLP\u00a0{n}", "-CLP\u00a0{n}"}, "CNY": {"CN\u00a5\u00a0{n}", "-CN\u00a5\u00a0{n}"}, "COP": {"COP\u00a0{n}", "-COP\u00a0{n}"}, "EUR": {"\u20ac\u00a0{n}", "-\u20ac\u00a0{n}"}, "GBP": {"\u00a3\u00a0{n}", "-\u00a3\u00a0{n}"}, "INR": {"\u20b9\u00a0{n}", "-\u20b9\u00a0{n}"}, "JPY": {"JP\u00a5\u00a0{n}", "-JP\u00a5\u00a0{n}"}, "MXN": {"MX$\u00a0{n}", "-MX$\u00a0{n}"}, "USD": {"US$\u00a0{n}", "-US$\u00a0{n}"}},
	{"ARS": {"{n}\u00a0ARS", "-{n}\u00a0ARS"}, "AUD": {"{n}\u00a0AU$", "-{n}\u00a0AU$"}, "BRL": {"{n}\u00a0R$", "-{n}\u00a0R$"}, "CAD": {"{n}\u00a0CA$", "-{n}\u00a0CA$"}, "CHF": {"{n}\u00a0CHF", "-{n}\u00a0CHF"}, "CLP": {"{n}\u00a0CLP", "-{n}\u00a0CLP"}, "CNY": {"{n}\u00a0CN\u00a5", "-{n}\u00a0CN\u00a5"}, "COP": {"{n}\u00a0COP", "-{n}\u00a0COP"}, "EUR": {"{n}\u00a0\u20ac", "-{n}\u00a0\u20ac"}, "GBP": {"{n}\u00a0\u00a3", "-{n}\u00a0\u00a3"}, "INR": {"{n}\u00a0\u20b9", "-{n}\u00a0\u20b9"}, "JPY": {"{n}\u00a0JP\u00a5", "-{n}\u00a0JP\u00a5"}, "MXN": {"{n}\u00a0MX$", "-{n}\u00a0MX$"}, "USD": {"{n}\u00a0US$", "-{n}\u00a0US$"}},
	{"ARS": {"{n}\u00a0ARS", "-{n}\u00a0ARS"}, "AUD": {"{n}\u00a0AU$", "-{n}\u00a0AU$"}, "BRL": {"{n}\u00a0R$", "-{n}\u00a0R$"}, "CAD": {"{n}\u00a0CA$", "-{n}\u00a0CA$"}, "CHF": {"{n}\u00a0CHF", "-{n}\u00a0CHF"}, "CLP": {"{n}\u00a0CLP", "-{n}\u00a0CLP"}, "CNY": {"{n}\u00a0CN\u00a5", "-{n}\u00a0CN\u00a5"}, "COP": {"{n}\u00a0COP", "-{n}\u00a0COP"}, "EUR": {"{n}\u00a0\u20ac", "-{n}\u00a0\u20ac"}, "GBP": {"{n}\u00a0\u00a3", "-{n}\u00a0\u00a3"}, "INR": {"{n}\u00a0\u20b9", "-{n}\u00a0\u20b9"}, "JPY": {"{n}\u00a0\u00a5", "-{n}\u00a0\u00a5"}, "MXN": {"{n}\u00a0MX$", "-{n}\u00a0MX$"}, "USD": {"{n}\u00a0$", "-{n}\u00a0$"}},
	{"ARS": {"ARS\u00a0{n}", "-ARS\u00a0{n}"}, "AUD": {"AU$\u00a0{n}", "-AU$\u00a0{n}"}, "BRL": {"R$\u00a0{n}", "-R$\u00a0{n}"}, "CAD": {"CA$\u00a0{n}", "-CA$\u00a0{n}"}, "CHF": {"CHF\u00a0{n}", "-CHF\u00a0{n}"}, "CLP": {"CLP\u00a0{n}", "-CLP\u00a0{n}"}, "CNY": {"CN\u00a5\u00a0{n}", "-CN\u00a5\u00a0{n}"}, "COP": {"COP\u00a0{n}", "-COP\u00a0{n}"}, "EUR": {"\u20ac\u00a0{n}", "-\u20ac\u00a0{n}"}, "GBP": {"\u00a3\u00a0{n}", "-\u00a3\u00a0{n}"}, "INR": {"\u20b9\u00a0{n}", "-\u20b9\u00a0{n}"}, "JPY": {"\u00a5\u00a0{n}", "-\u00a5\u00a0{n}"}, "MXN": {"MX$\u00a0{n}", "-MX$\u00a0{n}"}, "USD": {"$\u00a0{n}", "-$\u00a0{n}"}},
	{"ARS": {"ARS\u00a0{n}", "ARS-{n}"}, "AUD": {"AU$\u00a0{n}", "AU$-{n}"}, "BRL": {"R$\u00a0{n}", "R$-{n}"}, "CAD": {"CA$\u00a0{n}", "CA$-{n}"}, "CHF": {"CHF\u00a0{n}", "CHF-{n}"}, "CLP": {"CLP\u00a0{n}", "CLP-{n}"}, "CNY": {"CN\u00a5\u00a0{n}", "CN\u00a5-{n}"}, "COP": {"COP\u00a0{n}", "COP-{n}"}, "EUR": {"EUR\u00a0{n}", "EUR-{n}"}, "GBP": {"\u00a3\u00a0{n}", "\u00a3-{n}"}, "INR": {"\u20b9\u00a0{n}", "\u20b9-{n}"}, "JPY": {"\u00a5\u00a0{n}", "\u00a5-{n}"}, "MXN": {"MX$\u00a0{n}", "MX$-{n}"}, "USD": {"$\u00a0{n}", "$-{n}"}},
	{"ARS": {"{n}\u00a0$AR", "-{n}\u00a0$AR"}, "AUD": {"{n}\u00a0$AU", "-{n}\u00a0$AU"}, "BRL": {"{n}\u00a0R$", "-{n}\u00a0R$"}, "CAD": {"{n}\u00a0$CA", "-{n}\u00a0$CA"}, "CHF": {"{n}\u00a0CHF", "-{n}\u00a0CHF"}, "CLP": {"{n}\u00a0$CL", "-{n}\u00a0$CL"}, "CNY": {"{n}\u00a0CNY", "-{n}\u00a0CNY"}, "COP": {"{n}\u00a0$CO", "-{n}\u00a0$CO"}, "EUR": {"{n}\u00a0\u20ac", "-{n}\u00a0\u20ac"}, "GBP": {"{n}\u00a0\u00a3GB", "-{n}\u00a0\u00a3GB"}, "INR": {"{n}\u00a0\u20b9", "-{n}\u00a0\u20b9"}, "JPY": {"{n}\u00a0JPY", "-{n}\u00a0JPY"}, "MXN": {"{n}\u00a0$MX", "-{n}\u00a0$MX"}, "USD": {"{n}\u00a0$US", "-{n}\u00a0$US"}},
	{"ARS": {"{n}\u00a0ARS", "-{n}\u00a0ARS"}, "AUD": {"{n}\u00a0$\u00a0AU", "-{n}\u00a0$\u00a0AU"}, "BRL": {"{n}\u00a0R$", "-{n}\u00a0R$"}, "CAD": {"{n}\u00a0$", "-{n}\u00a0$"}, "CHF": {"{n}\u00a0CHF", "-{n}\u00a0CHF"}, "CLP": {"{n}\u00a0CLP", "-{n}\u00a0CLP"}, "CNY": {"{n}\u00a0CN\u00a5", "-{n}\u00a0CN\u00a5"}, "COP": {"{n}\u00a0COP", "-{n}\u00a0COP"}, "EUR": {"{n}\u00a0\u20ac", "-{n}\u00a0\u20ac"}, "GBP": {"{n}\u00a0\u00a3", "-{n}\u00a0\u00a3"}, "INR": {"{n}\u00a0INR", "-{n}\u00a0INR"}, "JPY": {"{n}\u00a0\u00a5", "-{n}\u00a0\u00a5"}, "MXN": {"{n}\u00a0MXN", "-{n}\u00a0MXN"}, "USD": {"{n}\u00a0$\u00a0US", "-{n}\u00a0$\u00a0US"}},
	{"CLP": {"{n}\u00a0$CL", "-{n}\u00a0$CL"}, "COP": {"{n}\u00a0$CO", "-{n}\u00a0$CO"}, "JPY": {"{n}\u00a0JPY", "-{n}\u00a0JPY"}},
	{"ARS": {"{n}\u00a0ARS", "-{n}\u00a0ARS"}, "AUD": {"{n}\u00a0A$", "-{n}\u00a0A$"}, "BRL": {"{n}\u00a0BRL", "-{n}\u00a0BRL"}, "CAD": {"{n}\u00a0CA$", "-{n}\u00a0CA$"}, "CHF": {"{n}\u00a0CHF", "-{n}\u00a0CHF"}, "CLP": {"{n}\u00a0CLP", "-{n}\u00a0CLP"}, "CNY": {"{n}\u00a0CN\u00a5", "-{n}\u00a0CN\u00a5"}, "COP": {"{n}\u00a0COP", "-{n}\u00a0COP"}, "EUR": {"{n}\u00a0\u20ac", "-{n}\u00a0\u20ac"}, "GBP": {"{n}\u00a0\u00a3", "-{n}\u00a0\u00a3"}, "INR": {"{n}\u00a0INR", "-{n}\u00a0INR"}, "JPY": {"{n}\u00a0JPY", "-{n}\u00a0JPY"}, "MXN": {"{n}\u00a0MXN", "-{n}\u00a0MXN"}, "USD": {"{n}\u00a0USD", "-{n}\u00a0USD"}},
	{"ARS": {"ARS\u00a0{n}", "ARS\u00a0-{n}"}, "AUD": {"AU$\u00a0{n}", "AU$\u00a0-{n}"}, "BRL": {"R$\u00a0{n}", "R$\u00a0-{n}"}, "CAD": {"C$\u00a0{n}", "C$\u00a0-{n}"}, "CHF": {"CHF\u00a0{n}", "CHF\u00a0-{n}"}, "CLP": {"CLP\u00a0{n}", "CLP\u00a0-{n}"}, "CNY": {"CN\u00a5\u00a0{n}", "CN\u00a5\u00a0-{n}"}, "COP": {"COP\u00a0{n}", "COP\u00a0-{n}"}, "EUR": {"\u20ac\u00a0{n}", "\u20ac\u00a0-{n}"}, "GBP": {"\u00a3\u00a0{n}", "\u00a3\u00a0-{n}"}, "INR": {"\u20b9\u00a0{n}", "\u20b9\u00a0-{n}"}, "JPY": {"JP\u00a5\u00a0{n}", "JP\u00a5\u00a0-{n}"}, "MXN": {"MX$\u00a0{n}", "MX$\u00a0-{n}"}, "USD": {"US$\u00a0{n}", "US$\u00a0-{n}"}},
	{"ARS": {"{n}\u00a0ARS", "-{n}\u00a0ARS"}, "AUD": {"{n}\u00a0A$", "-{n}\u00a0A$"}, "BRL": {"{n}\u00a0R$", "-{n}\u00a0R$"}, "CAD": {"{n}\u00a0CA$", "-{n}\u00a0CA$"}, "CHF": {"{n}\u00a0CHF", "-{n}\u00a0CHF"}, "CLP": {"{n}\u00a0CLP", "-{n}\u00a0CLP"}, "CNY": {"{n}\u00a0CN\u00a5", "-{n}\u00a0CN\u00a5"}, "COP": {"{n}\u00a0COP", "-{n}\u00a0COP"}, "EUR": {"{n}\u00a0\u20ac", "-{n}\u00a0\u20ac"}, "GBP": {"{n}\u00a0\u00a3", "-{n}\u00a0\u00a3"}, "INR": {"{n}\u00a0\u20b9", "-{n}\u00a0\u20b9"}, "JPY": {"{n}\u00a0\u00a5", "-{n}\u00a0\u00a5"}, "MXN": {"{n}\u00a0MX$", "-{n}\u00a0MX$"}, "USD": {"{n}\u00a0$", "-{n}\u00a0$"}},
	{"ARS": {"{n}\u00a0ARS", "-{n}\u00a0ARS"}, "AUD": {"{n}\u00a0AUD", "-{n}\u00a0AUD"}, "BRL": {"{n}\u00a0BRL", "-{n}\u00a0BRL"}, "CAD": {"{n}\u00a0CAD", "-{n}\u00a0CAD"}, "CHF": {"{n}\u00a0CHF", "-{n}\u00a0CHF"}, "CLP": {"{n}\u00a0CLP", "-{n}\u00a0CLP"}, "CNY": {"{n}\u00a0CNY", "-{n}\u00a0CNY"}, "COP": {"{n}\u00a0COP", "-{n}\u00a0COP"}, "EUR": {"{n}\u00a0EUR", "-{n}\u00a0EUR"}, "GBP": {"{n}\u00a0GBP", "-{n}\u00a0GBP"}, "INR": {"{n}\u00a0INR", "-{n}\u00a0INR"}, "JPY": {"{n}\u00a0\u00a5", "-{n}\u00a0\u00a5"}, "MXN": {"{n}\u00a0MXN", "-{n}\u00a0MXN"}, "USD": {"{n}\u00a0USD", "-{n}\u00a0USD"}},
	{"ARS": {"{n}\u00a0ARS", "-{n}\u00a0ARS"}, "AUD": {"{n}\u00a0AUD", "-{n}\u00a0AUD"}, "BRL": {"{n}\u00a0R$", "-{n}\u00a0R$"}, "CAD": {"{n}\u00a0CAD", "-{n}\u00a0CAD"}, "CHF": {"{n}\u00a0CHF", "-{n}\u00a0CHF"}, "CLP": {"{n}\u00a0CLP", "-{n}\u00a0CLP"}, "CNY": {"{n}\u00a0CNY", "-{n}\u00a0CNY"}, "COP": {"{n}\u00a0COP", "-{n}\u00a0COP"}, "EUR": {"{n}\u00a0\u20ac", "-{n}\u00a0\u20ac"}, "GBP": {"{n}\u00a0GBP", "-{n}\u00a0GBP"}, "INR": {"{n}\u00a0INR", "-{n}\u00a0INR"}, "JPY": {"{n}\u00a0JPY", "-{n}\u00a0JPY"}, "MXN": {"{n}\u00a0MXN", "-{n}\u00a0MXN"}, "USD": {"{n}\u00a0USD", "-{n}\u00a0USD"}},
	{"ARS": {"{n}\u00a0ARS", "\u2212{n}\u00a0ARS"}, "AUD": {"{n}\u00a0AUD", "\u2212{n}\u00a0AUD"}, "BRL": {"{n}\u00a0BR$", "\u2212{n}\u00a0BR$"}, "CAD": {"{n}\u00a0CA$", "\u2212{n}\u00a0CA$"}, "CHF": {"{n}\u00a0CHF", "\u2212{n}\u00a0CHF"}, "CLP": {"{n}\u00a0CLP", "\u2212{n}\u00a0CLP"}, "CNY": {"{n}\u00a0CNY", "\u2212{n}\u00a0CNY"}, "COP": {"{n}\u00a0COP", "\u2212{n}\u00a0COP"}, "EUR": {"{n}\u00a0\u20ac", "\u2212{n}\u00a0\u20ac"}, "GBP": {"{n}\u00a0GBP", "\u2212{n}\u00a0GBP"}, "INR": {"{n}\u00a0INR", "\u2212{n}\u00a0INR"}, "JPY": {"{n}\u00a0JPY", "\u2212{n}\u00a0JPY"}, "MXN": {"{n}\u00a0MX$", "\u2212{n}\u00a0MX$"}, "USD": {"{n}\u00a0US$", "\u2212{n}\u00a0US$"}},
	{"ARS": {"{n}\u00a0ARS", "\u2212{n}\u00a0ARS"}, "AUD": {"{n}\u00a0AUD", "\u2212{n}\u00a0AUD"}, "BRL": {"{n}\u00a0BRL", "\u2212{n}\u00a0BRL"}, "CAD": {"{n}\u00a0CAD", "\u2212{n}\u00a0CAD"}, "CHF": {"{n}\u00a0CHF", "\u2212{n}\u00a0CHF"}, "CLP": {"{n}\u00a0CLP", "\u2212{n}\u00a0CLP"}, "CNY": {"{n}\u00a0CNY", "\u2212{n}\u00a0CNY"}, "COP": {"{n}\u00a0COP", "\u2212{n}\u00a0COP"}, "EUR": {"{n}\u00a0\u20ac", "\u2212{n}\u00a0\u20ac"}, "GBP": {"{n}\u00a0\u00a3", "\u2212{n}\u00a0\u00a3"}, "INR": {"{n}\u00a0INR", "\u2212{n}\u00a0INR"}, "JPY": {"{n}\u00a0JPY", "\u2212{n}\u00a0JPY"}, "MXN": {"{n}\u00a0MXN", "\u2212{n}\u00a0MXN"}, "USD": {"{n}\u00a0USD", "\u2212{n}\u00a0USD"}},
	{"ARS": {"{n}\u00a0ARS", "\u2212{n}\u00a0ARS"}, "AUD": {"{n}\u00a0AUD", "\u2212{n}\u00a0AUD"}, "BRL": {"{n}\u00a0BRL", "\u2212{n}\u00a0BRL"}, "CAD": {"{n}\u00a0CAD", "\u2212{n}\u00a0CAD"}, "CHF": {"{n}\u00a0CHF", "\u2212{n}\u00a0CHF"}, "CLP": {"{n}\u00a0CLP", "\u2212{n}\u00a0CLP"}, "CNY": {"{n}\u00a0CNY", "\u2212{n}\u00a0CNY"}, "COP": {"{n}\u00a0COP", "\u2212{n}\u00a0COP"}, "EUR": {"{n}\u00a0\u20ac", "\u2212{n}\u00a0\u20ac"}, "GBP": {"{n}\u00a0\u00a3", "\u2212{n}\u00a0\u00a3"}, "INR": {"{n}\u00a0INR", "\u2212{n}\u00a0INR"}, "JPY": {"{n}\u00a0\u00a5", "\u2212{n}\u00a0\u00a5"}, "MXN": {"{n}\u00a0MXN", "\u2212{n}\u00a0MXN"}, "USD": {"{n}\u00a0$", "\u2212{n}\u00a0$"}},
	{"ARS": {"{n}\u00a0ARS", "-{n}\u00a0ARS"}, "AUD": {"{n}\u00a0AU$", "-{n}\u00a0AU$"}, "BRL": {"{n}\u00a0R$", "-{n}\u00a0R$"}, "CAD": {"{n}\u00a0CA$", "-{n}\u00a0CA$"}, "CHF": {"{n}\u00a0CHF", "-{n}\u00a0CHF"}, "CLP": {"{n}\u00a0CLP", "-{n}\u00a0CLP"}, "CNY": {"{n}\u00a0CN\u00a5", "-{n}\u00a0CN\u00a5"}, "COP": {"{n}\u00a0COP", "-{n}\u00a0COP"}, "EUR": {"{n}\u00a0\u20ac", "-{n}\u00a0\u20ac"}, "GBP": {"{n}\u00a0\u00a3", "-{n}\u00a0\u00a3"}, "INR": {"{n}\u00a0INR", "-{n}\u00a0INR"}, "JPY": {"{n}\u00a0JP\u00a5", "-{n}\u00a0JP\u00a5"}, "MXN": {"{n}\u00a0MX$", "-{n}\u00a0MX$"}, "USD": {"{n}\u00a0US$", "-{n}\u00a0US$"}},
	{"ARS": {"ARS\u00a0{n}", "-ARS\u00a0{n}"}, "AUD": {"AU${n}", "-AU${n}"}, "BRL": {"R${n}", "-R${n}"}, "CAD": {"CA${n}", "-CA${n}"}, "CHF": {"CHF\u00a0{n}", "-CHF\u00a0{n}"}, "CLP": {"CLP\u00a0{n}", "-CLP\u00a0{n}"}, "CNY": {"CN\u00a5{n}", "-CN\u00a5{n}"}, "COP": {"COP\u00a0{n}", "-COP\u00a0{n}"}, "EUR": {"\u20ac{n}", "-\u20ac{n}"}, "GBP": {"\u00a3{n}", "-\u00a3{n}"}, "INR": {"\u20b9{n}", "-\u20b9{n}"}, "JPY": {"\u00a5{n}", "-\u00a5{n}"}, "MXN": {"MX${n}", "-MX${n}"}, "USD": {"${n}", "-${n}"}},
	{"ARS": {"ARS\u00a0{n}", "-ARS\u00a0{n}"}, "AUD": {"A${n}", "-A${n}"}, "BRL": {"R${n}", "-R${n}"}, "CAD": {"CA${n}", "-CA${n}"}, "CHF": {"CHF\u00a0{n}", "-CHF\u00a0{n}"}, "CLP": {"CLP\u00a0{n}", "-CLP\u00a0{n}"}, "CNY": {"\u5143\u00a0{n}", "-\u5143\u00a0{n}"}, "COP": {"COP\u00a0{n}", "-COP\u00a0{n}"}, "EUR": {"\u20ac{n}", "-\u20ac{n}"}, "GBP": {"\u00a3{n}", "-\u00a3{n}"}, "INR": {"\u20b9{n}", "-\u20b9{n}"}, "JPY": {"\uffe5{n}", "-\uffe5{n}"}, "MXN": {"MX${n}", "-MX${n}"}, "USD": {"${n}", "-${n}"}},
	{"ARS": {"ARS\u00a0{n}", "-ARS\u00a0{n}"}, "AUD": {"AU${n}", "-AU${n}"}, "BRL": {"R${n}", "-R${n}"}, "CAD": {"CA${n}", "-CA${n}"}, "CHF": {"CHF\u00a0{n}", "-CHF\u00a0{n}"}, "CLP": {"CLP\u00a0{n}", "-CLP\u00a0{n}"}, "CNY": {"\u00a5{n}", "-\u00a5{n}"}, "COP": {"COP\u00a0{n}", "-COP\u00a0{n}"}, "EUR": {"\u20ac{n}", "-\u20ac{n}"}, "GBP": {"\u00a3{n}", "-\u00a3{n}"}, "INR": {"\u20b9{n}", "-\u20b9{n}"}, "JPY": {"JP\u00a5{n}", "-JP\u00a5{n}"}, "MXN": {"MX${n}", "-MX${n}"}, "USD": {"US${n}", "-US${n}"}},
	{"ARS": {"ARS\u00a0{n}", "-ARS\u00a0{n}"}, "AUD": {"AU${n}", "-AU${n}"}, "BRL": {"R${n}", "-R${n}"}, "CAD": {"CA${n}", "-CA${n}"}, "CHF": {"CHF\u00a0{n}", "-CHF\u00a0{n}"}, "CLP": {"CLP\u00a0{n}", "-CLP\u00a0{n}"}, "CNY": {"CN\u00a5{n}", "-CN\u00a5{n}"}, "COP": {"COP\u00a0{n}", "-COP\u00a0{n}"}, "EUR": {"\u20ac{n}", "-\u20ac{n}"}, "GBP": {"\u00a3{n}", "-\u00a3{n}"}, "INR": {"\u20b9{n}", "-\u20b9{n}"}, "JPY": {"JP\u00a5{n}", "-JP\u00a5{n}"}, "MXN": {"MX${n}", "-MX${n}"}, "USD": {"US${n}", "-US${n}"}},
	{"ARS": {"ARS\u00a0{n}", "-ARS\u00a0{n}"}, "AUD": {"AU${n}", "-AU${n}"}, "BRL": {"R${n}", "-R${n}"}, "CAD": {"CA${n}", "-CA${n}"}, "CHF": {"CHF\u00a0{n}", "-CHF\u00a0{n}"}, "CLP": {"CLP\u00a0{n}", "-CLP\u00a0{n}"}, "CNY": {"CN\u00a5{n}", "-CN\u00a5{n}"}, "COP": {"COP\u00a0{n}", "-COP\u00a0{n}"}, "EUR": {"\u20ac{n}", "-\u20ac{n}"}, "GBP": {"\u00a3{n}", "-\u00a3{n}"}, "INR": {"Rs\u00a0{n}", "-Rs\u00a0{n}"}, "JPY": {"JP\u00a5{n}", "-JP\u00a5{n}"}, "MXN": {"MX${n}", "-MX${n}"}, "USD": {"US${n}", "-US${n}"}},
	{"ARS": {"{n}\u00a0ARS", "-{n}\u00a0ARS"}, "AUD": {"{n}\u00a0AU$", "-{n}\u00a0AU$"}, "BRL": {"{n}\u00a0BRL", "-{n}\u00a0BRL"}, "CAD": {"{n}\u00a0CAD", "-{n}\u00a0CAD"}, "CHF": {"{n}\u00a0CHF", "-{n}\u00a0CHF"}, "CLP": {"{n}\u00a0CLP", "-{n}\u00a0CLP"}, "CNY": {"{n}\u00a0CNY", "-{n}\u00a0CNY"}, "COP": {"{n}\u00a0COP", "-{n}\u00a0COP"}, "EUR": {"{n}\u00a0\u20ac", "-{n}\u00a0\u20ac"}, "GBP": {"{n}\u00a0\u00a3", "-{n}\u00a0\u00a3"}, "INR": {"{n}\u00a0\u20b9", "-{n}\u00a0\u20b9"}, "JPY": {"{n}\u00a0\u00a5", "-{n}\u00a0\u00a5"}, "MXN": {"{n}\u00a0MXN", "-{n}\u00a0MXN"}, "USD": {"{n}\u00a0USD", "-{n}\u00a0USD"}},
	{"ARS": {"{n}\u00a0ARS", "-{n}\u00a0ARS"}, "AUD": {"{n}\u00a0AUD", "-{n}\u00a0AUD"}, "BRL": {"{n}\u00a0BRL", "-{n}\u00a0BRL"}, "CAD": {"{n}\u00a0CAD", "-{n}\u00a0CAD"}, "CHF": {"{n}\u00a0CHF", "-{n}\u00a0CHF"}, "CLP": {"{n}\u00a0CLP", "-{n}\u00a0CLP"}, "CNY": {"{n}\u00a0CNY", "-{n}\u00a0CNY"}, "COP": {"{n}\u00a0COP", "-{n}\u00a0COP"}, "EUR": {"{n}\u00a0EUR", "-{n}\u00a0EUR"}, "GBP": {"{n}\u00a0GBP", "-{n}\u00a0GBP"}, "INR": {"{n}\u00a0INR", "-{n}\u00a0INR"}, "JPY": {"{n}\u00a0JPY", "-{n}\u00a0JPY"}, "MXN": {"{n}\u00a0MXN", "-{n}\u00a0MXN"}, "USD": {"{n}\u00a0USD", "-{n}\u00a0USD"}},
	{"ARS": {"{n}\u00a0ARS", "-{n}\u00a0ARS"}, "AUD": {"{n}\u00a0A$", "-{n}\u00a0A$"}, "BRL": {"{n}\u00a0R$", "-{n}\u00a0R$"}, "CAD": {"{n}\u00a0CA$", "-{n}\u00a0CA$"}, "CHF": {"{n}\u00a0CHF", "-{n}\u00a0CHF"}, "CLP": {"{n}\u00a0CLP", "-{n}\u00a0CLP"}, "CNY": {"{n}\u00a0CN\u00a5", "-{n}\u00a0CN\u00a5"}, "COP": {"{n}\u00a0COP", "-{n}\u00a0COP"}, "EUR": {"{n}\u00a0\u20ac", "-{n}\u00a0\u20ac"}, "GBP": {"{n}\u00a0\u00a3", "-{n}\u00a0\u00a3"}, "INR": {"{n}\u00a0\u20b9", "-{n}\u00a0\u20b9"}, "JPY": {"{n}\u00a0JP\u00a5", "-{n}\u00a0JP\u00a5"}, "MXN": {"{n}\u00a0MX$", "-{n}\u00a0MX$"}, "USD": {"{n}\u00a0$", "-{n}\u00a0$"}},
	{"ARS": {"\u200f{n}\u00a0\u200fARS", "\u200f\u200e-{n}\u00a0\u200fARS"}, "AUD": {"\u200f{n}\u00a0\u200fA$", "\u200f\u200e-{n}\u00a0\u200fA$"}, "BRL": {"\u200f{n}\u00a0\u200fR$", "\u200f\u200e-{n}\u00a0\u200fR$"}, "CAD": {"\u200f{n}\u00a0\u200fCA$", "\u200f\u200e-{n}\u00a0\u200fCA$"}, "CHF": {"\u200f{n}\u00a0\u200fCHF", "\u200f\u200e-{n}\u00a0\u200fCHF"}, "CLP": {"\u200f{n}\u00a0\u200fCLP", "\u200f\u200e-{n}\u00a0\u200fCLP"}, "CNY": {"\u200f{n}\u00a0\u200f\u200eCN\u00a5\u200e", "\u200f\u200e-{n}\u00a0\u200f\u200eCN\u00a5\u200e"}, "COP": {"\u200f{n}\u00a0\u200fCOP", "\u200f\u200e-{n}\u00a0\u200fCOP"}, "EUR": {"\u200f{n}\u00a0\u200f\u20ac", "\u200f\u200e-{n}\u00a0\u200f\u20ac"}, "GBP": {"\u200f{n}\u00a0\u200f\u00a3", "\u200f\u200e-{n}\u00a0\u200f\u00a3"}, "INR": {"\u200f{n}\u00a0\u200f\u20b9", "\u200f\u200e-{n}\u00a0\u200f\u20b9"}, "JPY": {"\u200f{n}\u00a0\u200f\u00a5", "\u200f\u200e-{n}\u00a0\u200f\u00a5"}, "MXN": {"\u200f{n}\u00a0\u200fMX$", "\u200f\u200e-{n}\u00a0\u200fMX$"}, "USD": {"\u200f{n}\u00a0\u200f$", "\u200f\u200e-{n}\u00a0\u200f$"}},
	{"ARS": {"\u200f{n}\u00a0ARS", "\u200f\u200e-{n}\u00a0ARS"}, "AUD": {"\u200f{n}\u00a0AU$", "\u200f\u200e-{n}\u00a0AU$"}, "BRL": {"\u200f{n}\u00a0R$", "\u200f\u200e-{n}\u00a0R$"}, "CAD": {"\u200f{n}\u00a0CA$", "\u200f\u200e-{n}\u00a0CA$"}, "CHF": {"\u200f{n}\u00a0CHF", "\u200f\u200e-{n}\u00a0CHF"}, "CLP": {"\u200f{n}\u00a0CLP", "\u200f\u200e-{n}\u00a0CLP"}, "CNY": {"\u200f{n}\u00a0CN\u00a5", "\u200f\u200e-{n}\u00a0CN\u00a5"}, "COP": {"\u200f{n}\u00a0COP", "\u200f\u200e-{n}\u00a0COP"}, "EUR": {"\u200f{n}\u00a0\u20ac", "\u200f\u200e-{n}\u00a0\u20ac"}, "GBP": {"\u200f{n}\u00a0UK\u00a3", "\u200f\u200e-{n}\u00a0UK\u00a3"}, "INR": {"\u200f{n}\u00a0\u20b9", "\u200f\u200e-{n}\u00a0\u20b9"}, "JPY": {"\u200f{n}\u00a0JP\u00a5", "\u200f\u200e-{n}\u00a0JP\u00a5"}, "MXN": {"\u200f{n}\u00a0MX$", "\u200f\u200e-{n}\u00a0MX$"}, "USD": {"\u200f{n}\u00a0US$", "\u200f\u200e-{n}\u00a0US$"}},
}

// godeCurDigits are the fraction digits of the currencies without 2.
var godeCurDigits = map[string]int{"CLP": 0, "COP": 0, "JPY": 0}
`}
}
