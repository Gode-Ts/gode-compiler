// typeof narrows a property or a Record key of a union of primitives.
interface Cell { v: string | number; note?: string }
type Row = Record<string, string | number | boolean>
function show(c: Cell): string {
  if (typeof c.v === "number") return (c.v * 2).toFixed(1)
  return c.v.toUpperCase()
}
export function main(): void {
  const cells: Cell[] = [{ v: 1.25 }, { v: "ab" }]
  console.log(cells.map(show))
  const r: Row = { a: 1, b: "x", c: true }
  if (typeof r.a === "number" && r.a > 0) console.log(r.a + 1)
  if (typeof r.b === "string") { console.log(r.b.length); r.b = 5; console.log(r.b) }
  const flags = typeof r.c === "boolean" ? !r.c : null
  console.log(flags)
  const c = cells[1]
  console.log(typeof c.v === "string" ? c.v.repeat(2) : c.v)
}
