import { ResultAsync } from "neverthrow"

interface Row {
  id: number
}

class Db {
  async findMany(): Promise<Row[]> {
    return [{ id: 1 }, { id: 2 }]
  }

  async count(): Promise<number> {
    return 2
  }

  async broken(): Promise<number> {
    throw new Error("db down")
  }
}

const db = new Db()

function page(): ResultAsync<{ rows: Row[]; total: number }, Error> {
  return ResultAsync.fromPromise(Promise.all([db.findMany(), db.count()]), (e) => e as Error).map(([rows, total]) => ({ rows, total }))
}

function failing(): ResultAsync<number, string> {
  return ResultAsync.fromPromise(Promise.all([db.count(), db.broken()]), (e) => (e as Error).message).map(([a, b]) => a + b)
}

export async function main(): Promise<void> {
  const r = await page()
  console.log(r.isOk() ? `${r.value.rows.length} ${r.value.total}` : r.error.message)
  const f = await failing()
  console.log(f.isOk() ? f.value : "err " + f.error)
  // Of results of different types, not destructured: a tuple.
  const pair = await Promise.all([db.findMany(), db.count()])
  console.log(pair[0].length + pair[1], pair.length)
}
