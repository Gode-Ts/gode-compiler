import { ok, okAsync, err, Result, ResultAsync } from "neverthrow"

// row ? toRecord(row) : ok(null) in a function of no result type: a
// Result of a record or null, as TypeScript joins Result<T, E> and
// Ok<null, never>.
interface Row {
  readonly id: string
  readonly qty: number
}

interface Rec {
  readonly id: string
  readonly total: number
}

function toRecord(row: Row): Result<Rec, Error> {
  return row.qty < 0 ? err(new Error(`bad ${row.id}`)) : ok({ id: row.id, total: row.qty * 2 })
}

function find(rows: Row[], id: string) {
  const row = rows.find((r) => r.id === id)
  return row ? toRecord(row) : ok(null)
}

function findAsync(rows: Row[], id: string) {
  const row = rows.find((r) => r.id === id)
  return !row ? okAsync(null) : ResultAsync.fromSafePromise(Promise.resolve(row)).andThen((r) => toRecord(r))
}

export async function main(): Promise<void> {
  const rows = [{ id: "a", qty: 2 }, { id: "b", qty: -1 }]
  for (const id of ["a", "b", "c"]) {
    const r = find(rows, id)
    console.log(id, r.isOk() ? JSON.stringify(r.value) : r.error.message)
    const ra = await findAsync(rows, id)
    console.log(id, ra.isOk() ? (ra.value === null ? "none" : ra.value.total) : ra.error.message)
  }
}
