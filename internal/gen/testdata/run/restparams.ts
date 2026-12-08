// Rest parameters: functions, methods, constructors, spread arguments.

function sum(...xs: number[]): number {
  return xs.reduce((a, b) => a + b, 0)
}

function tag(name: string, ...parts: string[]): string {
  parts.push("end")
  return `${name}(${parts.join(",")}) ${parts.length}`
}

class Bag {
  items: string[]
  constructor(...items: string[]) {
    this.items = items
  }
  add(...more: string[]): this {
    this.items.push(...more)
    return this
  }
}

const apply = (f: (a: number, b: number) => number, a: number, b: number): number => f(a, b)

function main1(): void {
  console.log(sum(), sum(1), sum(1, 2, 3))
  const xs = [4, 5, 6]
  console.log(sum(...xs), sum(1, ...xs, 2), sum(...xs, ...xs))
  const parts = ["a", "b"]
  console.log(tag("t"), tag("t", "x"), tag("t", ...parts))
  console.log(parts)
  const b = new Bag("x", "y").add("z").add(...parts)
  console.log(b.items, new Bag().items.length)
  console.log([1, 2, 3].map((n) => sum(n, n)), apply(sum, 2, 3))
}

const join = (sep: string, ...xs: string[]): string => xs.join(sep)
function first<T>(...xs: T[]): T | undefined {
  return xs[0]
}
function main2(): void {
  console.log(join("-", "a", "b"), join("+"))
  console.log(first(1, 2), first("x"), first(...["p", "q"]), first<number>())
}

export function main(): void {
  main1()
  main2()
}
