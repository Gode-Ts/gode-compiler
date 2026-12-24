// read(() => Promise.all([...])) of calls of one type: a tuple of their
// results, as TypeScript reads it, destructured in map.
import { ResultAsync } from "neverthrow"

interface Row {
  tenantId: string
}

class Store {
  async findMany(table: string): Promise<Row[]> {
    return [{ tenantId: table + "-t1" }, { tenantId: table + "-t2" }]
  }
}

function read<T>(work: () => Promise<T>): ResultAsync<T, Error> {
  return ResultAsync.fromPromise(Promise.resolve().then(work), (cause) =>
    cause instanceof Error ? cause : new Error(String(cause)),
  )
}

interface Facts {
  readonly denied: readonly string[]
  readonly granted: readonly string[]
  readonly installed: readonly string[]
  readonly onboarded: readonly string[]
}

class FactsAdapter {
  constructor(private readonly store: Store) {}

  load(): ResultAsync<Facts, Error> {
    return read(() =>
      Promise.all([
        this.store.findMany("onboard"),
        this.store.findMany("grant"),
        this.store.findMany("install"),
        this.store.findMany("deny"),
      ]),
    ).map(([onboardings, grants, installations, denied]) => ({
      denied: denied.map((row) => row.tenantId),
      granted: grants.map((row) => row.tenantId),
      installed: installations.map((row) => row.tenantId),
      onboarded: onboardings.map((row) => row.tenantId),
    }))
  }

  pair(): ResultAsync<string, Error> {
    return read(async () => await Promise.all([this.store.findMany("a"), this.store.findMany("b")])).map(
      ([a, b]) => a[0].tenantId + "+" + b[1].tenantId,
    )
  }
}

export async function main(): Promise<void> {
  const adapter = new FactsAdapter(new Store())
  const facts = await adapter.load()
  console.log(JSON.stringify(facts.isOk() ? facts.value : null))
  const pair = await adapter.pair()
  console.log(pair.isOk() ? pair.value : pair.error.message)
  const rows = await Promise.all([adapter.load(), adapter.load()])
  console.log(rows.length)
}
