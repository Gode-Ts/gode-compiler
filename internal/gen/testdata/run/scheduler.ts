// A build scheduler: tasks with dependencies, topological levels run in
// parallel, retries with backoff, an event bus, and a summary table.

type Status = "pending" | "running" | "done" | "failed" | "skipped"

interface Task {
  name: string
  deps: string[]
  cost: number
  flaky?: number
}

interface Result {
  name: string
  status: Status
  attempts: number
  ms: number
}

type Listener<E> = (event: E) => void

class Bus<E extends { type: string }> {
  private listeners = new Map<string, Listener<E>[]>()
  on(type: string, fn: Listener<E>): () => void {
    const list = this.listeners.get(type) ?? []
    const at = list.length
    list.push(fn)
    this.listeners.set(type, list)
    return () => {
      this.listeners.set(type, (this.listeners.get(type) ?? []).filter((_, i) => i !== at))
    }
  }
  emit(event: E): number {
    const list = this.listeners.get(event.type) ?? []
    for (const fn of list) fn(event)
    return list.length
  }
}

type BuildEvent =
  | { type: "start"; task: string; attempt: number }
  | { type: "finish"; task: string; ok: boolean }
  | { type: "level"; index: number; tasks: string[] }

function levels(tasks: Task[]): string[][] {
  const byName = new Map(tasks.map((t) => [t.name, t]))
  const depth = new Map<string, number>()
  const visiting = new Set<string>()
  const visit = (name: string): number => {
    const known = depth.get(name)
    if (known !== undefined) return known
    if (visiting.has(name)) throw new Error(`cycle at ${name}`)
    const t = byName.get(name)
    if (!t) throw new Error(`unknown task ${name}`)
    visiting.add(name)
    const d = t.deps.length === 0 ? 0 : Math.max(...t.deps.map(visit)) + 1
    visiting.delete(name)
    depth.set(name, d)
    return d
  }
  tasks.forEach((t) => visit(t.name))
  const out: string[][] = []
  for (const [name, d] of depth) (out[d] ??= []).push(name)
  return out.map((l) => l.sort())
}

const sleep = (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms))

async function runTask(t: Task, bus: Bus<BuildEvent>, seed: { n: number }): Promise<Result> {
  let attempts = 0
  let elapsed = 0
  while (attempts < 3) {
    attempts++
    bus.emit({ type: "start", task: t.name, attempt: attempts })
    await sleep(1)
    elapsed += t.cost * attempts
    seed.n = (seed.n * 1103515245 + 12345) % 2147483648
    const roll = (seed.n % 100) / 100
    if (roll >= (t.flaky ?? 0)) {
      bus.emit({ type: "finish", task: t.name, ok: true })
      return { name: t.name, status: "done", attempts, ms: elapsed }
    }
  }
  bus.emit({ type: "finish", task: t.name, ok: false })
  return { name: t.name, status: "failed", attempts, ms: elapsed }
}

async function build(tasks: Task[]): Promise<Result[]> {
  const bus = new Bus<BuildEvent>()
  const log: string[] = []
  const off = bus.on("start", (e) => {
    if (e.type === "start" && e.attempt > 1) log.push(`retry ${e.task}#${e.attempt}`)
  })
  bus.on("finish", (e) => {
    if (e.type === "finish") log.push(`${e.ok ? "ok" : "FAIL"} ${e.task}`)
  })
  bus.on("level", (e) => {
    if (e.type === "level") log.push(`-- level ${e.index}: ${e.tasks.join(", ")}`)
  })
  const byName = new Map(tasks.map((t) => [t.name, t]))
  const results = new Map<string, Result>()
  const seed = { n: 42 }
  const lv = levels(tasks)
  for (const [i, names] of lv.entries()) {
    bus.emit({ type: "level", index: i, tasks: names })
    const runnable = names.filter((n) => byName.get(n)!.deps.every((d) => results.get(d)?.status === "done"))
    for (const n of names) if (!runnable.includes(n)) results.set(n, { name: n, status: "skipped", attempts: 0, ms: 0 })
    const done = await Promise.all(runnable.map((n) => runTask(byName.get(n)!, bus, seed)))
    for (const r of done) results.set(r.name, r)
    if (i === 0) off()
  }
  // Tasks of a level interleave in Node; their events are shown sorted.
  console.log([...log].sort().join("\n"))
  return tasks.map((t) => results.get(t.name)!)
}

function table(rows: Result[]): string {
  const head = ["task", "status", "tries", "ms"]
  const body = rows.map((r) => [r.name, r.status, String(r.attempts), r.ms.toFixed(1)])
  const widths = head.map((h, i) => Math.max(h.length, ...body.map((b) => b[i].length)))
  const line = (cells: string[]) => cells.map((c, i) => (i >= 2 ? c.padStart(widths[i]) : c.padEnd(widths[i]))).join(" | ")
  return [line(head), widths.map((w) => "-".repeat(w)).join("-+-"), ...body.map(line)].join("\n")
}

export async function main(): Promise<void> {
  const tasks: Task[] = [
    { name: "lint", deps: [], cost: 1.5 },
    { name: "compile", deps: ["codegen"], cost: 4 },
    { name: "codegen", deps: [], cost: 2, flaky: 0.5 },
    { name: "test", deps: ["compile"], cost: 6, flaky: 0.97 },
    { name: "docs", deps: ["codegen"], cost: 1 },
    { name: "package", deps: ["test", "docs", "lint"], cost: 3 },
  ]
  console.log(levels(tasks))
  const results = await build(tasks)
  console.log(table(results))
  const total = results.reduce((s, r) => s + r.ms, 0)
  const counts = results.reduce<Record<string, number>>((acc, r) => ({ ...acc, [r.status]: (acc[r.status] ?? 0) + 1 }), {})
  console.log(`total ${total.toFixed(1)}ms`, counts)
  try {
    levels([{ name: "a", deps: ["b"], cost: 1 }, { name: "b", deps: ["a"], cost: 1 }])
  } catch (e) {
    console.log((e as Error).message)
  }
}
