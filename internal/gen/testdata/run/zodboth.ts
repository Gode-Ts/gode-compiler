// zod 4 and zod 3 (zod/v3) in one program, as a package of zod 3 in a
// program of zod 4: each schema has the issues of the zod that made it.
// zodboth.out is what zod 4.6.6 prints under Node (the test runs offline).
import { z } from "zod"
import { z as z3 } from "zod/v3"

function issues(s: z.ZodType, v: unknown): string {
  const r = s.safeParse(v)
  if (r.success) return "ok " + JSON.stringify(r.data)
  return r.error.issues.map((i) => i.code + "@" + i.path.join(".") + ": " + i.message).join(" | ")
}

function issues3(s: z3.ZodType, v: unknown): string {
  const r = s.safeParse(v)
  if (r.success) return "ok " + JSON.stringify(r.data)
  return r.error.issues.map((i) => i.code + "@" + i.path.join(".") + ": " + i.message).join(" | ")
}

const Name4 = z.string().min(2).optional()
const Name3 = z3.string().min(2).optional()
const Day3 = z3.string().datetime()
const Mail4 = z.string().email()
const Mail3 = z3.string().email().max(5)

export function main(): void {
  const none: number[] = []
  console.log(issues(Name4, "a"), "||", issues3(Name3, "a"))
  console.log(issues(Name4, undefined), "||", issues3(Name3, undefined))
  console.log(issues(z.object({ n: z.number() }), {}), "||", issues3(z3.object({ n: z3.number() }), {}))
  console.log(issues3(Day3, "ayer"), "||", issues(Mail4, "x"), "||", issues3(Mail3, "x@y.com"))
  console.log(issues(z.array(z.number()).min(1), none), "||", issues3(z3.array(z3.number()).min(1), none))
  console.log(issues(z.coerce.number().int(), "1.5"), "||", issues3(z3.coerce.number().int(), "1.5"))
}
