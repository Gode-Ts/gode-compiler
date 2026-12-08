// Matrices with #private fields and getters, generators, switch (true),
// do...while, labeled loops, in, toLocaleString, Intl.NumberFormat.

class Matrix {
  #rows: number[][]
  static identity(n: number): Matrix {
    return new Matrix(Array.from({ length: n }, (_, i) => Array.from({ length: n }, (_, j) => (i === j ? 1 : 0))))
  }
  constructor(rows: number[][]) {
    this.#rows = rows
  }
  get size(): number {
    return this.#rows.length
  }
  at(i: number, j: number): number {
    return this.#rows[i]?.[j] ?? 0
  }
  mul(o: Matrix): Matrix {
    const n = this.size
    const out: number[][] = []
    for (let i = 0; i < n; i++) {
      const row: number[] = []
      for (let j = 0; j < n; j++) {
        let s = 0
        for (let k = 0; k < n; k++) s += this.at(i, k) * o.at(k, j)
        row.push(s)
      }
      out.push(row)
    }
    return new Matrix(out)
  }
  toString(): string {
    return this.#rows.map((r) => r.map((v) => String(v).padStart(4)).join("")).join("\n")
  }
}

function* fib(): Generator<number> {
  let [a, b] = [0, 1]
  while (true) {
    yield a
    ;[a, b] = [b, a + b]
  }
}

function take<T>(it: Iterable<T>, n: number): T[] {
  const out: T[] = []
  for (const x of it) {
    if (out.length >= n) break
    out.push(x)
  }
  return out
}

function classify(n: number): string {
  switch (true) {
    case n < 0:
      return "negative"
    case n === 0:
      return "zero"
    case n % 2 === 0:
      return "even"
    default:
      return "odd"
  }
}

export function main(): void {
  const m = new Matrix([
    [1, 2],
    [3, 4],
  ])
  console.log(m.mul(Matrix.identity(2)).toString())
  console.log(`${m.mul(m)}`, m.size)
  console.log(take(fib(), 10))
  console.log([-2, 0, 3, 8].map(classify))
  let i = 0
  do {
    i += 3
  } while (i < 10)
  outer: for (const a of [1, 2, 3]) {
    for (const b of [1, 2, 3]) {
      if (a * b === 4) {
        console.log("found", a, b)
        break outer
      }
    }
  }
  const obj: Record<string, number> = { a: 1 }
  console.log(i, "a" in obj, "b" in obj, typeof obj, typeof i, (1234567.891).toLocaleString(), (0.5).toFixed(0), (1.005).toFixed(2))
  const fmt = new Intl.NumberFormat("en-US", { style: "currency", currency: "USD" })
  console.log(fmt.format(1234.5))
}
