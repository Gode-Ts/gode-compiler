// A value of an interface is one of each interface it extends, the same
// object: passed, stored and returned as one, mutated through either.
interface Entity {
  id: number
  tags: string[]
}
interface Named extends Entity {
  name: string
}
interface Employee extends Named {
  salary: number
  boss?: Employee
}
interface Box<T> {
  value: T
}
interface Labeled<T> extends Box<T> {
  label: string
}

function rename(n: Named, to: string): void {
  n.name = to
}
function tag(e: Entity, t: string): Entity {
  e.tags.push(t)
  return e
}
function describe(n: Named | null): string {
  return n ? `${n.id}:${n.name}` : "nobody"
}
function unbox<T>(b: Box<T>): T {
  return b.value
}

function names(xs: Named[]): string {
  return xs.map((x) => x.name).join("+")
}

export function main(): void {
  const ana: Employee = { id: 1, tags: [], name: "ana", salary: 100 }
  const bo: Employee = { id: 2, tags: ["new"], name: "bo", salary: 80, boss: ana }
  rename(bo, "bob")
  tag(ana, "lead")
  const e: Entity = tag(bo, "x")
  console.log(ana, bo.name, bo.tags, e.id, describe(bo.boss ?? null), describe(null))
  const people: Named[] = [ana, bo, { id: 3, tags: [], name: "cy" }]
  console.log(people.map((p) => p.name).join(","), people.length)
  const parsed: Employee = JSON.parse('{"id":9,"tags":["a"],"name":"zed","salary":1}')
  console.log(parsed, describe(parsed), JSON.stringify(bo))
  const copy: Employee = { ...ana, salary: 200 }
  copy.name = "ana2"
  console.log(copy, ana.name)
  const lb: Labeled<number> = { value: 42, label: "answer" }
  console.log(unbox(lb), lb)
  const staff: Employee[] = [ana, bo]
  console.log(names(staff), names([]), staff.filter((s) => s.salary > 90).map((s) => s.name))
  let maybe: Employee | undefined = bo
  const asNamed: Named | undefined = maybe
  maybe = undefined
  console.log(asNamed?.name, maybe)
}
