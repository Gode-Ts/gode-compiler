import { err, ok, type Result } from "neverthrow"

let made = 0

function manifestOf(id: string): Result<{ id: string; pages: number }, Error> {
  made++
  return id === "" ? err(new Error("module without id")) : ok({ id, pages: 2 })
}

const manifest = manifestOf("core")
if (manifest.isErr()) {
  throw manifest.error
}

export const zentraModule = manifest.value
const pages = manifest.value.pages * 10
const label = `${zentraModule.id}:${pages}`

const limit = 3
if (limit > 5) {
  throw new Error("limit too high")
}
const doubled = limit * 2

export async function main(): Promise<void> {
  console.log(zentraModule.id, zentraModule.pages, pages, label, doubled, made)
}
