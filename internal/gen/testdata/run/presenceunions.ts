// Unions of object types told apart by a property being there or not,
// PropertyKey, NonNullable, x instanceof Promise of T | Promise<T>, and a
// property whose name is not a Go name, as Standard Schema writes them.

interface Success<T> {
  readonly value: T
  readonly issues?: undefined
}

interface Failure {
  readonly issues: ReadonlyArray<Issue>
}

type Outcome<T> = Success<T> | Failure

interface Segment {
  readonly key: PropertyKey
}

interface Issue {
  readonly message: string
  readonly path?: ReadonlyArray<PropertyKey | Segment> | undefined
}

interface Props<T> {
  readonly version: 1
  readonly validate: (value: unknown) => Outcome<T> | Promise<Outcome<T>>
  readonly types?: { readonly output: T } | undefined
}

interface Schema<T> {
  readonly "~standard": Props<T>
}

type Output<S extends Schema<unknown>> = NonNullable<S["~standard"]["types"]>["output"]

const numbers: Schema<number> = {
  "~standard": {
    version: 1,
    validate: (value: unknown): Outcome<number> => {
      if (typeof value === "number") {
        return { value: value * 2 }
      }
      return { issues: [{ message: "not a number", path: ["n", 0, { key: "x" }] }] }
    },
  },
}

function where(issue: Issue): string {
  return (issue.path ?? []).map((s) => (typeof s === "object" ? String(s.key) : String(s))).join(".")
}

async function run(schema: Schema<number>, input: unknown): Promise<string> {
  let result = schema["~standard"].validate(input)
  if (result instanceof Promise) {
    result = await result
  }
  if (result.issues) {
    return result.issues.map((i) => where(i) + ": " + i.message).join("; ")
  }
  return "value " + result.value
}

function size(o: Outcome<string>): number {
  if (o.issues !== undefined) {
    return -o.issues.length
  }
  return o.value.length
}

export async function main(): Promise<void> {
  console.log(await run(numbers, 21))
  console.log(await run(numbers, "x"))
  const ok: Outcome<string> = { value: "hola" }
  const bad: Outcome<string> = { issues: [{ message: "a" }, { message: "b" }] }
  console.log(size(ok), size(bad), ok.issues === undefined, bad.issues !== undefined)
  const out: Output<Schema<number>> = 3
  const key: PropertyKey = "k"
  console.log(out + 1, key)
}
