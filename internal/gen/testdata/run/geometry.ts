// A geometry kit: an abstract shape hierarchy, a visitor, overloads,
// toJSON, number formatting, and statistics over a scene.

interface Point {
  x: number
  y: number
}

abstract class Shape {
  static count = 0
  readonly id: number
  constructor(public name: string) {
    this.id = ++Shape.count
  }
  abstract area(): number
  abstract perimeter(): number
  abstract accept(v: Visitor<[Point, Point]>): [Point, Point]
  get kind(): string {
    return this.constructor.name
  }
  describe(): string {
    return `${this.name}#${this.id} area=${this.area().toFixed(2)} perim=${this.perimeter().toPrecision(4)}`
  }
  toJSON(): object {
    return { type: this.kind, name: this.name, area: Number(this.area().toFixed(3)) }
  }
}

class Circle extends Shape {
  constructor(name: string, public center: Point, public r: number) {
    super(name)
  }
  area(): number {
    return Math.PI * this.r ** 2
  }
  perimeter(): number {
    return 2 * Math.PI * this.r
  }
  accept(v: Visitor<[Point, Point]>): [Point, Point] {
    return v.circle(this)
  }
}

class Rect extends Shape {
  constructor(name: string, public min: Point, public max: Point) {
    super(name)
  }
  get w(): number {
    return this.max.x - this.min.x
  }
  get h(): number {
    return this.max.y - this.min.y
  }
  area(): number {
    return this.w * this.h
  }
  perimeter(): number {
    return 2 * (this.w + this.h)
  }
  accept(v: Visitor<[Point, Point]>): [Point, Point] {
    return v.rect(this)
  }
}

class Square extends Rect {
  constructor(name: string, corner: Point, side: number) {
    super(name, corner, { x: corner.x + side, y: corner.y + side })
  }
  describe(): string {
    return "square " + super.describe()
  }
}

interface Visitor<R> {
  circle(c: Circle): R
  rect(r: Rect): R
}

const bbox: Visitor<[Point, Point]> = {
  circle: (c) => [{ x: c.center.x - c.r, y: c.center.y - c.r }, { x: c.center.x + c.r, y: c.center.y + c.r }],
  rect: (r) => [r.min, r.max],
}

function scale(p: Point, k: number): Point
function scale(p: Point, kx: number, ky: number): Point
function scale(p: Point, kx: number, ky?: number): Point {
  return { x: p.x * kx, y: p.y * (ky ?? kx) }
}

function stats(xs: number[]): { mean: number; sd: number; min: number; max: number } {
  const mean = xs.reduce((a, b) => a + b, 0) / xs.length
  const sd = Math.sqrt(xs.reduce((a, b) => a + (b - mean) ** 2, 0) / xs.length)
  return { mean, sd, min: Math.min(...xs), max: Math.max(...xs) }
}

export function main(): void {
  const scene: Shape[] = [
    new Circle("sun", { x: 0, y: 0 }, 3),
    new Rect("door", { x: 1, y: 0 }, { x: 2, y: 2.5 }),
    new Square("tile", { x: -1, y: -1 }, 2),
    new Circle("dot", { x: 5, y: 5 }, 0.25),
  ]
  for (const s of scene) console.log(s.describe(), s instanceof Rect, s.kind)
  const boxes = scene.map((s) => s.accept(bbox))
  const all = boxes.flat()
  const xs = all.map((p) => p.x)
  const ys = all.map((p) => p.y)
  console.log("bounds", Math.min(...xs), Math.min(...ys), Math.max(...xs), Math.max(...ys))
  console.log(JSON.stringify(scene))
  const areas = scene.map((s) => s.area())
  const st = stats(areas)
  console.log(Object.entries(st).map(([k, v]) => `${k}=${v.toExponential(2)}`).join(" "))
  console.log(scale({ x: 1, y: 2 }, 3), scale({ x: 1, y: 2 }, 2, 0.5))
  const byKind = scene.reduce<Record<string, number>>((acc, s) => {
    acc[s.kind] = (acc[s.kind] ?? 0) + 1
    return acc
  }, {})
  console.log(byKind, Shape.count, (1234.5678).toPrecision(6), (0.000123).toPrecision(2), (1e21).toLocaleString("en-US"))
  const biggest = [...scene].sort((a, b) => b.area() - a.area())[0]
  console.log(`biggest: ${biggest.name} (${biggest.kind})`, biggest instanceof Circle ? biggest.r : -1)
}
