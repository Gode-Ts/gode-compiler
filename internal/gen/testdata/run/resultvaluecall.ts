// An arrow that returns an async call through a Result's value,
// () => client.value.store.count(), where a () => Promise<T> is expected.
import { ok, err, type Result } from "neverthrow"

class Store {
  constructor(private readonly rows: string[]) {}

  async count(): Promise<number> {
    return this.rows.length
  }

  async page(skip: number, take: number): Promise<string[]> {
    return this.rows.slice(skip, skip + take)
  }
}

interface Client {
  readonly store: Store
}

async function paginate<T>(input: {
  count: () => Promise<number>
  findMany: (args: { skip: number; take: number }) => Promise<T[]>
}): Promise<{ total: number; records: T[] }> {
  const total = await input.count()
  const records = await input.findMany({ skip: 1, take: 2 })
  return { total, records }
}

function resolveClient(open: boolean): Result<Client, Error> {
  return open ? ok({ store: new Store(["a", "b", "c", "d"]) }) : err(new Error("closed"))
}

async function list(open: boolean): Promise<string> {
  const client = resolveClient(open)
  if (client.isErr()) return client.error.message
  const page = await paginate({
    count: () => client.value.store.count(),
    findMany: ({ skip, take }) => client.value.store.page(skip, take),
  })
  return `${page.total}: ${page.records.join(",")}`
}

export async function main(): Promise<void> {
  console.log(await list(true))
  console.log(await list(false))
}
