// Plain objects read as Records (copied).
function total(r: Record<string, number>): number { return Object.values(r).reduce((a, b) => a + b, 0) }
function keys(r: Record<string, string[]>): string { return Object.keys(r).join("|") }
interface Scores { alice: number; bob: number }
export function main(): void {
  const s: Scores = { alice: 3, bob: 4 }
  const tree = { root: ["a", "b"], a: ["c"] }
  console.log(total(s), total({ x: 1, y: 2 }), keys(tree), total({}))
  const counts = { a: 1, b: 2 }
  const r: Record<string, number> = counts
  r.c = 3
  console.log(r, Object.entries(r).length)
}
