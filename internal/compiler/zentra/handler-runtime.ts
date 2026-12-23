// gode's handler-runtime.ts of @zentra-os/decorators: ZentraHandlerRuntime
// runs a handler class of @ZentraCommandHandler or @ZentraQueryHandler on
// an input: it resolves the handler with the providers, parses the input
// as the class it handles, runs it in a ZentraLogService operation and
// audits it when @Audited. What Zentra reads of the classes as the
// program runs, gode wrote where they are: the metadata's parse, execute
// and isHandler, and each class's static __zentraRun, which the
// program's ZentraHandlerRuntime.run(Handler, ...) calls for the
// handler's result type.
import { ZentraLogService, type ZentraLogContext } from "@zentra-os/logs"
import { errAsync, ResultAsync } from "@zentra-os/result"
import { getZentraAuditRuntimeDefaults } from "./audit-runtime"
import type { ZentraGodeClass, ZentraGodeHandlerMetadata } from "./decorators"
import { resolveHandlerWithProviders } from "./di-resolution"
import { randomUUID } from "node:crypto"
import { Getenv } from "go:os"
import { ZentraHandlerMetadataError, ZentraHandlerNotFoundError } from "./errors"
import type { AuditedMetadata, AuditFieldSelection } from "./interfaces"
import type { ZentraProviderClass } from "./types"
import { defaultLogger, zentraAuditedMetadataKey, zentraCommandHandlerMetadataKey, zentraQueryHandlerMetadataKey } from "./metadata-keys"
import type { AuditContext, AuditEventEntry, AuditEventPublisher, RunZentraHandlerOptions } from "./runtime-types"

interface godeAuditRuntimeOptions {
  readonly auditContext: AuditContext
  readonly auditPublisher: AuditEventPublisher
}

export class ZentraHandlerRuntime {
  static readonly instance = new ZentraHandlerRuntime()

  static getMetadata(target: ZentraGodeClass): ZentraGodeHandlerMetadata | undefined {
    return ZentraHandlerRuntime.instance.getMetadata(target)
  }

  // run takes any class, typed as Zentra's own handler classes are: it
  // reads the metadata the decorators recorded on it.
  static run<TResult>(target: ZentraProviderClass, input: unknown, options: RunZentraHandlerOptions = {}): ResultAsync<TResult, Error> {
    return ZentraHandlerRuntime.instance.run<TResult>(target, input, options)
  }

  getMetadata(target: ZentraGodeClass): ZentraGodeHandlerMetadata | undefined {
    return target[zentraCommandHandlerMetadataKey] ?? target[zentraQueryHandlerMetadataKey]
  }

  run<TResult>(handlerClass: ZentraProviderClass, input: unknown, options: RunZentraHandlerOptions = {}): ResultAsync<TResult, Error> {
    const target: ZentraGodeClass = handlerClass
    const metadata = this.getMetadata(target)
    if (!metadata) {
      return errAsync(new ZentraHandlerMetadataError(target.name))
    }
    let handler: unknown = options.handler
    if (handler === undefined && options.providers) {
      const resolved = resolveHandlerWithProviders(target, metadata, options.providers)
      if (resolved.isErr()) {
        return errAsync(resolved.error)
      }
      handler = resolved.value
    }
    const parsed = metadata.parse(input)
    if (parsed.isErr()) {
      return errAsync(parsed.error)
    }
    const glue = metadata.gode
    if (handler === undefined && glue && glue.parameters.length === 0) {
      handler = glue.construct([])
    }
    if (handler === undefined || !metadata.isHandler(handler)) {
      return errAsync(new ZentraHandlerNotFoundError(metadata.id))
    }
    const handlerInput = parsed.value
    const logger = options.logger ?? defaultLogger
    const startTime = Date.now()
    const context: ZentraLogContext = {
      className: metadata.handles.name,
      cqrsKind: metadata.kind,
      handlerId: metadata.id,
      trigger: metadata.trigger,
      ...(metadata.logContext ?? {}),
      ...(options.logContext ?? {}),
    }
    const ran = handler
    const resultAsync = ZentraLogService.run({
      context,
      logger,
      operation: metadata.id,
      run: () => metadata.execute(ran, handlerInput),
    })
    const auditedMeta = target[zentraAuditedMetadataKey]
    const auditOptions = auditedMeta ? godeResolveAuditRuntimeOptions(handlerInput, options, metadata.id) : null
    if (!auditedMeta || !auditOptions) {
      return resultAsync.map((result) => result as TResult)
    }
    return resultAsync
      .map((result) => {
        godePublishAuditEvent(auditedMeta, handlerInput, result, auditOptions, metadata.id, Date.now() - startTime, null)
        return result as TResult
      })
      .orElse((error: Error) => {
        godePublishAuditEvent(auditedMeta, handlerInput, null, auditOptions, metadata.id, Date.now() - startTime, error.message)
        return errAsync<TResult, Error>(error)
      })
  }
}

