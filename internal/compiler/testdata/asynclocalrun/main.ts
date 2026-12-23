// node:async_hooks' AsyncLocalStorage: run's store, read by getStore in
// the code it calls, nested and in Promise.all.
import { AsyncLocalStorage } from "node:async_hooks"

const transactionStorage = new AsyncLocalStorage<unknown>()

export function runWithTransaction<TTransaction, TValue>(
  transaction: TTransaction,
  work: () => Promise<TValue>,
): Promise<TValue> {
  return transactionStorage.run(transaction, work)
}

export function currentTransaction<TTransaction = unknown>(): TTransaction | undefined {
  return transactionStorage.getStore() as TTransaction | undefined
}

function describe(): string {
  const tx = currentTransaction<{ id: string }>()
  return tx ? "tx " + tx.id : "no tx"
}

async function pause(ms: number): Promise<void> {
  await new Promise<void>((resolve) => setTimeout(resolve, ms))
}

async function step(name: string, ms: number): Promise<string> {
  const before = describe()
  await pause(ms)
  return name + ": " + before + " / " + describe()
}

export async function main(): Promise<void> {
  console.log("outside:", describe())
  const [a, b] = await Promise.all([
    runWithTransaction({ id: "A" }, () => step("first", 30)),
    runWithTransaction({ id: "B" }, () => step("second", 10)),
  ])
  console.log(a)
  console.log(b)
  const nested = await runWithTransaction({ id: "outer" }, async () => {
    const inner = await runWithTransaction({ id: "inner" }, async () => describe())
    return inner + " then " + describe()
  })
  console.log(nested)
  console.log("after:", describe())
}
