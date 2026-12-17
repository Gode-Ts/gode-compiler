package gen

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/jsregex"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// Regular expressions run on Go's regexp, with JavaScript's semantics on
// top: the pattern syntax translated (internal/jsregex), lastIndex, the
// global loops of exec, match, replace and split, which advance past
// empty matches as JavaScript does, indices in UTF-16 code units, and
// match arrays that carry index, input and groups.

func init() {
	src := jsregex.Source
	src = src[strings.Index(src, "\n)\n")+3:]
	bt := jsregex.BacktrackSource
	bt = bt[strings.Index(bt, "\n)\n")+3:]
	helperDefs["godeRxTranslate"] = helperDef{imports: []string{"errors", "strconv", "strings", "unicode/utf8"}, deps: []string{"godeRxBacktrack"}, code: src}
	helperDefs["godeRxBacktrack"] = helperDef{imports: []string{"errors", "regexp", "strconv", "strings", "unicode/utf8"}, code: bt}
	helperDefs["godeReplaceStr"] = helperDef{imports: []string{"strings", "unicode/utf8"}, deps: []string{"godeRxExpand", "godeU16Len"}, code: godeReplaceStrCode}
	helperDefs["godeRxExpand"] = helperDef{imports: []string{"strings"}, deps: []string{"godeRecord"}, code: godeRxExpandCode}
	helperDefs["godeU16Len"] = helperDef{imports: []string{"unicode/utf8"}, code: godeU16LenCode}
	helperDefs["godeRxGroupPtr"] = helperDef{deps: []string{"godeRegExp"}, code: `
// godeRxGroupPtr is group i of a match, nil when it did not take part.
func godeRxGroupPtr(m []string, i int) *string {
	if godeRxUnset(m, i) {
		return nil
	}
	return &m[i]
}`}
	helperDefs["godeRegExp"] = helperDef{imports: []string{"regexp", "regexp/syntax", "strconv", "strings", "sync", "unicode/utf8"}, deps: []string{"godeRxTranslate", "godeRecord", "godeRxExpand", "godeU16Len", "godeNamedError"}, code: godeRegExpCode}
}

const godeU16LenCode = `
// godeU16Len is the length of s in UTF-16 code units.
func godeU16Len(s string) int {
	n := 0
	for i := 0; i < len(s); {
		c := s[i]
		if c < utf8.RuneSelf {
			n++
			i++
			continue
		}
		r, w := utf8.DecodeRuneInString(s[i:])
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
		i += w
	}
	return n
}

`

const godeRxExpandCode = `
// godeRxExpand is the text of a replacement for the match m at the byte
// offset at of s: $$, $&, $\` + "`" + `, $', $n, $nn and $<name>.
func godeRxExpand(repl string, m []string, s string, at int, g *godeRecord[string]) string {
	if !strings.Contains(repl, "$") {
		return repl
	}
	var b strings.Builder
	for i := 0; i < len(repl); i++ {
		c := repl[i]
		if c != '$' || i+1 >= len(repl) {
			b.WriteByte(c)
			continue
		}
		next := repl[i+1]
		switch {
		case next == '$':
			b.WriteByte('$')
			i++
		case next == '&':
			b.WriteString(m[0])
			i++
		case next == '` + "`" + `':
			b.WriteString(s[:at])
			i++
		case next == '\'':
			b.WriteString(s[at+len(m[0]):])
			i++
		case next >= '0' && next <= '9':
			n := int(next - '0')
			if i+2 < len(repl) && repl[i+2] >= '0' && repl[i+2] <= '9' {
				if nn := n*10 + int(repl[i+2]-'0'); nn >= 1 && nn < len(m) {
					b.WriteString(m[nn])
					i += 2
					continue
				}
			}
			if n >= 1 && n < len(m) {
				b.WriteString(m[n])
				i++
				continue
			}
			b.WriteByte('$')
		case next == '<' && g != nil:
			end := strings.IndexByte(repl[i+2:], '>')
			if end < 0 {
				b.WriteByte('$')
				continue
			}
			if v, ok := g.Lookup(repl[i+2 : i+2+end]); ok {
				b.WriteString(v)
			}
			i += 2 + end
		default:
			b.WriteByte('$')
		}
	}
	return b.String()
}

