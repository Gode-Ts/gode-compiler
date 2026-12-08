// Generator methods, static #private members, interfaces that extend
// others (generic ones and utility types), and intersections.
interface Named {
  name: string
}
interface Box<T> extends Named {
  value: T
}
interface Tagged extends Box<number>, Pick<Item, "tags"> {
  weight?: number
}
interface Item {
  id: number
  tags: string[]
  note: string
}
type Draft = Omit<Item, "id"> & { draft: true }

class Range {
  static #made = 0
  static #bump(): number {
    return ++Range.#made
  }
  readonly serial: number
  constructor(private lo: number, private hi: number, private step = 1) {
    this.serial = Range.#bump()
  }
  *values(): Generator<number> {
    for (let x = this.lo; x < this.hi; x += this.step) yield x
  }
  *pairs(): Generator<[number, number]> {
    let i = 0
    for (const v of this.values()) yield [i++, v]
  }
  static get made(): number {
    return Range.#made
  }
}

export function main(): void {
  const r = new Range(0, 10, 3)
  console.log([...r.values()], [...r.pairs()], new Range(1, 2).serial, r.serial)
  let total = 0
  for (const v of new Range(5, 8).values()) total += v
  console.log(total, Array.from(r.values(), (x) => x * x))
  const b: Box<string> = { name: "b", value: "x" }
  const t: Tagged = { name: "t", value: 2, tags: ["a"] }
  const d: Draft = { tags: [], note: "n", draft: true }
  console.log(b, t, d, JSON.stringify(t))
}
