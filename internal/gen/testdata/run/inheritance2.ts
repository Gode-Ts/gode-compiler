// Inheritance: overrides that throw where the base does not, async
// overrides, getters and setters through super, a constructor calling an
// overridden method, instances upcast in returns, Maps and nullables,
// and instanceof in callbacks and else-if chains.

class Base {
  log: string[] = []
  constructor() {
    this.log.push("base:" + this.tag())
  }
  tag(): string {
    return "base"
  }
  validate(n: number): number {
    return n
  }
  async load(id: string): Promise<string> {
    return "base-" + id
  }
  get size(): number {
    return this.log.length
  }
  set size(v: number) {
    this.log = this.log.slice(0, v)
  }
}

class Strict extends Base {
  limit = 10
  tag(): string {
    if (this.log.length > 0) return "strict(" + this.limit + ")"
    return "early"
  }
  tag2(): string {
    return "strict(" + this.limit + ")"
  }
  validate(n: number): number {
    if (n > this.limit) throw new Error(`${n} > ${this.limit}`)
    return super.validate(n) * 2
  }
  async load(id: string): Promise<string> {
    const b = await super.load(id)
    return b.toUpperCase()
  }
  get size(): number {
    return super.size * 100
  }
  set size(v: number) {
    super.size = v + 1
  }
}

class Stricter extends Strict {
  constructor(public extra: string = "x") {
    super()
    this.limit = 3
  }
}

function pick(flag: boolean): Base {
  if (flag) return new Strict()
  return new Base()
}

function maybe(n: number): Base | null {
  return n > 0 ? new Stricter("y") : null
}

export async function main(): Promise<void> {
  const items: Base[] = [new Base(), new Strict(), new Stricter()]
  for (const b of items) {
    try {
      console.log(b.tag(), b.validate(5), b.size, await b.load("k"))
    } catch (e) {
      console.log("error:", e.message, b.log)
    }
  }
  const byName = new Map<string, Base>()
  byName.set("s", new Stricter("z"))
  byName.set("b", pick(false))
  console.log([...byName.values()].map((v) => v.tag()), pick(true).tag())
  const m = maybe(1)
  const n = maybe(0)
  console.log(m?.tag(), n?.tag(), m instanceof Stricter, n instanceof Stricter)
  const st = items.filter((x) => x instanceof Strict)
  console.log(st.length, st.map((x) => x.size))
  const s = new Strict()
  s.size = 0
  console.log(s.size, s.log)
  s.size += 0
  for (const x of items) {
    if (x instanceof Stricter) {
      console.log("extra", x.extra, x.limit)
    } else if (x instanceof Strict) {
      console.log("limit", x.limit)
    } else {
      console.log("plain", x.log)
    }
  }
  console.log(items, JSON.stringify(m))
}
