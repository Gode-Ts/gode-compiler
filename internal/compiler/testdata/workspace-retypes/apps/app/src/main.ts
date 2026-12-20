import { type BillingTransactionContext, describeTx, type TenantTransactionContext } from "@pt/lib"
import type { CustomerRow } from "./names"

function billing(tx: BillingTransactionContext): number {
  return tx.depth * 10
}

export function main(): void {
  const tx: TenantTransactionContext = { id: "t1", depth: 2 }
  const row: CustomerRow = { name: "ana" }
  console.log(describeTx(tx, "serializable"), billing(tx), row.name)
}
