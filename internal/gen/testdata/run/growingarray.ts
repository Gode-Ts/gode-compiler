// const acc = [] that a loop fills with acc.push(x): an array of x's
// type, as TypeScript reads an array that grows.
import { errAsync, ok, okAsync, err, type Result, type ResultAsync } from "neverthrow"

interface Row {
  readonly id: string
  readonly name: string
}

interface Category {
  readonly categoryId: string
  readonly label: string
}

function fromRow(row: Row): Result<Category, Error> {
  if (row.name === "") return err(new Error(`fila ${row.id} sin nombre`))
  return ok({ categoryId: row.id, label: row.name.toUpperCase() })
}

function list(rows: readonly Row[]): ResultAsync<Category[], Error> {
  return okAsync(rows).andThen((loaded) => {
    const acc = []
    for (const row of loaded) {
      const parsed = fromRow(row)
      if (parsed.isErr()) return errAsync(parsed.error)
      acc.push(parsed.value)
    }
    return okAsync(acc)
  })
}

function labels(rows: readonly Row[]): string[] {
  const out = []
  for (const r of rows) {
    out.push(`${r.id}=${r.name}`)
  }
  return out
}

export async function main(): Promise<void> {
  const rows = [
    { id: "a", name: "uno" },
    { id: "b", name: "dos" },
  ]
  const r = await list(rows)
  console.log(r.isOk() ? r.value.map((c) => c.label).join(",") : r.error.message)
  const bad = await list([...rows, { id: "c", name: "" }])
  console.log(bad.isOk() ? "ok" : bad.error.message)
  console.log(labels(rows).join(";"), labels([]).length)
}
