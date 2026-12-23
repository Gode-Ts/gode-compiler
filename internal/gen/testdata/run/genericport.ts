// A class passed as a port by its shape, through as unknown as: the port's
// generic methods ($queryRaw<T>, $transaction<T>, as a Prisma client's) are
// one function for every type, the class's generic methods called at
// unknown types, and the transaction its callback takes the port's value
// of the instance.
interface Row {
  readonly id: string
  readonly count: number
}

class Delegate {
  async upsert<A>(args: A): Promise<unknown> {
    return `upserted ${JSON.stringify(args)}`
  }
}

class Db {
  private rows: Row[] = [{ id: "a", count: 1 }]
  readonly outbox = new Delegate()
  async $queryRaw<T = unknown>(query: string): Promise<T> {
    return (query === "rows" ? this.rows : []) as unknown as T
  }
  async $transaction<R>(fn: (tx: Db) => Promise<R>): Promise<R> {
    return fn(this)
  }
  async find(id: string): Promise<Row | null> {
    return this.rows.find((r) => r.id === id) ?? null
  }
}

interface Tx {
  find(id: string): Promise<Row | null>
  readonly outbox: {
    upsert(args: { where: { id: string }; payload: string }): Promise<unknown>
  }
}

interface Client extends Tx {
  $queryRaw<TValue>(query: string): Promise<TValue>
  $transaction<TValue>(work: (transaction: Tx) => Promise<TValue>): Promise<TValue>
}

async function total(client: Client): Promise<number> {
  const rows = await client.$queryRaw<Row[]>("rows")
  return rows.reduce((n, r) => n + r.count, 0)
}

export async function main(): Promise<void> {
  const client = new Db() as unknown as Client
  console.log(await total(client))
  const found = await client.$transaction(async (tx) => {
    console.log(await tx.outbox.upsert({ where: { id: "a" }, payload: "p" }))
    const r = await tx.find("a")
    return r?.count ?? -1
  })
  console.log(found)
  const label = await client.$transaction<string>(async (tx) => ((await tx.find("z")) === null ? "none" : "some"))
  console.log(label)
}
