interface DisconnectableDatabaseClient {
  $disconnect(): Promise<void>
}

class FakeClient {
  constructor(readonly name: string, readonly fail: boolean) {}
  async $disconnect(): Promise<void> {
    if (this.fail) {
      throw new Error("cannot disconnect " + this.name)
    }
    console.log("disconnected", this.name)
  }
}

function isDisconnectableDatabaseClient(value: unknown): value is DisconnectableDatabaseClient {
  return typeof value === "object" && value !== null && "$disconnect" in value && typeof value.$disconnect === "function"
}

async function disconnectAll(registered: Record<string, unknown>): Promise<number> {
  const registeredClients = Object.values(registered)
  const clients = [...new Set(registeredClients.filter(isDisconnectableDatabaseClient))]
  const disconnectResults = await Promise.allSettled(clients.map((client) => client.$disconnect()))
  const failures = disconnectResults.flatMap((result) => (result.status === "rejected" ? [result.reason] : []))
  if (failures.length > 0) {
    throw new AggregateError(failures, `Failed to disconnect ${failures.length} registered database client(s)`)
  }
  return clients.length
}

export async function main(): Promise<void> {
  extra()
  const shared = new FakeClient("shared", false)
  console.log(await disconnectAll({ a: shared, b: shared, c: "not a client", d: new FakeClient("audit", false) }))
  try {
    await disconnectAll({ a: new FakeClient("x", true) })
  } catch (e) {
    console.log(e instanceof Error ? e.name + ": " + e.message : "?")
  }
}

function isNamed(value: unknown): value is { name: string } {
  return typeof value === "object" && value !== null && "name" in value && typeof value.name === "string"
}

export function extra(): void {
  const raw: unknown[] = JSON.parse('[[1], {"name": "n1"}, "x", {"name": 2}, {"name": "n2"}]')
  const named = raw.filter(isNamed)
  console.log(named.map((n) => n.name).join(","))
}
