// What ZentraHandlerRuntime.run takes, and the audit entries it writes.
import type { ZentraCqrsHandler } from "@zentra-os/cqrs"
import type { ZentraLogContext, ZentraLogger } from "@zentra-os/logs"
import type { Result, ResultAsync } from "@zentra-os/result"
import type { ZentraCommandHandlerClass, ZentraQueryHandlerClass } from "./interfaces"
import type { ZentraProviderRegistration } from "./types"

export interface AuditContext {
  readonly actorUserId: string | null
  readonly tenantId: string
  readonly source: string
  readonly eventTypeOverride?: string
}

export interface AuditEventEntry {
  readonly eventId: string
  readonly eventType: string
  readonly occurredAt: string
  readonly actorUserId: string | null
  readonly tenantId: string
  readonly source: string
  readonly handlerId: string
  readonly command: Record<string, unknown>
  readonly output: unknown
  readonly auditData?: unknown
  readonly success: boolean
  readonly durationMs?: number
  readonly errorMessage?: string
}

export interface AuditEventPublisher {
  publish(entry: AuditEventEntry): Promise<void> | void
}

export interface RunZentraHandlerOptions {
  readonly logger?: ZentraLogger
  readonly logContext?: ZentraLogContext
  readonly handler?: ZentraCqrsHandler<unknown, unknown>
  readonly providers?: readonly ZentraProviderRegistration[]
  readonly auditContext?: AuditContext
  readonly auditPublisher?: AuditEventPublisher
}

export interface ZentraExecutableHandlerRegistry<THandler extends ZentraCommandHandlerClass | ZentraQueryHandlerClass> {
  list(): readonly THandler[]
  get(id: string): THandler | undefined
  execute<TResult = unknown>(id: string, input: unknown, options?: RunZentraHandlerOptions): ResultAsync<TResult, Error>
}

export interface ZentraHandlerRegistryEntry<THandler extends ZentraCommandHandlerClass | ZentraQueryHandlerClass> {
  readonly handlerClass: THandler
  readonly resolveHandler: () => Result<ZentraCqrsHandler<unknown, unknown>, Error>
}

export interface ZentraCommandRuntimeApi {
  execute<TResult = unknown>(id: string, input: unknown, options?: RunZentraHandlerOptions): ResultAsync<TResult, Error>
  get(id: string): ZentraCommandHandlerClass | undefined
  list(): readonly ZentraCommandHandlerClass[]
}

export interface ZentraQueryRuntimeApi {
  execute<TResult = unknown>(id: string, input: unknown, options?: RunZentraHandlerOptions): ResultAsync<TResult, Error>
  get(id: string): ZentraQueryHandlerClass | undefined
  list(): readonly ZentraQueryHandlerClass[]
}

export interface ZentraPageRuntimeEntry {
  readonly id: string
  readonly moduleId: string
}

export interface ZentraComponentRuntimeEntry {
  readonly id: string
  readonly moduleId: string
}

export interface ZentraApiRuntimeEntry {
  readonly id: string
  readonly moduleId: string
}

export interface ZentraComponentRuntimeApi {
  render(id: string, props?: Record<string, unknown>): Promise<unknown>
  get(id: string): ZentraComponentRuntimeEntry | undefined
  list(): readonly ZentraComponentRuntimeEntry[]
  listForSlot(pageId: string, slot: string): readonly ZentraComponentRuntimeEntry[]
}

export interface ZentraRuntimeRouteResolver {
  href(routeId: string): string | undefined
}

export interface ZentraRuntimeRenderContext {
  readonly command: ZentraCommandRuntimeApi
  readonly component: ZentraComponentRuntimeApi
  readonly query: ZentraQueryRuntimeApi
  readonly routes: ZentraRuntimeRouteResolver
}

export interface ZentraRuntimeOptions {
  readonly providers?: readonly ZentraProviderRegistration[]
  readonly routes?: ZentraRuntimeRouteResolver
}
