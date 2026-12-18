// z.record: string keys read by a key schema, values by a value schema;
// zod 4 reports a bad key as invalid_key, zod 3 at the key. zodrecord.out
// is what zod 4.6.6 prints under Node.
import { z } from "zod"
import { z as z3 } from "zod/v3"

const scores = z.record(z.string().min(2), z.number())
const loose = z.record(z.string(), z.unknown()).nullable()
const scores3 = z3.record(z3.string().min(2), z3.number())
const values3 = z3.record(z3.number())

type Scores = z.infer<typeof scores>

function total(s: Scores): number {
  let sum = 0
  for (const k of Object.keys(s)) {
    sum += s[k]
  }
  return sum
}

export function main(): void {
  const inputs: unknown[] = [{ ab: 1, cd: 2 }, "x", { a: 1, bc: "no" }, null, [1]]
  for (const input of inputs) {
    const r = scores.safeParse(input)
    console.log("v4", r.success ? JSON.stringify(r.data) : JSON.stringify(r.error.issues))
    const r3 = scores3.safeParse(input)
    console.log("v3", r3.success ? JSON.stringify(r3.data) : r3.error.issues.map((i) => i.path.join(".") + ": " + i.message).join("; "))
  }
  const ok = scores.parse({ zz: 3, yy: 4 })
  console.log(total(ok), Object.keys(ok).join(","))
  const l = loose.parse({ z: 1, a: { b: [1] } })
  console.log(JSON.stringify(l), l === null ? "null" : Object.keys(l).length)
  console.log(JSON.stringify(loose.parse(null)))
  const v = values3.safeParse({ a: 1, b: "x" })
  console.log(v.success ? JSON.stringify(v.data) : v.error.issues.map((i) => i.path.join(".") + ": " + i.message).join("; "))
}
