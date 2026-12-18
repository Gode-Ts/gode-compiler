// Promises as values, as @zentra-os/result and @zentra-os/logs use them.
// promisevalues.out is what neverthrow 8.2.0 prints under Node (the test
// runs offline).
import { err, errAsync, ok, okAsync, Result, ResultAsync } from "neverthrow"

function toError(cause: unknown): Error {
  return cause instanceof Error ? cause : new Error(String(cause))
}

function unwrap<T>(r: ResultAsync<T, Error>): Promise<T> {
  return r.match<T, never>((v) => v, (e) => Promise.reject(e) as never)
}

class Box {
  static unwrapAsync<T>(r: ResultAsync<T, Error>): Promise<T> {
    return unwrap(r)
  }
}

function fromPromiseResult<T>(create: () => Promise<Result<T, Error>>): ResultAsync<T, Error> {
  return ResultAsync.fromPromise(
    create().then((result) => {
      if (result.isErr()) {
        return Promise.reject(result.error)
      }
      return result.value
    }),
    toError,
  )
}

class Log {
  lines: string[] = []
  push(line: string): void {
    this.lines.push(line)
  }
}

function run<T>(work: () => ResultAsync<T, Error>, log: Log): ResultAsync<T, Error> {
  log.push("start")
  return ResultAsync.fromPromise<T, Error>(
    Promise.resolve().then(() => Box.unwrapAsync(work())),
    toError,
  )
    .map((value) => {
      log.push("ok")
      return value
    })
    .mapErr((error) => {
      log.push("failed " + error.message)
      return error
    })
}

async function half(n: number): Promise<Result<number, Error>> {
  return n % 2 === 0 ? ok(n / 2) : err(new Error(n + " es impar"))
}

async function fail(): Promise<number> {
  throw new Error("se cayó")
}

export async function main(): Promise<void> {
  console.log(await unwrap(okAsync(3)))
  try {
    await unwrap(errAsync(new Error("boom")))
  } catch (e) {
    console.log("caught", e instanceof Error ? e.message : "")
  }
  const log = new Log()
  const a = await run(() => okAsync(10), log)
  const b = await run(() => errAsync(new Error("mal")), log)
  console.log(a.isOk() ? a.value : -1, b.isErr() ? b.error.message : "", log.lines.join(", "))
  const c = await fromPromiseResult(() => half(8))
  const d = await fromPromiseResult(() => half(3))
  console.log(c.isOk() ? c.value : -1, d.isErr() ? d.error.message : "")
  const e = await ResultAsync.fromPromise(fail(), toError)
  console.log(e.isErr() ? e.error.message : "")
  const f = await ResultAsync.fromSafePromise(Promise.resolve(5))
  console.log(f.isOk() ? f.value : -1)
  const g = await fail().catch((cause) => (cause instanceof Error ? cause.message.length : 0))
  console.log(g)
  const steps: string[] = []
  const h = await Promise.resolve(2)
    .then((n) => n * 21)
    .finally(() => steps.push("finally"))
  console.log(h, steps.join(""))
}
