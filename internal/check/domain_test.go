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
	_, diags = Check([]*syntax.File{file}, Zod{}, Neverthrow{}, NodeCrypto{}, UUID{})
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
	// A mapped type over the keys of an object type is that object type's.
	if diags := checkLibs(t, `
type Frozen<T> = { readonly [K in keyof T]: T[K] }
export const a: Frozen<{ x: number }> = { x: 1 }
`); diags != "" {
		t.Fatalf("unexpected errors:\n%s", diags)
	}
	diags := checkLibs(t, `
type Scores = { [K in string]: number }
type Unwrap<T> = T extends Promise<infer U> ? U : T
export const a: Scores = {}
export const b: Unwrap<Promise<string>> = "s"
`)
	if !strings.Contains(diags, "mapped types are not supported yet") {
		t.Errorf("missing the mapped type's error in:\n%s", diags)
	}
	// Unwrap<Promise<string>>, a conditional type with infer, is string.
	if strings.Contains(diags, "conditional") || strings.Contains(diags, "in.ts:5") {
		t.Errorf("the conditional type is not read as string:\n%s", diags)
	}
}

// TestCheckDomainLibraries: node:crypto's randomUUID, createHash and
// createHmac only, of the algorithms and encodings Go has; uuid's v3, v4,
// v5, v7, validate, version, NIL and MAX, without options; instanceof Date of what may be a Date.
func TestCheckDomainLibraries(t *testing.T) {
	cases := []struct{ src, want string }{
		{"import { scryptSync } from \"node:crypto\"\n", "gode supports randomUUID, createHash, createHmac, randomBytes and timingSafeEqual"},
		{"import { createHash } from \"node:crypto\"\nexport const h: string = createHash(\"sha3-256\").update(\"a\").digest(\"hex\")\n", "algorithm \"sha3-256\" is not supported"},
		{"import { createHash } from \"node:crypto\"\nexport const h: string = createHash(\"sha256\").update(\"a\").digest(\"utf16le\")\n", "encoding \"utf16le\" is not supported"},
		{"import { createHmac } from \"node:crypto\"\nexport const h: string = createHmac(\"sha256\").digest(\"hex\")\n", "createHmac takes the algorithm and a string key"},
		{"import { inspect } from \"node:util\"\n", "gode supports isDeepStrictEqual"},
		{"import { randomUUID } from \"node:crypto\"\nexport const id: number = randomUUID()\n", "type string is not assignable to number"},
		{"export function f(n: number): boolean { return n instanceof Date }\n", "instanceof Date needs a Date"},
		{"import { v1 } from \"uuid\"\n", "uuid's \"v1\" is not supported"},
		{"import { ok, okAsync, Result, ResultAsync } from \"neverthrow\"\nexport const r: ResultAsync<number, string> = ok(1)\n", "type Result<number, string> is not assignable to ResultAsync<number, string>"},
		{"import { ok, okAsync, Result, ResultAsync } from \"neverthrow\"\nexport async function f(): Promise<boolean> { return okAsync(1).isOk() }\n", "ResultAsync has no isOk: await it for its Result"},
		{"import { ok, okAsync, Result, ResultAsync } from \"neverthrow\"\nexport const r = ok(1).andThen((n) => okAsync(n))\n", "use asyncAndThen"},
		{"import { ok, okAsync, Result, ResultAsync } from \"neverthrow\"\nexport function f(): number { const r: Result<number, string> = okAsync(1); return 0 }\n", "is not assignable to Result<number, string>"},
		{"import { ok, okAsync, Result, ResultAsync } from \"neverthrow\"\nexport function f(): number { return 1 }\nexport async function g(): Promise<number> { return await f() }\n", "await target \"f\" must return Promise<T>"},
		{"import * as uuid from \"uuid\"\n", "import the names, as import { name } from \"uuid\""},
		{"import { v7 } from \"uuid\"\nexport const id = v7({ msecs: 1 })\n", "options and buffers are not supported"},
		{"import { v5 } from \"uuid\"\nexport const id = v5(\"a\", v5.OID)\n", "has DNS and URL"},
		{"import { version } from \"uuid\"\nexport const n: string = version(\"x\")\n", "type number is not assignable to string"},
		{"import { v5 } from \"uuid\"\nexport const id = v5(1, v5.DNS)\n", "expected string, got number"},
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
