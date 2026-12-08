// Iterators driven by hand, private methods and accessors, callbacks
// typed by a rest signature, lookups tested for truth, ternaries of two
// primitive types, recursive unions.
type Tree = { kind: "leaf"; v: number } | { kind: "pair"; l: Tree; r: Tree }

function* count(n: number): Generator<number> {
  for (let i = 0; i < n; i++) yield i * 10
}

class Counter {
  #n = 0
  #step: number
  constructor(step: number) {
    this.#step = step
  }
  get #next(): number {
    return this.#n + this.#step
  }
  #bump(): void {
    this.#n = this.#next
  }
  tick(times: number): number {
    for (let i = 0; i < times; i++) this.#bump()
    return this.#n
  }
}

const ops: Record<string, (...xs: number[]) => number> = {
  sum: (...xs) => xs.reduce((a, b) => a + b, 0),
  first: (x) => x,
  pair: (a, b) => a * 100 + b,
}

function apply(name: string, ...xs: number[]): string {
  const f = ops[name]
  if (!f) return `no ${name}`
  return `${name}=${f(...xs)}`
}

function total(t: Tree): number {
  return t.kind === "leaf" ? t.v : total(t.l) + total(t.r)
}

export function main(): void {
  const it = count(3)
  let r = it.next()
  while (!r.done) {
    console.log("got", r.value)
    r = it.next()
  }
  console.log(r.done)
  const m = new Map([["a", 1], ["b", 2]])
  const mi = m[Symbol.iterator]()
  console.log(mi.next().value, mi.next().value, mi.next().done)
  const si = new Set(["x", "y"])[Symbol.iterator]()
  console.log(si.next().value, [..."hi"].length)
  const ai = [5, 6][Symbol.iterator]()
  ai.next()
  console.log(ai.next())
  console.log(new Counter(3).tick(4), new Counter(5).tick(0))
  console.log(apply("sum", 1, 2, 3), apply("first", 7, 8), apply("pair", 4, 2), apply("max", 1))
  for (const v of [3, 2.5, -1]) {
    const shown = Number.isInteger(v) ? v : v.toFixed(2)
    console.log(shown, typeof shown)
  }
  let t: Tree = { kind: "leaf", v: 1 }
  for (let i = 2; i <= 4; i++) t = { kind: "pair", l: t, r: { kind: "leaf", v: i } }
  console.log(total(t), JSON.stringify(t))
}
