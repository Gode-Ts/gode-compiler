// ok<T[]>([]) and okAsync([]) where a Result of a list is expected: the
// empty list of the type argument, or of the Result expected.
import { errAsync, ok, okAsync, type Result, type ResultAsync } from "neverthrow"

interface Effect {
  readonly kind: string
}

function effects(open: boolean): Result<readonly Effect[], Error> {
  if (!open) return ok<readonly Effect[]>([])
  return ok([{ kind: "notify" }])
}

function photos(done: boolean): ResultAsync<string[], Error> {
  return done ? okAsync(["a.jpg"]) : okAsync([])
}

function load(fail: boolean): ResultAsync<string[], Error> {
  const source: ResultAsync<string[], Error> = fail ? errAsync(new Error("x")) : okAsync(["b.jpg"])
  return source.orElse(() => okAsync([]))
}

export async function main(): Promise<void> {
  console.log(effects(false)._unsafeUnwrap().length, effects(true)._unsafeUnwrap()[0]?.kind)
  console.log((await photos(true))._unsafeUnwrap().join(","), (await photos(false))._unsafeUnwrap().length)
  console.log((await load(true))._unsafeUnwrap().length, (await load(false))._unsafeUnwrap().join(","))
}
