interface CursorModel {
  id: string;
  aggregateVersion: number;
}

class CursorDelegate {
  async findUnique(args: { where: { id: string }; select?: { aggregateVersion?: boolean } }): Promise<CursorModel | null> {
    return args.where.id === "c1" ? { id: "c1", aggregateVersion: 7 } : null;
  }
}

class Client {
  readonly cursor = new CursorDelegate();

  async $transaction<R>(fn: (tx: Client) => Promise<R>): Promise<R> {
    return fn(this);
  }
}

interface ProjectionTransaction {
  readonly cursor: {
    findUnique(input: { select: Record<string, boolean>; where: Record<string, unknown> }): Promise<{ aggregateVersion: number } | null>;
  };
}

async function currentVersion(transaction: unknown, id: string): Promise<number | null> {
  const client = transaction as ProjectionTransaction;
  const cursor = await client.cursor.findUnique({ select: { aggregateVersion: true }, where: { id } });
  return cursor?.aggregateVersion ?? null;
}

export async function main(): Promise<void> {
  const client = new Client();
  const versions = await client.$transaction(async (tx) => [await currentVersion(tx, "c1"), await currentVersion(tx, "c2")]);
  console.log(JSON.stringify(versions));
}
