// withClient<T>(work: (c) => Promise<T>): ResultAsync<T, E> where a
// ResultAsync<readonly View[], E> is returned: T is View[], of which the
// arrow's literals are.
import { ResultAsync, errAsync } from "neverthrow"

interface EarningView {
  readonly amount: { readonly currency: string; readonly minorUnits: number }
  readonly driverId: string
  readonly status: string
}

interface Row {
  currency: string
  amountMinorUnits: number
  driverId: string
  status: string
}

class Client {
  async findMany(): Promise<Row[]> {
    return [{ currency: "UYU", amountMinorUnits: 1200, driverId: "d1", status: "paid" }]
  }
}

class Adapter {
  private client = new Client()

  private withClient<TValue>(work: (client: Client) => Promise<TValue>): ResultAsync<TValue, Error> {
    return ResultAsync.fromPromise(work(this.client), (e) => (e instanceof Error ? e : new Error(String(e))))
  }

  list(driverId: string): ResultAsync<readonly EarningView[], Error> {
    if (driverId === "") return errAsync(new Error("denied"))
    return this.withClient(async (client) => {
      const rows = await client.findMany()
      return rows.map((row) => ({
        amount: { currency: row.currency, minorUnits: row.amountMinorUnits },
        driverId: row.driverId,
        status: row.status,
      }))
    })
  }
}

export async function main(): Promise<void> {
  const adapter = new Adapter()
  const ok = await adapter.list("d1")
  console.log(ok.isOk() ? JSON.stringify(ok.value) : ok.error.message)
  const denied = await adapter.list("")
  console.log(denied.isOk() ? "ok" : denied.error.message)
}
