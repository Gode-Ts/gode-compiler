interface Ride {
  id: string
}
interface Tracking {
  ride: Ride
  meters: number
}
interface Driver {
  name: string
}
interface LiveMap {
  activeRide: Ride | null
  tracking: Tracking | null
  drivers: Driver[]
}

async function findRide(user: string): Promise<Ride | null> {
  return user === "busy" ? { id: "r1" } : null
}

async function findTracking(user: string): Promise<Tracking | null> {
  return user === "busy" ? { ride: { id: "r1" }, meters: 120 } : null
}

async function drivers(): Promise<Driver[]> {
  return [{ name: "Ana" }, { name: "Luis" }]
}

async function liveMap(user: string): Promise<LiveMap> {
  return (async () => {
    const [activeRide, tracking] = await Promise.all([findRide(user), findTracking(user)])
    const resolved = activeRide ?? tracking?.ride ?? null
    if (resolved) {
      return { activeRide: resolved, tracking, drivers: [] }
    }
    const list = await drivers()
    return { activeRide: null, tracking: null, drivers: list }
  })()
}

export async function main(): Promise<void> {
  for (const u of ["busy", "free"]) {
    const m = await liveMap(u)
    console.log(m.activeRide?.id ?? "-", m.tracking?.meters ?? 0, m.drivers.map((d) => d.name).join(","))
  }
}
