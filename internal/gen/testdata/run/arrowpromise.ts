import { ResultAsync } from "neverthrow"

// An arrow, not async, whose body is an async call, in a method that is
// not async: it returns the promise, which the function it is passed to
// awaits.
interface Row {
  readonly key: string
  readonly on: boolean
}

class Db {
  async findUnique(key: string): Promise<Row | null> {
    if (key === "boom") throw new Error("db down")
    return key === "x" ? null : { key, on: key.length > 1 }
  }
}

function within<T>(db: Db, work: (database: Db) => Promise<T>): ResultAsync<T, Error> {
  return ResultAsync.fromPromise(work(db), (e) => (e instanceof Error ? e : new Error(String(e))))
}

class Repo {
  constructor(private readonly db: Db) {}

  get(key: string): ResultAsync<string, Error> {
    const read = (database: Db) => database.findUnique(key)
    return within(this.db, read).map((row) => (row ? `${row.key}:${row.on}` : "none"))
  }
}

export async function main(): Promise<void> {
  const repo = new Repo(new Db())
  for (const key of ["ab", "x", "boom"]) {
    const r = await repo.get(key)
    console.log(key, r.isOk() ? r.value : `err ${r.error.message}`)
  }
}
