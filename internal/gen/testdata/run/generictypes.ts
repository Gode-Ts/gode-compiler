// Generic interfaces and type aliases, inferred from arguments or from
// the type expected of the call; abstract classes; constructor.name;
// Object.fromEntries; flat.

interface Result<T> {
  ok: boolean
  value?: T
  error?: string
}

type Pair<A, B> = { first: A; second: B }

interface Repo<T extends { id: number }> {
  get(id: number): T | undefined
  all(): T[]
}

interface Product {
  id: number
  name: string
  price: number
  tags: string[]
}

abstract class Shape {
  abstract area(): number
  describe(): string {
    return `${this.constructor.name} with area ${this.area().toFixed(2)}`
  }
}

class Circle extends Shape {
  constructor(private r: number) {
    super()
  }
  area(): number {
    return Math.PI * this.r ** 2
  }
}

class MemRepo implements Repo<Product> {
  private items = new Map<number, Product>()
  add(p: Product): this {
    this.items.set(p.id, p)
    return this
  }
  get(id: number): Product | undefined {
    return this.items.get(id)
  }
  all(): Product[] {
    return Array.from(this.items.values())
  }
}

function ok<T>(value: T): Result<T> {
  return { ok: true, value }
}

function fail<T>(error: string): Result<T> {
  return { ok: false, error }
}

function parsePrice(s: string): Result<number> {
  const n = Number(s)
  return Number.isNaN(n) ? fail(`bad price: ${s}`) : ok(n)
}

function pair<A, B>(first: A, second: B): Pair<A, B> {
  return { first, second }
}

export function main(): void {
  const repo = new MemRepo()
  repo.add({ id: 1, name: "pen", price: 1.5, tags: ["office"] }).add({ id: 2, name: "mug", price: 7, tags: ["kitchen", "gift"] })
  console.log(repo.get(2)?.name, repo.get(3)?.name ?? "none", repo.all().length)
  for (const s of ["3.5", "abc"]) {
    const r = parsePrice(s)
    console.log(r.ok ? `price ${r.value}` : r.error)
  }
  const p = pair("x", 10)
  console.log(p, p.first.length + p.second)
  console.log(new Circle(2).describe())
  const grid = Array.from({ length: 3 }, (_, i) => Array.from({ length: 3 }, (_, j) => i * 3 + j))
  console.log(grid, grid.flat().filter((n) => n % 2 === 0))
  const byTag = new Map<string, string[]>()
  for (const prod of repo.all()) for (const t of prod.tags) byTag.set(t, [...(byTag.get(t) ?? []), prod.name])
  console.log(Object.fromEntries(byTag))
  const total = repo.all().reduce((sum, { price }) => sum + price, 0)
  console.log(total.toFixed(2), Math.round(total * 100) / 100)
}
