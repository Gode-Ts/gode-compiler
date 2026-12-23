import { ResultAsync, okAsync, ok, err, type ResultAsync as ResultAsyncType } from "neverthrow"

interface ResetRecord {
  resetEmailSent: true
  resetToken: string | null
  expiresAt: string | null
}

interface User {
  id: string
}

function toError(e: unknown): Error {
  return e instanceof Error ? e : new Error(String(e))
}

async function findByEmail(email: string): Promise<User | null> {
  return email === "a@b.c" ? { id: "u1" } : null
}

async function createToken(input: { userId: string }): Promise<{ expiresAt: string }> {
  return { expiresAt: "2026-12-24T00:00:00.000Z-" + input.userId }
}

function requestReset(email: string): ResultAsyncType<ResetRecord, Error> {
  return ResultAsync.fromPromise(findByEmail(email), toError).andThen((user) => {
    if (!user) {
      return okAsync({
        resetEmailSent: true as const,
        resetToken: null,
        expiresAt: null,
      })
    }
    const resetToken = "tok-" + user.id
    return ResultAsync.fromPromise(createToken({ userId: user.id }), toError).map((record) => ({
      resetEmailSent: true as const,
      resetToken,
      expiresAt: record.expiresAt,
    }))
  })
}

function check(n: number): ResultAsyncType<{ n: number; label: string | null }, Error> {
  return okAsync(n).andThen((v) => {
    if (v < 0) {
      return err(new Error("negative"))
    }
    if (v === 0) {
      return ok({ n: v, label: null })
    }
    return okAsync({ n: v, label: "pos" })
  })
}

export async function main(): Promise<void> {
  const a = await requestReset("a@b.c")
  console.log(JSON.stringify(a.isOk() ? a.value : null))
  const b = await requestReset("x@y.z")
  console.log(JSON.stringify(b.isOk() ? b.value : null))
  for (const n of [-1, 0, 3]) {
    const r = await check(n)
    console.log(r.isOk() ? JSON.stringify(r.value) : r.error.message)
  }
}
