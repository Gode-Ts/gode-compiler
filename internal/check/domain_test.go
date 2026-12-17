package check

import (
	"strings"
	"testing"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

func checkLibs(t *testing.T, src string) string {
	t.Helper()
	file, diags := syntax.Parse("in.ts", []byte(src))
	if diags.HasErrors() {
		t.Fatalf("parse errors:\n%s", diags.String())
	}
	_, diags = Check([]*syntax.File{file}, Zod{}, Neverthrow{}, NodeCrypto{})
	return diags.String()
}

// TestCheckUnusedGenericsAreNotChecked: a generic function's signature
// is checked for each instance, so one that is never called may use
// types gode does not support; using them is still an error.
func TestCheckUnusedGenericsAreNotChecked(t *testing.T) {
	if diags := checkLibs(t, `
type Frozen<T> = { readonly [K in keyof T]: T[K] }
type Unwrap<T> = T extends Promise<infer U> ? U : T
function freeze<T>(v: T): Frozen<T> { return v as Frozen<T> }
function unwrap<T>(v: T): Unwrap<T> { return v as Unwrap<T> }
export function main(): void { console.log("ok") }
`); diags != "" {
		t.Fatalf("unexpected errors:\n%s", diags)
	}
	diags := checkLibs(t, `
type Frozen<T> = { readonly [K in keyof T]: T[K] }
type Unwrap<T> = T extends Promise<infer U> ? U : T
export const a: Frozen<{ x: number }> = { x: 1 }
export const b: Unwrap<Promise<string>> = "s"
`)
	for _, want := range []string{"mapped types are not supported yet", "conditional types are not supported yet"} {
		if !strings.Contains(diags, want) {
			t.Errorf("missing %q in:\n%s", want, diags)
		}
	}
}

// TestCheckDomainLibraries: zod or zod/v3, not both; node:crypto's
// randomUUID only; instanceof Date of what may be a Date.
func TestCheckDomainLibraries(t *testing.T) {
	cases := []struct{ src, want string }{
		{"import { z } from \"zod\"\nimport { z as z3 } from \"zod/v3\"\nexport const a = z.string()\nexport const b = z3.string()\n", "uses zod or zod/v3, not both"},
		{"import { createHash } from \"node:crypto\"\n", "gode supports randomUUID"},
		{"import { randomUUID } from \"node:crypto\"\nexport const id: number = randomUUID()\n", "type string is not assignable to number"},
		{"export function f(n: number): boolean { return n instanceof Date }\n", "instanceof Date needs a Date"},
		{"import { ok, type Result } from \"neverthrow\"\nexport function f(): Result<void, Error> { return ok(1) }\n", "expected undefined, got number"},
	}
	for _, c := range cases {
		if diags := checkLibs(t, c.src); !strings.Contains(diags, c.want) {
			t.Errorf("%q: want %q, got:\n%s", c.src, c.want, diags)
		}
	}
	if diags := checkLibs(t, `
import { z, type ZodType, type ZodTypeAny, type output } from "zod/v3"
import { ok, err, type Result } from "neverthrow"
function parse<S extends ZodTypeAny>(s: S, v: unknown): Result<output<S>, string> {
  const r = s.safeParse(v)
  return r.success ? ok(r.data) : err(r.error.issues[0].message)
}
const name: ZodType<string> = z.string().min(1)
export function main(): void {
  const r = parse(name, "x")
  console.log(r.isOk() ? r.value.toUpperCase() : r.error)
}
`); diags != "" {
		t.Fatalf("unexpected errors:\n%s", diags)
	}
}
