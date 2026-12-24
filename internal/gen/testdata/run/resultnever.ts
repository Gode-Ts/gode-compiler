// A Result<never, E> of a helper that only fails, returned where a
// Result<T, Error> is: its error, of an Error class, as the other's.
import { err, ok, type Result } from "neverthrow"

class AppError extends Error {
  constructor(message: string) {
    super(message)
    this.name = "AppError"
  }
}

interface Saved {
  readonly id: string
  readonly version: number
}

function invalidInput(message: string): Result<never, AppError> {
  return err(new AppError(message))
}

function success(id: string, version: number): Result<Saved, never> {
  return ok({ id, version })
}

function save(name: string): Result<Saved, Error> {
  if (name === "") return invalidInput("Completá el nombre.")
  return success(`id-${name}`, 1)
}

async function saveLater(name: string): Promise<Result<Saved, Error>> {
  if (name.length > 5) return invalidInput("Nombre largo.")
  const r = save(name)
  return r.isErr() ? err(r.error) : success(r.value.id, r.value.version + 1)
}

export async function main(): Promise<void> {
  for (const n of ["", "ana", "bartolomeo"]) {
    const r = await saveLater(n)
    console.log(r.isOk() ? `${r.value.id}@${r.value.version}` : `${r.error.name}: ${r.error.message}`)
  }
}
