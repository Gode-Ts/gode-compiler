// Narrowing by assignment: x = v and x += v leave x not null, and
// if (!x) x = v narrows x after the if.

class Box { v = 1 }
class Cache {
  static inst: Box | null = null
  slot: Box | null = null
  get(): Box {
    if (!this.slot) this.slot = new Box()
    return this.slot
  }
}
function one(): Box {
  let b: Box | null = null
  if (!b) b = new Box()
  return b
}
function two(): Box {
  if (Cache.inst === null) {
    Cache.inst = new Box()
  }
  return Cache.inst
}
export function main(): void {
  console.log(one().v, two().v, new Cache().get().v)
  main2()
  main3()
}
const memo = new Map<number, number>()
let hits: number | undefined
function three(n: number): number {
  let v = memo.get(n)
  if (v === undefined) {
    console.log("computing", n)
    v = n * n
    memo.set(n, v)
  }
  if (hits === undefined) hits = 0
  hits += 1
  return v + hits
}
function four(o: { label?: string }): string {
  if (!o.label) o.label = "none"
  return o.label.toUpperCase()
}
function main2(): void {
  console.log(three(3), three(3), three(4), four({}), four({ label: "x" }))
}

let hits2: number | undefined
function f2(): number {
  let k: number | undefined
  k = 2
  k += 1
  const a = k + 1
  if (hits2 === undefined) hits2 = 0
  const b = hits2 + 1
  hits2 += 1
  return a + b + hits2
}

function main3(): void {
  console.log(f2(), f2())
}
