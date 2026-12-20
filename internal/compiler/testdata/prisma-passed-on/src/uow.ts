// A unit of work that passes the client's type on as it imports it.
import type { Prisma, PrismaClient } from "../generated/prisma/shop/index"

export type { PrismaClient }

export type ShopTransaction = Prisma.TransactionClient

export function describeClient(client: PrismaClient | null): string {
  return client === null ? "no client" : "a client"
}