`

const godeReplaceStrCode = `
// godeReplaceStr is s.replace(pattern, text) and s.replaceAll(pattern,
// text) of a string pattern, with the $ patterns of the text.
func godeReplaceStr(s, pattern, repl string, all bool) string {
	return godeReplaceStrFunc(s, pattern, func(m string, at float64, in string) string {
		return godeRxExpand(repl, []string{m}, s, godeU16Byte(s, int(at)), nil)
	}, all)
}

// godeU16Byte turns the UTF-16 index u of s into a byte offset.
func godeU16Byte(s string, u int) int {
	b := 0
	for at := 0; at < u && b < len(s); {
		r, w := utf8.DecodeRuneInString(s[b:])
		if r >= 0x10000 {
			at += 2
		} else {
			at++
		}
		b += w
	}
	return b
}

// godeReplaceStrFunc is s.replace(pattern, fn) and s.replaceAll(pattern,
// fn) of a string pattern.
func godeReplaceStrFunc(s, pattern string, fn func(m string, at float64, in string) string, all bool) string {
	var b strings.Builder
	last, at16 := 0, 0
	for from := 0; from <= len(s); {
		i := strings.Index(s[from:], pattern)
		if i < 0 {
			break
		}
		i += from
		at16 += godeU16Len(s[last:i])
		b.WriteString(s[last:i])
		b.WriteString(fn(pattern, float64(at16), s))
		at16 += godeU16Len(pattern)
		last = i + len(pattern)
		if !all {
			break
		}
		from = last
		if pattern == "" {
			if from >= len(s) {
				break
			}
			_, w := utf8.DecodeRuneInString(s[from:])
			b.WriteString(s[from : from+w])
			at16 += godeU16Len(s[from : from+w])
			from += w
			last = from
		}
	}
	b.WriteString(s[last:])
	return b.String()
}
`

const godeRegExpCode = `
// godeRxCompiled is a pattern compiled once and shared by every RegExp
// object made from it.
type godeRxCompiled struct {
	re      *regexp.Regexp
	bt      *godeRxBT
	ctx     bool
	once    sync.Once
	wrap    *regexp.Regexp
	names   []string
	named   bool
	global  bool
	unicode bool
}

var godeRxCache sync.Map

// godeRegExp is a JavaScript RegExp object.
type godeRegExp struct {
	LastIndex float64
	source    string
	flags     string
	c         *godeRxCompiled
	// at caches where the last search ended, to turn UTF-16 indices
	// into byte offsets without counting from the start each time.
	atStr  string
	atByte int
	atU16  int
}

