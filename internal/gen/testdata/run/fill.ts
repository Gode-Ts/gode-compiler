// new Array<T>(n), fill(v, start?, end?), Partial<Record<K, V>>, and
// arrow bodies whose value a void callback drops.
const moves: Record<string, Partial<Record<string, string>>> = { a: { go: "b" }, b: {} }
export function main(): void {
  const counts = new Array<number>(5).fill(0)
  counts[2]++
  console.log(counts, [1, 2, 3, 4, 5].fill(9, 1, 3), [1, 2, 3, 4].fill(7, -2), [1, 2, 3].fill(0, 5), [1, 2, 3].fill(4, 1, -1))
  const grid: string[] = new Array<string>(3).fill(".").map((d, i) => d.repeat(i + 1))
  console.log(grid)
  const log: string[] = []
  ;[{ x: 1 }, { x: 2 }].forEach(({ x }) => log.push(String(x)))
  const to = moves["a"]["go"]
  const none = moves["b"]["go"]
  console.log(log, to, none === undefined)
}
