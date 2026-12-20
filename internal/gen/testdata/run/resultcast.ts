// A Result of one ok type cast through unknown to a Result of another,
// and a value narrowed from unknown cast back to unknown.
import { err, ok, type Result } from "neverthrow"

interface Manifest {
  readonly id: string
}

function unique(ids: readonly string[]): Result<readonly string[], Error> {
  const seen = new Set<string>()
  for (const id of ids) {
    if (seen.has(id)) {
      return err(new Error(`Duplicate "${id}"`))
    }
    seen.add(id)
  }
  return ok(ids)
}

function manifest(id: string, ids: readonly string[]): Result<Manifest, Error> {
  const u = unique(ids)
  if (u.isErr()) return u as unknown as Result<Manifest, Error>
  return ok({ id })
}

function isResult(value: unknown): value is { isOk(): boolean; isErr(): boolean } {
  return typeof value === "object" && value !== null && "isOk" in value && "isErr" in value
}

function unwrap(value: unknown): Result<Manifest, Error> {
  if (!isResult(value)) {
    return err(new Error("Expected a Result"))
  }
  return value as unknown as Result<Manifest, Error>
}

export function main(): void {
  const a = manifest("m", ["x", "y"])
  console.log(a.isOk() ? a.value.id : a.error.message)
  const b = manifest("m", ["x", "x"])
  console.log(b.isOk() ? b.value.id : b.error.message)
  const c = unwrap(ok<Manifest, Error>({ id: "u" }))
  console.log(c.isOk() ? c.value.id : c.error.message)
  const d = unwrap(42)
  console.log(d.isOk() ? d.value.id : d.error.message)
}
