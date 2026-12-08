package jsregex

// This file is copied into the programs godec writes, with translate.go:
// a backtracking matcher for the patterns Go's regexp cannot run, those
// with lookahead, lookbehind or backreferences. Their structure (groups,
// alternatives, repeats, assertions) is matched here, and each character
// test is the Go translation of its atom, so classes, escapes, the i flag
// and \p{...} mean what they mean in the other patterns.

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// godeRxErrBacktrack is what translating a pattern reports when Go's
// regexp cannot run it but the backtracking matcher can.
var godeRxErrBacktrack = errors.New("lookahead, lookbehind and backreferences need the backtracking matcher")

// godeRxNode is a part of a pattern: kind is 'c' (a character test), 's'
// (a sequence), 'a' (alternatives), 'q' (a repeat), 'g' (a capturing
// group), 'L' (a lookaround), 'r' (a backreference), or an assertion '^',
// '$', 'b' or 'B'.
type godeRxNode struct {
	kind     byte
	kids     []*godeRxNode
	pred     func(rune) bool
	min, max int // of a repeat; max < 0 has no bound
	lazy     bool
	group    int    // of a group or a backreference
	name     string // of a backreference by name, until resolved
	ahead    bool   // of a lookaround
	neg      bool
	glo, ghi int // the groups in a repeat, cleared at each repetition
	width    int // of a lookbehind: the most bytes it can take, or < 0
}

// godeRxBT is a pattern compiled for the backtracking matcher.
type godeRxBT struct {
	root   *godeRxNode
	groups int
	names  []string
	icase  bool
	multi  bool
}

type godeRxParser struct {
	src     string
	i       int
	unicode bool
	icase   bool
	dotAll  bool
	groups  int
	total   int
	names   []string
	refs    []*godeRxNode
}

// godeRxParseBT compiles a pattern for the backtracking matcher.
func godeRxParseBT(pattern, flags string) (*godeRxBT, error) {
	p := &godeRxParser{src: pattern, unicode: strings.Contains(flags, "u"), icase: strings.Contains(flags, "i"), dotAll: strings.Contains(flags, "s"), names: []string{""}}
	p.total = godeRxCountGroups(pattern)
	root, err := p.alt()
	if err != nil {
		return nil, err
	}
	if p.i < len(p.src) {
		return nil, errors.New("Unmatched ')'")
	}
	for _, r := range p.refs {
		for g, n := range p.names {
			if n == r.name && n != "" {
				r.group = g
			}
		}
		if r.group == 0 {
			return nil, errors.New("Invalid named capture referenced")
		}
	}
	return &godeRxBT{root: root, groups: p.groups, names: p.names, icase: p.icase, multi: strings.Contains(flags, "m")}, nil
}

// godeRxCountGroups counts the capturing groups of a pattern, which a
// backreference to a later group needs to know of.
func godeRxCountGroups(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '[':
			for i++; i < len(s) && s[i] != ']'; i++ {
				if s[i] == '\\' {
					i++
				}
			}
		case '(':
			rest := s[i+1:]
			if !strings.HasPrefix(rest, "?") || strings.HasPrefix(rest, "?<") && !strings.HasPrefix(rest, "?<=") && !strings.HasPrefix(rest, "?<!") {
				n++
			}
		}
	}
	return n
}

func (p *godeRxParser) alt() (*godeRxNode, error) {
	var alts []*godeRxNode
	for {
		seq, err := p.seq()
		if err != nil {
			return nil, err
		}
		alts = append(alts, seq)
		if p.i < len(p.src) && p.src[p.i] == '|' {
			p.i++
			continue
		}
		break
	}
	if len(alts) == 1 {
		return alts[0], nil
	}
	return &godeRxNode{kind: 'a', kids: alts}, nil
}

func (p *godeRxParser) seq() (*godeRxNode, error) {
	n := &godeRxNode{kind: 's'}
	for p.i < len(p.src) && p.src[p.i] != '|' && p.src[p.i] != ')' {
		g0 := p.groups
		t, repeatable, err := p.term()
		if err != nil {
			return nil, err
		}
		q, err := p.quant()
		if err != nil {
			return nil, err
		}
		if q != nil {
			if !repeatable {
				return nil, errors.New("Nothing to repeat")
			}
			q.kids, q.glo, q.ghi = []*godeRxNode{t}, g0+1, p.groups+1
			t = q
		}
		n.kids = append(n.kids, t)
	}
	return n, nil
}

