// okAsync([]) in a branch of a ternary: an empty array of the other
// branch's Result, also inside ResultAsync.combine.
import { ok, okAsync, ResultAsync, type Result } from "neverthrow"

interface Assignment {
  readonly userId: string
  readonly role: string
}

function assignments(userIds: readonly string[]): ResultAsync<Assignment[], Error> {
  return okAsync(userIds.map((userId) => ({ userId, role: "admin" })))
}

function roles(): ResultAsync<string[], Error> {
  return okAsync(["admin", "viewer"])
}

function list(userIds: readonly string[]): ResultAsync<string, Error> {
  return ResultAsync.combine([userIds.length === 0 ? okAsync([]) : assignments(userIds), roles()] as const).map(
    ([found, all]) => `${found.map((a) => `${a.userId}:${a.role}`).join(",") || "-"} de ${all.length}`,
  )
}

function names(raw: string | null): Result<string[], Error> {
  return raw === null ? ok([]) : ok(raw.split(","))
}

export async function main(): Promise<void> {
  console.log((await list(["u1", "u2"]))._unsafeUnwrap(), (await list([]))._unsafeUnwrap())
  console.log(names(null)._unsafeUnwrap().length, names("a,b")._unsafeUnwrap().join("|"))
}
