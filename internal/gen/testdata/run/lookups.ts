// const v = rec[k] or xs[i], compared with undefined or null: undefined
// when the key or index is not there.
const prices: Record<string, number> = { apple: 1.5, pear: 0 }
function price(name: string): string {
  const p = prices[name]
  if (p === undefined) return `${name}: unknown`
  return `${name}: ${p.toFixed(2)}`
}
function nth(xs: string[], i: number): string {
  const x = xs[i]
  return x !== undefined ? x.toUpperCase() : "(none)"
}
function count(words: string[]): Record<string, number> {
  const out: Record<string, number> = {}
  for (const w of words) {
    const n = out[w]
    out[w] = n === undefined ? 1 : n + 1
  }
  return out
}
export function main(): void {
  console.log(price("apple"), price("pear"), price("kiwi"))
  console.log(nth(["a", "b"], 1), nth(["a"], 3), nth([], 0))
  console.log(count("a b a c a b".split(" ")))
  const row = ["x", "", "z"]
  const mid = row[1]
  console.log(mid ?? "nothing", mid === undefined)
}
