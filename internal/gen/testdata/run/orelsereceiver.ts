import { errAsync, okAsync, type ResultAsync } from "neverthrow"

// orElse(() => okAsync([])) of a ResultAsync of a readonly array: the
// empty array is of its elements, which the next andThen reads.
interface Membership {
  readonly tenantId: string
  readonly role: string
}

function list(userId: string): ResultAsync<readonly Membership[], Error> {
  if (userId === "none") return errAsync(new Error("down"))
  return okAsync([{ tenantId: "t1", role: "admin" }, { tenantId: "t2", role: "staff" }])
}

function tenants(userId: string): ResultAsync<string, never> {
  return list(userId)
    .orElse(() => okAsync([]))
    .andThen((memberships) => okAsync(memberships.map((m) => m.tenantId).join(",") || "-"))
}

export async function main(): Promise<void> {
  console.log((await tenants("u1"))._unsafeUnwrap(), (await tenants("none"))._unsafeUnwrap())
}
