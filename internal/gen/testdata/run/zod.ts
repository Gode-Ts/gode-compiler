// zod schemas, validated by gode's runtime; zod.out is what zod 4.6.7
// prints under Node (the test runs offline, without the package).
import { z } from "zod"

const Tag = z.enum(["work", "home", "urgent"])

const Task = z.object({
  title: z.string().trim().min(3, "El título necesita 3 letras"),
  done: z.boolean().default(false),
  priority: z.number().int().min(1).max(5),
  tags: z.array(Tag).max(3),
  email: z.string().email({ message: "Email inválido" }).optional(),
  note: z.string().nullable(),
})

type Task = z.infer<typeof Task>

const Signup = z
  .object({ password: z.string().min(6), confirm: z.string() })
  .refine((v) => v.password === v.confirm, { message: "No coinciden", path: ["confirm"] })

const Id = z.coerce.number().int().positive()
const Slug = z.string().toLowerCase().regex(/^[a-z0-9-]+$/)
const Len = z.string().transform((s) => s.length)
const Point = z.object({ x: z.number(), y: z.number() }).strict()
const Shape = z.union([z.literal("circle"), z.literal("square")])
const Mixed = z.union([z.string(), z.number()])

function describe(t: Task): string {
  return t.title + " p" + t.priority + " " + (t.done ? "hecha" : "pendiente") + " [" + t.tags.join(",") + "]"
}

export async function main(): Promise<void> {
  const input: unknown = JSON.parse('{"title":"  Comprar pan ","priority":2,"tags":["home"],"note":null}')
  const r = Task.safeParse(input)
  if (r.success) {
    console.log(describe(r.data), r.data.email ?? "sin email", r.data.note === null)
  }
  const bad = Task.safeParse(JSON.parse('{"title":"ab","priority":9.5,"tags":["home","x"],"email":"nope","extra":1}'))
  if (!bad.success) {
    console.log(JSON.stringify(bad.error.issues))
    console.log(bad.error.issues.map((i) => i.path.join(".") + ": " + i.message).join(" | "))
    const flat = bad.error.flatten()
    console.log(JSON.stringify(flat))
    console.log(flat.fieldErrors.title?.[0] ?? "-", flat.formErrors.length)
    console.log(z.prettifyError(bad.error))
    console.log(bad.error.message)
  }
  try {
    Signup.parse({ password: "secreto", confirm: "otro" })
  } catch (e) {
    if (e instanceof z.ZodError) {
      console.log("zod", e.issues[0].path[0], e.issues[0].message, e.issues[0].code)
    }
  }
  console.log(Id.parse("42"), Id.safeParse("x").success, Id.safeParse("-3").success)
  console.log(Slug.parse("Hola-Mundo"), Slug.safeParse("con espacio").success)
  console.log(Len.parse("cuatro"))
  const p = Point.safeParse({ x: 1, y: 2, z: 3 })
  console.log(p.success ? "ok" : JSON.stringify(p.error.issues))
  console.log(Shape.parse("circle"), JSON.stringify(Shape.safeParse("tri")))
  const m = Mixed.safeParse(true)
  console.log(m.success ? "" : JSON.stringify(m.error.issues))
  const Small = Task.pick({ title: true, priority: true })
  const s = Small.parse({ title: "hola", priority: 3, tags: 5 })
  console.log(s.title, s.priority, JSON.stringify(s))
  const Loose = Task.partial()
  console.log(JSON.stringify(Loose.parse({})))
  const Ext = Point.extend({ label: z.string().default("p") })
  console.log(JSON.stringify(Ext.parse({ x: 0, y: 1 })))
  const n = z.number().safeParse("3")
  console.log(n.success ? "" : n.error.issues[0].message)
}
