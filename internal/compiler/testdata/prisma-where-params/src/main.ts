// The where of a delegate's arguments, read with Parameters<...>[0]: the
// model's, of which a function gives a property.
import type { PrismaClient } from "../generated/prisma/shop/index"

type OrderWhere = NonNullable<Parameters<PrismaClient["order"]["count"]>[0]>["where"]

type Filter = "all" | "paid" | "open"

function statusWhere(filter: Filter): { status?: NonNullable<OrderWhere>["status"] } {
  if (filter === "paid") return { status: "PAID" }
  if (filter === "open") {
    return { status: { in: ["PENDING"] } }
  }
  return {}
}

export function main(): void {
  const base: OrderWhere = { tenantId: "t1", customerId: "c1" }
  for (const filter of ["all", "paid", "open"] as const) {
    const where: OrderWhere = {
      ...base,
      ...statusWhere(filter),
    }
    console.log(JSON.stringify(where))
  }
}
