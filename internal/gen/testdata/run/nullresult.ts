import { ResultAsync, okAsync, type ResultAsync as ResultAsyncType } from "neverthrow"

interface AdminUser {
  id: string
  role: string
}

function toError(e: unknown): Error {
  return e instanceof Error ? e : new Error(String(e))
}

function countAdmins(n: number): Promise<number> {
  return Promise.resolve(n)
}

function ensure(n: number): ResultAsyncType<AdminUser | null, Error> {
  return ResultAsync.fromPromise(countAdmins(n), toError).andThen((count): ResultAsyncType<AdminUser | null, Error> => {
    if (count > 0) {
      return ResultAsync.fromPromise(Promise.resolve(null), toError)
    }
    return okAsync({ id: "u1", role: "super-admin" })
  })
}

export async function main(): Promise<void> {
  const a = await ensure(1)
  console.log(a.isOk(), a.isOk() ? JSON.stringify(a.value) : "")
  const b = await ensure(0)
  console.log(b.isOk(), b.isOk() ? b.value?.id ?? "none" : "")
  const c = await ensure(2)
  console.log(c.isOk() && c.value === null)
}