// godeRecord reads a value as the record JSON writes of it; {} for another.
function godeRecord(value: unknown): Record<string, unknown> {
  if (value === null || value === undefined) {
    return {}
  }
  const read: unknown = JSON.parse(JSON.stringify(value))
  if (typeof read === "object" && read !== null && !Array.isArray(read)) {
    return read as Record<string, unknown>
  }
  return {}
}

function godeSelectFields(value: Record<string, unknown>, selection: AuditFieldSelection | undefined): Record<string, unknown> {
  if (!selection) {
    return value
  }
  const out: Record<string, unknown> = {}
  if ("include" in selection) {
    for (const key of selection.include) {
      if (key in value) {
        out[key] = value[key]
      }
    }
    return out
  }
  for (const [key, v] of Object.entries(value)) {
    if (!selection.exclude.includes(key)) {
      out[key] = v
    }
  }
  return out
}

// godeExtractPrimitives is the command an audit entry holds: what its
// toPrimitives() gives, as of a Zentra command, or its properties.
function godeExtractPrimitives(input: unknown): Record<string, unknown> {
  if (typeof input !== "object" || input === null) {
    return { value: input }
  }
  const command = input as { toPrimitives?: () => unknown }
  if (command.toPrimitives) {
    return godeRecord(command.toPrimitives())
  }
  return godeRecord(input)
}

function godePublishAuditEvent(
  meta: AuditedMetadata,
  input: unknown,
  output: unknown,
  options: godeAuditRuntimeOptions,
  handlerId: string,
  durationMs: number,
  errorMessage: string | null,
): void {
  const { auditContext, auditPublisher } = options
  const commandPrimitives = godeSelectFields(godeExtractPrimitives(input), meta.command)
  const outputRecord = output === null ? null : godeRecord(output)
  const auditData = outputRecord?.auditData
  const auditedOutput: unknown = meta.output && outputRecord ? godeSelectFields(outputRecord, meta.output) : output
  const entry: AuditEventEntry = {
    eventId: randomUUID(),
    eventType: auditContext.eventTypeOverride ?? meta.eventType,
    occurredAt: new Date().toISOString(),
    actorUserId: auditContext.actorUserId,
    tenantId: auditContext.tenantId,
    source: auditContext.source,
    handlerId,
    command: commandPrimitives,
    output: auditedOutput,
    auditData,
    success: errorMessage === null,
    durationMs,
    errorMessage: errorMessage ?? undefined,
  }
  // A publish that throws or rejects is logged, and the handler's result
  // stands.
  const publish = async (): Promise<void> => {
    await auditPublisher.publish(entry)
  }
  publish().catch((error: unknown) => {
    defaultLogger.error({ error, eventType: meta.eventType }, "Audit publish failed")
  })
}

function godeResolveAuditRuntimeOptions(input: unknown, options: RunZentraHandlerOptions, handlerId: string): godeAuditRuntimeOptions | null {
  if (handlerId === "audit.audit.record-audit-event") {
    return null
  }
  const defaults = getZentraAuditRuntimeDefaults()
  const auditContext = options.auditContext ?? defaults.resolveAuditContext?.(input, handlerId) ?? godeResolveDefaultAuditContext(input)
  const auditPublisher = options.auditPublisher ?? defaults.auditPublisher
  return auditContext && auditPublisher ? { auditContext, auditPublisher } : null
}

function godeResolveDefaultAuditContext(input: unknown): AuditContext {
  const command = godeExtractPrimitives(input)
  return {
    actorUserId: godeFirstStringValue(command, [
      "actorUserId",
      "updatedByAdminUserId",
      "updatedByUserId",
      "createdByUserId",
      "archivedByUserId",
      "deletedByUserId",
      "requestedByAdminUserId",
      "userId",
    ]),
    source: godeNormalizeString(Getenv("ZENTRA_AUDIT_SOURCE")) ?? "zentra-handler-runtime",
    tenantId: godeFirstStringValue(command, ["tenantId"]) ?? godeNormalizeString(Getenv("ZENTRA_AUDIT_DEFAULT_TENANT_ID")) ?? "SYSTEM",
  }
}

function godeFirstStringValue(input: Record<string, unknown>, keys: readonly string[]): string | null {
  for (const key of keys) {
    const value = godeNormalizeString(input[key])
    if (value) {
      return value
    }
  }
  return null
}

function godeNormalizeString(value: unknown): string | null {
  const normalized = String(value ?? "").trim()
  return normalized.length > 0 ? normalized : null
}
