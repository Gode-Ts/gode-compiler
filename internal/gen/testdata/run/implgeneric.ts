// A class that implements an interface of a generic method with its own
// generic method, called through the interface at two types.
class TxClient {
  constructor(readonly id: string) {}
}

export interface TransactionRunner<TTransaction> {
  $transaction<TValue>(work: (transaction: TTransaction) => Promise<TValue>): Promise<TValue>
}

class Client implements TransactionRunner<TxClient> {
  private calls = 0
  async $transaction<R>(fn: (tx: TxClient) => Promise<R>): Promise<R> {
    this.calls++
    return fn(new TxClient("tx" + this.calls))
  }
}

function resolveRunner(): TransactionRunner<TxClient> {
  return new Client()
}

export async function main(): Promise<void> {
  const runner = resolveRunner()
  const n = await runner.$transaction(async (tx) => tx.id.length)
  const s = await runner.$transaction(async (tx) => "in " + tx.id)
  console.log(n, s)
}
