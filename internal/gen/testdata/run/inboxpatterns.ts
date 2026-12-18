// Patterns of @zentra-os/integration-events' inbox and registry: a generic
// interface's methods, structuredClone of data with unknown values and of
// a spread where a type is expected, an object with more properties
// passed where fewer read-only ones are, a field = 2 as const, a generic
// callback's results typed by the expected result, and a spread of a
// string into a string | null.

interface Upcaster {
  readonly fromVersion: number
  upcast(data: Record<string, unknown>): Record<string, unknown>
}

interface Definition<TData = unknown> {
  readonly type: string
  readonly upcasters?: readonly Upcaster[]
  readonly sample?: TData
}

interface Fence {
  readonly consumerId: string
  readonly lockToken: string
}

interface Claimed {
  readonly consumerId: string
  readonly lockToken: string
  readonly data: Record<string, unknown>
  readonly at: Date
}

type Stored = Omit<Claimed, "lockToken"> & {
  readonly lockToken: string | null
  readonly attempts: number
}

type Mutation = { readonly status: "updated" } | { readonly status: "stale" } | { readonly status: "missing" }

class Store {
  readonly version = 2 as const
  private readonly records = new Map<string, Stored>()

  private run<T>(work: () => T): T {
    return work()
  }

  private key(input: { consumerId: string }): string {
    return JSON.stringify([input.consumerId])
  }

  claim(input: Claimed): Claimed | null {
    return this.run(() => {
      if (this.records.has(this.key(input))) return null
      this.records.set(this.key(input), { ...input, attempts: 1 })
      return structuredClone(input)
    })
  }

  release(input: Fence & { readonly reason: string }): Mutation {
    return this.update(input)
  }

  private update(input: Fence): Mutation {
    return this.run(() => {
      const record = this.records.get(this.key(input))
      if (!record) return { status: "missing" }
      if (record.lockToken !== input.lockToken) return { status: "stale" }
      this.records.set(this.key(input), structuredClone({ ...record, lockToken: null, attempts: record.attempts + 1 }))
      return { status: "updated" }
    })
  }

  dump(): string {
    return [...this.records.values()].map((r) => r.consumerId + " " + r.lockToken + " " + r.attempts + " " + JSON.stringify(r.data)).join("; ")
  }
}

function find(d: Definition, from: number): Upcaster | undefined {
  return d.upcasters?.find((u) => u.fromVersion === from)
}

export function main(): void {
  const d: Definition = { type: "t", upcasters: [{ fromVersion: 1, upcast: (data) => ({ ...data, v: 2 }) }] }
  const u = find(d, 1)
  console.log(u ? JSON.stringify(u.upcast({ a: 1 })) : "none", find(d, 3) === undefined)

  const store = new Store()
  const input: Claimed = { consumerId: "c1", lockToken: "t1", data: { nested: { xs: [1, 2] } }, at: new Date(0) }
  const copy = store.claim(input)
  console.log(store.version, copy === null ? "null" : JSON.stringify(copy), copy !== input, store.claim(input) === null)
  console.log(store.release({ consumerId: "c1", lockToken: "bad", reason: "x" }).status)
  console.log(store.release({ consumerId: "c1", lockToken: "t1", reason: "x" }).status)
  console.log(store.release({ consumerId: "c2", lockToken: "t1", reason: "x" }).status)
  console.log(store.dump())
}
