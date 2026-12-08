// A CSV report: rest parameters, ?? on elements, Map grouping, a text
// table, JSON.stringify indented, reduce<T>, string | number cells.

// A small CSV report: parsing, grouping, statistics and a text table.

interface Sale {
  region: string
  product: string
  units: number
  price: number
  date: string
}

const csv = `region,product,units,price,date
North,Widget,12,9.99,2026-01-15
South,Gadget,5,24.5,2026-01-17
North,Gadget,7,24.5,2026-02-02
East,Widget,20,9.99,2026-02-10
South,Widget,3,9.99,2026-03-01
East,Doohickey,1,199,2026-03-05
North,Widget,9,9.99,2026-03-20`

function parse(text: string): Sale[] {
  const [header, ...rows] = text.trim().split("\n")
  const cols = (header ?? "").split(",")
  return rows.map((row) => {
    const cells = row.split(",")
    const get = (name: string): string => cells[cols.indexOf(name)] ?? ""
    return {
      region: get("region"),
      product: get("product"),
      units: Number(get("units")),
      price: parseFloat(get("price")),
      date: get("date"),
    }
  })
}

function groupBy<T>(xs: T[], key: (x: T) => string): Map<string, T[]> {
  const m = new Map<string, T[]>()
  for (const x of xs) {
    const k = key(x)
    const list = m.get(k)
    if (list) list.push(x)
    else m.set(k, [x])
  }
  return m
}

function median(xs: number[]): number {
  const s = [...xs].sort((a, b) => a - b)
  const mid = Math.floor(s.length / 2)
  return s.length % 2 ? s[mid]! : (s[mid - 1]! + s[mid]!) / 2
}

class Table {
  private rows: string[][] = []
  constructor(private readonly header: string[]) {}
  add(...cells: (string | number)[]): this {
    this.rows.push(cells.map((c) => (typeof c === "number" ? c.toFixed(2) : c)))
    return this
  }
  render(): string {
    const all = [this.header, ...this.rows]
    const widths = this.header.map((_, i) => Math.max(...all.map((r) => (r[i] ?? "").length)))
    const line = (r: string[]) => r.map((c, i) => (i === 0 ? c.padEnd(widths[i]!) : c.padStart(widths[i]!))).join(" | ")
    const sep = widths.map((w) => "-".repeat(w)).join("-+-")
    return [line(this.header), sep, ...this.rows.map(line)].join("\n")
  }
}

export function main(): void {
  const sales = parse(csv)
  console.log(`${sales.length} sales`)
  const byRegion = groupBy(sales, (s) => s.region)
  const t = new Table(["region", "units", "revenue", "median"])
  for (const [region, list] of [...byRegion.entries()].sort(([a], [b]) => a.localeCompare(b))) {
    const units = list.reduce((n, s) => n + s.units, 0)
    const revenue = list.reduce((n, s) => n + s.units * s.price, 0)
    t.add(region, units, revenue, median(list.map((s) => s.units * s.price)))
  }
  console.log(t.render())

  const byMonth: Record<string, number> = {}
  for (const s of sales) {
    const month = s.date.slice(0, 7)
    byMonth[month] = (byMonth[month] ?? 0) + s.units
  }
  console.log(JSON.stringify(byMonth, null, 2))
  console.log(Object.entries(byMonth).map(([m, u]) => `${m}: ${"#".repeat(u)}`).join("\n"))

  const top = sales.slice().sort((a, b) => b.units * b.price - a.units * a.price || a.date.localeCompare(b.date))[0]
  console.log("top:", top?.product, top?.region)
  const products = new Set(sales.map((s) => s.product))
  console.log([...products].join(", "), products.size, products.has("Gizmo"))
  const dates = sales.map((s) => new Date(s.date + "T00:00:00Z"))
  const span = (dates[dates.length - 1]!.getTime() - dates[0]!.getTime()) / 86400000
  console.log(`span ${span} days, first ${dates[0]!.toISOString().slice(0, 10)}`)
  const summary = { total: sales.length, regions: [...byRegion.keys()], best: top ? { product: top.product, units: top.units } : null }
  console.log(summary)
  const words = "the quick brown fox jumps over the lazy dog the end".split(/\s+/)
  const freq = words.reduce<Record<string, number>>((acc, w) => {
    acc[w] = (acc[w] || 0) + 1
    return acc
  }, {})
  const sorted = Object.entries(freq).sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]))
  console.log(sorted.slice(0, 3))
  console.log(words.filter((w, i) => words.indexOf(w) === i).length, words.some((w) => w.startsWith("q")), words.every((w) => w.length > 2))
  console.log("Total: " + sales.reduce((n, s) => n + s.units * s.price, 0).toLocaleString("en-US", { style: "currency", currency: "USD" }))
}
