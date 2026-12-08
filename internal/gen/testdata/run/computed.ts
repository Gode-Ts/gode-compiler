// Computed property names in Record literals; writing past the end of an
// array makes it longer; (x ??= []).push(v).
export function main(): void {
  const words = ["apple", "avocado", "banana", "blueberry", "cherry", "apple"]
  const byLetter = words.reduce<Record<string, string[]>>((acc, w) => ({ ...acc, [w[0]]: [...(acc[w[0]] ?? []), w] }), {})
  const counts: Record<string, number> = {}
  for (const w of words) counts[w] = (counts[w] ?? 0) + 1
  const n = 3
  const squares: Record<string, number> = { [n]: n * n, [n + 1]: (n + 1) ** 2, ["lit"]: 0 }
  console.log(byLetter, counts, squares)
  const grid: number[][] = []
  for (let i = 0; i < 3; i++) (grid[i] ??= []).push(i)
  const sparse: string[] = []
  sparse[0] = "a"
  sparse[sparse.length] = "b"
  let k = 2
  sparse[k++] = "c"
  const groups: Record<string, number[]> = {}
  for (const x of [1, 2, 3, 4, 5]) (groups[x % 2 ? "odd" : "even"] ??= []).push(x)
  console.log(grid, sparse, k, groups)
}
