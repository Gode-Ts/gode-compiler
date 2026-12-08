// Classes that implement interfaces pass as them: methods bound to the
// instance (its own override), properties copied, logged and serialized
// as the instance.
interface Counter {
  readonly label: string
  count(): number
  bump(by: number): void
  reset?: () => void
}

interface Shape {
  kind: string
  area(): number
  describe(): string
}

abstract class Base implements Shape {
  constructor(public kind: string) {}
  abstract area(): number
  describe(): string {
    return `${this.kind} of ${this.area().toFixed(2)}`
  }
}

class Circle extends Base {
  constructor(private r: number) {
    super("circle")
  }
  area(): number {
    return Math.PI * this.r * this.r
  }
}

class Square extends Base {
  constructor(public side: number) {
    super("square")
  }
  area(): number {
    return this.side ** 2
  }
  describe(): string {
    return "a square, " + super.describe()
  }
}

class Clicks implements Counter {
  #n = 0
  constructor(readonly label: string) {}
  count(): number {
    return this.#n
  }
  bump(by: number): void {
    this.#n += by
  }
}

function useCounter(c: Counter, times: number): string {
  for (let i = 0; i < times; i++) c.bump(i)
  c.reset?.()
  return `${c.label}=${c.count()}`
}

function biggest(xs: Shape[]): Shape | null {
  let best: Shape | null = null
  for (const s of xs) if (!best || s.area() > best.area()) best = s
  return best
}

export function main(): void {
  const clicks = new Clicks("clicks")
  console.log(useCounter(clicks, 4), clicks.count(), useCounter(clicks, 2))
  const sq = new Square(3)
  const shapes: Shape[] = [new Circle(1), sq, { kind: "blob", area: () => 0.5, describe: () => "blob" }]
  console.log(shapes.map((s) => s.describe()))
  sq.side = 4
  console.log(biggest(shapes)?.describe(), shapes[1].area())
  console.log(shapes)
  console.log(JSON.stringify(shapes), JSON.stringify(biggest([])))
  const list: Base[] = [new Circle(2), new Square(1)]
  const asShapes: Shape[] = list
  console.log(asShapes.map((s) => s.kind).join(","), asShapes[0])
}
