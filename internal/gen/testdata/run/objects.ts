type Point = { x: number, y: number }
type User = { name: string, age: number, nick?: string, tags: string[] }

const registry: Record<string, User> = {}
const log: string[] = []

function move(p: Point, dx: number): void {
  p.x = p.x + dx
}

function register(u: User): void {
  registry[u.name] = u
  log.push("registered " + u.name)
}

function nickOf(u: User): string {
  return u.nick ?? "(none)"
}

function find(name: string): User | null {
  return registry[name] ?? null
}

export function main(): void {
  const p: Point = { x: 1, y: 2 }
  const q = p
  move(q, 5)
  console.log(p.x, q.x, JSON.stringify(p))
  const ana: User = { name: "ana", age: 30, tags: ["a", "b"] }
  register(ana)
  register({ name: "bo", age: 17, nick: "bobo", tags: [] })
  console.log(nickOf(ana), nickOf(registry["bo"]), log.join("; "))
  const found = find("ana")
  if (found !== null) {
    console.log("found", found.name, found.age)
  }
  const missing = find("zed")
  if (!missing) {
    console.log("missing ok")
  }
  console.log(missing?.name ?? "no name", found?.name)
  const older = { ...ana, age: 31 }
  console.log(older.age, ana.age, JSON.stringify(older))
  const anon = { kind: "pt", at: p }
  console.log(JSON.stringify(anon), Object.keys(registry).join(","))
  const counts: Record<string, number> = { a: 1 }
  counts["b"] = (counts["b"] ?? 0) + 2
  counts.a += 1
  console.log(JSON.stringify(counts))
}
