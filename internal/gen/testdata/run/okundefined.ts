import { err, ok, okAsync, type Result, type ResultAsync } from "neverthrow"

function save(n: number): Result<number, Error> {
  return n > 0 ? ok(n) : err(new Error("negative"))
}

function persist(n: number): Result<void, Error> {
  const written = save(n)
  return written.isErr() ? err(written.error) : ok(undefined)
}

function decide(n: number): ResultAsync<void, Error> {
  return okAsync(n).andThen((v) => (v === 1 ? ok(undefined) : err(new Error("not one"))))
}

function touched(n: number) {
  return save(n).andThen((v) => {
    if (v > 5) return ok(undefined)
    return ok(undefined)
  })
}

export async function main(): Promise<void> {
  console.log(persist(2).isOk(), persist(-1).isErr())
  const a = await decide(1)
  const b = await decide(2)
  console.log(a.isOk(), b.isErr() ? b.error.message : "")
  console.log(touched(7).isOk(), touched(-1).isErr())
}