func (p *godeRxParser) quant() (*godeRxNode, error) {
	if p.i >= len(p.src) {
		return nil, nil
	}
	q := &godeRxNode{kind: 'q', max: -1}
	switch p.src[p.i] {
	case '*':
		p.i++
	case '+':
		q.min = 1
		p.i++
	case '?':
		q.max = 1
		p.i++
	case '{':
		n, ok := godeRxBraces(p.src[p.i:])
		if !ok {
			return nil, nil
		}
		lo, hi, comma := strings.Cut(p.src[p.i+1:p.i+n-1], ",")
		q.min, _ = strconv.Atoi(lo)
		switch {
		case !comma:
			q.max = q.min
		case hi != "":
			q.max, _ = strconv.Atoi(hi)
		}
		if q.min > 1000 || q.max > 1000 {
			return nil, errors.New("a repeat count above 1000 is not supported")
		}
		if q.max >= 0 && q.max < q.min {
			return nil, errors.New("numbers out of order in {} quantifier")
		}
		p.i += n
	default:
		return nil, nil
	}
	if p.i < len(p.src) && p.src[p.i] == '?' {
		q.lazy = true
		p.i++
	}
	return q, nil
}

// term reads one part of a sequence, and whether a repeat may follow it.
func (p *godeRxParser) term() (*godeRxNode, bool, error) {
	c, w := utf8.DecodeRuneInString(p.src[p.i:])
	switch c {
	case '(':
		rest := p.src[p.i+1:]
		var node *godeRxNode
		repeatable := true
		switch {
		case strings.HasPrefix(rest, "?:"):
			p.i += 3
			node = &godeRxNode{kind: 's'}
		case strings.HasPrefix(rest, "?=") || strings.HasPrefix(rest, "?!"):
			node = &godeRxNode{kind: 'L', ahead: true, neg: rest[1] == '!'}
			p.i += 3
			repeatable = false
		case strings.HasPrefix(rest, "?<=") || strings.HasPrefix(rest, "?<!"):
			node = &godeRxNode{kind: 'L', neg: rest[2] == '!'}
			p.i += 4
			repeatable = false
		case strings.HasPrefix(rest, "?<"):
			end := strings.IndexByte(rest, '>')
			if end < 0 {
				return nil, false, errors.New("Invalid capture group name")
			}
			p.groups++
			p.names = append(p.names, rest[2:end])
			node = &godeRxNode{kind: 'g', group: p.groups}
			p.i += end + 2
		case strings.HasPrefix(rest, "?"):
			return nil, false, errors.New("Invalid group")
		default:
			p.groups++
			p.names = append(p.names, "")
			node = &godeRxNode{kind: 'g', group: p.groups}
			p.i++
		}
		inner, err := p.alt()
		if err != nil {
			return nil, false, err
		}
		if p.i >= len(p.src) || p.src[p.i] != ')' {
			return nil, false, errors.New("Unterminated group")
		}
		p.i++
		if node.kind == 's' {
			return inner, true, nil
		}
		node.kids = []*godeRxNode{inner}
		if node.kind == 'L' && !node.ahead {
			node.width = godeRxWidth(inner)
		}
		return node, repeatable, nil
	case '^', '$':
		p.i++
		return &godeRxNode{kind: byte(c)}, false, nil
	case '*', '+', '?':
		return nil, false, errors.New("Nothing to repeat")
	case '\\':
		if p.i+1 < len(p.src) {
			switch d := p.src[p.i+1]; {
			case d == 'b' || d == 'B':
				p.i += 2
				return &godeRxNode{kind: d}, false, nil
			case d >= '1' && d <= '9':
				j := p.i + 1
				for j < len(p.src) && p.src[j] >= '0' && p.src[j] <= '9' {
					j++
				}
				if n, _ := strconv.Atoi(p.src[p.i+1 : j]); n <= p.total {
					p.i = j
					return &godeRxNode{kind: 'r', group: n}, true, nil
				}
				return nil, false, errors.New("octal escapes are not supported")
			case d == 'k' && p.i+2 < len(p.src) && p.src[p.i+2] == '<':
				end := strings.IndexByte(p.src[p.i:], '>')
				if end < 0 {
					return nil, false, errors.New("Invalid named reference")
				}
				r := &godeRxNode{kind: 'r', name: p.src[p.i+3 : p.i+end]}
				p.refs = append(p.refs, r)
				p.i += end + 1
				return r, true, nil
			}
		}
		out, n, _, err := godeRxEscape(p.src[p.i:], false, p.unicode)
		if err != nil {
			return nil, false, err
		}
		p.i += n
		return p.char(out)
	case '[':
		out, n, err := godeRxClass(p.src[p.i:], p.unicode)
		if err != nil {
			return nil, false, err
		}
		p.i += n
		return p.char(out)
	case '.':
		p.i++
		if p.dotAll {
			return p.char(`(?s:.)`)
		}
		return p.char(`[^\n\r\x{2028}\x{2029}]`)
	case '{':
		if _, ok := godeRxBraces(p.src[p.i:]); ok {
			return nil, false, errors.New("Nothing to repeat")
		}
	}
	p.i += w
	return p.char(regexpQuote(string(c)))
}

