// Unions of primitives and object types: typeof picks the primitives or
// the objects, whose discriminant then tells them apart.
interface Leaf {
  kind: "leaf"
  value: number
}
interface Pair {
  kind: "pair"
  left: Tree
  right: Tree
}
type Tree = number | string | Leaf | Pair
type Cell = string | { formula: string } | null

function sum(t: Tree): number {
  if (typeof t === "number") return t
  if (typeof t === "string") return t.length
  switch (t.kind) {
    case "leaf":
      return t.value
    case "pair":
      return sum(t.left) + sum(t.right)
  }
}

function render(c: Cell): string {
  if (c === null) return "-"
  return typeof c === "object" ? "=" + c.formula : c.toUpperCase()
}

export function main(): void {
  const t: Tree = { kind: "pair", left: 3, right: { kind: "pair", left: { kind: "leaf", value: 10 }, right: "abcd" } }
  console.log(sum(t), sum(7), sum("xy"), typeof t)
  const ts: Tree[] = [1, "two", { kind: "leaf", value: 3 }]
  ts.push({ kind: "pair", left: 1, right: 1 })
  console.log(ts.map(sum), ts.map((x) => typeof x), ts)
  const cells: Cell[] = ["a1", { formula: "SUM(A)" }, null]
  console.log(cells.map(render).join(" | "), JSON.stringify(cells))
  let cur: Tree = 5
  cur = { kind: "leaf", value: 2 }
  if (typeof cur !== "number" && typeof cur !== "string") console.log(cur.kind)
  const m = new Map<string, Tree>([["x", 1], ["y", { kind: "leaf", value: 4 }]])
  for (const [k, v] of m) console.log(k, typeof v === "object" ? v.kind : v)
}
