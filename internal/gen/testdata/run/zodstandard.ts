// A zod schema where a Standard Schema is read, as zod's implement it:
// validate parses and gives { value } or { issues }, and S extends
// StandardSchemaV1 inferred from one reads what the schema does.
import { z } from "zod"

interface Props<Input, Output> {
  readonly version: 1
  readonly vendor: string
  readonly validate: (value: unknown) => Outcome<Output> | Promise<Outcome<Output>>
  readonly types?: { readonly input: Input; readonly output: Output } | undefined
}

interface StandardSchemaV1<Input = unknown, Output = Input> {
  readonly "~standard": Props<Input, Output>
}

interface Success<T> {
  readonly value: T
  readonly issues?: undefined
}

interface Issue {
  readonly message: string
  readonly path?: ReadonlyArray<PropertyKey | { readonly key: PropertyKey }> | undefined
}

interface Failure {
  readonly issues: ReadonlyArray<Issue>
}

type Outcome<T> = Success<T> | Failure

type OutputOf<S extends StandardSchemaV1> = NonNullable<S["~standard"]["types"]>["output"]

function check<S extends StandardSchemaV1>(schema: S, input: unknown): OutputOf<S> | string {
  let result = schema["~standard"].validate(input)
  if (result instanceof Promise) {
    result = await_(result)
  }
  if (result.issues) {
    return result.issues.map((i) => (i.path ?? []).length + " " + i.message).join("; ")
  }
  return result.value as OutputOf<S>
}

function await_<T>(x: T): T {
  return x
}

interface Definition {
  readonly type: string
  readonly schema: StandardSchemaV1<unknown, unknown>
}

const Task = z.object({ title: z.string().min(1), tags: z.array(z.string()).max(2) })

export function main(): void {
  const defs: Definition[] = [{ type: "task", schema: Task }, { type: "count", schema: z.number().int() }]
  for (const d of defs) {
    const r = d.schema["~standard"].validate(d.type === "task" ? { title: "x", tags: ["a"] } : 2.5)
    console.log(d.type, d.schema["~standard"].vendor, d.schema["~standard"].version, r instanceof Promise ? "async" : r.issues ? r.issues.length + " " + r.issues[0].message : JSON.stringify(r.value))
  }
  const ok = check(Task, { title: "Comprar", tags: ["casa"] })
  console.log(typeof ok === "string" ? ok : ok.title + " " + ok.tags.length)
  console.log(check(Task, { title: "", tags: ["a", "b", "c"] }))
  console.log(check(Task, "nope"))
}
