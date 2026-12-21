import { errAsync, okAsync, type ResultAsync } from "neverthrow"

interface Item {
  id: string
  label: string
}

class QueryBus {
  execute<T>(id: string, input: { tenantId: string }): ResultAsync<T, Error> {
    if (id === "fail") return errAsync(new Error(`no handler ${id}`))
    const rows: Item[] = [{ id: `${input.tenantId}-1`, label: id }]
    return okAsync(rows as T)
  }
}

async function availability(tenantId: string): Promise<boolean> {
  return tenantId.startsWith("t")
}

export async function main(): Promise<void> {
  const bus = new QueryBus()
  const [origins, pensions, available] = await Promise.all([
    bus.execute<readonly Item[]>("origins", { tenantId: "t1" }),
    bus.execute<readonly Item[]>("fail", { tenantId: "t1" }),
    availability("t1"),
  ])
  const originOptions = origins.isOk() ? origins.value : []
  const pensionOptions = pensions.isOk() ? pensions.value : []
  console.log(originOptions.map((o) => o.label).join(","), pensionOptions.length, available)
  console.log(pensions.isErr() ? pensions.error.message : "ok")
  const [a, b] = await Promise.all([bus.execute<readonly Item[]>("x", { tenantId: "t2" }), bus.execute<readonly Item[]>("y", { tenantId: "t3" })])
  console.log(a.isOk() && b.isOk() ? a.value[0]?.id + " " + b.value[0]?.id : "err")
  const all = await Promise.all([bus.execute<readonly Item[]>("p", { tenantId: "t4" }), bus.execute<readonly Item[]>("fail", { tenantId: "t4" })])
  console.log(all.map((r) => (r.isOk() ? r.value.length : r.error.message)).join(";"))
}
