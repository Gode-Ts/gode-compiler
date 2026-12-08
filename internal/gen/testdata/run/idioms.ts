// Modern built-ins: findLast, toSorted, with, Object/Map.groupBy,
// structuredClone, delete, Object.freeze, String.raw, Set algebra.
interface P { name: string; age: number; team: string }
export function main(): void {
  const ps: P[] = [{ name: "ana", age: 31, team: "x" }, { name: "bo", age: 25, team: "y" }, { name: "cy", age: 40, team: "x" }]
  console.log(ps.findLast((p) => p.team === "x")?.name, ps.findLastIndex((p) => p.age > 100))
  console.log(ps.toSorted((a, b) => a.age - b.age).map((p) => p.name), ps.toReversed().map((p) => p.name), ps.with(0, ps[2]).length)
  const g = Object.groupBy(ps, (p) => p.team)
  console.log(g, Map.groupBy(ps, (p) => p.age > 30).get(true)?.length)
  const clone = structuredClone(ps[0])
  clone.age = 99
  console.log(ps[0].age, clone)
  const o: Record<string, number> = { a: 1, b: 2 }
  delete o.a
  console.log("b" in o, "a" in o, Object.keys(o))
  const frozen = Object.freeze({ k: 1 })
  console.log(frozen.k, String.raw`a\nb`, Math.trunc(-4.7), Number.parseFloat("3.5x"))
  const a = new Set([1, 2, 3]), b = new Set([2, 3, 4])
  console.log(a.union(b), a.intersection(b), a.difference(b), a.isSubsetOf(b))
  let i = 0
  outer: for (const x of [1, 2, 3]) { for (const y of [1, 2]) { if (x * y === 4) break outer; i += x * y } }
  console.log(i, [1, 2, 3].at(-1), "abc".at(-2), "héllo".codePointAt(1))
}
