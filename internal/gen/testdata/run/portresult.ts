// A Result of an instance of a class read as a Result of a port with a
// generic method, $transaction<TValue>, the class's of an extra optional
// parameter.
import { ok, type Result } from "neverthrow"

class TxClient {
  constructor(readonly id: string) {}
}

class Client {
  private calls = 0
  async $transaction<R>(fn: (tx: TxClient) => Promise<R>, options?: { timeout?: number }): Promise<R> {
    this.calls++
    return fn(new TxClient("tx" + this.calls + (options?.timeout ?? "")))
  }
}

const client = new Client()

function getClient(): Result<Client, Error> {
  return ok(client)
}

export interface TransactionRunner<TTransaction> {
  $transaction<TValue>(work: (transaction: TTransaction) => Promise<TValue>): Promise<TValue>
}

function resolveRunner(): Result<TransactionRunner<TxClient>, Error> {
  return getClient()
}

export async function main(): Promise<void> {
  const runner = resolveRunner()
  if (runner.isErr()) return
  const n = await runner.value.$transaction(async (tx) => tx.id.length)
  const s = await runner.value.$transaction(async (tx) => "in " + tx.id)
  console.log(n, s)
}
