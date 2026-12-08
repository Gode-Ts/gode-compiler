// < and > on unions of primitives compare as JavaScript does; a callback
// made by a call, xs.sort(byKeys(...)), is made once.
type Key = number | string
function cmp(x: Key, y: Key): string {
  return [x < y, x <= y, x > y, x >= y].map((b) => (b ? "1" : "0")).join("")
}
function byKeys<T>(...keys: ((x: T) => Key)[]): (a: T, b: T) => number {
  console.log("byKeys", keys.length)
  return (a, b) => {
    for (const k of keys) {
      const x = k(a)
      const y = k(b)
      if (x < y) return -1
      if (x > y) return 1
    }
    return 0
  }
}
interface Row {
  name: string
  score: number
  tags: readonly string[]
}
export function main(): void {
  const vals: Key[] = [1, "1", "2", "10", 10, "a", "", " ", "-3", -3, "1e2", 100, "0x10", 16, "NaN"]
  const out: string[] = []
  for (const x of vals) for (const y of vals) out.push(cmp(x, y))
  console.log(out.join(" "))
  const n: Key = 5
  console.log(n < 7, "b" > n)
  const rows: Row[] = [
    { name: "bo", score: 3, tags: ["x"] },
    { name: "al", score: 5, tags: [] },
    { name: "cy", score: 3, tags: ["y", "z"] },
  ]
  console.log(rows.sort(byKeys<Row>((r) => -r.score, (r) => r.name)).map((r) => r.name))
  console.log([...rows].sort(byKeys<Row>((r) => r.tags.length)).map((r) => `${r.name}:${r.tags.join("+")}`))
}
