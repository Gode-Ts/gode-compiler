package syntax

import (
	"bytes"
	"regexp"
	"strings"
)

var (
	// import("source").Name, of a type: import("./types").Row<T>.
	importTypeRe = regexp.MustCompile(`\bimport\(\s*(["'][^"'\n]+["'])\s*\)\s*\.\s*([A-Z][A-Za-z0-9_$]*)`)
	// export type * from "source" and export type * as ns from "source".
	exportTypeStarRe = regexp.MustCompile(`\bexport\s+type\s+\*`)
)

// rewriteImportTypes is src with what tree-sitter does not read written
// as what it does, at the same positions:
//   - import("source").Name, a type of a module, is Name, which an
//     import type { Name } from "source" at the end of the file names (the
//     files of a program, and of a package, share their names);
//   - export type * from "source" is export * from "source": gode reads
//     a module's types and values alike.
func rewriteImportTypes(src []byte) []byte {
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
