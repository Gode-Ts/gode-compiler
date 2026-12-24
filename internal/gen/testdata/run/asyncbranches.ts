// An async call in a branch of a ternary: returned from an async
// function, passed where a Promise is wanted, and returned by an arrow.
import { ResultAsync } from "neverthrow"

async function load(id: string): Promise<number> {
  return id.length
}

async function compare(id: string, expected: number): Promise<number> {
  return id.length === expected ? 1 : 0
}

async function insertOrCompare(id: string): Promise<number> {
  const created = await load(id)
  return created === 1 ? 1 : compare(id, 0)
}

function save(id: string, expected: number): ResultAsync<number, Error> {
  return ResultAsync.fromPromise(
    expected === 0 ? insertOrCompare(id) : compare(id, expected),
    (e) => new Error(String(e)),
  )
}

async function viaArrow(id: string): Promise<number> {
  const read = (key: string) => load(key)
  const n = await read(id)
  return n * 10
}

export async function main(): Promise<void> {
  console.log(await insertOrCompare("a"), await insertOrCompare("abc"))
  console.log((await save("abc", 0))._unsafeUnwrap(), (await save("abc", 3))._unsafeUnwrap())
  console.log(await viaArrow("xy"))
}