// char is a test of one character, by the Go pattern of its atom.
func (p *godeRxParser) char(goText string) (*godeRxNode, bool, error) {
	pat := goText
	if p.icase {
		pat = "(?i)" + pat
	}
	re, err := regexp.Compile(`^(?:` + pat + `)$`)
	if err != nil {
		return nil, false, err
	}
	var ascii [128]bool
	for r := range ascii {
		ascii[r] = re.MatchString(string(rune(r)))
	}
	pred := func(r rune) bool {
		if r < 128 {
			return ascii[r]
		}
		return re.MatchString(string(r))
	}
	return &godeRxNode{kind: 'c', pred: pred}, true, nil
}

// godeRxWidth is the most bytes n can take, or -1 when it has no bound.
func godeRxWidth(n *godeRxNode) int {
	switch n.kind {
	case 'c':
		return utf8.UTFMax
	case 's', 'g':
		w := 0
		for _, k := range n.kids {
			kw := godeRxWidth(k)
			if kw < 0 {
				return -1
			}
			w += kw
		}
		return w
	case 'a':
		w := 0
		for _, k := range n.kids {
			kw := godeRxWidth(k)
			if kw < 0 {
				return -1
			}
			w = max(w, kw)
		}
		return w
	case 'q':
		kw := godeRxWidth(n.kids[0])
		if kw < 0 || n.max < 0 {
			return -1
		}
		return kw * n.max
	case 'r':
		return -1
	}
	return 0
}

// godeRxMatcher runs a pattern on one string; caps are the byte offsets
// of the groups, -1 where a group did not take part.
type godeRxMatcher struct {
	s    string
	bt   *godeRxBT
	caps []int
}

// find returns the first match at the byte offset off or after it, as
// FindStringSubmatchIndex would, or nil.
func (b *godeRxBT) find(s string, off int) []int {
	m := &godeRxMatcher{s: s, bt: b, caps: make([]int, 2*(b.groups+1))}
	for start := off; start <= len(s); {
		for x := range m.caps {
			m.caps[x] = -1
		}
		end := -1
		if m.match(b.root, start, func(j int) bool { end = j; return true }) {
			m.caps[0], m.caps[1] = start, end
			return m.caps
		}
		if start == len(s) {
			break
		}
		_, w := utf8.DecodeRuneInString(s[start:])
		start += w
	}
	return nil
}

func godeRxLineEnd(r rune) bool { return r == '\n' || r == '\r' || r == 0x2028 || r == 0x2029 }

func godeRxWord(r rune) bool {
	return r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
}

