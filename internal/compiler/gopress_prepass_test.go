package compiler

import "testing"

func TestNormalizeGopressSource(t *testing.T) {
	cases := map[string]struct{ in, want string }{
		"plain template":       {"res.send(`hola`)", `res.send("hola")`},
		"empty template":       {"const s = ``", `const s = ""`},
		"interpolated member":  {"res.send(`Hola ${req.params.name}!`)", `res.send("Hola " + req.params.name + "!")`},
		"expression is parens": {"const s = `n=${a + b}`", `const s = "n=" + (a + b)`},
		"lone interpolation":   {"const s = `${name}`", `const s = "" + name`},
		"escapes and newline":  {"const s = `a\\`b\nc\\${x}`", `const s = "a` + "`" + `b\nc${x}"`},
		"nested template":      {"const s = `a${`b${c}`}`", `const s = "a" + ("b" + c)`},
		"strings untouched":    {`const s = "${x} 7/2"`, `const s = "${x} 7/2"`},
		"comments untouched":   {"// `x` 7 / 2\nconst a = 1", "// `x` 7 / 2\nconst a = 1"},
		"int division":         {"const h = 7 / 2", "const h = 7.0 / 2"},
		"tight division":       {"const h = 7/2", "const h = 7.0/2"},
		"float left untouched": {"const h = 7.5 / 2", "const h = 7.5 / 2"},
		"ident untouched":      {"const h = x1 / 2", "const h = x1 / 2"},
		"var right untouched":  {"const h = 7 / n", "const h = 7 / n"},
		"compound assign":      {"x /= 2", "x /= 2"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := normalizeGopressSource(tc.in); got != tc.want {
				t.Fatalf("normalizeGopressSource(%q)\n got: %s\nwant: %s", tc.in, got, tc.want)
			}
		})
	}
}
