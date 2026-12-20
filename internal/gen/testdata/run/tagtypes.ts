// Type arguments of tagged templates written over several lines, and in
// an arrow's body.
interface Row {
  n: number
}

class Db {
  q<T>(strings: readonly string[], ...values: unknown[]): T {
    return [{ n: strings.length * 10 + values.length }] as unknown as T
  }
}

function run(db: Db, fn: (t: Db) => Row[]): Row[] {
  return fn(db)
}

export function main(): void {
  const db = new Db()
  const a = run(db, (t) =>
    t.q<Row[]>`
      SELECT ${1}
    `,
  )
  const b = db.q<
    readonly { readonly n: number }[]
  >`
    SELECT ${1}, ${2}
  `
  console.log(a[0].n, b[0].n)
}
