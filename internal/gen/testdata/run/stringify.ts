// JSON.stringify(value, null, indentation).
interface Item {
  name: string
  tags: string[]
  meta: Record<string, number>
  next?: Item
}
export function main(): void {
  const item: Item = { name: "a\"b", tags: [], meta: {}, next: { name: "c", tags: ["x", "y"], meta: { k: 1.5, j: -0 } } }
  console.log(JSON.stringify(item, null, 2))
  console.log(JSON.stringify(item, null, "\t"))
  console.log(JSON.stringify([[2], [], [3, 4]], null, 4))
  console.log(JSON.stringify(item.tags, null, 0), JSON.stringify("s", null, 2), JSON.stringify(item, null, 20).split("\n")[1])
  console.log(JSON.stringify({ a: 1 }, null, "--"), JSON.stringify({ a: [1] }, null))
  const byMonth: Record<string, number> = { "2026-01": 12, "2026-02": 27 }
  console.log(JSON.stringify(byMonth, null, 2))
}
