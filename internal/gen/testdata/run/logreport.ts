// A log analyzer: named groups, lookahead in a replace, Date parsing,
// percentiles per route, a class with toString in templates.

// A log analyzer: parses access log lines with named groups, buckets by
// minute, computes latency percentiles per route, flags slow requests,
// and renders a report with durations and sizes.

const raw = `
2024-03-05T10:15:02.120Z GET /api/users 200 35ms 1.2kb
2024-03-05T10:15:09.900Z GET /api/users/42 200 12ms 640b
2024-03-05T10:15:44.001Z POST /api/orders 201 180ms 3.4kb
2024-03-05T10:16:01.500Z GET /api/users 500 1250ms 90b
2024-03-05T10:16:30.250Z GET /health 200 1ms 2b
2024-03-05T10:16:31.000Z DELETE /api/orders/7 404 8ms 120b
garbage line here
2024-03-05T10:17:59.999Z GET /api/users/42 200 22ms 700b
2024-03-05T10:18:00.000Z POST /api/orders 201 95ms 2.9kb
`

interface Entry {
  at: Date
  method: string
  path: string
  status: number
  ms: number
  bytes: number
}

class Duration {
  constructor(private readonly ms: number) {}
  toString(): string {
    if (this.ms < 1000) return `${this.ms}ms`
    const s = this.ms / 1000
    return s < 60 ? `${s.toFixed(2)}s` : `${Math.floor(s / 60)}m${Math.round(s % 60)}s`
  }
}

const LINE = /^(?<at>\S+) (?<method>[A-Z]+) (?<path>\S+) (?<status>\d{3}) (?<ms>\d+)ms (?<size>[\d.]+)(?<unit>kb|b)$/

function parse(text: string): { entries: Entry[]; bad: number } {
  const entries: Entry[] = []
  let bad = 0
  for (const line of text.split("\n")) {
    if (!line.trim()) continue
    const m = LINE.exec(line)
    if (!m || !m.groups) {
      bad++
      continue
    }
    const g = m.groups
    const size = parseFloat(g.size) * (g.unit === "kb" ? 1024 : 1)
    entries.push({ at: new Date(g.at), method: g.method, path: g.path, status: Number(g.status), ms: Number(g.ms), bytes: Math.round(size) })
  }
  return { entries, bad }
}

function route(path: string): string {
  return path.replace(/\/\d+(?=\/|$)/g, "/:id")
}

function percentile(sorted: number[], p: number): number {
  if (sorted.length === 0) return NaN
  const idx = (sorted.length - 1) * p
  const lo = Math.floor(idx)
  const hi = Math.ceil(idx)
  return sorted[lo] + (sorted[hi] - sorted[lo]) * (idx - lo)
}

function human(bytes: number): string {
  const units = ["B", "KB", "MB"]
  let v = bytes
  let u = 0
  while (v >= 1024 && u < units.length - 1) {
    v /= 1024
    u++
  }
  return `${v.toFixed(u === 0 ? 0 : 1)}${units[u]}`
}

export function main(): void {
  const { entries, bad } = parse(raw)
  console.log(`${entries.length} entries, ${bad} unparsable`)
  const byMinute = new Map<string, number>()
  for (const e of entries) {
    const key = e.at.toISOString().slice(11, 16)
    byMinute.set(key, (byMinute.get(key) ?? 0) + 1)
  }
  console.log([...byMinute].map(([k, n]) => `${k}=${n}`).join(", "))
  const routes = new Map<string, Entry[]>()
  for (const e of entries) {
    const r = `${e.method} ${route(e.path)}`
    const list = routes.get(r) ?? []
    list.push(e)
    routes.set(r, list)
  }
  const rows = [...routes.entries()]
    .map(([r, es]) => {
      const lat = es.map((e) => e.ms).sort((a, b) => a - b)
      return { r, n: es.length, p50: percentile(lat, 0.5), p95: percentile(lat, 0.95), errors: es.filter((e) => e.status >= 500).length, bytes: es.reduce((s, e) => s + e.bytes, 0) }
    })
    .sort((a, b) => b.p95 - a.p95 || a.r.localeCompare(b.r))
  for (const row of rows) {
    console.log(`${row.r.padEnd(22)} n=${row.n} p50=${new Duration(row.p50)} p95=${new Duration(Math.round(row.p95))} err=${row.errors} ${human(row.bytes)}`)
  }
  const slow = entries.filter((e) => e.ms > 100)
  console.log("slow:", slow.map((e) => `${e.path}@${e.at.getUTCHours()}:${String(e.at.getUTCMinutes()).padStart(2, "0")}`))
  const span = entries[entries.length - 1].at.getTime() - entries[0].at.getTime()
  console.log("span", String(new Duration(span)), "statuses", [...new Set(entries.map((e) => e.status))].sort())
  const ids = [...raw.matchAll(/\/(\d+)\b/g)].map((m) => Number(m[1]))
  console.log("ids", ids, "max", Math.max(...ids), "total", human(entries.reduce((s, e) => s + e.bytes, 0)))
}
