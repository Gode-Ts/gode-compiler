// Generic functions: one calling another, tuples, empty arrays typed by
// another argument, records, nullable results, explicit type arguments,
// and instances for classes and object literals.

class Box {
  constructor(public v: number) {}
}

function last<T>(xs: T[]): T | undefined {
  return xs[xs.length - 1]
}

function lastOr<T>(xs: T[], fallback: T): T {
  return last(xs) ?? fallback
}

function swap<A, B>(p: [A, B]): [B, A] {
  return [p[1], p[0]]
}

function chunk<T>(xs: T[], size: number): T[][] {
  const out: T[][] = []
  for (let i = 0; i < xs.length; i += size) out.push(xs.slice(i, i + size))
  return out
}

function toRecord<T>(xs: T[], key: (x: T) => string): Record<string, T> {
  const r: Record<string, T> = {}
  for (const x of xs) r[key(x)] = x
  return r
}

function maxBy<T>(xs: T[], score: (x: T) => number): T | null {
  let best: T | null = null
  let bestScore = -Infinity
  for (const x of xs) {
    const s = score(x)
    if (s > bestScore) {
      best = x
      bestScore = s
    }
  }
  return best
}

function empty<T>(): T[] {
  return []
}

function zip<A, B>(as: A[], bs: B[]): [A, B][] {
  const out: [A, B][] = []
  for (let i = 0; i < Math.min(as.length, bs.length); i++) out.push([as[i], bs[i]])
  return out
}

export function main(): void {
  const boxes = [new Box(3), new Box(9), new Box(1)]
  console.log(last(boxes), lastOr([], 5), lastOr(["a"], "z"))
  console.log(swap(["k", 2]), chunk([1, 2, 3, 4, 5], 2), chunk(["a", "b", "c"], 5))
  console.log(toRecord(boxes, (b) => "b" + b.v))
  console.log(maxBy(boxes, (b) => b.v), maxBy<string>([], (s) => s.length))
  const e = empty<number>()
  e.push(4)
  console.log(e, zip([1, 2, 3], ["x", "y"]), JSON.stringify(zip(["p"], [true])))
  console.log(last([{ a: 1 }, { a: 2 }]))
}
