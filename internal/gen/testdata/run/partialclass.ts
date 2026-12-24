// Partial<Pick<C, "m">> of a class C: an instance of C, of which a check
// reads a method before the value is used as a C.
class Client {
  constructor(private readonly name: string) {}
  async queryRaw(sql: string): Promise<string> {
    return `${this.name}: ${sql}`
  }
}

interface Context {
  readonly native: unknown
}

async function run(ctx: Context): Promise<string> {
  const native = ctx.native as Partial<Pick<Client, "queryRaw">> | null
  if (typeof native?.queryRaw !== "function") {
    return "sin transacción"
  }
  const client = native as Client
  return client.queryRaw("select 1")
}

export async function main(): Promise<void> {
  console.log(await run({ native: new Client("tx") }), await run({ native: null }))
}
