// An object spread into a Record of unknowns, and flatMap whose callback
// returns either nothing or an object of the array's element type.
interface Binding {
  readonly id: string
  readonly retries?: number
}

interface Sub {
  readonly id: string
  readonly retries?: number
  readonly on: boolean
}

function bindings(subs: readonly Sub[]): readonly Binding[] {
  return subs.flatMap((s) => {
    if (!s.on) {
      return []
    }
    return [{ id: s.id, ...(s.retries ? { retries: s.retries } : {}) }]
  })
}

export function main(): void {
  const context = { tenantId: "t1", count: 2 }
  const zentra = "runtime"
  const merged: Record<string, unknown> = { ...context, zentra }
  console.log(JSON.stringify(merged), Object.keys(merged).length)
  const subs: Sub[] = [
    { id: "a", on: true },
    { id: "b", on: false },
    { id: "c", retries: 3, on: true },
  ]
  console.log(JSON.stringify(bindings(subs)))
}
