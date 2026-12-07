// Classes: fields with initializers, parameter properties, #private
// fields, methods, getters and setters, static fields and methods, this
// in arrows, and console.log and JSON of instances.

class Counter {
  static instances = 0
  count = 0
  readonly label: string
  #hidden = "secret"
  note?: string

  constructor(label: string) {
    this.label = label
    Counter.instances++
  }

  increment(by?: number): number {
    const step = by ?? 1
    this.count += step
    return this.count
  }

  get double(): number {
    return this.count * 2
  }

  set double(v: number) {
    this.count = v / 2
  }

  describe(): string {
    return `${this.label}: ${this.count} (${this.#hidden.length})`
  }

  static create(): Counter {
    return new Counter("auto")
  }
}

class Stack {
  items: number[] = []
  push(x: number): void {
    this.items.push(x)
  }
  pop(): number | undefined {
    return this.items.pop()
  }
  get size(): number {
    return this.items.length
  }
  isEmpty(): boolean {
    return this.size === 0
  }
}

function sumAll(s: Stack): number {
  let total = 0
  while (!s.isEmpty()) {
    total += s.pop() ?? 0
  }
  return total
}

export function main(): void {
  const c = new Counter("clicks")
  c.increment()
  c.increment()
  console.log(c.count, c.double, c.describe())
  c.double = 10
  console.log(c.count, c)
  c.double += 4
  console.log(c.count)
  const d = Counter.create()
  console.log(Counter.instances, d.label, JSON.stringify(d))
  const s = new Stack()
  for (const x of [1, 2, 3]) s.push(x)
  console.log(s.size, s, sumAll(s), s.size)
  const counters = [new Counter("a"), new Counter("b")]
  counters.forEach((k) => k.increment())
  console.log(counters.map((k) => k.describe()), counters)
  console.log(Counter.instances)
}
