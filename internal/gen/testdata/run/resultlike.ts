// Results as TypeScript unions hold them: Result | ResultAsync | a Promise
// of them, one type; a Result where an object of its members is read, as
// a "result-like" is duck-typed; Result<T> | T for T a string, an object
// or void, told apart by typeof and in; and T inferred through unions.
import { err, errAsync, ok, okAsync, Result, ResultAsync } from "neverthrow"

type HandlerResult<T> = Result<T, Error> | ResultAsync<T, Error> | Promise<Result<T, Error> | ResultAsync<T, Error>>

type ResultLike<TValue, TError = unknown> =
  | Result<TValue, TError>
  | {
      error?: TError
      isErr(): boolean
      value?: TValue
    }

interface Task {
  readonly id: string
  readonly done: boolean
}

type MaybeTask = Result<Task, Error> | Task
type MaybeText = Result<string, Error> | string
type Never = Result<never, Error> | never

function toError(cause: unknown): Error {
  return cause instanceof Error ? cause : new Error(String(cause))
}

async function unwrapResultLike<TValue>(
  result: Promise<ResultLike<TValue> | TValue> | ResultLike<TValue> | TValue,
): Promise<TValue> {
  const value = await result

  if (typeof value === "object" && value !== null && "isErr" in value && typeof value.isErr === "function") {
    const resultLike = value as {
      error?: unknown
      isErr(): boolean
      value?: TValue
    }

    if (resultLike.isErr()) {
      return Promise.reject(toError(resultLike.error))
    }

    return resultLike.value as TValue
  }

  return value as TValue
}

function settle<T>(r: HandlerResult<T>): ResultAsync<T, Error> {
  return ResultAsync.fromPromise(
    Promise.resolve(r).then((resolved) => unwrapResultLike(resolved as Result<T, Error> | T)),
    toError,
  )
}

function pick(n: number): HandlerResult<string> {
  if (n === 0) return ok("cero")
  if (n === 1) return okAsync("uno")
  if (n === 2) return errAsync(new Error("dos"))
  return err(new Error("otro"))
}

export async function main(): Promise<void> {
  for (const n of [0, 1, 2, 3]) {
    const r = await settle(pick(n))
    console.log(n, r.isOk() ? r.value : r.error.message)
  }
  const a = await settle(ok("hola"))
  const b = await settle(err<string, Error>(new Error("mal")))
  const c = await settle(okAsync<Task, Error>({ id: "t1", done: false }))
  const d = await settle(ok<void, Error>(undefined))
  console.log(a.isOk() ? a.value : a.error.message, b.isOk() ? b.value : b.error.message)
  console.log(c.isOk() ? c.value.id : c.error.message, d.isOk())
  console.log(await unwrapResultLike(7), await unwrapResultLike({ id: "t2", done: true }))
  const t: MaybeTask = ok({ id: "t", done: true })
  const s: MaybeText = "x"
  const e: Never = err(new Error("e"))
  console.log(typeof t, typeof s, typeof e)
}
