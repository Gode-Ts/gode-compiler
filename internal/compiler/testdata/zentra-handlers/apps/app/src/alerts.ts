// The alert slice: a command, a query, a repository and their handlers.
import { ZentraCommandHandlerBase, ZentraQueryHandlerBase } from "@zentra-os/cqrs"
import { Audited, createProviderToken, ZentraCommandHandler, ZentraQueryHandler, ZentraRepository } from "@zentra-os/decorators"
import { OptionalText, RequiredText, ValidatedCommand, ValidatedQuery, ZentraCommand, ZentraQuery, ZodSchema } from "@zentra-os/decorators/validation"
import { ResultAsync, type ResultAsync as ResultAsyncType, z } from "@zentra-os/result"

export interface CreateAlertInput {
  tenantId: string
  title: string
  severity: string
  active: boolean
}

export interface AlertRecord {
  id: string
  tenantId: string
  title: string
  severity: string
  active: boolean
}

export interface AlertRepositoryPort {
  create(input: CreateAlertInput): Promise<AlertRecord>
  list(query: ListAlertQuery): Promise<readonly AlertRecord[]>
}

export const alertRepositoryToken = createProviderToken<AlertRepositoryPort>("alerts.repository")

@ZentraCommand("alerts.create")
export class CreateAlertCommand extends ValidatedCommand<CreateAlertInput> {
  @RequiredText tenantId!: string
  @RequiredText title!: string
  @RequiredText severity!: string
  @ZodSchema(z.boolean()) active!: boolean
}

@ZentraQuery("alerts.list")
export class ListAlertQuery extends ValidatedQuery {
  @OptionalText tenantId?: string
}

function toError(cause: unknown): Error {
  return cause instanceof Error ? cause : new Error(String(cause))
}

const rows: AlertRecord[] = []

@ZentraRepository(alertRepositoryToken)
export class AlertRepositoryAdapter implements AlertRepositoryPort {
  async create(input: CreateAlertInput): Promise<AlertRecord> {
    if (input.title === "boom") {
      throw new Error("db down")
    }
    const row = { id: `a${rows.length + 1}`, ...input }
    rows.push(row)
    return row
  }

  async list(query: ListAlertQuery): Promise<readonly AlertRecord[]> {
    const tenantId = query.toPrimitives().tenantId
    return rows.filter((r) => tenantId === undefined || r.tenantId === tenantId)
  }
}

@ZentraCommandHandler({
  handles: CreateAlertCommand,
  id: "alerts.create-alert",
  inject: { repository: alertRepositoryToken },
  trigger: "manual",
})
@Audited("alerts.create-alert", { command: { exclude: ["severity"] } })
export class CreateAlertCommandHandler extends ZentraCommandHandlerBase<CreateAlertCommand, AlertRecord> {
  constructor(private readonly repository: AlertRepositoryPort) {
    super()
  }

  protected handle(command: CreateAlertCommand): ResultAsyncType<AlertRecord, Error> {
    return ResultAsync.fromPromise(this.repository.create(command.toPrimitives()), toError)
  }
}

@ZentraQueryHandler({
  handles: ListAlertQuery,
  id: "alerts.list-alert",
  inject: [alertRepositoryToken],
})
export class ListAlertQueryHandler extends ZentraQueryHandlerBase<ListAlertQuery, readonly AlertRecord[]> {
  constructor(private readonly repository: AlertRepositoryPort) {
    super()
  }

  protected handle(query: ListAlertQuery): ResultAsyncType<readonly AlertRecord[], Error> {
    return ResultAsync.fromPromise(this.repository.list(query), toError)
  }
}

export const alertProviders = [AlertRepositoryAdapter, CreateAlertCommandHandler, ListAlertQueryHandler] as const
