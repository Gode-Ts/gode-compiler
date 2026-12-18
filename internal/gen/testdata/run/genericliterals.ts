// Object literals with arrows for a generic interface: properties left
// out, set where they are optional, objects as Records, and functions
// returning a ResultAsync whose type the call infers.
// genericliterals.out is what neverthrow 8.2.0 prints under Node.
import { errAsync, okAsync, ResultAsync } from "neverthrow"

interface Input<T> {
  readonly name: string
  readonly level?: string
  readonly context?: Record<string, unknown>
  readonly note?: string
  readonly run: () => ResultAsync<T, Error>
}

function go<T>(input: Input<T>): ResultAsync<T, Error> {
  const ctx = input.context ?? {}
  console.log(input.name, input.level ?? "-", JSON.stringify(ctx), input.note === undefined)
  return input.run()
}

export async function main(): Promise<void> {
  const a = await go({ name: "a", run: () => okAsync(1) })
  console.log(a.isOk() ? a.value : -1)
  const b = await go({ name: "b", level: "warn", context: { intento: 2, quien: "yo" }, run: () => errAsync(new Error("boom")) })
  console.log(b.isErr() ? b.error.message : "")
  const c = await go({ name: "c", note: "n", run: () => okAsync("x") })
  console.log(c.isOk() ? c.value : "")
}
