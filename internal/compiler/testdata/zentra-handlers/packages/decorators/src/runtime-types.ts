// What ZentraHandlerRuntime.run takes, and the audit entries it writes.
import type { ZentraCqrsHandler } from "@zentra-os/cqrs"
import type { ZentraLogContext, ZentraLogger } from "@zentra-os/logs"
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
