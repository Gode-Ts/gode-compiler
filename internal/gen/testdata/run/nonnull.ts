// x! binds tighter than any operator before it: 1 - d!.g is 1 - ((d!).g),
// although tree-sitter reads (1 - d)!.g.
interface Box {
  n: number
  next: Box | null
  tags: string[] | null
}
function main1(): void {
  const dates = [new Date(1000), new Date(864001000)]
  console.log((dates[1]!.getTime() - dates[0]!.getTime()) / 86400000, 1 - dates[0]!.getTime())
  const b: Box = { n: 2, next: { n: 5, next: null, tags: ["x", "yy"] }, tags: null }
  console.log(10 - b.next!.n, -b.next!.n, 3 * b.next!.tags!.length, !b.next!.tags, typeof b.next!.n)
  console.log(1 + b.next!.tags![1]!.length, b.n < b.next!.n, 2 ** b.next!.n, (b.n + b.next!.n).toFixed(1))
  const m = new Map<string, number>([["a", 4]])
  console.log(100 / m.get("a")!, 1 + m.get("a")! * 2, `${7 - m.get("a")!}`)
}
function main2(): void {
  const m = new Map<string, number>([["a", 4]])
  const k = m.get("a")
  console.log(1 + k! * 2 * 3, 1 + k! * 2 - 3, 2 ** k! ** 0.5, 1 - k! - 1, 1 < k! + 1, k! > 1 && k! < 9, 0 || k! + 1)
  console.log(1 + (k! * 2), (1 + k!) * 2, -k! * 2, 10 - k! / 2 * 4 % 3)
}
export function main(): void {
  main1()
  main2()
  main3()
}
function main3(): void {
  const h = [{ prio: 3 }, { prio: 1 }]
  const l = 0
  const m = 1
  const n = 2
  console.log(l < n && h[l]!.prio < h[m]!.prio, l < n && h[m]!.prio < h[l]!.prio, -(h[0]!.prio + h[1]!.prio) * 2, !(h[0]! === h[1]!))
}
