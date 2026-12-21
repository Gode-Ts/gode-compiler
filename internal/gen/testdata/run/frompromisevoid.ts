import { ResultAsync, errAsync } from "neverthrow"

const rows: string[] = ["a", "b"]

async function deleteMany(tenant: string): Promise<number> {
  if (tenant === "down") {
    throw new Error("db down")
  }
  const n = rows.length
  rows.splice(0)
  return n
}

function toError(e: unknown): Error {
  return e instanceof Error ? e : new Error(String(e))
}

function purge(tenant: string): ResultAsync<void, Error> {
  if (tenant === "") {
    return errAsync(new Error("no tenant"))
  }
  return ResultAsync.fromPromise(
    deleteMany(tenant).then(() => undefined),
    toError,
  )
}

export async function main(): Promise<void> {
  for (const t of ["", "down", "t1"]) {
    const r = await purge(t)
    console.log(r.isOk() ? "ok" : `err ${r.error.message}`, rows.length)
  }
}
