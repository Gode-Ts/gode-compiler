import { z } from "zod"

const brandIdSchema = z.string().min(2)

const authFields = {
  brandId: brandIdSchema.optional(),
  contractVersion: z.literal(2).optional(),
  channel: z.string().default("web"),
}

const loginSchema = z.strictObject({
  ...authFields,
  email: z.string().email(),
})

const refreshSchema = z.object({
  token: z.string(),
  ...authFields,
  channel: z.enum(["app", "web"]),
})

type Login = z.infer<typeof loginSchema>

function describe(l: Login): string {
  return `${l.email} ${l.brandId ?? "-"} ${l.contractVersion ?? 0} ${l.channel}`
}

export async function main(): Promise<void> {
  const a = loginSchema.safeParse({ email: "a@b.co", brandId: "mv" })
  if (a.success) console.log(describe(a.data), JSON.stringify(a.data))
  console.log(loginSchema.safeParse({ email: "a@b.co", extra: 1 }).success)
  console.log(loginSchema.safeParse({ email: "a@b.co", brandId: "m" }).success)
  const r = refreshSchema.safeParse({ token: "t", channel: "app", contractVersion: 2 })
  if (r.success) console.log(JSON.stringify(r.data), Object.keys(r.data).join(","))
  console.log(refreshSchema.safeParse({ token: "t", channel: "x" }).success)
  console.log(Object.keys(authFields).length)
}
