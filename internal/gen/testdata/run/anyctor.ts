// biome-ignore lint/suspicious/noExplicitAny: generated clients differ.
type PrismaClientConstructor = new (...args: any[]) => any

interface PersistenceOptions {
  readonly databaseUrlEnvVar: string
  readonly PrismaClient: PrismaClientConstructor
}

class AlertClient {
  readonly url: string
  constructor(options?: { datasourceUrl?: string; log?: string[] }) {
    this.url = options?.datasourceUrl ?? ""
  }
  async count(): Promise<number> {
    return this.url.length
  }
}

const registry = new Map<string, PersistenceOptions>()

function register(id: string, options: PersistenceOptions): void {
  registry.set(id, options)
}

function clientFor<TClient = Record<string, unknown>>(id: string, url: string): TClient | Error {
  const config = registry.get(id)
  if (!config) {
    return new Error(`Module "${id}" has no persistence config registered.`)
  }
  const client = new config.PrismaClient({
    datasourceUrl: url,
    log: ["error", "warn"],
  } as Record<string, unknown>)
  return client as unknown as TClient
}

export async function main(): Promise<void> {
  register("alert", { databaseUrlEnvVar: "ALERT_DB", PrismaClient: AlertClient })
  const c = clientFor<AlertClient>("alert", "postgres://x")
  if (c instanceof Error) {
    console.log("error", c.message)
    return
  }
  console.log(c.url, await c.count())
  const missing = clientFor<AlertClient>("nope", "")
  console.log(missing instanceof Error ? missing.message : "?")
}
