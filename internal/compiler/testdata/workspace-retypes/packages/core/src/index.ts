export interface TransactionContext {
  readonly id: string
  readonly depth: number
}

export type Isolation = "read-committed" | "serializable"
