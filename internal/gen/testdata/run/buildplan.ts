// A build planner: typed JSON manifest, Result union, topological waves,
// cycle detection with a recursive arrow, critical path, a table.

// A build planner: parses a JSON manifest, validates it, orders tasks
// topologically, groups them in parallel waves, finds cycles and the
// critical path, and prints a table.

interface TaskSpec {
  name: string
  deps?: string[]
  cost?: number
  tags?: string[]
}

interface Manifest {
  version: number
  tasks: TaskSpec[]
}

type Result<T> = { ok: true; value: T } | { ok: false; error: string }

const manifestText = `{
  "version": 2,
  "tasks": [
    { "name": "fetch", "cost": 3, "tags": ["net"] },
    { "name": "parse", "deps": ["fetch"], "cost": 2 },
    { "name": "lint", "deps": ["parse"], "cost": 1, "tags": ["check"] },
    { "name": "typecheck", "deps": ["parse"], "cost": 4, "tags": ["check"] },
    { "name": "bundle", "deps": ["typecheck", "assets"], "cost": 5 },
    { "name": "assets", "cost": 2, "tags": ["net", "io"] },
    { "name": "test", "deps": ["typecheck", "lint"], "cost": 6, "tags": ["check"] },
    { "name": "release", "deps": ["bundle", "test"] }
  ]
}`

function load(text: string): Result<Manifest> {
  let m: Manifest
  try {
    m = JSON.parse(text) as Manifest
  } catch (e) {
    return { ok: false, error: `bad JSON: ${(e as Error).name}` }
  }
  const names = new Set(m.tasks.map((t) => t.name))
  for (const t of m.tasks) {
    for (const d of t.deps ?? []) {
      if (!names.has(d)) return { ok: false, error: `${t.name} needs unknown ${d}` }
    }
  }
  return { ok: true, value: m }
}

function graph(tasks: TaskSpec[]): Map<string, Set<string>> {
  const g = new Map<string, Set<string>>()
  for (const { name, deps = [] } of tasks) {
    if (!g.has(name)) g.set(name, new Set())
    for (const d of deps) g.get(name)!.add(d)
  }
  return g
}

function waves(g: Map<string, Set<string>>): string[][] | null {
  const remaining = new Map([...g].map(([k, v]) => [k, new Set(v)]))
  const out: string[][] = []
  while (remaining.size > 0) {
    const ready = [...remaining].filter(([, deps]) => deps.size === 0).map(([k]) => k).sort()
    if (ready.length === 0) return null
    out.push(ready)
    for (const r of ready) remaining.delete(r)
    for (const deps of remaining.values()) for (const r of ready) deps.delete(r)
  }
  return out
}

function findCycle(g: Map<string, Set<string>>): string[] | undefined {
  const state = new Map<string, "visiting" | "done">()
  const stack: string[] = []
  const visit = (n: string): string[] | undefined => {
    const s = state.get(n)
    if (s === "done") return undefined
    if (s === "visiting") return [...stack.slice(stack.indexOf(n)), n]
    state.set(n, "visiting")
    stack.push(n)
    for (const d of g.get(n) ?? []) {
      const c = visit(d)
      if (c) return c
    }
    stack.pop()
    state.set(n, "done")
    return undefined
  }
  for (const n of g.keys()) {
    const c = visit(n)
    if (c) return c
  }
  return undefined
}

function criticalPath(tasks: TaskSpec[], order: string[]): { length: number; path: string[] } {
  const cost = new Map(tasks.map((t) => [t.name, t.cost ?? 0]))
  const deps = new Map(tasks.map((t) => [t.name, t.deps ?? []]))
  const best = new Map<string, { length: number; prev?: string }>()
  for (const n of order) {
    let length = 0
    let prev: string | undefined
    for (const d of deps.get(n)!) {
      const b = best.get(d)!
      if (b.length > length) {
        length = b.length
        prev = d
      }
    }
    best.set(n, { length: length + cost.get(n)!, prev })
  }
  let end = order[0]
  for (const n of order) if (best.get(n)!.length > best.get(end)!.length) end = n
  const path: string[] = []
  for (let cur: string | undefined = end; cur !== undefined; cur = best.get(cur)!.prev) path.unshift(cur)
  return { length: best.get(end)!.length, path }
}

export function main(): void {
  const r = load(manifestText)
  if (!r.ok) {
    console.log("error:", r.error)
    return
  }
  const { version, tasks } = r.value
  console.log(`manifest v${version}: ${tasks.length} tasks`)
  const g = graph(tasks)
  const ws = waves(g)
  if (!ws) throw new Error("cycle")
  ws.forEach((w, i) => console.log(`wave ${i + 1}: ${w.join(", ")}`))
  const order = ws.flat()
  const { length, path } = criticalPath(tasks, order)
  console.log(`critical path (${length}): ${path.join(" -> ")}`)
  const byTag = new Map<string, string[]>()
  for (const t of tasks) for (const tag of t.tags ?? ["untagged"]) byTag.set(tag, [...(byTag.get(tag) ?? []), t.name])
  for (const [tag, names] of [...byTag].sort(([a], [b]) => a.localeCompare(b))) console.log(tag.padEnd(9), names.join(" "))
  const header = ["task", "cost", "deps"]
  const rows = tasks.map((t) => [t.name, String(t.cost ?? "-"), (t.deps ?? []).join("+") || "(none)"])
  const widths = header.map((h, i) => Math.max(h.length, ...rows.map((row) => row[i].length)))
  const line = (cells: string[]) => cells.map((c, i) => c.padEnd(widths[i])).join(" | ")
  console.log(line(header))
  console.log(widths.map((w) => "-".repeat(w)).join("-+-"))
  for (const row of rows) console.log(line(row))
  const cyclic = graph([...tasks, { name: "fetch", deps: ["release"] }])
  console.log("cycle:", findCycle(cyclic)?.join(" -> ") ?? "none", "| original:", findCycle(g)?.length ?? "none")
  for (const bad of ["{oops", `{"version":1,"tasks":[{"name":"a","deps":["b"]}]}`]) {
    const res = load(bad)
    console.log(res.ok ? "ok" : res.error)
  }
}
