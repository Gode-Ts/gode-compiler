export class Sql {
  constructor(readonly strings: readonly string[], readonly values: readonly unknown[]) {}
}
export function sql(strings: TemplateStringsArray, ...values: unknown[]): Sql {
  return new Sql(strings, values)
}
export class PrismaClientKnownRequestError extends Error {
  readonly code: string
  constructor(message: string, options: { code: string }) {
    super(message)
    this.name = "PrismaClientKnownRequestError"
    this.code = options.code
  }
}
export interface UserWhereInput {
  id?: unknown
  email?: unknown
}
import type { PrismaClient } from "./index"
export type TransactionClient = PrismaClient
