// The row of a select written as a variable of the file: GetPayload<{
// select: typeof orderRowSelect }> has the relations it selects.
import type { Prisma } from "../generated/prisma/shop/index"

export const orderRowSelect = {
  id: true,
  number: true,
  status: true,
  customer: { select: { email: true, name: true } },
  lines: { orderBy: { sku: "asc" }, select: { sku: true, quantity: true } },
} as const satisfies Prisma.OrderSelect

type OrderRow = Prisma.OrderGetPayload<{ select: typeof orderRowSelect }>

function describe(row: OrderRow): string {
  const items = row.lines.map((l) => `${l.sku}x${l.quantity}`).join(",")
  return `#${row.number} ${row.status} ${row.customer.email} ${row.customer.name ?? "-"} [${items}]`
}

export function main(): void {
  const row: OrderRow = {
    id: "o1",
    number: 7,
    status: "PAID",
    customer: { email: "a@b.c", name: null },
    lines: [{ sku: "A1", quantity: 2 }, { sku: "B2", quantity: 1 }],
  }
  console.log(describe(row))
}
