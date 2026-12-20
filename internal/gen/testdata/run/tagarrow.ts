// A tagged template with type arguments that starts an arrow's body on
// a line of its own, which tree-sitter reads as a call of the arrow.
class Db {
  $queryRaw<T>(strings: readonly string[], ...values: unknown[]): T {
    return [{ n: strings.length * 10 + values.length }] as unknown as T
  }
  $transaction<T>(fn: (t: Db) => T): T {
    return fn(this)
  }
}

interface Row {
  n: number
}

export function main(): void {
  const db = new Db()
  const now = 3
  const a = db.$transaction(
    (transaction) =>
      transaction.$queryRaw<Row[]>`
      WITH claimed AS (
        SELECT "id" WHERE "nextAttemptAt" <= ${now}
          AND ("lockedUntil" IS NULL OR "lockedUntil" <= ${now})
      )
      SELECT * FROM claimed`,
  )
  console.log(a[0].n)
}
