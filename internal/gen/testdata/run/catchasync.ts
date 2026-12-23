import { ResultAsync } from "neverthrow"

interface Row {
  id: string
  eventId: string
}

class DuplicateError extends Error {
  constructor(readonly code: string) {
    super("duplicate")
  }
}

const rows = new Map<string, Row>()

async function create(eventId: string): Promise<Row> {
  if (rows.has(eventId)) {
    throw new DuplicateError("P2002")
  }
  const row = { id: "r" + (rows.size + 1), eventId }
  rows.set(eventId, row)
  return row
}

async function findUnique(eventId: string): Promise<Row | null> {
  return rows.get(eventId) ?? null
}

function toError(e: unknown): Error {
  return e instanceof Error ? e : new Error(String(e))
}

class Repo {
  createEvent(eventId: string): ResultAsync<string, Error> {
    return ResultAsync.fromPromise(
      create(eventId)
        .then((r) => r.id + ":" + r.eventId)
        .catch(async (cause) => {
          if (cause instanceof DuplicateError && cause.code === "P2002") {
            const existing = await findUnique(eventId)
            if (existing) {
              return existing.id + ":" + existing.eventId + " (existing)"
            }
          }
          return Promise.reject(toError(cause))
        }),
      toError,
    )
  }
}

export async function main(): Promise<void> {
  const repo = new Repo()
  for (const id of ["e1", "e2", "e1"]) {
    const r = await repo.createEvent(id)
    console.log(r.isOk() ? r.value : "err " + r.error.message)
  }
}
