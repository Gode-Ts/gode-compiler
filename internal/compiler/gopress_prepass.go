package compiler

import (
	"strconv"
	"strings"
)

// normalizeGopressSource rewrites TypeScript constructs whose meaning the
// text-based gopress compiler would otherwise change silently. Each rewrite
// keeps the program valid TypeScript with the same JavaScript semantics:
//
//   - template literals become string concatenation, so `Hola ${name}` is not
//     passed to Go as a raw string that prints "${name}" literally;
//   - a division of two integer literals gets a decimal point, so 7 / 2 stays
//     3.5 instead of Go's integer division result 3.
//
// Comments and ordinary string literals are copied unchanged.
func normalizeGopressSource(src string) string {
	if !strings.ContainsAny(src, "`/") {
		return src
	}
	var out strings.Builder
	out.Grow(len(src))
	for i := 0; i < len(src); {
		switch {
		case strings.HasPrefix(src[i:], "//"):
			end := strings.IndexByte(src[i:], '\n')
			if end < 0 {
				end = len(src) - i
			}
			out.WriteString(src[i : i+end])
			i += end
		case strings.HasPrefix(src[i:], "/*"):
			end := strings.Index(src[i+2:], "*/")
			stop := len(src)
			if end >= 0 {
				stop = i + 2 + end + 2
			}
			out.WriteString(src[i:stop])
			i = stop
		case src[i] == '"' || src[i] == '\'':
			end := skipQuoted(src, i)
			out.WriteString(src[i:end])
			i = end
		case src[i] == '`':
			lowered, end := lowerTemplateLiteral(src, i)
			out.WriteString(lowered)
			i = end
		case src[i] >= '0' && src[i] <= '9' && (i == 0 || !(isIdentPartRune(rune(src[i-1])) || src[i-1] == '.')):
			end := i
			for end < len(src) && src[end] >= '0' && src[end] <= '9' {
				end++
			}
			out.WriteString(src[i:end])
			if dividesIntLiteral(src, end) {
				out.WriteString(".0")
			}
			i = end
		default:
			out.WriteByte(src[i])
			i++
		}
	}
	return out.String()
}

// skipQuoted returns the index just past the quoted string starting at start.
func skipQuoted(src string, start int) int {
	quote := src[start]
	j := start + 1
	for j < len(src) && src[j] != quote && src[j] != '\n' {
		if src[j] == '\\' {
			j++
		}
		j++
	}
	if j < len(src) && src[j] == quote {
		j++
	}
	return j
}

// lowerTemplateLiteral converts the template literal starting at start into a
// concatenation of quoted strings and parenthesized expressions. It returns the
// replacement and the index just past the closing backtick.
func lowerTemplateLiteral(src string, start int) (string, int) {
	var parts []string
	var text strings.Builder
	flush := func() {
		if text.Len() > 0 {
			parts = append(parts, strconv.Quote(text.String()))
			text.Reset()
		}
	}
	i := start + 1
	for i < len(src) {
		ch := src[i]
		switch {
		case ch == '`':
			flush()
			if len(parts) == 0 {
				return `""`, i + 1
			}
			if len(parts) == 1 && !strings.HasPrefix(parts[0], "\"") {
				// A lone interpolation still has to produce a string.
				parts = append([]string{`""`}, parts...)
			}
			return strings.Join(parts, " + "), i + 1
		case ch == '\\' && i+1 < len(src):
			text.WriteString(cookTemplateEscape(src[i+1]))
			i += 2
		case ch == '$' && i+1 < len(src) && src[i+1] == '{':
			flush()
			end := matchTemplateExpr(src, i+1)
			if end < 0 {
				return src[start:], len(src)
			}
			expr := strings.TrimSpace(normalizeGopressSource(src[i+2 : end]))
			if !isSimpleReference(expr) {
				expr = "(" + expr + ")"
			}
			parts = append(parts, expr)
			i = end + 1
		default:
			text.WriteByte(ch)
			i++
		}
	}
	// Unterminated template: leave it untouched for the parser to report.
	return src[start:], len(src)
}

func cookTemplateEscape(ch byte) string {
	switch ch {
	case 'n':
		return "\n"
	case 't':
		return "\t"
	case 'r':
		return "\r"
	case '0':
		return "\x00"
	default:
		return string(ch)
	}
}

// matchTemplateExpr returns the index of the } closing the ${ that starts at
// open (the index of '{'), skipping nested braces and strings.
func matchTemplateExpr(src string, open int) int {
	depth := 0
	for i := open; i < len(src); i++ {
		switch src[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		case '"', '\'':
			i = skipQuoted(src, i) - 1
		case '`':
			_, end := lowerTemplateLiteral(src, i)
			i = end - 1
		}
	}
	return -1
}

// isSimpleReference reports whether expr is an identifier or a dotted member
// chain such as req.params.id, which needs no parentheses in a concatenation.
func isSimpleReference(expr string) bool {
	if expr == "" {
		return false
	}
	for _, part := range strings.Split(expr, ".") {
		if !isGoIdentifier(part) {
			return false
		}
	}
	return true
}

// dividesIntLiteral reports whether the integer literal ending at end is the
// left operand of a division by another integer literal.
func dividesIntLiteral(src string, end int) bool {
	if end < len(src) && (isIdentPartRune(rune(src[end])) || src[end] == '.') {
		return false
	}
	j := end
	for j < len(src) && (src[j] == ' ' || src[j] == '\t') {
		j++
	}
	if j >= len(src) || src[j] != '/' || (j+1 < len(src) && (src[j+1] == '/' || src[j+1] == '*' || src[j+1] == '=')) {
		return false
	}
	j++
	for j < len(src) && (src[j] == ' ' || src[j] == '\t') {
		j++
	}
	start := j
	for j < len(src) && src[j] >= '0' && src[j] <= '9' {
		j++
	}
	if j == start {
		return false
	}
	return j >= len(src) || !(isIdentPartRune(rune(src[j])) || src[j] == '.')
}
