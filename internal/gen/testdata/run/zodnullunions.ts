import { z } from "zod"

const nullableText = z
  .union([z.string(), z.null(), z.undefined()])
  .transform((value) => {
    const normalized = String(value ?? "").trim()
    return normalized.length > 0 ? normalized : null
  })

const maybeName = z.union([z.string(), z.null()])
const flag = z.union([z.null(), z.boolean()])
const when = z.union([z.date(), z.string(), z.null()])

const filters = z.object({
  subjectType: nullableText,
  owner: maybeName,
  done: flag.optional(),
})

function show(label: string, input: unknown): void {
  const r = filters.safeParse(input)
  console.log(label, r.success ? JSON.stringify(r.data) : r.error.issues.map((i) => `${i.path.join(".")}:${i.code}`).join(","))
}

export async function main(): Promise<void> {
  show("a", { subjectType: "  resident ", owner: "ana", done: true })
  show("b", { subjectType: null, owner: null })
  show("c", { owner: null, done: null })
  show("d", { subjectType: "   ", owner: 5 })
  show("e", { subjectType: 7, owner: "x" })
  const w = when.safeParse(null)
  const s = when.safeParse("2026-01-01")
  console.log(w.success && w.data === null, s.success && typeof s.data === "string" ? s.data : "")
  const t = nullableText.parse(undefined)
  console.log(t === null, nullableText.parse(" ok "))
}
