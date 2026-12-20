// Instantiation expressions, toStored<T> as a value, a static method's
// this parameter, and InstanceType<C>.
interface Stored<T> {
  id: string
  snapshot: T
}

interface Row {
  id: string
  snapshot: unknown
}

function toStored<T>(row: Row): Stored<T> {
  return { id: row.id, snapshot: row.snapshot as T }
}

class Store {
  list<TSnapshot>(rows: Row[]): Stored<TSnapshot>[] {
    return rows.map(toStored<TSnapshot>)
  }
}

class Entity {
  constructor(readonly name: string) {}

  static create<C extends typeof Entity>(this: C, name: string): InstanceType<C> {
    return new Entity(name.toUpperCase()) as InstanceType<C>
  }
}

export function main(): void {
  const rows: Row[] = [{ id: "a", snapshot: { n: 1 } }, { id: "b", snapshot: { n: 2 } }]
  const out = new Store().list<{ n: number }>(rows)
  console.log(out.map((s) => `${s.id}:${s.snapshot.n}`).join(","))
  const pick = toStored<string>;
  console.log(pick({ id: "c", snapshot: "x" }).snapshot.length)
  console.log(Entity.create("ana").name)
}
