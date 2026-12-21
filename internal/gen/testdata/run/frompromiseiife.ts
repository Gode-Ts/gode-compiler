import { ResultAsync } from "neverthrow"

interface Ride {
  id: string
}
interface LiveMap {
  activeRide: Ride | null
  drivers: string[]
}

async function findRide(user: string): Promise<Ride | null> {
  if (user === "down") {
    throw new Error("db down")
  }
  return user === "busy" ? { id: "r1" } : null
}

async function drivers(): Promise<string[]> {
  return ["Ana", "Luis"]
}

function mapError(error: unknown): Error {
  return error instanceof Error ? error : new Error(String(error))
}

class LiveMapHandler {
  handle(user: string): ResultAsync<LiveMap, Error> {
    return ResultAsync.fromPromise(
      (async () => {
        const ride = await findRide(user)
        if (ride) {
          return { activeRide: ride, drivers: [] }
        }
        const list = await drivers()
        return { activeRide: null, drivers: list }
      })(),
      mapError,
    )
  }
}

export async function main(): Promise<void> {
  const h = new LiveMapHandler()
  for (const u of ["busy", "free", "down"]) {
    const r = await h.handle(u)
    console.log(r.match((m) => `${m.activeRide?.id ?? "-"} ${m.drivers.join(",")}`, (e) => `error: ${e.message}`))
  }
}
