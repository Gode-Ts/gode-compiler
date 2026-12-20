import { type ZodType, z } from "zod"

export const requiredText = z.string().trim().min(1)
export const id = z.string().min(2).refine((v) => v !== "xx") as unknown as ZodType<string>

function page(n: number): number {
  return Math.max(1, n)
}

export const zp = {
  requiredText,
  id,
  page,
} as const

// Aliases of the object's schemas, which schemas read.
const requiredTextSchema = zp.requiredText
const idSchema = requiredTextSchema



type Person = z.infer<typeof personSchema>

const personSchema = z.object({
  firstName: requiredTextSchema,
  lastName: idSchema,
})

// A schema read after zp is declared, through an alias of its property.
type Badge = z.infer<typeof badgeSchema>

const badgeId = zp.id

const badgeSchema = z.object({
  badge: badgeId,
})

export function main(): void {
  const r = personSchema.safeParse({ firstName: " Ana ", lastName: "Paz" })
  const p: Person | null = r.success ? r.data : null
  console.log(p ? `${p.firstName} ${p.lastName}` : "invalid", personSchema.safeParse({ firstName: "" }).success, zp.page(0))
  const b = badgeSchema.safeParse({ badge: "b7" })
  const badge: Badge | null = b.success ? b.data : null
  console.log(badge ? badge.badge : "invalid", badgeSchema.safeParse({ badge: "xx" }).success)
}
