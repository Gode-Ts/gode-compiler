// Promise.all([...]) as the body of an arrow passed as () => Promise<T>:
// a tuple of the calls' results, read through ResultAsync.
import { ResultAsync } from "neverthrow"

interface Row {
  tenantId: string
}

class Store {
  async findMany(table: string): Promise<Row[]> {
    return [{ tenantId: table + "-t1" }, { tenantId: table + "-t2" }]
  }
  async count(table: string): Promise<number> {
    return table.length
  }
}

function read<T>(work: () => Promise<T>): ResultAsync<T, Error> {
  return ResultAsync.fromPromise(Promise.resolve().then(work), (cause) =>
    cause instanceof Error ? cause : new Error(String(cause)),
  )
}

class Facts {
  constructor(private readonly store: Store) {}

  load(): ResultAsync<{ granted: string[]; installed: string[]; total: number }, Error> {
    return read(() =>
      Promise.all([this.store.findMany("grant"), this.store.findMany("install"), this.store.count("users")]),
    ).map(([grants, installs, total]) => ({
      granted: grants.map((row) => row.tenantId),
      installed: installs.map((row) => row.tenantId),
      total,
    }))
  }
}

export async function main(): Promise<void> {
  const facts = await new Facts(new Store()).load()
  console.log(JSON.stringify(facts.isOk() ? facts.value : null))
}
