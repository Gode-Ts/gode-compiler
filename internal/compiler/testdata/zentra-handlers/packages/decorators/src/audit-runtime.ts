// The audit defaults a program configures for ZentraHandlerRuntime.
import type { AuditContext, AuditEventPublisher } from "./runtime-types"

export interface ZentraAuditRuntimeDefaults {
  readonly auditPublisher?: AuditEventPublisher | undefined
  readonly resolveAuditContext?: ((input: unknown, handlerId: string) => AuditContext | undefined) | undefined
}

let defaults: ZentraAuditRuntimeDefaults = {}

export function configureZentraAuditRuntimeDefaults(input: ZentraAuditRuntimeDefaults): void {
  defaults = input
}

export function getZentraAuditRuntimeDefaults(): ZentraAuditRuntimeDefaults {
  return defaults
}