func godeRxCompile(pattern, flags string) (*godeRxCompiled, error) {
	key := flags + "/" + pattern
	if c, ok := godeRxCache.Load(key); ok {
		return c.(*godeRxCompiled), nil
	}
	info, err := godeRxTranslate(pattern, flags)
	if err == godeRxErrBacktrack {
		// Lookaround or backreferences: the backtracking matcher.
		bt, err := godeRxParseBT(pattern, flags)
		if err != nil {
			return nil, err
		}
		c := &godeRxCompiled{bt: bt, ctx: true, names: bt.names, global: strings.Contains(flags, "g"), unicode: strings.Contains(flags, "u")}
		for _, n := range c.names {
			c.named = c.named || n != ""
		}
		godeRxCache.Store(key, c)
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	re, err := regexp.Compile(info.Go)
	if err != nil {
		return nil, err
	}
	c := &godeRxCompiled{re: re, ctx: info.Context, names: re.SubexpNames(), global: strings.Contains(flags, "g"), unicode: strings.Contains(flags, "u")}
	for _, n := range c.names {
		c.named = c.named || n != ""
	}
	godeRxCache.Store(key, c)
	return c, nil
}

// godeRxFrom is new RegExp(pattern, flags) of strings checked when the
// program was compiled.
func godeRxFrom(pattern, flags string) *godeRegExp {
	r, err := godeRxNew(pattern, flags)
	if err != nil {
		panic(err)
	}
	return r
}

// godeRxGlobal is the error of matchAll and replaceAll given a RegExp that
// is not global.
func godeRxGlobal(r *godeRegExp, msg string) error {
	if !r.c.global {
		return &godeNamedError{"TypeError", msg}
	}
	return nil
}

// godeRxArg is argument i of a replace function: group i, or "" past
// the groups.
func godeRxArg(m []string, i int) string {
	if i < len(m) {
		return m[i]
	}
	return ""
}

// godeRxLimit is the limit of split: ToUint32.
func godeRxLimit(v float64) int {
	if v != v || v == 0 {
		return 0
	}
	u := uint32(int64(v))
	if v < 0 {
		u = uint32(int64(v) + 1<<32)
	}
	return int(u)
}

// godeRxLit is the value of a regular expression literal, checked when
// the program was compiled.
func godeRxLit(pattern, flags string) *godeRegExp {
	c, err := godeRxCompile(pattern, flags)
	if err != nil {
		panic(err)
	}
	return &godeRegExp{source: pattern, flags: flags, c: c}
}

// godeRxNew is new RegExp(pattern, flags).
func godeRxNew(pattern, flags string) (*godeRegExp, error) {
	c, err := godeRxCompile(pattern, flags)
	if err != nil {
		if strings.HasPrefix(err.Error(), "Invalid flags") {
			return nil, err
		}
		msg := err.Error()
		if se, ok := err.(*syntax.Error); ok {
			switch se.Code {
			case syntax.ErrMissingParen:
				msg = "Unterminated group"
			case syntax.ErrUnexpectedParen:
				msg = "Unmatched ')'"
			case syntax.ErrMissingBracket:
				msg = "Unterminated character class"
			case syntax.ErrMissingRepeatArgument:
				msg = "Nothing to repeat"
			case syntax.ErrInvalidCharRange:
				msg = "Range out of order in character class"
			case syntax.ErrInvalidRepeatSize:
				msg = "numbers out of order in {} quantifier"
			case syntax.ErrTrailingBackslash:
				msg = "\\ at end of pattern"
			}
		}
		return nil, &godeNamedError{"SyntaxError", "Invalid regular expression: /" + pattern + "/" + flags + ": " + msg}
	}
	order := ""
	for _, f := range "dgimsuvy" {
		if strings.ContainsRune(flags, f) {
			order += string(f)
		}
	}
	return &godeRegExp{source: godeRxSource(pattern), flags: order, c: c}, nil
}

// godeRxSource is the source of new RegExp(pattern): slashes and line
// terminators escaped, and (?:) for an empty pattern.
func godeRxSource(p string) string {
	if p == "" {
		return "(?:)"
	}
	var b strings.Builder
	class, escaped := false, false
	for _, r := range p {
		switch {
		case escaped:
			escaped = false
		case r == '\\':
			escaped = true
		case r == '[':
			class = true
		case r == ']':
			class = false
		case r == '/' && !class:
			b.WriteByte('\\')
		}
		switch r {
		case '\n':
			b.WriteString("\\n")
		case '\r':
			b.WriteString("\\r")
		case ' ':
			b.WriteString("\\u2028")
		case ' ':
			b.WriteString("\\u2029")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (r *godeRegExp) Source() string { return r.source }
func (r *godeRegExp) Flags() string  { return r.flags }
func (r *godeRegExp) Has(f string) bool {
	return strings.Contains(r.flags, f)
}
func (r *godeRegExp) String() string { return "/" + r.source + "/" + r.flags }

// GodeRx is how console.log writes a RegExp.
func (r *godeRegExp) GodeRx() string { return r.String() }

// MarshalJSON writes {}, as JSON.stringify writes a RegExp.
func (r *godeRegExp) MarshalJSON() ([]byte, error) { return []byte("{}"), nil }

// byteAt turns the UTF-16 index u of s into a byte offset, rounded up to
// the start of a character.
func (r *godeRegExp) byteAt(s string, u int) int {
	b, at := 0, 0
	if r.atStr == s && r.atU16 <= u {
		b, at = r.atByte, r.atU16
	}
	for at < u && b < len(s) {
		c, w := utf8.DecodeRuneInString(s[b:])
		if c >= 0x10000 {
			at += 2
		} else {
			at++
		}
		b += w
	}
	return b
}

// u16At turns the byte offset b of s into a UTF-16 index, and remembers
// it for byteAt.
func (r *godeRegExp) u16At(s string, b int) int {
	from, at := 0, 0
	if r.atStr == s && r.atByte <= b {
		from, at = r.atByte, r.atU16
	}
	at += godeU16Len(s[from:b])
	r.atStr, r.atByte, r.atU16 = s, b, at
	return at
}

// find returns the match that starts at the byte offset off or after it,
// as byte offsets of the match and its groups, or nil.
func (r *godeRegExp) find(s string, off int) []int {
	c := r.c
	if c.bt != nil {
		if off > len(s) {
			return nil
		}
		return c.bt.find(s, off)
	}
	switch {
	case off > len(s):
		return nil
	case off == 0:
		return c.re.FindStringSubmatchIndex(s)
	case !c.ctx:
		loc := c.re.FindStringSubmatchIndex(s[off:])
		for i := range loc {
			if loc[i] >= 0 {
				loc[i] += off
			}
		}
		return loc
	}
	// ^, \b and \B look at the text before where the search starts: run
	// on it from the character before, which the match may not take.
	c.once.Do(func() {
		c.wrap = regexp.MustCompile("^(?s:.)(?s:.*?)(" + c.re.String() + ")")
	})
	_, w := utf8.DecodeLastRuneInString(s[:off])
	from := off - w
	loc := c.wrap.FindStringSubmatchIndex(s[from:])
	if loc == nil {
		return nil
	}
	loc = loc[2:]
	for i := range loc {
		if loc[i] >= 0 {
			loc[i] += from
		}
	}
	return loc
}

// advance is the byte offset after an empty match at b.
func godeRxAdvance(s string, b int) int {
	if b >= len(s) {
		return b + 1
	}
	_, w := utf8.DecodeRuneInString(s[b:])
	return b + w
}

const (
	godeRxMagic = "\x00godeRxMatch"
	// godeRxUnsetMagic marks the result of split, which only says which
	// of its strings are undefined.
	godeRxUnsetMagic = "\x00godeRxUnset"
)

// array makes the match array of loc: its strings, and after them, past
// its length, its index, input, which groups did not take part and the
// names of the groups.
func (r *godeRegExp) array(s string, loc []int) []string {
	n := len(loc) / 2
	out := make([]string, n, n+5)
	unset := make([]byte, n)
	for i := 0; i < n; i++ {
		unset[i] = '0'
		if loc[2*i] < 0 {
			unset[i] = '1'
			continue
		}
		out[i] = s[loc[2*i]:loc[2*i+1]]
	}
	names := ""
	if r.c.named {
		names = strings.Join(r.c.names, "\x00")
	}
	meta := out[:n+5]
	meta[n] = godeRxMagic
	meta[n+1] = strconv.Itoa(r.u16At(s, loc[0]))
	meta[n+2] = s
	meta[n+3] = string(unset)
	meta[n+4] = names
	return out
}

// godeRxMeta reads what array put after a match array, or reports that m
// is not one.
func godeRxMeta(m []string) ([]string, bool) {
	if cap(m)-len(m) < 5 {
		return nil, false
	}
	meta := m[len(m) : len(m)+5]
	if meta[0] != godeRxMagic || len(meta[3]) != len(m) {
		return nil, false
	}
	return meta, true
}

// godeRxElem is match[i] as string | undefined: undefined past the end
// and where the group did not take part.
func godeRxElem(m []string, i int) *string {
	if i >= len(m) {
		return nil
	}
	if meta, ok := godeRxMeta(m); ok && meta[3][i] == '1' {
		return nil
	}
	v := m[i]
	return &v
}

// godeRxIndex is match.index.
func godeRxIndex(m []string) float64 {
	if meta, ok := godeRxMeta(m); ok {
		n, _ := strconv.Atoi(meta[1])
		return float64(n)
	}
	return 0
}

// godeRxInput is match.input.
func godeRxInput(m []string) string {
	if meta, ok := godeRxMeta(m); ok {
		return meta[2]
	}
	return ""
}

// godeRxUnset reports whether group i of a match did not take part in it.
func godeRxUnset(m []string, i int) bool {
	meta, ok := godeRxMeta(m)
	return ok && meta[3][i] == '1'
}

// godeRxGroups is match.groups: undefined (nil) without named groups.
func godeRxGroups(m []string) *godeRecord[string] {
	meta, ok := godeRxMeta(m)
	if !ok || meta[4] == "" {
		return nil
	}
	g := godeNewRecord[string]()
	g.nullProto = true
	for i, name := range strings.Split(meta[4], "\x00") {
		if name == "" {
			continue
		}
		g.Set(name, m[i])
		if meta[3][i] == '1' {
			if g.undef == nil {
				g.undef = map[string]bool{}
			}
			g.undef[name] = true
		}
	}
	return g
}

func godeRxToLength(v float64) int {
	if !(v > 0) {
		return 0
	}
	if v > 1<<53 {
		return 1 << 53
	}
	return int(v)
}

// exec is RegExp.prototype.exec as byte offsets: the match from
// lastIndex, which a global RegExp moves past it.
func (r *godeRegExp) exec(s string) []int {
	if !r.c.global {
		return r.find(s, 0)
	}
	u := godeRxToLength(r.LastIndex)
	if u > godeU16Len(s) {
		r.LastIndex = 0
		return nil
	}
	loc := r.find(s, r.byteAt(s, u))
	if loc == nil {
		r.LastIndex = 0
		return nil
	}
	r.LastIndex = float64(r.u16At(s, loc[1]))
	return loc
}

// Exec is re.exec(s): the match array, or nil for null.
func (r *godeRegExp) Exec(s string) []string {
	loc := r.exec(s)
	if loc == nil {
		return nil
	}
	return r.array(s, loc)
}

// Test is re.test(s).
func (r *godeRegExp) Test(s string) bool {
	return r.exec(s) != nil
}

// all is every match from the start, for a global match, replace or
// split, moving past empty matches; it leaves lastIndex at 0.
func (r *godeRegExp) all(s string) [][]int {
	var out [][]int
	for off := 0; off <= len(s); {
		loc := r.find(s, off)
		if loc == nil {
			break
		}
		out = append(out, loc)
		off = loc[1]
		if loc[1] == loc[0] {
			off = godeRxAdvance(s, off)
		}
	}
	r.LastIndex = 0
	return out
}

// godeRxMatch is s.match(re).
func godeRxMatch(s string, r *godeRegExp) []string {
	if !r.c.global {
		return r.Exec(s)
	}
	locs := r.all(s)
	if len(locs) == 0 {
		return nil
	}
	out := make([]string, len(locs))
	for i, loc := range locs {
		out[i] = s[loc[0]:loc[1]]
	}
	return out
}

// godeRxMatchAll is s.matchAll(re): it reads the matches of a copy of re
// as it goes.
func godeRxMatchAll(s string, r *godeRegExp) func() ([]string, bool) {
	cp := &godeRegExp{LastIndex: r.LastIndex, source: r.source, flags: r.flags, c: r.c}
	done := false
	return func() ([]string, bool) {
		if done {
			return nil, false
		}
		loc := cp.exec(s)
		if loc == nil {
			done = true
			return nil, false
		}
		if loc[0] == loc[1] {
			cp.LastIndex = float64(cp.u16At(s, godeRxAdvance(s, loc[1])))
		}
		return cp.array(s, loc), true
	}
}

// godeRxSearch is s.search(re).
func godeRxSearch(s string, r *godeRegExp) float64 {
	loc := r.find(s, 0)
	if loc == nil {
		return -1
	}
	return float64(r.u16At(s, loc[0]))
}

// godeRxReplace is s.replace(re, text) and s.replaceAll(re, text).
func godeRxReplace(s string, r *godeRegExp, repl string, all bool) string {
	return godeRxReplaceFunc(s, r, func(m []string, at float64, in string, g *godeRecord[string]) string {
		return godeRxExpand(repl, m, s, r.byteAt(s, int(at)), g)
	}, all)
}

// godeRxReplaceFunc is s.replace(re, fn) and s.replaceAll(re, fn).
func godeRxReplaceFunc(s string, r *godeRegExp, fn func(m []string, at float64, in string, g *godeRecord[string]) string, all bool) string {
	var locs [][]int
	if r.c.global {
		locs = r.all(s)
	} else if loc := r.exec(s); loc != nil {
		locs = [][]int{loc}
	}
	var b strings.Builder
	last := 0
	for _, loc := range locs {
		m := r.array(s, loc)
		b.WriteString(s[last:loc[0]])
		b.WriteString(fn(m, godeRxIndex(m), s, godeRxGroups(m)))
		last = loc[1]
	}
	b.WriteString(s[last:])
	return b.String()
}

// godeRxSplit is s.split(re, limit), with lim < 0 for no limit.
func godeRxSplit(s string, r *godeRegExp, lim int) []string {
	out, unset := godeRxSplitUnset(s, r, lim)
	if !strings.Contains(unset, "1") {
		return out
	}
	n := len(out)
	m := make([]string, n, n+5)
	copy(m, out)
	meta := m[:n+5]
	meta[n] = godeRxUnsetMagic
	meta[n+3] = unset
	return m
}

func godeRxSplitUnset(s string, r *godeRegExp, lim int) ([]string, string) {
	out := []string{}
	var unset []byte
	push := func(v string, u bool) {
		out = append(out, v)
		if u {
			unset = append(unset, '1')
		} else {
			unset = append(unset, '0')
		}
	}
	if lim == 0 {
		return out, ""
	}
	if s == "" {
		if loc := r.find(s, 0); loc != nil && loc[0] == 0 {
			return out, ""
		}
		return []string{s}, "0"
	}
	p := 0
	for q := 0; q < len(s); {
		loc := r.find(s, q)
		if loc == nil || loc[0] >= len(s) {
			break
		}
		if loc[1] == p {
			q = godeRxAdvance(s, loc[0])
			continue
		}
		push(s[p:loc[0]], false)
		if len(out) == lim {
			return out, string(unset)
		}
		for i := 2; i < len(loc); i += 2 {
			v := ""
			if loc[i] >= 0 {
				v = s[loc[i]:loc[i+1]]
			}
			push(v, loc[i] < 0)
			if len(out) == lim {
				return out, string(unset)
			}
		}
		p = loc[1]
		q = p
	}
	push(s[p:], false)
	return out, string(unset)
}
`

// regexNew writes new RegExp(pattern, flags).
func (g *gen) regexNew(e *syntax.NewExpr) string {
	g.helper("godeRegExp")
	args := g.seq(len(e.Args), func(i int) string { return g.expr(e.Args[i]) })
	if len(args) == 1 {
		args = append(args, `""`)
	}
	if g.typeOf(e).Rx != nil {
		return "godeRxFrom(" + args[0] + ", " + args[1] + ")"
	}
	return g.checkErr("godeRxNew("+args[0]+", "+args[1]+")", &check.Func{Result: check.RegExpT, Throws: true})
}

// regexMember writes a property of a RegExp or of a match array.
func (g *gen) regexMember(x, name string) string {
	switch name {
	case "regexp.source":
		return x + ".Source()"
	case "regexp.flags":
		return x + ".Flags()"
	case "match.index":
		return "godeRxIndex(" + x + ")"
	case "match.input":
		return "godeRxInput(" + x + ")"
	case "match.groups":
		return "godeRxGroups(" + x + ")"
	}
	flag := map[string]string{"global": "g", "ignoreCase": "i", "multiline": "m", "dotAll": "s", "unicode": "u", "unicodeSets": "v", "sticky": "y", "hasIndices": "d"}[strings.TrimPrefix(name, "regexp.")]
	return x + ".Has(" + strconv.Quote(flag) + ")"
}

// regexCall writes the methods of a RegExp, and the string methods given
// one.
func (g *gen) regexCall(e *syntax.CallExpr, name string) string {
	g.helper("godeRegExp")
	recv := e.Fn.(*syntax.MemberExpr).X
	all := append([]syntax.Expr{recv}, e.Args...)
	fnArg := -1
	if strings.HasSuffix(name, "Fn") {
		fnArg = 2 // after the receiver and the pattern
	}
	args := g.seq(len(all), func(i int) string {
		if i == fnArg {
			return g.replaceFunc(e)
		}
		return g.expr(all[i])
	})
	method := name[strings.IndexByte(name, '.')+1:]
	needGlobal := func(msg string) {
		if g.typeOf(e.Args[0]).Rx == nil {
			g.checkErr("godeRxGlobal("+args[1]+", "+strconv.Quote(msg)+")", &check.Func{Result: check.Void, Throws: true})
		}
	}
	switch name {
	case "regexp.test":
		return args[0] + ".Test(" + args[1] + ")"
	case "regexp.exec":
		return args[0] + ".Exec(" + args[1] + ")"
	case "regexp.toString":
		return args[0] + ".String()"
	case "rx.match":
		return "godeRxMatch(" + args[0] + ", " + args[1] + ")"
	case "rx.matchAll":
		needGlobal("String.prototype.matchAll called with a non-global RegExp argument")
		return "godeRxMatchAll(" + args[0] + ", " + args[1] + ")"
	case "rx.search":
		return "godeRxSearch(" + args[0] + ", " + args[1] + ")"
	case "rx.split":
		lim := "-1"
		if len(args) == 3 {
			lim = "godeRxLimit(" + args[2] + ")"
		}
		return "godeRxSplit(" + args[0] + ", " + args[1] + ", " + lim + ")"
	case "rx.replace", "rx.replaceAll", "rx.replaceFn", "rx.replaceAllFn":
		all := strings.HasPrefix(method, "replaceAll")
		if all {
			needGlobal("replaceAll must be called with a global RegExp")
		}
		fn := "godeRxReplace"
		if fnArg >= 0 {
			fn = "godeRxReplaceFunc"
		}
		return fn + "(" + args[0] + ", " + args[1] + ", " + args[2] + ", " + strconv.FormatBool(all) + ")"
	case "string.replace", "string.replaceAll", "string.replaceFn", "string.replaceAllFn":
		g.helper("godeReplaceStr")
		all := strings.HasPrefix(method, "replaceAll")
		fn := "godeReplaceStr"
		if fnArg >= 0 {
			fn = "godeReplaceStrFunc"
		}
		return fn + "(" + args[0] + ", " + args[1] + ", " + args[2] + ", " + strconv.FormatBool(all) + ")"
	}
	panic("gen: unsupported RegExp call " + name)
}

// replaceFunc writes the function given to replace as the function the
// helpers call: with the match array, its index, the input and the
// groups, it calls the program's function with as many of them as it
// takes.
func (g *gen) replaceFunc(e *syntax.CallExpr) string {
	arrow := e.Args[1].(*syntax.ArrowFunc)
	fnType := g.typeOf(arrow).Func
	f := g.temp()
	g.line("%s := %s", f, g.arrow(arrow, nil))
	n := len(fnType.Params)
	if g.typeOf(e.Args[0]).Kind != check.KRegExp {
		// A string pattern: (match, offset, string).
		args := []string{"m", "at", "in"}[:n]
		return fmt.Sprintf("func(m string, at float64, in string) string { return %s(%s) }", f, strings.Join(args, ", "))
	}
	rx := g.typeOf(e.Args[0]).Rx
	args := make([]string, n)
	for i := range args {
		switch {
		case i == 0:
			args[i] = "m[0]"
		case rx == nil:
			args[i] = fmt.Sprintf("godeRxArg(m, %d)", i)
		case i <= rx.Groups && fnType.Params[i].Kind == check.KNullable:
			g.helper("godeRxGroupPtr")
			args[i] = fmt.Sprintf("godeRxGroupPtr(m, %d)", i)
		case i <= rx.Groups:
			args[i] = fmt.Sprintf("m[%d]", i)
		case i == rx.Groups+1:
			args[i] = "at"
		case i == rx.Groups+2:
			args[i] = "in"
		default:
			args[i] = "g"
		}
	}
	return fmt.Sprintf("func(m []string, at float64, in string, g *godeRecord[string]) string { return %s(%s) }", f, strings.Join(args, ", "))
}
