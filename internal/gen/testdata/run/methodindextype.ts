interface RideWhere {
  status?: string
  tenantId?: string
}

class RideDelegate {
  constructor(private readonly rows: { status: string; tenantId: string }[]) {}

  count(args?: { where?: RideWhere }): number {
    const where = args?.where
    return this.rows.filter((r) => (where?.status === undefined || r.status === where.status) && (where?.tenantId === undefined || r.tenantId === where.tenantId)).length
  }
}

class Client {
  readonly ride: RideDelegate
  constructor(rows: { status: string; tenantId: string }[]) {
    this.ride = new RideDelegate(rows)
  }
}

type Where = NonNullable<Parameters<Client["ride"]["count"]>[0]>["where"]

function stats(client: Client, where: Where): string {
  const total = client.ride.count({ where })
  const done = client.ride.count({ where: { ...where, status: "done" } })
  return `${done}/${total}`
}

export async function main(): Promise<void> {
  const client = new Client([
    { status: "done", tenantId: "a" },
    { status: "open", tenantId: "a" },
    { status: "done", tenantId: "b" },
  ])
  console.log(stats(client, { tenantId: "a" }), stats(client, {}), stats(client, undefined))
}
