import { z } from "zod"

const requiredText = (max: number) => z.string().trim().min(1).max(max)

function optionalBoundedText(max: number) {
  return z.string().trim().max(max).optional()
}

const identifierSchema = z.string().trim().min(1)

export const visitSchema = z.object({
  visitId: identifierSchema,
  visitorName: requiredText(10),
  notes: requiredText(20).optional(),
  relation: optionalBoundedText(5),
})

export type Visit = z.output<typeof visitSchema>

export async function main(): Promise<void> {
  const a = visitSchema.safeParse({ visitId: " v1 ", visitorName: " Ana ", relation: "hija" })
  console.log(a.success, a.success ? JSON.stringify(a.data) : "")
  const b = visitSchema.safeParse({ visitId: "v2", visitorName: "Nombre demasiado largo" })
  console.log(b.success, b.success ? "" : b.error.issues.map((i) => i.path.join(".") + ":" + i.code).join(","))
  const c = visitSchema.safeParse({ visitId: "v3", visitorName: "Bo", relation: "abuela!" })
  console.log(c.success, c.success ? "" : c.error.issues.map((i) => i.path.join(".") + ":" + i.code).join(","))
  const v: Visit = { visitId: "x", visitorName: "y" }
  console.log(v.notes === undefined, v.relation ?? "none")
}
