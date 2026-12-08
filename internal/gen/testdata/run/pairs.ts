// [k, v] returned by map's callback where entries are expected, as in
// new Map(xs.map(...)) and Object.fromEntries(xs.map(...)), is a pair.
interface Item {
  name: string
  cost?: number
  deps?: string[]
}
export function main(): void {
  const items: Item[] = [{ name: "a", cost: 2 }, { name: "b", deps: ["a"] }]
  const cost = new Map(items.map((t) => [t.name, t.cost ?? 0]))
  const deps = new Map(items.map((t) => [t.name, t.deps ?? []]))
  const sets = new Map([...deps].map(([k, v]) => [k, new Set(v)]))
  console.log(cost, deps, sets)
  console.log(Object.fromEntries(items.map((t) => [t.name, t.cost ?? -1])))
  const named = new Map(items.map((t) => {
    const key = t.name.toUpperCase()
    return [key, t]
  }))
  console.log(named.get("B")?.deps)
}
