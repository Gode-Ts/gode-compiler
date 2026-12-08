// Generic functions of the program: inferred and written type arguments,
// several type parameters, callbacks, constraints read as the instance's
// type, defaults, recursion, async, and throwing instances.

type User = { id: string; age: number }

function first<T>(xs: T[]): T | undefined {
  return xs.length > 0 ? xs[0] : undefined
}

function identity<T>(x: T): T {
  return x
}

function pair<A, B>(a: A, b: B): [A, B] {
  return [a, b]
}

function mapAll<T, U>(xs: T[], f: (x: T) => U): U[] {
  const out: U[] = []
  for (const x of xs) out.push(f(x))
  return out
}

function groupBy<T>(xs: T[], key: (x: T) => string): Map<string, T[]> {
  const m = new Map<string, T[]>()
  for (const x of xs) {
    const k = key(x)
    const list = m.get(k) ?? []
    list.push(x)
    m.set(k, list)
  }
  return m
}

function byId<T extends { id: string }>(xs: T[], id: string): T | null {
  for (const x of xs) if (x.id === id) return x
  return null
}

function uniq<T>(xs: T[]): T[] {
  return [...new Set(xs)]
}

function repeat<T>(x: T, n: number = 2): T[] {
  const out: T[] = []
  for (let i = 0; i < n; i++) out.push(x)
  return out
}

function reverse<T>(xs: T[]): T[] {
  if (xs.length <= 1) return xs.slice()
  return [...reverse(xs.slice(1)), xs[0]]
}

function sumBy<T>(xs: T[], f: (x: T) => number): number {
  return xs.reduce((acc, x) => acc + f(x), 0)
}

function mustFind<T>(xs: T[], pred: (x: T) => boolean): T {
  const found = xs.find((x) => pred(x))
  if (found === undefined) throw new Error("not found")
  return found
}

async function later<T>(x: T): Promise<T> {
  return x
}

export async function main(): Promise<void> {
  const users: User[] = [
    { id: "a", age: 30 },
    { id: "b", age: 20 },
    { id: "c", age: 30 },
  ]
  console.log(first([3, 1, 2]), first<string>([]), first(users))
  console.log(identity("hi"), identity(42), identity(users[1]))
  console.log(pair("x", 1), pair(true, [1, 2]))
  console.log(mapAll([1, 2, 3], (n) => n * 10), mapAll(users, (u) => u.id.toUpperCase()))
  console.log(groupBy(users, (u) => String(u.age)))
  console.log(byId(users, "c"), byId(users, "zz"))
  console.log(uniq([1, 2, 2, 3, 1]), uniq(["a", "b", "a"]))
  console.log(repeat("ab"), repeat(0, 3), reverse([1, 2, 3, 4]), reverse(["x", "y"]))
  console.log(sumBy(users, (u) => u.age), mustFind(users, (u) => u.age < 25).id)
  try {
    mustFind([1, 2], (n) => n > 5)
  } catch (e) {
    console.log("caught", e.message)
  }
  console.log(await later("done"), await later(7))
}
