// Iterable classes: *[Symbol.iterator]() in for...of, spreads, Array.from and yield*.
class Range {
  constructor(private lo: number, private hi: number, private step = 1) {}
  *[Symbol.iterator](): Generator<number> {
    for (let i = this.lo; i < this.hi; i += this.step) yield i
  }
}
class Bag<T> {
  private items: T[] = []
  add(x: T): this { this.items.push(x); return this }
  *[Symbol.iterator](): IterableIterator<T> {
    for (const x of this.items) yield x
  }
}
class Tree {
  kids: Tree[] = []
  constructor(public name: string) {}
  *[Symbol.iterator](): Generator<string> {
    yield this.name
    for (const k of this.kids) yield* k
  }
}
export function main(): void {
  const r = new Range(0, 10, 3)
  for (const x of r) console.log(x)
  console.log([...r], Array.from(new Range(1, 4)), [...new Range(5, 6)].length)
  const it = r[Symbol.iterator]()
  console.log(it.next(), it.next().value)
  const b = new Bag<string>().add("a").add("b")
  console.log([...b].join("+"))
  const t = new Tree("root")
  const c = new Tree("c")
  c.kids.push(new Tree("d"))
  t.kids.push(new Tree("a"), c)
  console.log([...t])
  let total = 0
  for (const n of new Range(0, 100)) { if (n > 5) break; total += n }
  console.log(total)
}
