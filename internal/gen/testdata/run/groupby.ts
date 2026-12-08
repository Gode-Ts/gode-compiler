// Grouping into a Map of arrays: const list = m.get(k), then pushes to
// list change the entry, as in JavaScript.
interface Sale {
  region: string
  units: number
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

class Index {
  private readonly byFirst = new Map<string, string[]>()
  add(word: string): void {
    const first = word[0] ?? ""
    const list = this.byFirst.get(first)
    if (!list) {
      this.byFirst.set(first, [word])
      return
    }
    list.push(word)
    if (list.length > 2) list.shift()
  }
  dump(): string {
    return [...this.byFirst.entries()].map(([k, v]) => k + "=" + v.join("/")).join(" ")
  }
}

export function main(): void {
  const sales: Sale[] = [
    { region: "N", units: 1 },
    { region: "S", units: 2 },
    { region: "N", units: 3 },
    { region: "N", units: 4 },
  ]
  const g = groupBy(sales, (s) => s.region)
  console.log(g)
  const idx = new Index()
  for (const w of "apple avocado banana apricot blueberry cherry".split(" ")) idx.add(w)
  console.log(idx.dump())
  const counts = new Map<number, number[]>()
  for (let i = 0; i < 6; i++) {
    const key = i % 2
    const xs = counts.get(key)
    if (xs === undefined) {
      counts.set(key, [i])
    } else {
      xs.push(i, i * 10)
    }
  }
  console.log(counts)
}
