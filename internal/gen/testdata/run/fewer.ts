// Functions taking fewer parameters than their type; functions kept in a Record.
type Visit = (node: string, depth: number, path: string[]) => void
type Pick2 = (a: number, b: number) => number
function walk(tree: Record<string, string[]>, root: string, fn: Visit, depth = 0, path: string[] = []): void {
  fn(root, depth, path)
  for (const k of tree[root] ?? []) walk(tree, k, fn, depth + 1, [...path, root])
}
function first(a: number): number { return a * 10 }
function apply(f: Pick2, a: number, b: number): number { return f(a, b) }
const seen: string[] = []
function note(n: string): number { seen.push(n); return seen.length }
class Ui { onClick: ((x: number, y: number) => void) | null = null }
export function main(): void {
  const tree: Record<string, string[]> = { root: ["a", "b"], a: ["c"] }
  walk(tree, "root", note)
  walk(tree, "root", (n, d) => seen.push(`${n}@${d}`))
  console.log(seen)
  console.log(apply(first, 2, 3), apply(() => 7, 1, 1))
  const ops: Pick2[] = [first, (a, b) => a + b, () => 0]
  console.log(ops.map((f) => f(5, 6)))
  const ui = new Ui()
  let clicks = 0
  ui.onClick = () => { clicks++ }
  ui.onClick?.(1, 2)
  ui.onClick?.(3, 4)
  console.log(clicks)
  const handlers: Record<string, Visit> = { log: (n) => console.log("visit", n), note }
  handlers.log("x", 0, [])
  handlers["note"]("y", 1, [])
  console.log(seen.length)
}
