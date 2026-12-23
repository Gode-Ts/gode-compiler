package tailwind

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// source is where Tailwind reads class names: the files under Base that
// Pattern (a glob) matches, or, Negated, that it does not read.
type source struct {
	Base    string
	Pattern string
	Negated bool
	// auto: the directory Tailwind detects sources in, the files git or
	// a build would not keep (node_modules, the build's output) left out.
	auto bool
}

// scanned are the extensions of the files read for class names: text
// files a template or code is written in.
var scanned = map[string]bool{
	".ts": true, ".tsx": true, ".js": true, ".jsx": true, ".mjs": true, ".cjs": true, ".mts": true, ".cts": true,
	".html": true, ".htm": true, ".md": true, ".mdx": true, ".vue": true, ".svelte": true, ".astro": true,
	".php": true, ".twig": true, ".erb": true, ".liquid": true, ".hbs": true, ".njk": true, ".rs": true, ".go": true,
	".templ": true, ".py": true, ".rb": true, ".ex": true, ".heex": true, ".svg": true,
}

// skippedDirs are directories a detected source leaves out, as
// Tailwind does (node_modules, version control) and with them the
// output of builds.
var skippedDirs = map[string]bool{
	"node_modules": true, ".git": true, ".hg": true, ".svn": true, ".next": true, ".gode": true,
	".turbo": true, ".vercel": true, "dist": true, "coverage": true, ".cache": true,
}

// scan is the class names candidates in the files of sources, sorted,
// and how many files were read.
func scan(sources []source) ([]string, int) {
	var negated []*regexp.Regexp
	for _, s := range sources {
		if s.Negated {
			pattern := s.Pattern
			if st, err := os.Stat(filepath.Join(s.Base, filepath.FromSlash(pattern))); err == nil && st.IsDir() {
				// A directory: all that is in it.
				pattern = strings.TrimSuffix(pattern, "/") + "/**"
			}
			negated = append(negated, globRegexp(s.Base, pattern))
		}
	}
	seen := map[string]bool{}
	read := map[string]bool{}
	for _, s := range sources {
		if s.Negated || s.Base == "" {
			continue
		}
		root, rest := s.Base, s.Pattern
		if rest == "" {
			rest = "**/*"
		}
		// The pattern's directories before its first glob: where to walk.
		parts := strings.Split(filepath.ToSlash(rest), "/")
		i := 0
		for i < len(parts)-1 && !strings.ContainsAny(parts[i], "*?{[") {
			root = filepath.Join(root, parts[i])
			i++
		}
		match := globRegexp(s.Base, s.Pattern)
		if !strings.ContainsAny(rest, "*?{[") {
			// A file or a directory, named.
			root, match = filepath.Join(s.Base, filepath.FromSlash(rest)), nil
		}
		explicit := !s.auto
		walk(root, explicit, func(path string) {
			if read[path] {
				return
			}
			if match != nil && !match.MatchString(filepath.ToSlash(path)) {
				return
			}
			for _, n := range negated {
				if n.MatchString(filepath.ToSlash(path)) {
					return
				}
			}
			read[path] = true
			b, err := os.ReadFile(path)
			if err != nil {
				return
			}
			for _, c := range candidates(string(b)) {
				seen[c] = true
			}
		})
	}
	out := make([]string, 0, len(seen))
	for c := range seen {
		out = append(out, c)
	}
	sort.Strings(out)
	return out, len(read)
}

// walk calls f for each file to read under root, root itself if a file:
// symbolic links followed, the directories skippedDirs names left out but
// for root and, explicit, the directories of a source named inside one.
func walk(root string, explicit bool, f func(string)) {
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		return
	}
	st, err := os.Stat(real)
	if err != nil {
		return
	}
	if !st.IsDir() {
		if scanned[strings.ToLower(filepath.Ext(real))] || explicit {
			f(real)
		}
		return
	}
	visited := map[string]bool{}
	var visit func(dir string)
	visit = func(dir string) {
		if visited[dir] {
			return
		}
		visited[dir] = true
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			p := filepath.Join(dir, e.Name())
			if e.Type()&fs.ModeSymlink != 0 {
				r, err := filepath.EvalSymlinks(p)
				if err != nil {
					continue
				}
				st, err := os.Stat(r)
				if err != nil {
					continue
				}
				if st.IsDir() {
					if !skippedDirs[e.Name()] {
						visit(r)
					}
					continue
				}
				p = r
			} else if e.IsDir() {
				if !skippedDirs[e.Name()] {
					visit(p)
				}
				continue
			}
			if scanned[strings.ToLower(filepath.Ext(p))] && !strings.HasSuffix(p, ".d.ts") {
				f(p)
			}
		}
	}
	visit(real)
}

