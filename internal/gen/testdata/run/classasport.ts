class Client {
  private readonly rows: string[] = ["a", "b"];

  async $queryRaw<T>(sql: string): Promise<T> {
    return [sql, ...this.rows] as unknown as T;
  }

  async count(): Promise<number> {
    return this.rows.length;
  }
}

interface OutboxClient {
  $queryRaw<TValue>(query: string): Promise<TValue>;
  count(): Promise<number>;
}

function getClient(): unknown {
  return new Client();
}

function resolve(): OutboxClient {
  return getClient() as OutboxClient;
}

function resolveDirect(client: Client): OutboxClient {
  return client as unknown as OutboxClient;
}

export async function main(): Promise<void> {
  const c = resolve();
  const rows = await c.$queryRaw<string[]>("select 1");
  console.log(rows.join(","), await c.count());
  const d = resolveDirect(new Client());
  console.log((await d.$queryRaw<string[]>("x")).length);
}
