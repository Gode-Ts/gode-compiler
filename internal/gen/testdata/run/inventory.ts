// An inventory service: async functions with simulated latency, a cache
// with TTL, interfaces with methods, abstract classes, generics with
// constraints, iterators, Promise.all, sorting with multiple keys.

interface Product {
  sku: string
  name: string
  price: number
  stock: number
  tags: readonly string[]
}

interface Repo<T extends { sku: string }> {
  get(sku: string): Promise<T | undefined>
  list(): Promise<T[]>
}

abstract class Store<T extends { sku: string }> implements Repo<T> {
  protected items = new Map<string, T>()
  abstract describe(item: T): string
  async get(sku: string): Promise<T | undefined> {
    await sleep(1)
    return this.items.get(sku)
  }
  async list(): Promise<T[]> {
    await sleep(1)
    return [...this.items.values()]
  }
  add(item: T): this {
    this.items.set(item.sku, item)
    return this
  }
}

class ProductStore extends Store<Product> {
  describe(p: Product): string {
    return `${p.name} (${p.sku}) $${p.price.toFixed(2)} x${p.stock}`
  }
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms))
}

class Cache<V> {
  private entries = new Map<string, { value: V; at: number }>()
  hits = 0
  misses = 0
  constructor(private readonly ttl: number) {}
  get(key: string, now: number): V | undefined {
    const e = this.entries.get(key)
    if (!e || now - e.at > this.ttl) {
      this.misses++
      return undefined
    }
    this.hits++
    return e.value
  }
  set(key: string, value: V, now: number): void {
    this.entries.set(key, { value, at: now })
  }
}

function* lowStock(items: Iterable<Product>, limit: number): Generator<Product> {
  for (const p of items) if (p.stock < limit) yield p
}

function byKeys<T>(...keys: ((x: T) => number | string)[]): (a: T, b: T) => number {
  return (a, b) => {
    for (const k of keys) {
      const x = k(a)
      const y = k(b)
      if (x < y) return -1
      if (x > y) return 1
    }
    return 0
  }
}

export async function main(): Promise<void> {
  const store = new ProductStore()
  store
    .add({ sku: "A1", name: "Anvil", price: 99.5, stock: 3, tags: ["heavy"] })
    .add({ sku: "B2", name: "Bolt", price: 0.25, stock: 1200, tags: ["small", "metal"] })
    .add({ sku: "C3", name: "Crate", price: 12, stock: 0, tags: [] })
    .add({ sku: "D4", name: "Drill", price: 99.5, stock: 7, tags: ["tool"] })
  const all = await store.list()
  const sorted = [...all].sort(byKeys<Product>((p) => -p.price, (p) => p.name))
  for (const p of sorted) console.log(store.describe(p))
  const [a, missing] = await Promise.all([store.get("A1"), store.get("ZZ")])
  console.log(a?.name, missing === undefined, missing?.name ?? "none")
  console.log([...lowStock(all, 5)].map((p) => p.sku))
  const cache = new Cache<Product>(10)
  let clock = 0
  for (const sku of ["A1", "A1", "B2", "A1"]) {
    clock += 4
    let p = cache.get(sku, clock)
    if (!p) {
      p = await store.get(sku)
      if (p) cache.set(sku, p, clock)
    }
    console.log(clock, sku, p?.stock)
  }
  console.log(`hits=${cache.hits} misses=${cache.misses}`)
  const value = all.reduce((sum, p) => sum + p.price * p.stock, 0)
  const tags = [...new Set(all.flatMap((p) => p.tags))].sort()
  console.log(value.toFixed(2), tags, all.every((p) => p.price > 0), all.findIndex((p) => p.stock === 0))
  const report = Object.fromEntries(all.map((p) => [p.sku, p.stock > 0 ? "in" : "out"]))
  console.log(report)
}
