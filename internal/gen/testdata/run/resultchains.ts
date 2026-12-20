import { errAsync, okAsync, type ResultAsync } from "neverthrow"

// ResultAsync chains: a map callback that returns undefined where void
// is the sequence's type, and one that returns an object literal where
// the function's result names its type.
type Summary = { eventId: string; handled: number; subscriberIds: string[] }

function handleOne(id: string): ResultAsync<string, Error> {
  return id === "bad" ? errAsync(new Error("bad subscriber")) : okAsync(id.toUpperCase())
}

function handle(eventId: string, ids: string[]): ResultAsync<Summary, Error> {
  const seen: string[] = []
  let sequence = okAsync<void, Error>(undefined)
  for (const id of ids) {
    sequence = sequence.andThen(() => {
      if (id === "") {
        return errAsync(new Error("empty id"))
      }
      return handleOne(id).map((v) => {
        seen.push(v)
        return undefined
      })
    })
  }
  return sequence.map(() => ({
    eventId,
    handled: seen.length,
    subscriberIds: seen,
  }))
}

export async function main(): Promise<void> {
  const a = await handle("e1", ["x", "y"])
  console.log(a.isOk() ? JSON.stringify(a.value) : a.error.message)
  const b = await handle("e2", ["x", "bad", "z"])
  console.log(b.isOk() ? JSON.stringify(b.value) : b.error.message)
}
