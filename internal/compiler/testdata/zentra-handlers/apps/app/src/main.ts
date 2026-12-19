// Zentra's handler runtime: handlers resolved with their providers, their
// input parsed as the class they handle, audited when @Audited.
import { type AuditEventEntry, type AuditEventPublisher, configureZentraAuditRuntimeDefaults, defineZentraPermissions, ZentraHandlerRuntime, ZentraQueryHandler } from "@zentra-os/decorators"
import { ValidatedQuery, ZentraQuery } from "@zentra-os/decorators/validation"
import { okAsync, type ResultAsync } from "@zentra-os/result"
import { alertProviders, alertRepositoryToken, CreateAlertCommandHandler, type AlertRepositoryPort, ListAlertQuery, ListAlertQueryHandler } from "./alerts"

const audited: string[] = []
const auditPublisher: AuditEventPublisher = {
  publish: (entry: AuditEventEntry): void => {
    audited.push(`${entry.eventType} ${entry.tenantId} ${entry.actorUserId} ${entry.source} ${entry.success} ${entry.errorMessage ?? "-"} ${JSON.stringify(entry.command)}`)
  },
}

const clockToken = "alerts.clock"

interface Clock {
  now(): string
}

@ZentraQueryHandler({
  handles: ListAlertQuery,
  id: "alerts.count-alert",
  inject: { repository: alertRepositoryToken, clock: clockToken },
})
export class CountAlertQueryHandler {
  constructor(
    private readonly repository: AlertRepositoryPort,
    private readonly clock: Clock,
  ) {}

  execute(query: ListAlertQuery): ResultAsync<string, Error> {
    return okAsync(query).andThen(() => okAsync(`at ${this.clock.now()}`))
  }
}

@ZentraQuery("ping")
export class PingQuery extends ValidatedQuery {}

@ZentraQueryHandler({
  handles: PingQuery,
  id: "ping",
  inject: { clock: clockToken, repository: alertRepositoryToken },
})
export class MisorderedHandler {
  constructor(
    private readonly repository: AlertRepositoryPort,
    private readonly clock: Clock,
  ) {}

  execute(query: PingQuery): ResultAsync<string, Error> {
    return okAsync("pong")
  }
}

const countProviders = [
  ...alertProviders,
  { provide: clockToken, useValue: { now: () => "noon" } },
] as const

const factoryProviders = [
  ...alertProviders,
  { provide: clockToken, useFactory: () => ({ now: () => "dusk" }) },
] as const

export const alertPermissions = defineZentraPermissions({
  moduleId: "alerts",
  moduleLabel: "Alertas",
  permissions: {
    view: { key: "alerts.view", description: "Ver alertas" },
    manage: { key: "alerts.manage", description: "Gestionar alertas" },
  },
})

export async function main(): Promise<void> {
  console.log(alertPermissions.keys.view, alertPermissions.keys.manage, JSON.stringify(alertPermissions.catalog))
  const a = await ZentraHandlerRuntime.run(CreateAlertCommandHandler, { tenantId: "t1", title: "Disk", severity: "high", active: true }, { providers: alertProviders, auditPublisher })
  console.log(a.isOk() ? a.value.id + " " + a.value.title : a.error.message)
  const b = await ZentraHandlerRuntime.run(CreateAlertCommandHandler, { tenantId: "t1", title: "", severity: "low", active: true }, { providers: alertProviders })
  console.log(b.isOk() ? b.value.id : b.error.name)
  const c = await ZentraHandlerRuntime.run(CreateAlertCommandHandler, { tenantId: "t2", title: "boom", severity: "low", active: true }, { providers: alertProviders, auditPublisher, auditContext: { actorUserId: "u1", tenantId: "t9", source: "test" } })
  console.log(c.isOk() ? c.value.id : c.error.message)
  configureZentraAuditRuntimeDefaults({ auditPublisher, resolveAuditContext: (input, handlerId) => ({ actorUserId: null, tenantId: "t0", source: handlerId }) })
  const d = await ZentraHandlerRuntime.run(CreateAlertCommandHandler, { tenantId: "t2", title: "Net", severity: "low", active: false }, { providers: alertProviders })
  console.log(d.isOk() ? d.value.id : d.error.message)
  console.log(audited.join("\n"))
  const all = await ZentraHandlerRuntime.run(ListAlertQueryHandler, {}, { providers: alertProviders })
  console.log(all.isOk() ? all.value.map((r) => r.id).join(",") : all.error.message)
  const query = ListAlertQuery.create({ tenantId: "t2" })
  if (query.isOk()) {
    const t2 = await ZentraHandlerRuntime.run(ListAlertQueryHandler, query.value, { providers: alertProviders })
    console.log(t2.isOk() ? t2.value.map((r) => r.title).join(",") : t2.error.message)
  }
  const n = await ZentraHandlerRuntime.run(CountAlertQueryHandler, {}, { providers: countProviders })
  console.log(n.isOk() ? n.value : n.error.message)
  const m = await ZentraHandlerRuntime.run(CountAlertQueryHandler, {}, { providers: factoryProviders })
  console.log(m.isOk() ? m.value : m.error.message)
  const missing = await ZentraHandlerRuntime.run(CountAlertQueryHandler, {}, { providers: alertProviders })
  console.log(missing.isOk() ? missing.value : missing.error.name + ": " + missing.error.message)
  const order = await ZentraHandlerRuntime.run(MisorderedHandler, {}, { providers: countProviders })
  console.log(order.isOk() ? order.value : order.error.name + ": " + order.error.message)
}
