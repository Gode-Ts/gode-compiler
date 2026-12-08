// push and pop where the array is kept: Map entries through m.get(k)!,
// records, properties of parameters, elements of arrays of arrays, and
// the m.get(k) ?? [] pattern that stores the array back.

type Bag = { items: string[]; nested: { xs: number[] } }

function fill(b: Bag): void {
  b.items.push("z")
  b.nested.xs.push(b.nested.xs.length)
}

function groupBy(words: string[]): Map<string, string[]> {
  const m = new Map<string, string[]>()
  for (const w of words) {
    const k = w[0]
    if (!m.has(k)) m.set(k, [])
    m.get(k)!.push(w)
  }
  return m
}

function groupBy2(words: string[]): Map<number, string[]> {
  const m = new Map<number, string[]>()
  for (const w of words) {
    const list = m.get(w.length) ?? []
    list.push(w)
    m.set(w.length, list)
  }
  return m
}

function build(n: number): number[] {
  const out: number[] = []
  for (let i = 0; i < n; i++) out.push(i * i)
  const last = out.pop()
  console.log("popped", last)
  return out
}

export function main(): void {
  const m = new Map<string, number[]>()
  m.set("a", [])
  m.get("a")!.push(1, 2)
  const popped = m.get("a")!.pop()
  const rec: Record<string, number[]> = { x: [] }
  rec["x"].push(2)
  rec.x.push(3)
  const b: Bag = { items: [], nested: { xs: [] } }
  fill(b)
  fill(b)
  const grid: number[][] = [[], []]
  grid[0].push(4)
  grid[1].push(grid[0].length)
  const stack: string[] = []
  stack.push("a")
  stack.push("b")
  const top = stack.pop()
  console.log(m, popped, rec, b, grid, stack, top)
  console.log(groupBy(["apple", "avocado", "banana", "cherry", "blue"]), groupBy2(["a", "bb", "cc", "d"]))
  console.log(build(5))
}
