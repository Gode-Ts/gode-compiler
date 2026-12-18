// Generic methods of object types, whose type parameters are only in
// Result types: one Go function, inferred or written at each call.
import { errAsync, okAsync, type ResultAsync } from "neverthrow"

interface Tx {
  readonly id: string
  readonly tenantId: string
}

interface UnitOfWork<TTx extends Tx = Tx> {
  run<TValue>(input: {
    readonly tenantId: string
    readonly work: (tx: TTx) => ResultAsync<TValue, Error>
  }): ResultAsync<TValue, Error>
}

function joined<TTx extends Tx>(tx: TTx, mismatch: () => Error): UnitOfWork<TTx> {
  return {
    run<TValue>(input: {
      readonly tenantId: string
      readonly work: (tx: TTx) => ResultAsync<TValue, Error>
    }): ResultAsync<TValue, Error> {
      if (input.tenantId !== tx.tenantId) {
        return errAsync(mismatch())
      }
      return input.work(tx)
    },
  }
}

class Orders {
  constructor(private readonly uow: UnitOfWork) {}

  count(tenantId: string): ResultAsync<number, Error> {
    return this.uow.run({ tenantId, work: (tx) => okAsync(tx.id.length) })
  }

  label(tenantId: string): ResultAsync<string, Error> {
    return this.uow.run<string>({ tenantId, work: (tx) => okAsync("tx " + tx.id) })
  }
}

export async function main(): Promise<void> {
  const tx: Tx = { id: "t-123", tenantId: "acme" }
  const uow = joined(tx, () => new Error("wrong tenant"))
  const orders = new Orders(uow)
  const n = await orders.count("acme")
  console.log(n.isOk() ? n.value + 1 : n.error.message)
  const l = await orders.label("acme")
  console.log(l.isOk() ? l.value.toUpperCase() : l.error.message)
  const bad = await orders.count("other")
  console.log(bad.isOk() ? bad.value : bad.error.message)
}
