import { okAsync, errAsync, type ResultAsync } from "neverthrow"

interface PurgeInput {
  readonly tenantId: string
}

interface Page {
  readonly items: string[]
  readonly total: number
}

interface AuditPort {
  purge(input: PurgeInput): ResultAsync<void, Error>
  list(query: { tenantId: string; limit?: number }): Promise<Page>
  label(): string
}

class AuditRepository implements AuditPort {
  private readonly rows = new Map<string, string[]>([["t1", ["a", "b", "c"]], ["t2", ["x"]]])

  purge(input: { tenantId: string }): ResultAsync<void, Error> {
    if (!this.rows.has(input.tenantId)) {
      return errAsync(new Error("no tenant " + input.tenantId))
    }
    this.rows.delete(input.tenantId)
    return okAsync(undefined)
  }

  async list(query: { tenantId: string; limit: number | undefined }): Promise<{ items: string[]; total: number }> {
    const rows = this.rows.get(query.tenantId) ?? []
    return { items: rows.slice(0, query.limit ?? 10), total: rows.length }
  }

  label(): string {
    return "audit"
  }
}

class Service {
  constructor(private readonly port: AuditPort) {}

  async run(tenantId: string): Promise<string> {
    const page = await this.port.list({ tenantId, limit: 2 })
    const r = await this.port.purge({ tenantId })
    return this.port.label() + " " + JSON.stringify(page) + " " + (r.isOk() ? "purged" : r.error.message)
  }
}

export async function main(): Promise<void> {
  const service = new Service(new AuditRepository())
  console.log(await service.run("t1"))
  console.log(await service.run("t1"))
  console.log(await service.run("t2"))
}
