interface UpsertArgs {
  where: { rideId_eventType: { rideId: string; eventType: string } }
  create: { tenantId: string; rideId: string; eventType: string; payloadJson: string; attempts?: number }
  update: { payloadJson?: string }
}

interface OutboxRow {
  rideId: string
  eventType: string
  payloadJson: string
}

class OutboxDelegate {
  private rows: OutboxRow[] = []
  async upsert(args: UpsertArgs): Promise<OutboxRow> {
    const key = args.where.rideId_eventType
    const found = this.rows.find((r) => r.rideId === key.rideId && r.eventType === key.eventType)
    if (found) {
      return found
    }
    const row = { rideId: args.create.rideId, eventType: args.create.eventType, payloadJson: args.create.payloadJson }
    this.rows.push(row)
    return row
  }
  count(): number {
    return this.rows.length
  }
}

class Client {
  readonly rideNotificationOutbox = new OutboxDelegate()
  readonly name = "tx"
}

interface OutboxTransactionClient {
  rideNotificationOutbox: {
    upsert(args: {
      where: { rideId_eventType: { rideId: string; eventType: string } }
      create: { tenantId: string; rideId: string; eventType: string; payloadJson: string }
      update: Record<string, never>
    }): Promise<unknown>
  }
}

async function writeIntent(tx: OutboxTransactionClient, rideId: string, eventType: string): Promise<void> {
  const out = await tx.rideNotificationOutbox.upsert({
    where: { rideId_eventType: { rideId, eventType } },
    create: { tenantId: "t1", rideId, eventType, payloadJson: JSON.stringify({ rideId }) },
    update: {},
  })
  console.log("upserted", JSON.stringify(out))
}

class LoggingDelegate extends OutboxDelegate {
  override async upsert(args: UpsertArgs): Promise<OutboxRow> {
    console.log("logging", args.create.rideId, args.create.attempts ?? "no attempts", JSON.stringify(args.update))
    return super.upsert(args)
  }
}

class LoggingClient {
  readonly rideNotificationOutbox: OutboxDelegate = new LoggingDelegate()
}

interface Clock {
  now(): Promise<number>
  label?: string
}

class FixedClock {
  readonly label = "fixed"
  now(): number {
    return 42
  }
}

interface Reader {
  rows(query: { limit?: number; tags: string[] }): Promise<{ id: string; score?: number }[]>
}

class TableReader {
  async rows(query: { limit: number | undefined; tags: string[] }): Promise<{ id: string; score: number }[]> {
    return query.tags.slice(0, query.limit ?? 9).map((t, i) => ({ id: t, score: i * 10 }))
  }
}

async function read(clock: Clock, reader: Reader): Promise<string> {
  const rows = await reader.rows({ limit: 2, tags: ["a", "b", "c"] })
  return (await clock.now()) + " " + (clock.label ?? "-") + " " + JSON.stringify(rows)
}

export async function main(): Promise<void> {
  const client = new Client()
  await writeIntent(client, "r1", "conductor_asignado")
  await writeIntent(client, "r1", "conductor_asignado")
  await writeIntent(client, "r2", "viaje_iniciado")
  console.log(client.rideNotificationOutbox.count())
  const logging = new LoggingClient()
  await writeIntent(logging, "r9", "x")
  console.log(await read(new FixedClock(), new TableReader()))
}
