// ResultAsync.combine of a tuple (as const) and of an array: the values,
// or the first error in their order.
import { errAsync, okAsync, ResultAsync } from "neverthrow"

type Role = { id: string; slug: string }

class AppError extends Error {
  constructor(readonly code: string) {
    super(code)
  }
}

function listRoles(tenant: string): ResultAsync<Role[], AppError> {
  return tenant === "" ? errAsync(new AppError("no-tenant")) : okAsync([{ id: "r1", slug: "admin" }])
}

function countMembers(tenant: string): ResultAsync<number, AppError> {
  return ResultAsync.fromPromise(Promise.resolve(tenant.length), () => new AppError("count"))
}

async function load(tenant: string): Promise<string> {
  const r = await ResultAsync.combine([listRoles(tenant), countMembers(tenant)] as const).map(([roles, n]) => roles.map((x) => x.slug).join(",") + " n=" + n)
  return r.match(
    (v) => "ok " + v,
    (e) => "err " + e.code,
  )
}

async function all(tenants: string[]): Promise<string> {
  const r = await ResultAsync.combine(tenants.map((t) => countMembers(t)))
  return r.isOk() ? r.value.join("+") : "err"
}

export async function main(): Promise<void> {
  console.log(await load("acme"))
  console.log(await load(""))
  console.log(await all(["a", "bb", "ccc"]), await all([]))
}
