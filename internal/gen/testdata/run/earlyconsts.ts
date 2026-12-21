import { z } from "zod"

export const TOKEN_TYPE = "mobile-access" as const
const ISSUER = "movitaxi"
const DEFAULTS: { currency: string; tip: number } = { currency: "UYU", tip: 0 }

const claimsSchema = z.object({
  typ: z.literal(TOKEN_TYPE),
  iss: z.literal(ISSUER),
  exp: z.number(),
})

export type Claims = z.infer<typeof claimsSchema>

function settings(tenantId: string, row: { tenantId: string; currency: string; tip: number } | null) {
  return row ?? { tenantId, ...DEFAULTS }
}

type Settings = ReturnType<typeof settings>

function show(s: Settings): string {
  return `${s.tenantId}:${s.currency}:${s.tip}`
}

export async function main(): Promise<void> {
  const r = claimsSchema.safeParse({ typ: "mobile-access", iss: "movitaxi", exp: 5 })
  if (r.success) {
    const c: Claims = r.data
    console.log(c.typ, c.iss, c.exp)
  }
  console.log(claimsSchema.safeParse({ typ: "x", iss: "movitaxi", exp: 5 }).success)
  console.log(show(settings("t1", null)), show(settings("t2", { tenantId: "t2", currency: "USD", tip: 5 })))
}
