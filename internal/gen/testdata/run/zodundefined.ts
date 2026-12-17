// zod 4 with undefined and null inputs; zodundefined.out is what zod 4.6.6
// prints under Node (the test runs offline).
import { z } from "zod"

function issues(s: z.ZodType, v: unknown): string {
  const r = s.safeParse(v)
  if (r.success) return "ok " + JSON.stringify(r.data)
  return r.error.issues.map((i) => i.code + "@" + i.path.join(".") + ": " + i.message).join(" | ")
}

const User = z.object({ name: z.string(), nick: z.string().optional(), note: z.string().nullable() })

export function main(): void {
  console.log(issues(z.string(), undefined), "|", issues(z.string(), null))
  console.log(issues(z.string().optional(), undefined), "|", issues(z.string().optional(), null))
  console.log(issues(z.string().nullable(), null), "|", issues(z.string().nullable(), undefined))
  console.log(issues(User, JSON.parse('{"name":"a","note":null}')))
  console.log(issues(User, JSON.parse('{"name":"a"}')))
  const loose: { name: string; nick?: string; note?: string | null } = { name: "b", nick: undefined }
  console.log(issues(User, loose))
}
