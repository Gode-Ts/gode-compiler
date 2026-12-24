// The schema of a property of an object schema, schema.shape.name: made
// nullable in an extend, and parsed on its own.
import { z } from "zod"

const materialization = z.object({
  assignmentId: z.string().min(1),
  isMandatory: z.boolean(),
  label: z.string().max(5),
})

const occurrence = materialization.extend({
  assignmentId: materialization.shape.assignmentId.nullable(),
  occurrenceId: z.string(),
})

export function main(): void {
  const ok = occurrence.safeParse({ assignmentId: null, isMandatory: true, label: "x", occurrenceId: "o1" })
  console.log(ok.success, ok.success ? ok.data.assignmentId : "-")
  const bad = occurrence.safeParse({ assignmentId: "", isMandatory: true, label: "x", occurrenceId: "o1" })
  console.log(bad.success, bad.success ? "" : bad.error.issues.map((i) => `${i.path.join(".")}:${i.code}`).join(","))
  const label = materialization.shape.label.safeParse("demasiado")
  console.log(label.success, materialization.shape.isMandatory.parse(false))
}
