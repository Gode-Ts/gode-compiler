// zod 3's API (zod/v3), with its issues and messages; zodv3.out is what
// zod 4.6.6's zod/v3 prints under Node (the test runs offline).
import { z, type ZodType } from "zod/v3"

function issues(s: ZodType<unknown>, v: unknown): string {
  const r = s.safeParse(v)
  if (r.success) return "ok " + JSON.stringify(r.data)
  return r.error.issues.map((i) => i.code + "@" + i.path.join(".") + ": " + i.message).join(" | ")
}

function normalizeDay(value: Date | string): string | Date {
  if (value instanceof Date) {
    if (Number.isNaN(value.getTime())) return value
    return value.toISOString().slice(0, 10)
  }
  return value.trim()
}

function blankToNaN(value: unknown): unknown {
  if (typeof value !== "string") return value
  const t = value.trim()
  return t.length > 0 ? t : Number.NaN
}

function pick<T extends readonly [string, ...string[]]>(allowed: T) {
  return z.enum(allowed).optional()
}

const day = z
  .union([z.string(), z.date()])
  .transform((value, ctx) => {
    const n = normalizeDay(value)
    if (typeof n !== "string") {
      ctx.addIssue({ code: z.ZodIssueCode.custom, message: "Invalid day" })
      return z.NEVER
    }
    return n
  }) as unknown as ZodType<string>

const cents = z.preprocess(blankToNaN, z.coerce.number().int().nonnegative()) as unknown as ZodType<number>

const tools = { day, cents, pick } as const

export function main(): void {
  console.log(issues(z.string(), 5))
  console.log(issues(z.object({ a: z.string() }), {}))
  console.log(issues(z.string(), undefined), issues(z.string(), null))
  console.log(issues(z.string().optional(), undefined), issues(z.string().optional(), null))
  console.log(issues(z.string().nullable(), null), issues(z.string().nullable(), undefined))
  const withNull: unknown = JSON.parse('{"a":null}')
  const withUndefined: { a?: number } = { a: undefined }
  console.log(issues(z.object({ a: z.string().nullish() }), withNull), issues(z.object({ a: z.number().optional() }), withUndefined))
  console.log(issues(z.object({ a: z.string() }), withNull), issues(z.object({ a: z.number() }), withUndefined))
  console.log(issues(z.string().min(3), "ab"))
  console.log(issues(z.string().max(2), "abc"))
  console.log(issues(z.string().length(2), "abc"))
  console.log(issues(z.string().email(), "x"))
  console.log(issues(z.string().uuid(), "x"))
  console.log(issues(z.string().url(), "x"))
  console.log(issues(z.number().int(), 1.5))
  console.log(issues(z.number().positive(), 0))
  console.log(issues(z.number().nonnegative(), -1))
  console.log(issues(z.number().lte(5), 6))
  console.log(issues(z.number(), Number.NaN))
  console.log(issues(z.string().refine((s) => s.length > 1), "a"))
  console.log(issues(z.date(), "2024"))
  console.log(issues(z.date(), new Date("nope")))
  console.log(issues(z.literal(5), 6))
  console.log(issues(z.enum(["a", "b"]), "c"))
  const none: number[] = []
  console.log(issues(z.array(z.number()).min(1), none))
  console.log(issues(z.string().regex(/^a/), "b"))
  console.log(issues(z.string().startsWith("a"), "b"))
  console.log(issues(z.object({ a: z.number() }).strict(), { a: 1, b: 2 }))
  console.log(issues(z.object({ a: z.number(), b: z.string() }), { a: "x" }))
  console.log(issues(z.string().datetime(), "2024-01-15T10:30:00Z"))
  console.log(issues(z.string().datetime(), "2024-01-15T10:30:00+03:00"))
  console.log(issues(z.string().datetime({ offset: true }), "2024-01-15T10:30:00+03:00"))
  console.log(issues(z.string().datetime({ offset: true }), "2024-02-30T10:30:00Z"))
  for (const v of ["2024-02-29", " 2024-05-06 ", new Date(Date.UTC(2024, 4, 6, 12)), new Date("nope"), 7] as unknown[]) {
    console.log("day", issues(tools.day, v))
  }
  for (const v of [5, "12", "", "  ", -1, 2.5, "x"] as unknown[]) {
    console.log("cents", issues(tools.cents, v))
  }
  const sort = tools.pick(["name", "date"])
  console.log(issues(sort, "name"), issues(sort, "x"))
  console.log(issues(z.object({ s: sort }), {}))
}
