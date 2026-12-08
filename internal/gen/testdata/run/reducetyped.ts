// reduce<T>(...) and reduce typed by what is expected of it.
interface Stats {
  count: number
  longest: string
}
export function main(): void {
  const words = "the quick brown fox jumps over the lazy dog the end".split(/\s+/)
  const freq = words.reduce<Record<string, number>>((acc, w) => {
    acc[w] = (acc[w] || 0) + 1
    return acc
  }, {})
  console.log(freq, Object.entries(freq).sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0])).slice(0, 3))
  const stats: Stats = words.reduce((s, w) => ({ count: s.count + 1, longest: w.length > s.longest.length ? w : s.longest }), { count: 0, longest: "" })
  console.log(stats)
  const byLen = words.reduce((m, w) => m.set(w.length, [...(m.get(w.length) ?? []), w]), new Map<number, string[]>())
  console.log(byLen)
  const lens = words.reduce<number[]>((xs, w) => [...xs, w.length], [])
  const total = words.reduce((n, w) => n + w.length, 0)
  console.log(lens, total)
}
