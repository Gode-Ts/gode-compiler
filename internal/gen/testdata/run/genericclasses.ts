// Generic classes: instances by type arguments, contextual and inferred
// from the constructor, recursive ones, defaults of type parameters; and
// methods returning this; generic methods.

class Stack<T> {
  private items: T[] = []
  push(x: T): void {
    this.items.push(x)
  }
  pop(): T | undefined {
    return this.items.pop()
  }
  peek(): T | undefined {
    return this.items[this.items.length - 1]
  }
  get size(): number {
    return this.items.length
  }
  toArray(): T[] {
    return [...this.items]
  }
}

class Cache<K, V> {
  private store = new Map<K, V>()
  private hits = 0
  constructor(private readonly limit: number) {}
  get(key: K): V | undefined {
    const v = this.store.get(key)
    if (v !== undefined) this.hits++
    return v
  }
  set(key: K, value: V): void {
    if (this.store.size >= this.limit) {
      for (const first of this.store.keys()) {
        this.store.delete(first)
        break
      }
    }
    this.store.set(key, value)
  }
  stats(): string {
    return `${this.store.size}/${this.limit} hits=${this.hits}`
  }
}

class Box<T> {
  constructor(public value: T) {}
  map(f: (v: T) => T): Box<T> {
    return new Box<T>(f(this.value))
  }
  describe(show: (v: T) => string): string {
    return "Box(" + show(this.value) + ")"
  }
}

class Result<T, E = string> {
  constructor(readonly ok: boolean, readonly value: T | null, readonly error: E | null) {}
  static_like(): string {
    return this.ok ? "ok" : "err"
  }
}

type Point = { x: number; y: number }

function sum(s: Stack<number>): number {
  let total = 0
  for (const x of s.toArray()) total += x
  return total
}

function mainA(): void {
  const s = new Stack<number>()
  s.push(1)
  s.push(2)
  s.push(3)
  console.log(s.size, s.peek(), s.pop(), s.size, sum(s))
  console.log(s)
  const names = new Stack<string>()
  names.push("a")
  console.log(names.pop(), names.pop(), names.size)
  const pts: Stack<Point> = new Stack()
  pts.push({ x: 1, y: 2 })
  console.log(pts.peek()?.x, pts)
  const c = new Cache<string, number>(2)
  c.set("a", 1)
  c.set("b", 2)
  console.log(c.get("a"), c.get("z"))
  c.set("c", 3)
  console.log(c.get("a"), c.get("c"), c.stats())
  const b = new Box(21)
  const doubled = b.map((n) => n * 2).map((n) => n + 1)
  console.log(b.value, doubled.value, doubled, doubled.describe((n) => `n=${n}`))
  const r = new Result<number>(true, 5, null)
  console.log(r.static_like(), r.value, r)
  console.log(JSON.stringify({ s: s.toArray(), b }))
}

class ListNode<T> {
  next: ListNode<T> | null = null
  constructor(public value: T) {}
}

class LinkedList<T> {
  head: ListNode<T> | null = null
  length = 0
  add(v: T): this {
    const node = new ListNode(v)
    node.next = this.head
    this.head = node
    this.length++
    return this
  }
  values(): T[] {
    const out: T[] = []
    for (let n = this.head; n !== null; n = n.next) out.push(n.value)
    return out
  }
}

class Pair<A, B> {
  constructor(public first: A, public second: B) {}
  swap(): Pair<B, A> {
    return new Pair(this.second, this.first)
  }
}

class Queue<T> {
  private items: T[]
  constructor(items: T[]) {
    this.items = items
  }
  take(): T | undefined {
    return this.items.shift()
  }
}

function mainB(): void {
  const l = new LinkedList<string>()
  l.add("a")
  l.add("b")
  console.log(l.values(), l.length, l.head?.value)
  const p = new Pair("x", 1)
  const q = p.swap()
  console.log(p, q, q.first + 1)
  const qu = new Queue([3, 4])
  console.log(qu.take(), qu.take(), qu.take())
}

class Query {
  private parts: string[] = []
  where(cond: string): this {
    this.parts.push("WHERE " + cond)
    return this
  }
  limit(n: number): this {
    this.parts.push("LIMIT " + n)
    return this
  }
  build(): string {
    return this.parts.join(" ")
  }
}

export function main(): void {
  mainA()
  mainB()
  mainC()
  console.log(new Query().where("a = 1").limit(5).build())
}

class Box2<T> {
  constructor(public value: T) {}
  map<U>(f: (v: T) => U): Box2<U> {
    return new Box2<U>(f(this.value))
  }
  pairWith<U>(other: Box2<U>): [T, U] {
    return [this.value, other.value]
  }
}

class Registry {
  private items = new Map<string, number>()
  add(name: string, n: number): void {
    this.items.set(name, n)
  }
  collect<R>(f: (name: string, n: number) => R): R[] {
    const out: R[] = []
    for (const [k, v] of this.items) out.push(f(k, v))
    return out
  }
}

function mainC(): void {
  const b = new Box2(21)
  const s = b.map((n) => n * 2).map((n) => `n=${n}`)
  console.log(b.value, s.value, s, b.pairWith(s))
  const flags = s.map((x) => x.length > 3)
  console.log(flags.value)
  const r = new Registry()
  r.add("a", 1)
  r.add("b", 2)
  console.log(r.collect((k, v) => k + v), r.collect((k, v) => v * 10))
}