// match runs n at the byte offset i, then k where it ends; k says whether
// the rest of the pattern matched.
func (m *godeRxMatcher) match(n *godeRxNode, i int, k func(int) bool) bool {
	switch n.kind {
	case 'c':
		if i < len(m.s) {
			if r, w := utf8.DecodeRuneInString(m.s[i:]); n.pred(r) {
				return k(i + w)
			}
		}
		return false
	case 's':
		return m.seq(n.kids, 0, i, k)
	case 'a':
		for _, alt := range n.kids {
			if m.match(alt, i, k) {
				return true
			}
		}
		return false
	case 'g':
		g := n.group
		return m.match(n.kids[0], i, func(j int) bool {
			o0, o1 := m.caps[2*g], m.caps[2*g+1]
			m.caps[2*g], m.caps[2*g+1] = i, j
			if k(j) {
				return true
			}
			m.caps[2*g], m.caps[2*g+1] = o0, o1
			return false
		})
	case 'q':
		return m.repeat(n, i, 0, k)
	case 'r':
		s0, s1 := m.caps[2*n.group], m.caps[2*n.group+1]
		if s0 < 0 {
			return k(i)
		}
		sub := m.s[s0:s1]
		if i+len(sub) > len(m.s) {
			return false
		}
		got := m.s[i : i+len(sub)]
		if got == sub || m.bt.icase && strings.EqualFold(got, sub) {
			return k(i + len(sub))
		}
		return false
	case 'L':
		saved := append([]int(nil), m.caps...)
		var ok bool
		if n.ahead {
			ok = m.match(n.kids[0], i, func(int) bool { return true })
		} else {
			lo := 0
			if n.width >= 0 {
				lo = max(0, i-n.width)
			}
			for q := lo; q <= i && !ok; q++ {
				if q < len(m.s) && !utf8.RuneStart(m.s[q]) {
					continue
				}
				ok = m.match(n.kids[0], q, func(j int) bool { return j == i })
			}
		}
		if ok == n.neg {
			copy(m.caps, saved)
			return false
		}
		if n.neg {
			copy(m.caps, saved)
		}
		if k(i) {
			return true
		}
		copy(m.caps, saved)
		return false
	case '^':
		if i == 0 {
			return k(i)
		}
		if r, _ := utf8.DecodeLastRuneInString(m.s[:i]); m.bt.multi && godeRxLineEnd(r) {
			return k(i)
		}
		return false
	case '$':
		if i == len(m.s) {
			return k(i)
		}
		if r, _ := utf8.DecodeRuneInString(m.s[i:]); m.bt.multi && godeRxLineEnd(r) {
			return k(i)
		}
		return false
	case 'b', 'B':
		before, after := false, false
		if i > 0 {
			r, _ := utf8.DecodeLastRuneInString(m.s[:i])
			before = godeRxWord(r)
		}
		if i < len(m.s) {
			r, _ := utf8.DecodeRuneInString(m.s[i:])
			after = godeRxWord(r)
		}
		if (before != after) == (n.kind == 'b') {
			return k(i)
		}
		return false
	}
	return false
}

func (m *godeRxMatcher) seq(kids []*godeRxNode, x, i int, k func(int) bool) bool {
	if x == len(kids) {
		return k(i)
	}
	return m.match(kids[x], i, func(j int) bool { return m.seq(kids, x+1, j, k) })
}

// repeat runs the repeat n from its count-th time at i: greedy ones try
// once more before going on, lazy ones after, and a time that takes
// nothing once the least count is reached does not count.
func (m *godeRxMatcher) repeat(n *godeRxNode, i, count int, k func(int) bool) bool {
	again := func() bool {
		if n.max >= 0 && count >= n.max {
			return false
		}
		saved := append([]int(nil), m.caps[2*n.glo:2*n.ghi]...)
		for x := 2 * n.glo; x < 2*n.ghi; x++ {
			m.caps[x] = -1
		}
		if m.match(n.kids[0], i, func(j int) bool {
			if j == i && count >= n.min {
				return false
			}
			return m.repeat(n, j, count+1, k)
		}) {
			return true
		}
		copy(m.caps[2*n.glo:2*n.ghi], saved)
		return false
	}
	switch {
	case count < n.min:
		return again()
	case n.lazy:
		return k(i) || again()
	}
	return again() || k(i)
}
