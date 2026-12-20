package syntax

import (
	"bytes"
	"regexp"
	"strings"
)

var (
	// import("source").Name, of a type: import("./types").Row<T>.
	importTypeRe = regexp.MustCompile(`\bimport\(\s*(["'][^"'\n]+["'])\s*\)\s*\.\s*([A-Z][A-Za-z0-9_$]*)`)
	// type Name = import("source").Name, of the same name.
	selfAliasRe = regexp.MustCompile(`\b(export\s+)?type\s+([A-Z][A-Za-z0-9_$]*)\s*=\s*import\(\s*(["'][^"'\n]+["'])\s*\)\s*\.\s*([A-Z][A-Za-z0-9_$]*)\s*(;|\n|$)`)
	// export type * from "source" and export type * as ns from "source".
	exportTypeStarRe = regexp.MustCompile(`\bexport\s+type\s+\*`)
	// A lazy facade: export const f: T = (...args) =>
	// import("source").then(({ f }) => f(...args)).
	lazyFacadeRe = regexp.MustCompile(`\bexport\s+const\s+([A-Za-z_$][\w$]*)\s*(?::\s*[^=;]+?)?\s*=\s*\(\s*\.\.\.([A-Za-z_$][\w$]*)\s*\)\s*=>\s*import\(\s*("[^"\n]+"|'[^'\n]+')\s*\)\s*\.then\(\s*\(\s*\{\s*([A-Za-z_$][\w$]*)\s*\}\s*\)\s*=>\s*([A-Za-z_$][\w$]*)\(\s*\.\.\.([A-Za-z_$][\w$]*)\s*,?\s*\)\s*,?\s*\)\s*;?`)
)

// rewriteLazyFacades is src with each lazy facade, export const f: T =
// (...args) => import("./x").then(({ g }) => g(...args)), written as
// export { g as f } from "./x", at the same lines: gode compiles the
// module with the program, so the facade is the module's function.
func rewriteLazyFacades(src []byte) []byte {
	if !bytes.Contains(src, []byte(".then(")) || !bytes.Contains(src, []byte("import(")) {
		return src
	}
	var out []byte
	last := 0
	for _, m := range lazyFacadeRe.FindAllSubmatchIndex(src, -1) {
		name := string(src[m[2]:m[3]])
		args := string(src[m[4]:m[5]])
		source := string(src[m[6]:m[7]])
		param := string(src[m[8]:m[9]])
		called := string(src[m[10]:m[11]])
		spread := string(src[m[12]:m[13]])
		if called != param || spread != args {
			continue
		}
		seg := src[m[0]:m[1]]
		repl := "export { " + param + " as " + name + " } from " + source + ";"
		lines := bytes.Count(seg, []byte("\n"))
		if len(repl)+lines > len(seg) {
			continue
		}
		out = append(out, src[last:m[0]]...)
		out = append(out, repl...)
		out = append(out, bytes.Repeat([]byte(" "), len(seg)-len(repl)-lines)...)
		out = append(out, bytes.Repeat([]byte("\n"), lines)...)
		last = m[1]
	}
	if out == nil {
		return src
	}
	return append(out, src[last:]...)
}

// rewriteSelfAliases is src with each export type PrismaClient =
// import("./client").PrismaClient, an alias of a module's type by its own
// name, written as import type { PrismaClient } from "./client"; export
// type { PrismaClient }, at the same lines: the files of a program share
// their names, so the alias would read itself.
func rewriteSelfAliases(src []byte) []byte {
	if !bytes.Contains(src, []byte("import(")) {
		return src
	}
	var out []byte
	last := 0
	for _, m := range selfAliasRe.FindAllSubmatchIndex(src, -1) {
		name, read := string(src[m[4]:m[5]]), string(src[m[8]:m[9]])
		if name != read {
			continue
		}
		source := string(src[m[6]:m[7]])
		seg := src[m[0]:m[1]]
		repl := "import type { " + name + " } from " + source + ";"
		if m[2] >= 0 {
			repl += " export type { " + name + " };"
		}
		lines := bytes.Count(seg, []byte("\n"))
		out = append(out, src[last:m[0]]...)
		out = append(out, repl...)
		if pad := len(seg) - len(repl) - lines; pad > 0 {
			out = append(out, bytes.Repeat([]byte(" "), pad)...)
		}
		out = append(out, bytes.Repeat([]byte("\n"), lines)...)
		last = m[1]
	}
	if out == nil {
		return src
	}
	return append(out, src[last:]...)
}

// rewriteImportTypes is src with what tree-sitter does not read written
// as what it does, at the same positions:
//   - import("source").Name, a type of a module, is Name, which an
//     import type { Name } from "source" at the end of the file names (the
//     files of a program, and of a package, share their names);
//   - export type * from "source" is export * from "source": gode reads
//     a module's types and values alike.
func rewriteImportTypes(src []byte) []byte {
	src = rewriteLazyFacades(src)
	src = rewriteSelfAliases(src)
	hasImport := bytes.Contains(src, []byte("import("))
	hasStar := bytes.Contains(src, []byte("export type"))
	if !hasImport && !hasStar {
		return src
	}
	out := append([]byte(nil), src...)
	if hasStar {
		for _, m := range exportTypeStarRe.FindAllIndex(out, -1) {
			// "export type *": type and its space become spaces.
			seg := out[m[0]:m[1]]
			i := bytes.Index(seg, []byte("type"))
			for k := i; k < i+len("type"); k++ {
				seg[k] = ' '
			}
		}
	}
	if !hasImport {
		return out
	}
	added := map[string]bool{}
	var tail strings.Builder
	for _, m := range importTypeRe.FindAllSubmatchIndex(src, -1) {
		name := string(src[m[4]:m[5]])
		source := string(src[m[2]:m[3]])
		// import("source"). becomes spaces; Name stays.
		for k := m[0]; k < m[4]; k++ {
			if out[k] != '\n' {
				out[k] = ' '
			}
		}
		key := source + " " + name
		if !added[key] {
			added[key] = true
			tail.WriteString("\nimport type { " + name + " } from " + source + "\n")
		}
	}
	if tail.Len() == 0 {
		return out
	}
	return append(out, tail.String()...)
}
