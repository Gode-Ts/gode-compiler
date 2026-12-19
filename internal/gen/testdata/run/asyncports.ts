// A class with async methods implements a port of methods returning
// promises, and is read as one from unknown; a method returning
// Promise<void> | void takes a function returning nothing; a method of an
// instance read as an optional function; "k" in a union of an object type
// and an array; a ResultAsync returned from an async function.
import { errAsync, okAsync, type ResultAsync } from "neverthrow"

interface Row {
  id: string
}

interface RowStore {
  save(id: string): Promise<Row>
  all(): Promise<readonly Row[]>
}

class MemoryStore implements RowStore {
  private readonly rows: Row[] = []

  async save(id: string): Promise<Row> {
    if (id === "") {
      throw new Error("empty id")
    }
    const row = { id }
    this.rows.push(row)
    return row
  }

  async all(): Promise<readonly Row[]> {
    return this.rows
  }
}

interface Publisher {
  publish(entry: string): Promise<void> | void
}

const published: string[] = []
const syncPublisher: Publisher = { publish: (entry: string) => { published.push("sync " + entry) } }
const asyncPublisher: Publisher = {
  publish: async (entry: string) => {
    if (entry === "bad") {
      throw new Error("refused")
    }
    published.push("async " + entry)
  },
}

function send(p: Publisher, entry: string): Promise<void> {
  const publish = async (): Promise<void> => {
    await p.publish(entry)
  }
  return publish().catch((error: unknown) => {
    published.push("failed " + (error instanceof Error ? error.message : "?"))
  })
}

class Command {
  constructor(readonly name: string) {}
  toPrimitives(): { name: string } {
    return { name: this.name }
  }
}

function primitives(input: unknown): string {
  if (typeof input !== "object" || input === null) {
    return "none"
  }
  const command = input as { toPrimitives?: () => unknown }
  if (command.toPrimitives) {
    return JSON.stringify(command.toPrimitives())
  }
  return JSON.stringify(input)
}

type Listing = { isErr(): boolean; rows: Row[] } | Row[]

function count(listing: Listing): number {
  if ("isErr" in listing) {
    return listing.isErr() ? -1 : listing.rows.length
  }
  return listing.length
}

async function find(store: RowStore, id: string) {
  const rows = await store.all()
  const row = rows.find((r) => r.id === id)
  if (!row) {
    return errAsync<Row, Error>(new Error("no " + id))
  }
  return okAsync<Row, Error>(row)
}

export async function main(): Promise<void> {
  const dependency: unknown = new MemoryStore()
  const store = dependency as RowStore
  console.log((await store.save("a")).id, (await store.save("b")).id)
  try {
    await store.save("")
  } catch (error) {
    console.log("save:", error instanceof Error ? error.message : "?")
  }
  console.log((await store.all()).map((r) => r.id).join(","))
  await send(syncPublisher, "one")
  await send(asyncPublisher, "two")
  await send(asyncPublisher, "bad")
  console.log(published.join(" | "))
  console.log(primitives(new Command("go")), primitives({ name: "plain" }), primitives(3))
  console.log(count([{ id: "x" }]), count({ isErr: () => false, rows: [{ id: "y" }, { id: "z" }] }), count({ isErr: () => true, rows: [] }))
  const found = await find(store, "b")
  console.log(found.isOk() ? found.value.id : found.error.message)
  const missing = await find(store, "q")
  console.log(missing.isOk() ? missing.value.id : missing.error.message)
}