// globRegexp is the regular expression of the paths pattern matches
// under base: ** any directories, * any name part, ? a character, {a,b}
// either.
func globRegexp(base, pattern string) *regexp.Regexp {
	full := filepath.ToSlash(filepath.Join(base, filepath.FromSlash(pattern)))
	if real, err := filepath.EvalSymlinks(base); err == nil {
		full = filepath.ToSlash(filepath.Join(real, filepath.FromSlash(pattern)))
	}
	var b strings.Builder
	b.WriteString("^")
	for i := 0; i < len(full); i++ {
		c := full[i]
		switch c {
		case '*':
			if i+1 < len(full) && full[i+1] == '*' {
				i++
				if i+1 < len(full) && full[i+1] == '/' {
					i++
					b.WriteString("(?:.*/)?")
				} else {
					b.WriteString(".*")
				}
			} else {
				b.WriteString("[^/]*")
			}
		case '?':
			b.WriteString("[^/]")
		case '{':
			b.WriteString("(?:")
		case '}':
			b.WriteString(")")
		case ',':
			if strings.Contains(full[:i], "{") {
				b.WriteString("|")
			} else {
				b.WriteString(",")
			}
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	b.WriteString("$")
	re, err := regexp.Compile(b.String())
	if err != nil {
		return regexp.MustCompile("^$")
	}
	return re
}

// candidates are the strings of src that may be class names: its runs of
// characters a class name has, split where markup and code separate
// them; square brackets (arbitrary values: w-[calc(100%-1rem)]) and the
// parentheses after a "-" (bg-(--brand)) kept whole, and a run with a
// space in them dropped, as Tailwind's scanner does. Tailwind keeps those
// it has a utility for, so more are only slower.
func candidates(src string) []string {
	var out []string
	add := func(s string) {
		s = strings.TrimRight(s, ".,:;")
		s = strings.TrimLeft(s, ".")
		if len(s) == 0 || len(s) > 300 {
			return
		}
		// A class name starts with a letter, a digit, -, !, @, * or [.
		c := s[0]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '!' || c == '@' || c == '*' || c == '[') {
			return
		}
		out = append(out, s)
	}
	start := -1
	var closers []byte // the brackets open in the run
	for i := 0; i <= len(src); i++ {
		if i == len(src) {
			if start >= 0 && len(closers) == 0 {
				add(src[start:])
			}
			break
		}
		c := src[i]
		if len(closers) > 0 {
			switch c {
			case '[':
				closers = append(closers, ']')
			case '(':
				closers = append(closers, ')')
			case ']', ')':
				if c == closers[len(closers)-1] {
					closers = closers[:len(closers)-1]
				} else {
					closers, start = nil, -1
				}
			case ' ', '\t', '\n', '\r', '"', '`', '\'', '{', '}', ';':
				// Not a class name: Tailwind's have no spaces (they write
				// _), quotes only paired inside.
				if c == '\'' || c == '"' {
					if j := strings.IndexByte(src[i+1:], c); j >= 0 && !strings.ContainsAny(src[i+1:i+1+j], " \n") {
						i += j + 1
						continue
					}
				}
				closers, start = nil, -1
			}
			continue
		}
		switch c {
		case '[':
			if start < 0 {
				start = i
			}
			closers = append(closers, ']')
			continue
		case '(':
			if start >= 0 && i > start && src[i-1] == '-' {
				closers = append(closers, ')')
				continue
			}
		}
		switch c {
		case ' ', '\t', '\n', '\r', '"', '\'', '`', '<', '>', '{', '}', '=', ';', ',', '\\', '(', ')', '|', '&', '+', '^', '$', '~', ']':
			if start >= 0 {
				add(src[start:i])
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
	}
	return out
}
