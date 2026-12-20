import { type ZodType, z } from "zod"

export const requiredText = z.string().trim().min(1)
export const id = z.string().min(2).refine((v) => v !== "xx") as unknown as ZodType<string>

function page(n: number): number {
  return Math.max(1, n)
}

// An object of schemas and functions, which a schema reads, whose type a
// type reads (before the module's variables are).
export const zp = {
  requiredText,
  id,
  page,
} as const

type Session = z.infer<typeof sessionSchema>

const sessionSchema = z.object({
  sessionId: zp.requiredText,
  userId: zp.id,
})

function parseSession(input: unknown): string {
  const r = sessionSchema.safeParse(input)
  if (!r.success) return "invalid"
  const s: Session = r.data
  return `${s.sessionId}/${s.userId}`
}

export function main(): void {
  console.log(parseSession({ sessionId: " s1 ", userId: "u1" }), parseSession({ sessionId: "", userId: "x" }), zp.page(0))
}
