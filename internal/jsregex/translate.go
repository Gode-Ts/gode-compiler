package jsregex

// This file is copied into the programs godec writes, as a helper, so its
// names start with godeRx and it imports only the standard library.

import (
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"
)

// godeRxSpace is the set JavaScript's \s matches: whitespace and line
// terminators, Unicode's among them; Go's \s is ASCII only.
const godeRxSpace = `\t\n\x{0B}\f\r \x{A0}\x{1680}\x{2000}-\x{200A}\x{2028}\x{2029}\x{202F}\x{205F}\x{3000}\x{FEFF}`

// godeRxInfo is what translating a pattern learns about it.
type godeRxInfo struct {
	Go     string // the pattern in Go's syntax, flags included
	Groups int    // capturing groups
	// Context is set when a match depends on the text before where the
	// search starts (^, \b, \B), so the pattern cannot be run on a
	// suffix of the text.
	Context bool
}

// godeRxTranslate turns a JavaScript pattern and its flags into Go regexp
// syntax. It reports what Go cannot run: backreferences, lookaround, the
// sticky flag and the v flag.
func godeRxTranslate(pattern, flags string) (godeRxInfo, error) {
	var info godeRxInfo
	seen := map[rune]bool{}
	for _, f := range flags {
		if !strings.ContainsRune("dgimsuyv", f) || seen[f] {
			return info, errors.New("Invalid flags supplied to RegExp constructor '" + flags + "'")
		}
		seen[f] = true
	}
	if seen['y'] || seen['v'] {
		return info, errors.New("the " + map[bool]string{true: "y", false: "v"}[seen['y']] + " flag is not supported")
	}
	unicode := seen['u']
	var b strings.Builder
	if seen['i'] {
		b.WriteString("(?i)")
	}
	if seen['m'] {
		b.WriteString("(?m)")
	}
	src := pattern
	i := 0
	// atom reports whether the last thing written can take a quantifier.
	atom := false
	for i < len(src) {
		c, w := utf8.DecodeRuneInString(src[i:])
		switch c {
		case '\\':
			out, n, ctx, err := godeRxEscape(src[i:], false, unicode)
			if err != nil {
				return info, err
			}
			info.Context = info.Context || ctx
			b.WriteString(out)
			i += n
			atom = !ctx
			continue
		case '[':
			out, n, err := godeRxClass(src[i:], unicode)
			if err != nil {
				return info, err
			}
			b.WriteString(out)
			i += n
			atom = true
			continue
		case '(':
			rest := src[i+1:]
			switch {
			case strings.HasPrefix(rest, "?:"):
				b.WriteString("(?:")
				i += 3
			case strings.HasPrefix(rest, "?=") || strings.HasPrefix(rest, "?!") || strings.HasPrefix(rest, "?<=") || strings.HasPrefix(rest, "?<!"):
				return info, errors.New("lookahead and lookbehind (?= ?! ?<= ?<!) are not supported")
			case strings.HasPrefix(rest, "?<"):
				end := strings.IndexByte(rest, '>')
				if end < 0 {
					return info, errors.New("Invalid capture group name")
				}
				b.WriteString("(?P<" + rest[2:end] + ">")
				info.Groups++
				i += end + 2
			case strings.HasPrefix(rest, "?"):
				return info, errors.New("Invalid group")
			default:
				b.WriteByte('(')
				info.Groups++
				i++
			}
			atom = false
			continue
		case ')':
			b.WriteByte(')')
			atom = true
		case '.':
			if seen['s'] {
				b.WriteString(`(?s:.)`)
			} else {
				b.WriteString(`[^\n\r\x{2028}\x{2029}]`)
			}
			atom = true
		case '^':
			b.WriteByte('^')
			info.Context = true
			atom = false
		case '$', '|':
			b.WriteRune(c)
			atom = false
		case '*', '+', '?':
			b.WriteRune(c)
			atom = c == '?' // a lazy quantifier after it
		case '{':
			if n, ok := godeRxBraces(src[i:]); ok && atom {
				q := src[i : i+n]
				for _, part := range strings.Split(strings.Trim(q, "{}"), ",") {
					if v, err := strconv.Atoi(part); err == nil && v > 1000 {
						return info, errors.New("a repeat count above 1000 is not supported")
					}
				}
				b.WriteString(q)
				i += n
				atom = false
				continue
			}
			b.WriteString(`\{`)
			atom = true
		case '}', ']':
			b.WriteString(`\` + string(c))
			atom = true
		default:
			b.WriteString(src[i : i+w])
			atom = true
		}
		i += w
	}
	info.Go = b.String()
	return info, nil
}

// godeRxBraces returns the length of a quantifier {n}, {n,} or {n,m} at
// the start of s.
func godeRxBraces(s string) (int, bool) {
	end := strings.IndexByte(s, '}')
	if end < 0 {
		return 0, false
	}
	body := s[1:end]
	lo, hi, comma := strings.Cut(body, ",")
	digits := func(t string) bool {
		for _, r := range t {
			if r < '0' || r > '9' {
				return false
			}
		}
		return true
	}
	if lo == "" || !digits(lo) || comma && !digits(hi) {
		return 0, false
	}
	return end + 1, true
}

// godeRxEscape translates the escape at the start of s, in a class or
// not. It returns the Go text, the length read and whether it is an
// assertion that depends on the text before it (\b, \B).
func godeRxEscape(s string, inClass, unicode bool) (string, int, bool, error) {
	if len(s) < 2 {
		return "", 0, false, errors.New(`\ at end of pattern`)
	}
	c, w := utf8.DecodeRuneInString(s[1:])
	n := 1 + w
	hex := func(digits string) (rune, bool) {
		v, err := strconv.ParseUint(digits, 16, 32)
		return rune(v), err == nil
	}
	switch c {
	case 'd', 'D', 'w', 'W':
		return `\` + string(c), n, false, nil
	case 's':
		if inClass {
			return godeRxSpace, n, false, nil
		}
		return "[" + godeRxSpace + "]", n, false, nil
	case 'S':
		if inClass {
			return "", 0, false, errors.New(`\S inside a character class is not supported`)
		}
		return "[^" + godeRxSpace + "]", n, false, nil
	case 'b':
		if inClass {
			return `\x{08}`, n, false, nil
		}
		return `\b`, n, true, nil
	case 'B':
		if inClass {
			return "B", n, false, nil
		}
		return `\B`, n, true, nil
	case 'n':
		return `\n`, n, false, nil
	case 'r':
		return `\r`, n, false, nil
	case 't':
		return `\t`, n, false, nil
	case 'f':
		return `\f`, n, false, nil
	case 'v':
		return `\x{0B}`, n, false, nil
	case '0':
		if len(s) > 2 && s[2] >= '0' && s[2] <= '9' {
			return "", 0, false, errors.New("octal escapes are not supported")
		}
		return `\x{00}`, n, false, nil
	case 'c':
		if len(s) > 2 && (s[2] >= 'a' && s[2] <= 'z' || s[2] >= 'A' && s[2] <= 'Z') {
			return `\x{` + strconv.FormatInt(int64(s[2]%32), 16) + `}`, 3, false, nil
		}
		return `\\c`, n, false, nil
	case 'x':
		if len(s) >= 4 {
			if v, ok := hex(s[2:4]); ok && !strings.ContainsAny(s[2:4], "+-") {
				return `\x{` + strconv.FormatInt(int64(v), 16) + `}`, 4, false, nil
			}
		}
		return "x", n, false, nil
	case 'u':
		if unicode && len(s) > 2 && s[2] == '{' {
			end := strings.IndexByte(s, '}')
			if v, ok := hex(s[3:max(3, end)]); end > 3 && ok && v <= 0x10FFFF {
				return `\x{` + strconv.FormatInt(int64(v), 16) + `}`, end + 1, false, nil
			}
			return "", 0, false, errors.New("Invalid Unicode escape")
		}
		if len(s) >= 6 {
			if v, ok := hex(s[2:6]); ok && !strings.ContainsAny(s[2:6], "+-") {
				// A surrogate pair is one character.
				if v >= 0xD800 && v < 0xDC00 && len(s) >= 12 && s[6] == '\\' && s[7] == 'u' {
					if lo, ok := hex(s[8:12]); ok && lo >= 0xDC00 && lo < 0xE000 {
						r := (v-0xD800)<<10 + (lo - 0xDC00) + 0x10000
						return `\x{` + strconv.FormatInt(int64(r), 16) + `}`, 12, false, nil
					}
				}
				if v >= 0xD800 && v < 0xE000 {
					return "", 0, false, errors.New("a lone surrogate escape is not supported")
				}
				return `\x{` + strconv.FormatInt(int64(v), 16) + `}`, 6, false, nil
			}
		}
		if unicode {
			return "", 0, false, errors.New("Invalid Unicode escape")
		}
		return "u", n, false, nil
	case 'p', 'P':
		if !unicode {
			return string(c), n, false, nil
		}
		end := strings.IndexByte(s, '}')
		if len(s) < 4 || s[2] != '{' || end < 0 {
			return "", 0, false, errors.New("Invalid property name")
		}
		name := s[3:end]
		for _, prefix := range []string{"General_Category=", "gc=", "Script=", "sc=", "Script_Extensions=", "scx="} {
			name = strings.TrimPrefix(name, prefix)
		}
		return `\` + string(c) + "{" + name + "}", end + 1, false, nil
	case 'k':
		if len(s) > 2 && s[2] == '<' {
			return "", 0, false, errors.New("backreferences are not supported")
		}
		return "k", n, false, nil
	}
	if c >= '1' && c <= '9' {
		return "", 0, false, errors.New("backreferences are not supported")
	}
	if c < utf8.RuneSelf && !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_') {
		// Punctuation: itself, escaped.
		return `\` + string(c), n, false, nil
	}
	// Any other letter stands for itself, as in JavaScript.
	return regexpQuote(string(c)), n, false, nil
}

func regexpQuote(s string) string {
	var b strings.Builder
	for _, r := range s {
		if strings.ContainsRune(`\.+*?()|[]{}^$`, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// godeRxClass translates the character class at the start of s.
func godeRxClass(s string, unicode bool) (string, int, error) {
	i := 1
	negate := false
	if i < len(s) && s[i] == '^' {
		negate = true
		i++
	}
	var b strings.Builder
	empty := true
	for {
		if i >= len(s) {
			return "", 0, errors.New("Unterminated character class")
		}
		c, w := utf8.DecodeRuneInString(s[i:])
		if c == ']' {
			i++
			break
		}
		empty = false
		switch c {
		case '\\':
			out, n, _, err := godeRxEscape(s[i:], true, unicode)
			if err != nil {
				return "", 0, err
			}
			b.WriteString(out)
			i += n
			continue
		case '[', '&', '~', '^':
			b.WriteString(`\` + string(c))
		default:
			b.WriteString(s[i : i+w])
		}
		i += w
	}
	if empty {
		if negate {
			return `(?s:.)`, i, nil // [^] matches any character
		}
		return `[^\x00-\x{10FFFF}]`, i, nil // [] matches none
	}
	if negate {
		return "[^" + b.String() + "]", i, nil
	}
	return "[" + b.String() + "]", i, nil
}
