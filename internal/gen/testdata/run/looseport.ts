interface OutboxCreateInput {
  eventId: string;
  attempts?: number;
  createdAt: Date;
}

interface OutboxModel {
  id: string;
  eventId: string;
  attempts: number;
  createdAt: Date;
}

class OutboxDelegate {
  private readonly rows: OutboxModel[] = [];

  async create(args: { data: OutboxCreateInput }): Promise<OutboxModel> {
    const row: OutboxModel = {
      id: `row-${this.rows.length + 1}`,
      eventId: args.data.eventId,
      attempts: args.data.attempts ?? 0,
      createdAt: args.data.createdAt,
    };
    this.rows.push(row);
    return row;
  }

  async count(args?: { where?: { eventId?: string } }): Promise<number> {
    const id = args?.where?.eventId;
    return this.rows.filter((r) => id === undefined || r.eventId === id).length;
  }
}

class Client {
  readonly outbox = new OutboxDelegate();

  async $queryRaw<T>(query: string, ...values: unknown[]): Promise<T> {
    return [{ query, values: values.length }] as unknown as T;
  }

  async $transaction<R>(fn: (tx: Client) => Promise<R>, options?: { timeout?: number }): Promise<R> {
    console.log("tx timeout", options?.timeout ?? "none");
    return fn(this);
  }
}

interface OutboxRow {
  readonly id: string;
  readonly eventId: string;
  readonly createdAt: Date;
}

interface OutboxTransaction {
  outbox: {
    create(input: { data: Record<string, unknown> }): Promise<OutboxRow>;
    count(input: { where: Record<string, unknown> }): Promise<number>;
  };
}

interface OutboxClient extends OutboxTransaction {
  $queryRaw<TValue>(query: string): Promise<TValue>;
  $transaction<TValue>(work: (transaction: OutboxTransaction) => Promise<TValue>): Promise<TValue>;
}

function resolve(client: Client): OutboxClient {
  return client as unknown as OutboxClient;
}

export async function main(): Promise<void> {
  const client = resolve(new Client());
  const created = await client.$transaction(async (tx) => {
    const row = await tx.outbox.create({ data: { eventId: "e1", createdAt: new Date("2026-01-02T03:04:05.000Z") } });
    await tx.outbox.create({ data: { eventId: "e2", attempts: 3, createdAt: new Date(0) } });
    return row;
  });
  console.log(created.id, created.eventId, created.createdAt.toISOString());
  console.log(await client.outbox.count({ where: { eventId: "e2" } }));
  const rows = await client.$queryRaw<{ query: string; values: number }[]>("select 1");
  console.log(JSON.stringify(rows));
}
