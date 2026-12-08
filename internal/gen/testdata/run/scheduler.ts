// A task scheduler: a generic heap, topological sort, retries, a log.

// A task scheduler: priority queue, dependency graph (topological sort),
// event log with timestamps, retry with backoff, string formatting.

type Status = "pending" | "running" | "done" | "failed"

interface Task {
  id: string
  priority: number
  deps: string[]
  attempts: number
  status: Status
  duration?: number
}

class PriorityQueue<T> {
  private heap: { item: T; prio: number }[] = []

  get size(): number {
    return this.heap.length
  }

  push(item: T, prio: number): void {
    this.heap.push({ item, prio })
    let i = this.heap.length - 1
    while (i > 0) {
      const parent = (i - 1) >> 1
      if (this.heap[parent]!.prio <= this.heap[i]!.prio) break
      const tmp = this.heap[parent]!
      this.heap[parent] = this.heap[i]!
      this.heap[i] = tmp
      i = parent
    }
  }

  pop(): T | undefined {
    if (this.heap.length === 0) return undefined
    const top = this.heap[0]!
    const last = this.heap.pop()!
    if (this.heap.length > 0) {
      this.heap[0] = last
      let i = 0
      for (;;) {
        const l = 2 * i + 1
        const r = l + 1
        let m = i
        if (l < this.heap.length && this.heap[l]!.prio < this.heap[m]!.prio) m = l
        if (r < this.heap.length && this.heap[r]!.prio < this.heap[m]!.prio) m = r
        if (m === i) break
        ;[this.heap[i], this.heap[m]] = [this.heap[m]!, this.heap[i]!]
        i = m
      }
    }
    return top.item
  }
}

function topoSort(tasks: Task[]): string[] {
  const indeg = new Map<string, number>()
  const out = new Map<string, string[]>()
  for (const t of tasks) {
    indeg.set(t.id, indeg.get(t.id) ?? 0)
    for (const d of t.deps) {
      indeg.set(t.id, (indeg.get(t.id) ?? 0) + 1)
      if (!out.has(d)) out.set(d, [])
      out.get(d)!.push(t.id)
    }
  }
  const ready = [...indeg.entries()].filter(([, n]) => n === 0).map(([id]) => id).sort()
  const order: string[] = []
  while (ready.length) {
    const id = ready.shift()!
    order.push(id)
    for (const next of out.get(id) ?? []) {
      const n = indeg.get(next)! - 1
      indeg.set(next, n)
      if (n === 0) {
        ready.push(next)
        ready.sort()
      }
    }
  }
  if (order.length !== tasks.length) throw new Error(`cycle among ${tasks.length - order.length} tasks`)
  return order
}

const log: string[] = []
let clock = 0

function emit(kind: string, ...details: (string | number)[]): void {
  const ts = String(clock).padStart(4, "0")
  log.push(`[${ts}] ${kind.toUpperCase().padEnd(6)} ${details.join(" ")}`)
}

function run(task: Task): boolean {
  task.attempts++
  task.status = "running"
  emit("start", task.id, `attempt=${task.attempts}`)
  const fails = task.id.charCodeAt(0) % 3 === 0 && task.attempts < 3
  clock += task.duration ?? 10
  if (fails) {
    task.status = "failed"
    emit("fail", task.id, `retry in ${2 ** task.attempts * 5}ms`)
    return false
  }
  task.status = "done"
  emit("done", task.id)
  return true
}

export function main(): void {
  const tasks: Task[] = [
    { id: "build", priority: 2, deps: ["fetch"], attempts: 0, status: "pending", duration: 30 },
    { id: "fetch", priority: 1, deps: [], attempts: 0, status: "pending" },
    { id: "test", priority: 3, deps: ["build"], attempts: 0, status: "pending", duration: 25 },
    { id: "lint", priority: 1, deps: ["fetch"], attempts: 0, status: "pending", duration: 5 },
    { id: "deploy", priority: 5, deps: ["test", "lint"], attempts: 0, status: "pending" },
  ]
  const order = topoSort(tasks)
  console.log("order:", order.join(" -> "))
  const byId = new Map(tasks.map((t) => [t.id, t] as const))
  const q = new PriorityQueue<Task>()
  for (const [i, id] of order.entries()) q.push(byId.get(id)!, byId.get(id)!.priority * 10 + i)
  while (q.size > 0) {
    const t = q.pop()!
    if (!run(t)) q.push(t, t.priority * 10 + 100)
  }
  console.log(log.join("\n"))
  const counts = tasks.reduce((acc, t) => {
    acc[t.status] = (acc[t.status] ?? 0) + 1
    return acc
  }, {} as Record<string, number>)
  console.log(counts, `total time ${clock}ms`, tasks.map((t) => `${t.id}:${t.attempts}`).join(","))
  try {
    topoSort([{ id: "a", priority: 1, deps: ["b"], attempts: 0, status: "pending" }, { id: "b", priority: 1, deps: ["a"], attempts: 0, status: "pending" }])
  } catch (e) {
    console.log("error:", e instanceof Error ? e.message : String(e))
  }
}
