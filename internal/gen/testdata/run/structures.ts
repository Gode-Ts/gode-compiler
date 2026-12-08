// LRU cache, priority queue, CSV rows of string | number, rate limiter.
class ParseError extends Error {
  constructor(message: string, public line: number, public col: number) {
    super(`${message} at ${line}:${col}`)
    this.name = "ParseError"
  }
}

class LRU<K, V> {
  private map = new Map<K, V>()
  constructor(private readonly cap: number) {}
  get(k: K): V | undefined {
    if (!this.map.has(k)) return undefined
    const v = this.map.get(k)!
    this.map.delete(k)
    this.map.set(k, v)
    return v
  }
  set(k: K, v: V): void {
    if (this.map.has(k)) this.map.delete(k)
    else if (this.map.size >= this.cap) {
      const oldest = this.map.keys().next().value!
      this.map.delete(oldest)
    }
    this.map.set(k, v)
  }
  get keys(): K[] { return [...this.map.keys()] }
}

class PQ<T> {
  private heap: { pri: number; seq: number; item: T }[] = []
  private seq = 0
  push(item: T, pri: number): void {
    this.heap.push({ pri, seq: this.seq++, item })
    let i = this.heap.length - 1
    while (i > 0) {
      const p = (i - 1) >> 1
      if (this.less(i, p)) { [this.heap[i], this.heap[p]] = [this.heap[p], this.heap[i]]; i = p } else break
    }
  }
  pop(): T | undefined {
    if (this.heap.length === 0) return undefined
    const top = this.heap[0]
    const last = this.heap.pop()!
    if (this.heap.length > 0) {
      this.heap[0] = last
      let i = 0
      for (;;) {
        const l = 2 * i + 1, r = l + 1
        let m = i
        if (l < this.heap.length && this.less(l, m)) m = l
        if (r < this.heap.length && this.less(r, m)) m = r
        if (m === i) break;
        [this.heap[i], this.heap[m]] = [this.heap[m], this.heap[i]]
        i = m
      }
    }
    return top.item
  }
  get size(): number { return this.heap.length }
  private less(a: number, b: number): boolean {
    const x = this.heap[a], y = this.heap[b]
    return x.pri < y.pri || (x.pri === y.pri && x.seq < y.seq)
  }
}

type Row = Record<string, string | number>

function parseCSV(text: string): Row[] {
  const lines = text.trim().split(/\r?\n/)
  const header = lines[0].split(",").map((h) => h.trim())
  return lines.slice(1).map((line, i) => {
    const cells = line.split(",")
    if (cells.length !== header.length) throw new ParseError(`expected ${header.length} cells, got ${cells.length}`, i + 2, 1)
    const row: Row = {}
    header.forEach((h, j) => {
      const c = cells[j].trim()
      const n = Number(c)
      row[h] = c !== "" && !Number.isNaN(n) ? n : c
    })
    return row
  })
}

class RateLimiter {
  private hits = new Map<string, number[]>()
  constructor(private limit: number, private windowMs: number) {}
  allow(key: string, now: number): boolean {
    const recent = (this.hits.get(key) ?? []).filter((t) => now - t < this.windowMs)
    if (recent.length >= this.limit) { this.hits.set(key, recent); return false }
    recent.push(now)
    this.hits.set(key, recent)
    return true
  }
}

export function main(): void {
  const cache = new LRU<string, number>(3)
  for (const [k, v] of [["a", 1], ["b", 2], ["c", 3]] as [string, number][]) cache.set(k, v)
  cache.get("a")
  cache.set("d", 4)
  console.log(cache.keys, cache.get("b"), cache.get("c"))

  const pq = new PQ<string>()
  const jobs: [string, number][] = [["low", 5], ["high", 1], ["mid", 3], ["high2", 1], ["mid2", 3]]
  jobs.forEach(([j, p]) => pq.push(j, p))
  const order: string[] = []
  while (pq.size > 0) order.push(pq.pop()!)
  console.log(order.join(" > "))

  const rows = parseCSV("name, qty, price\nwidget, 3, 2.50\ngadget, 10, 0.99\nthing, , 7\n")
  console.log(rows)
  const totals = rows.map((r) => (typeof r.qty === "number" && typeof r.price === "number" ? r.qty * r.price : 0))
  console.log(totals.map((t) => t.toFixed(2)))
  try {
    parseCSV("a,b\n1,2\n3")
  } catch (e) {
    if (e instanceof ParseError) console.log(e.name, e.message, e.line)
    else throw e
  }

  const rl = new RateLimiter(2, 1000)
  const results = [0, 100, 200, 1100, 1150, 1200, 2500].map((t) => (rl.allow("u1", t) ? "ok" : "no"))
  console.log(results.join(","))
}
