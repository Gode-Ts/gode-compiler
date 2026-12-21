package compiler_test

import (
	"strings"
	"testing"
)

// Two files keep each a getSecret, a TTL, an encode, an interface Row and
// a class Cache to themselves; a third exports one encode another file
// imports. Each reads its own, the class its name, as Node runs them.
func TestPrivateNamesOfEachFile(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	result := compileFiles(t, map[string]string{
		"main.ts": `import { describeA, signA } from "./a"
import { describeB, signB, wrapB } from "./b"

export async function main(): Promise<void> {
  console.log(signA(1), "|", signB(2), "|", wrapB("x"))
  console.log(describeA(), "|", describeB())
}
`,
		"a.ts": `const TTL = 60

function getSecret(): string {
  return "secret-a"
}

function encode(value: unknown): string {
  return "a:" + JSON.stringify(value)
}

export function signA(n: number): string {
  return encode({ n, ttl: TTL }) + "." + getSecret()
}

interface Row {
  id: number
}

class Cache {
  rows: Row[] = [{ id: 1 }]
}

export function describeA(): string {
  const c = new Cache()
  return c.constructor.name + ":" + c.rows.length
}
`,
		"b.ts": `import { encode } from "./c"

const TTL = 120

function getSecret(): string {
  return "secret-b"
}

export function signB(n: number): string {
  return encode({ n, ttl: TTL }) + "." + getSecret()
}

export function wrapB(x: string): string {
  return encode(x) + TTL
}

interface Row {
  label: string
}

class Cache {
  rows: Row[] = [{ label: "x" }, { label: "y" }]
}

export function describeB(): string {
  const c = new Cache()
  const getSecret = (k: string) => k.toUpperCase()
  return c.constructor.name + ":" + c.rows.map((r) => r.label).join(",") + ":" + getSecret("s")
}
`,
		"c.ts": `export function encode(value: unknown): string {
  return "c:" + JSON.stringify(value)
}
`,
	})
	if result.Diagnostics.HasErrors() {
		t.Fatal(result.Diagnostics.String())
	}
	want := `a:{"n":1,"ttl":60}.secret-a | c:{"n":2,"ttl":120}.secret-b | c:"x"120
Cache:1 | Cache:x,y:S
`
	if got := string(buildAndRun(t, t.TempDir(), result)); got != want {
		t.Errorf("output = %q, want %q", got, want)
	}
}

// A message about a renamed name shows it as the file wrote it.
func TestPrivateNamesInMessages(t *testing.T) {
	result := compileFiles(t, map[string]string{
		"main.ts": `import { one } from "./a"

function helper(): number {
  return 1
}

export async function main(): Promise<void> {
  console.log(one() + helper())
}
`,
		"a.ts": `function helper(): number {
  return 2
}

export function one(): number {
  return helper(3)
}
`,
	})
	msg := result.Diagnostics.String()
	if !result.Diagnostics.HasErrors() || strings.Contains(msg, "__") {
		t.Fatalf("want an error naming helper as written, got %q", msg)
	}
}
