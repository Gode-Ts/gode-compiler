// What a delegate's method gives, as ReturnType reads it: the model's
// row, of no select, or of a list, a count.
import type { Prisma } from "../generated/prisma/shop/index"

type Db = Prisma.TransactionClient
type CustomerRow = Awaited<ReturnType<Db["customer"]["upsert"]>>
type Found = Awaited<ReturnType<Db["customer"]["findUnique"]>>
type Listed = Awaited<ReturnType<Db["orderLine"]["findMany"]>>
type Counted = Awaited<ReturnType<Db["order"]["count"]>>
type Changed = Awaited<ReturnType<Db["order"]["updateMany"]>>

function describe(row: CustomerRow, found: Found, lines: Listed, n: Counted, changed: Changed): string {
  const skus = lines.map((l) => `${l.sku}x${l.quantity}`).join(",")
  return `${row.email} ${row.name ?? "-"} ${row.tags.join("+")} ${row.visits} ${found?.email ?? "none"} [${skus}] ${n} ${changed.count}`
}

export function main(): void {
  const at = new Date("2026-01-02T03:04:05Z")
  const row: CustomerRow = {
    id: "c1", tenantId: "t1", email: "a@b.c", name: null, tags: ["vip", "new"], profile: null,
    active: true, score: 1.5, visits: 3, createdAt: at, updatedAt: at,
  }
  console.log(describe(row, null, [{ id: 1, orderId: "o1", sku: "A1", quantity: 2, price: 1.5 }], 3, { count: 1 }))
  console.log(describe(row, row, [], 0, { count: 0 }))
}
