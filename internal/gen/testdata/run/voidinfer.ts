// A callback that returns nothing, of (x) => Promise<R>: R is void.
class Db {
  log: string[] = []

  async run<R>(fn: (db: Db) => Promise<R>): Promise<R> {
    this.log.push("begin")
    try {
      return await fn(this)
    } finally {
      this.log.push("end")
    }
  }

  async one(): Promise<number> {
    return 1
  }
}

function sync<R>(fn: () => R): R {
  return fn()
}

export async function main(): Promise<void> {
  const db = new Db()
  const n = await db.run(async (d) => (await d.one()) + 1)
  await db.run(async (d) => {
    db.log.push(`void ${await d.one()}`)
  })
  sync(() => {
    db.log.push("sync void")
  })
  console.log(n, db.log.join(" | "))
}
