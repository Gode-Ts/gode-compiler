// The keys Zentra records a class's metadata under, and its default
// logger.
import type { ZentraLogger } from "@zentra-os/logs"
import type { ZentraRuntimeRouteResolver } from "./runtime-types"

export const zentraCommandHandlerMetadataKey = Symbol.for("zentra.command-handler")
export const zentraQueryHandlerMetadataKey = Symbol.for("zentra.query-handler")
export const zentraPageMetadataKey = Symbol.for("zentra.page")
export const zentraApiMetadataKey = Symbol.for("zentra.api")
export const zentraComponentMetadataKey = Symbol.for("zentra.component")
export const zentraEventSubscriberMetadataKey = Symbol.for("zentra.event-subscriber")
export const zentraModuleMetadataKey = Symbol.for("zentra.module")
export const zentraAuditedMetadataKey = Symbol.for("zentra.audited")
export const zentraDiBindingMetadataKey = Symbol.for("zentra.di-binding")

export const defaultLogger: ZentraLogger = {
  error: (fields: Record<string, unknown>, message: string): void => {},
}

export const defaultRouteResolver: ZentraRuntimeRouteResolver = {
  href: (): string | undefined => undefined,
}
