package compiler

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// nextFontFile is the TypeScript gode gives next/font/google as.
const nextFontFile = "gode_next_font.ts"

// nextFontSource is what each font of next/font/google is: a function of
// its options giving the class names and style Next.js gives, the family
// first, then its fallback, as Next.js names them.
const nextFontSource = `export interface GodeNextFontOptions {
  subsets?: string[]
  weight?: string | string[]
  style?: string | string[]
  variable?: string
  display?: string
  preload?: boolean
  fallback?: string[]
  adjustFontFallback?: boolean
  axes?: string[]
}

export interface GodeNextFontStyle {
  fontFamily: string
}

export interface GodeNextFont {
  className: string
  variable: string
  style: GodeNextFontStyle
}

function __godeNextFont(family: string, id: string, options: GodeNextFontOptions): GodeNextFont {
  const fallback = options.fallback ?? []
  const families = ["'" + family + "'", "'" + family + " Fallback'", ...fallback]
  return {
    className: "__className_" + id,
    variable: options.variable === undefined ? "" : "__variable_" + id,
    style: { fontFamily: families.join(", ") },
  }
}
`

// nextFontPackage is next/font/google of the fonts files import from it:
// a function for each, as Next.js compiles them.
func nextFontPackage(files []*syntax.File) (nativePackage, bool) {
	names := map[string]bool{}
	for _, f := range files {
		for _, imp := range f.Imports {
			if imp.Source != "next/font/google" || imp.TypeOnly {
				continue
			}
			for _, n := range imp.Names {
				names[n] = true
			}
		}
	}
	if len(names) == 0 {
		return nativePackage{}, false
	}
	sorted := make([]string, 0, len(names))
	for n := range names {
		sorted = append(sorted, n)
	}
	sort.Strings(sorted)
	exports := map[string]string{}
	var src strings.Builder
	src.WriteString(nextFontSource)
	for _, n := range sorted {
		goName := "GodeNextFont_" + n
		exports[n] = goName
		// Roboto_Mono is the family "Roboto Mono".
		family := strings.ReplaceAll(n, "_", " ")
		id := strings.ToLower(n)
		fmt.Fprintf(&src, "\nexport function %s(options: GodeNextFontOptions = {}): GodeNextFont {\n  return __godeNextFont(%q, %q, options)\n}\n", goName, family, id)
	}
	return nativePackage{
		name:    "next/font/google",
		file:    nextFontFile,
		source:  src.String(),
		exports: map[string]map[string]string{"next/font/google": exports},
		example: `import { Inter } from "next/font/google"`,
	}, true
}
