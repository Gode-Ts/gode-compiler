// An order workflow: a typed event bus, a state machine with a
// transition table, a retrying async step with timeouts, permissions as
// bit flags, and a text histogram.

type OrderState = "new" | "paid" | "shipped" | "delivered" | "cancelled"

interface Events {
  transition: { id: number; from: OrderState; to: OrderState }
  rejected: { id: number; state: OrderState; action: string }
}

class Bus {
  private seq = 0
  private handlers: { id: number; name: keyof Events; fn: (p: string) => void }[] = []
  on<K extends keyof Events>(name: K, fn: (payload: Events[K]) => void): () => void {
    const id = ++this.seq
    this.handlers.push({ id, name, fn: (p) => fn(JSON.parse(p) as Events[K]) })
    return () => {
      this.handlers = this.handlers.filter((h) => h.id !== id)
    }
  }
  emit<K extends keyof Events>(name: K, payload: Events[K]): number {
    const list = this.handlers.filter((h) => h.name === name)
    for (const h of list) h.fn(JSON.stringify(payload))
    return list.length
  }
}

const transitions: Record<OrderState, Partial<Record<string, OrderState>>> = {
  new: { pay: "paid", cancel: "cancelled" },
  paid: { ship: "shipped", cancel: "cancelled" },
  shipped: { deliver: "delivered" },
  delivered: {},
  cancelled: {},
}

enum Perm {
  None = 0,
  Read = 1 << 0,
  Write = 1 << 1,
  Admin = 1 << 2,
}

class Order {
  private static nextId = 1
  state: OrderState = "new"
  readonly history: OrderState[] = ["new"]
  private constructor(readonly id: number, readonly total: number) {}
  static create(total: number): Order {
    return new Order(Order.nextId++, total)
  }
  apply(action: string, bus: Bus): boolean {
    const to = transitions[this.state][action]
    if (to === undefined) {
      bus.emit("rejected", { id: this.id, state: this.state, action })
      return false
    }
    bus.emit("transition", { id: this.id, from: this.state, to })
    this.state = to
    this.history.push(to)
    return true
  }
}

function delay<T>(ms: number, value: T): Promise<T> {
  return new Promise((resolve) => setTimeout(() => resolve(value), ms))
}

async function flakyShip(attempt: number): Promise<string> {
  const ms = attempt < 2 ? 30 : 5
  const label = await delay(ms, `label-${attempt}`)
  return ms > 15 ? "timeout" : label
}

function histogram(values: number[], buckets: number): string[] {
  const min = Math.min(...values)
  const max = Math.max(...values)
  const width = (max - min) / buckets || 1
  const counts = new Array<number>(buckets).fill(0)
  for (const v of values) counts[Math.min(buckets - 1, Math.floor((v - min) / width))]++
  const peak = Math.max(...counts)
  return counts.map((c, i) => {
    const lo = (min + i * width).toFixed(1).padStart(6)
    const bar = "#".repeat(Math.round((c / peak) * 20))
    return `${lo} | ${bar.padEnd(20)} ${c}`
  })
}

export async function main(): Promise<void> {
  const bus = new Bus()
  const log: string[] = []
  const off = bus.on("transition", ({ id, from, to }) => log.push(`#${id} ${from}->${to}`))
  bus.on("rejected", (e) => log.push(`#${e.id} cannot ${e.action} when ${e.state}`))
  const orders = [Order.create(120), Order.create(35.5), Order.create(80)]
  const script: [number, string][] = [[0, "pay"], [1, "ship"], [0, "ship"], [2, "cancel"], [2, "pay"], [0, "deliver"], [1, "pay"]]
  for (const [i, action] of script) orders[i].apply(action, bus)
  off()
  orders[1].apply("ship", bus)
  console.log(log.join("\n"))
  console.log(orders.map((o) => `${o.id}:${o.state}:${o.history.length}`).join(" "))

  outer: for (const o of orders) {
    for (const s of o.history) {
      if (s === "cancelled") {
        console.log("first cancelled order", o.id)
        break outer
      }
    }
  }

  let attempt = 0
  let label = "timeout"
  while (label === "timeout" && attempt < 4) {
    label = await flakyShip(attempt)
    console.log("attempt", attempt, label)
    attempt++
  }

  const roles: Record<string, Perm> = { guest: Perm.Read, editor: Perm.Read | Perm.Write, root: Perm.Read | Perm.Write | Perm.Admin }
  for (const [role, p] of Object.entries(roles)) {
    const names = [Perm.Read, Perm.Write, Perm.Admin].filter((f) => (p & f) !== 0).map((f) => Perm[f])
    console.log(role.padEnd(7), p.toString(2).padStart(3, "0"), names.join("|"), (p & Perm.Admin) === Perm.None ? "no-admin" : "admin")
  }
  const totals = [12, 15, 3, 44, 27, 31, 8, 19, 22, 40, 5, 35, 29, 18]
  console.log(histogram(totals, 4).join("\n"))
}
