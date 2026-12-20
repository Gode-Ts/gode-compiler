import type { Isolation, TenantTransactionContext } from "./port/tx.port"

export type { TenantTransactionContext, BillingTransactionContext } from "./port/tx.port"

export function describeTx(tx: TenantTransactionContext, isolation: Isolation): string {
  return `${tx.id}@${tx.depth}:${isolation}`
}
