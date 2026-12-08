// Generic methods overridden down a hierarchy, with super calls and throws.
abstract class Node {
  abstract fold<A>(init: A, f: (acc: A, n: Node) => A): A
  describe<T>(wrap: (s: string) => T): T { return wrap("node") }
}
class Leaf extends Node {
  constructor(public v: number) { super() }
  fold<B>(init: B, f: (acc: B, n: Node) => B): B { return f(init, this) }
  describe<U>(wrap: (s: string) => U): U { return wrap(`leaf ${this.v}`) }
}
class Branch extends Node {
  constructor(public kids: Node[]) { super() }
  fold<A>(init: A, f: (acc: A, n: Node) => A): A {
    let acc = f(init, this)
    for (const k of this.kids) acc = k.fold(acc, f)
    return acc
  }
}
class Strict extends Branch {
  fold<A>(init: A, f: (acc: A, n: Node) => A): A {
    if (this.kids.length === 0) throw new Error("empty branch")
    return super.fold(init, f)
  }
}
export function main(): void {
  const t: Node = new Branch([new Leaf(1), new Branch([new Leaf(2), new Leaf(3)]), new Strict([new Leaf(4)])])
  console.log(t.fold(0, (s, n) => (n instanceof Leaf ? s + n.v : s)))
  console.log(t.fold<string[]>([], (xs, n) => [...xs, n instanceof Leaf ? `L${n.v}` : "B"]))
  const nodes: Node[] = [new Leaf(7), new Branch([])]
  console.log(nodes.map((n) => n.describe((s) => s.length)), nodes.map((n) => n.describe((s) => s.toUpperCase())))
  try {
    new Branch([new Strict([])]).fold(0, (s) => s + 1)
  } catch (e) {
    console.log("caught", (e as Error).message)
  }
}
