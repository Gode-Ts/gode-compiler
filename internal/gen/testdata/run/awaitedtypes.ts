import { err, ok, okAsync, type Result, type ResultAsync } from "neverthrow"

async function loadContext(id: string): Promise<{ tenantId: string; roles: string[] }> {
  return { tenantId: `t-${id}`, roles: ["admin"] }
}

function lookup(id: string): ResultAsync<number, Error> {
  return okAsync(id.length)
}

type Context = Awaited<ReturnType<typeof loadContext>>
type Lookup = Awaited<ReturnType<typeof lookup>>
type Plain = Awaited<Promise<string>>

function describe(ctx: Context): string {
  return `${ctx.tenantId}:${ctx.roles.join(",")}`
}

function settle(r: Lookup): string {
  return r.isOk() ? `ok ${r.value}` : `err ${r.error.message}`
}

function parse(s: string): Result<number, TypeError> {
  const n = Number(s)
  return Number.isNaN(n) ? err(new TypeError(`not a number: ${s}`)) : ok(n)
}

async function later<T>(value: PromiseLike<T> | T): Promise<T> {
  return await value
}

export async function main(): Promise<void> {
  console.log(describe(await loadContext("a")))
  console.log(settle(await lookup("abc")))
  const p: Plain = "plain"
  console.log(p)
  const bad = parse("x")
  console.log(parse("4").isOk(), bad.isErr() ? bad.error.message : "")
  console.log(await later(Promise.resolve(5)))
}
