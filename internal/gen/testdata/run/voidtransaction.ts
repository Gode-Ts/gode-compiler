// A callback that returns nothing given a port's generic $transaction<TValue>,
// awaited as a statement and returned from a Promise<void> function.
class Tx {
  constructor(readonly id: string) {}
}

export interface Runner {
  $transaction<TValue>(work: (tx: Tx) => Promise<TValue>): Promise<TValue>
}

class Client {
  async $transaction<R>(fn: (tx: Tx) => Promise<R>): Promise<R> {
    return fn(new Tx("t1"))
  }
}

function runner(): Runner {
  return new Client()
}

const state = { saved: "" }

function save(): Promise<void> {
  return runner().$transaction(async (tx) => {
    state.saved = "saved " + tx.id
  })
}

export async function main(): Promise<void> {
  const log: string[] = []
  await save()
  await runner().$transaction(async (tx) => {
    log.push("in " + tx.id)
  })
  const n = await runner().$transaction(async (tx) => tx.id.length)
  console.log(log.join(","), n, state.saved)
}
