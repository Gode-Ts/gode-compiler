import { ResultAsync, ok, err, Result } from "neverthrow"

interface Entry {
  id: string
}

interface Publisher {
  publish(entry: Entry): Promise<void> | void
}

const recorded: string[] = []

function command(entry: Entry): Result<string, Error> {
  return entry.id === "" ? err(new Error("empty")) : ok(entry.id)
}

function record(id: string): ResultAsync<string, Error> {
  return ResultAsync.fromPromise(
    (async () => {
      if (id === "boom") {
        throw new Error("record failed")
      }
      recorded.push(id)
      return id
    })(),
    (e) => (e instanceof Error ? e : new Error(String(e))),
  )
}

function createPublisher(): Publisher {
  return {
    publish(entry: Entry): Promise<void> | void {
      const c = command(entry)
      if (c.isErr()) {
        return
      }
      return record(c.value).match(
        () => undefined,
        (error) => {
          throw error
        },
      )
    },
  }
}

export async function main(): Promise<void> {
  const p = createPublisher()
  await p.publish({ id: "a" })
  await p.publish({ id: "" })
  try {
    await p.publish({ id: "boom" })
  } catch (e) {
    console.log("caught", (e as Error).message)
  }
  console.log(recorded.join(","))
}
