// zod 3 (zod/v3): superRefine, z.coerce.date(), a fatal issue of ctx and
// the keys an object does not have; zodv3refine.out is what zod 4.6.6's
// zod/v3 prints under Node (the test runs offline).
import { z } from "zod/v3"

function issues(s: z.ZodTypeAny, v: unknown): string {
  const r = s.safeParse(v)
  if (r.success) return "ok " + JSON.stringify(r.data)
  return r.error.issues.map((i) => i.code + "@" + i.path.join(".") + ": " + i.message).join(" | ")
}

const Range = z
  .object({ from: z.coerce.date(), to: z.coerce.date(), label: z.string().optional() })
  .superRefine((v, ctx) => {
    if (v.from.getTime() > v.to.getTime()) {
      ctx.addIssue({ code: z.ZodIssueCode.custom, message: "from is after to", path: ["from"] })
    }
    if (v.label === "") {
      ctx.addIssue({ code: z.ZodIssueCode.custom, message: "empty label" })
    }
  })

const Stamp = z
  .unknown()
  .transform((v, ctx) => {
    if (typeof v === "string") return v.trim()
    ctx.addIssue({ code: "invalid_union", message: "Invalid input", fatal: true })
    return ""
  })
  .refine((v) => v.length > 0, "empty stamp")

const Loose = z.object({ any: z.unknown(), stamp: Stamp.nullable() })

export function main(): void {
  const nothing: unknown = null
  console.log(issues(Range, { from: "2026-01-01", to: "2026-02-01" }))
  console.log(issues(Range, { from: "2026-03-01", to: 0, label: "" }))
  console.log(issues(Range, { from: "nope", to: nothing }))
  console.log(issues(Range, { from: new Date(5), to: true }))
  console.log(issues(Range, {}))
  console.log(issues(Stamp, "  a "))
  console.log(issues(Stamp, "   "))
  console.log(issues(Stamp, 7))
  console.log(issues(Loose, { stamp: nothing }))
  console.log(issues(Loose, { any: 1, stamp: " x" }))
  console.log(issues(Loose, {}))
}
