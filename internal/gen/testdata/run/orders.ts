// A program in everyday TypeScript: interfaces, destructured parameters,
// a generic groupBy into a Record, Object.entries and Object.keys.

interface Order {
  id: string
  customer: { name: string; email?: string }
  lines: { sku: string; qty: number; price: number }[]
  status: "pending" | "paid" | "shipped"
  createdAt: string
}

const TAX = 0.21

function orderTotal({ lines }: Order): number {
  return lines.reduce((sum, { qty, price }) => sum + qty * price, 0)
}

function groupBy<T, K extends string>(xs: T[], key: (x: T) => K): Record<K, T[]> {
  const out = {} as Record<K, T[]>
  for (const x of xs) {
    const k = key(x)
    const list = out[k] ?? []
    list.push(x)
    out[k] = list
  }
  return out
}

const fmt = (n: number) => "$" + n.toFixed(2)

export function main(): void {
  const orders: Order[] = [
    { id: "o1", customer: { name: "Ana", email: "ana@x.io" }, lines: [{ sku: "A", qty: 2, price: 9.5 }], status: "paid", createdAt: "2024-03-01T10:00:00Z" },
    { id: "o2", customer: { name: "Bo" }, lines: [{ sku: "B", qty: 1, price: 100 }, { sku: "C", qty: 3, price: 1.25 }], status: "pending", createdAt: "2024-03-02T12:30:00Z" },
    { id: "o3", customer: { name: "Cy" }, lines: [], status: "shipped", createdAt: "2024-02-28T08:15:00Z" },
  ]
  const byStatus = groupBy(orders, (o) => o.status)
  for (const [status, list] of Object.entries(byStatus)) {
    console.log(status, list.map((o) => o.id).join(","))
  }
  const totals = orders.map((o) => ({ id: o.id, total: orderTotal(o), withTax: +(orderTotal(o) * (1 + TAX)).toFixed(2) }))
  console.log(totals)
  const sorted = [...orders].sort((a, b) => (a.createdAt < b.createdAt ? -1 : 1))
  console.log(sorted.map(({ id, customer: { name } }) => `${id}:${name}`))
  const emails = orders.map((o) => o.customer.email ?? "(none)")
  console.log(emails, fmt(1234.5))
  const { id: firstId, ...rest } = orders[0]
  console.log(firstId, Object.keys(rest))
  const dates = orders.map((o) => new Date(o.createdAt).toISOString().slice(0, 10))
  console.log(dates, Math.max(...orders.map(orderTotal)))
}
