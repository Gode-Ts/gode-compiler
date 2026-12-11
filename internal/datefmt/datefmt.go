// Package datefmt holds how each locale writes dates, read from Node's ICU
// by gen.mjs: for each set of options of toLocaleDateString and its kin, a
// template whose fields the generated code fills in.
//
// A template is text with fields between \x01 marks: Y and y (the year,
// whole or its last two digits), M and MM (the month's number), N<i> (the
// month's name from name list i), d and dd, W<i> (the weekday's name), the
// hour as H (0-23), k (1-24), h (1-12) or K (0-11), doubled when padded to
// two digits, m and m2, s and s2, and A<i> (AM and PM from name list i).
package datefmt

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"sync"
)

//go:embed datefmt.json.gz
var raw []byte

type data struct {
	Node      string           `json:"node"`
	ICU       string           `json:"icu"`
	Locales   []string         `json:"locales"`
	Combos    []string         `json:"combos"`
	Templates []string         `json:"templates"`
	Names     [][]string       `json:"names"`
	Table     map[string][]int `json:"table"`
	combo     map[string]int
}

var load = sync.OnceValue(func() *data {
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		panic(err)
	}
	b, err := io.ReadAll(zr)
	if err != nil {
		panic(err)
	}
	var d data
	if err := json.Unmarshal(b, &d); err != nil {
		panic(err)
	}
	d.combo = map[string]int{}
	for i, k := range d.Combos {
		d.combo[k] = i
	}
	return &d
})

// Resolve finds the locale of the table a tag such as es-AR, es_AR.UTF-8
// or es names: itself, or its language.
func Resolve(tag string) (string, bool) {
	d := load()
	if i := strings.IndexAny(tag, ".@"); i >= 0 {
		tag = tag[:i]
	}
	parts := strings.Split(strings.ReplaceAll(tag, "_", "-"), "-")
	lang := strings.ToLower(parts[0])
	if lang == "" {
		return "", false
	}
	if len(parts) > 1 {
		region := parts[1]
		if len(region) == 2 {
			region = strings.ToUpper(region)
		}
		if _, ok := d.Table[lang+"-"+region]; ok {
			return lang + "-" + region, true
		}
	}
	if _, ok := d.Table[lang]; ok {
		return lang, true
	}
	return "", false
}

// Locales lists the locales of the table.
func Locales() []string {
	out := append([]string(nil), load().Locales...)
	sort.Strings(out)
	return out
}

// Template is how loc writes dates with the options key, from Key.
func Template(loc, key string) (string, bool) {
	d := load()
	i, ok := d.combo[key]
	row := d.Table[loc]
	if !ok || row == nil || row[i] == 0 {
		return "", false
	}
	return d.Templates[row[i]], true
}

// Names is name list i.
func Names(i int) []string { return load().Names[i] }

// NameRefs lists the name lists a template reads.
func NameRefs(t string) []int {
	var out []int
	for i, f := range strings.Split(t, "\x01") {
		if i%2 == 1 && len(f) > 1 && (f[0] == 'N' || f[0] == 'W' || f[0] == 'A') {
			n, _ := strconv.Atoi(f[1:])
			out = append(out, n)
		}
	}
	return out
}

// The kinds of call, for the options a call adds when none are given.
const (
	DateString = iota // toLocaleDateString: the date
	TimeString        // toLocaleTimeString: the time
	String            // toLocaleString: the date and the time
	Format            // Intl.DateTimeFormat: the date
)

var order = []string{"weekday", "year", "month", "day", "hour", "minute", "second", "hour12"}

var values = map[string][]string{
	"weekday": {"short", "long"}, "year": {"numeric", "2-digit"}, "month": {"numeric", "2-digit", "short", "long"},
	"day": {"numeric", "2-digit"}, "hour": {"numeric", "2-digit"}, "minute": {"numeric", "2-digit"}, "second": {"numeric", "2-digit"},
	"dateStyle": {"full", "long", "medium", "short"}, "timeStyle": {"medium", "short"}, "hour12": {"true", "false"},
}

// Key names the options of a call of kind, opts as written (timeZone left
// out), with those the call adds, as the table does.
func Key(kind int, opts map[string]string) (string, error) {
	for k, v := range opts {
		vals, ok := values[k]
		if !ok {
			return "", fmt.Errorf("the option %s is not supported", k)
		}
		if !contains(vals, v) {
			return "", fmt.Errorf("%s: %q is not supported; use %s", k, v, strings.Join(vals, ", "))
		}
	}
	o := map[string]string{}
	for k, v := range opts {
		o[k] = v
	}
	if o["dateStyle"] != "" || o["timeStyle"] != "" {
		for _, f := range order[:7] {
			if o[f] != "" {
				return "", fmt.Errorf("dateStyle and timeStyle cannot be used with %s", f)
			}
		}
		switch {
		case kind == DateString && o["timeStyle"] != "":
			return "", fmt.Errorf("a date alone takes no timeStyle")
		case kind == TimeString && o["dateStyle"] != "":
			return "", fmt.Errorf("a time alone takes no dateStyle")
		}
		key := ""
		for _, f := range []string{"dateStyle", "timeStyle", "hour12"} {
			if o[f] != "" && (f != "hour12" || o["timeStyle"] != "") {
				key += "," + f + "=" + o[f]
			}
		}
		return key[1:], nil
	}
	has := func(fs ...string) bool {
		for _, f := range fs {
			if o[f] != "" {
				return true
			}
		}
		return false
	}
	date := []string{"weekday", "year", "month", "day"}
	time := []string{"hour", "minute", "second"}
	need := false
	switch kind {
	case DateString:
		need = !has(date...)
	case TimeString:
		need = !has(time...)
	default:
		need = !has(append(date, time...)...)
	}
	if need && kind != TimeString {
		o["year"], o["month"], o["day"] = "numeric", "numeric", "numeric"
	}
	if need && (kind == TimeString || kind == String) {
		o["hour"], o["minute"], o["second"] = "numeric", "numeric", "numeric"
	}
	if !has(time...) {
		delete(o, "hour12")
	}
	var parts []string
	for _, f := range order {
		if o[f] != "" {
			parts = append(parts, f+"="+o[f])
		}
	}
	key := strings.Join(parts, ",")
	if _, ok := load().combo[key]; !ok {
		return "", fmt.Errorf("these options are not supported together: %s (the time fields go hour, minute, second, from hour on)", key)
	}
	return key, nil
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if x == y {
			return true
		}
	}
	return false
}
