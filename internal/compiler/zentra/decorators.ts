// gode's decorators.ts of @zentra-os/decorators: what Zentra's handler
// and DI decorators record on a class, as metadata keyed by the
// package's symbols. gode adds to @ZentraCommandHandler and
// @ZentraQueryHandler what the runtime does with the handler, typed:
// parse, execute and isHandler, and writes a named inject in the order of
// the constructor's parameters.
import type { ZentraLogContext } from "@zentra-os/logs"
import type { Result, ResultAsync } from "@zentra-os/result"
import type {
  AuditFieldSelection,
  AuditedMetadata,
  ZentraApiOptions,
  ZentraComponentOptions,
  ZentraDiBindingMetadata,
  ZentraEventSubscriberOptions,
  ZentraModuleOptions,
  ZentraPageOptions,
} from "./interfaces"
import {
  zentraApiMetadataKey,
  zentraAuditedMetadataKey,
  zentraCommandHandlerMetadataKey,
  zentraComponentMetadataKey,
  zentraDiBindingMetadataKey,
  zentraEventSubscriberMetadataKey,
  zentraModuleMetadataKey,
  zentraPageMetadataKey,
  zentraQueryHandlerMetadataKey,
} from "./metadata-keys"
import { registerZentraModulePersistence } from "./persistence"
import type { ZentraHandlerTrigger, ZentraInject, ZentraProviderRegistration, ZentraProviderToken } from "./types"

// The options of a handler decorator, as the program writes them, with
// what gode adds.
export interface ZentraGodeHandlerOptions {
  readonly id: string
  readonly handles: { readonly name: string; readonly prototype: object }
  readonly providers?: readonly ZentraProviderRegistration[]
  readonly inject?: ZentraInject
  readonly trigger?: ZentraHandlerTrigger
  readonly logContext?: ZentraLogContext
  readonly parse: (input: unknown) => Result<unknown, Error>
  readonly execute: (handler: unknown, input: unknown) => ResultAsync<unknown, Error>
  readonly isHandler: (value: unknown) => boolean
  readonly gode?: ZentraGodeClassGlue
}

// What gode writes of a class for the DI container: its constructor's
// parameters and a call of it on the dependencies, each read as its
// parameter's type.
export interface ZentraGodeClassGlue {
  readonly parameters: readonly string[]
  readonly construct: (dependencies: readonly unknown[]) => unknown
}

export const zentraGodeClassKey = Symbol.for("@zentra-os/gode/class")

function godeDefineGlue(target: ZentraGodeClass, glue: ZentraGodeClassGlue | undefined): void {
  if (glue) {
    Object.defineProperty(target, zentraGodeClassKey, { value: glue })
  }
}

// What a handler decorator records.
export interface ZentraGodeHandlerMetadata {
  readonly id: string
  readonly kind: "command" | "query"
  readonly trigger: ZentraHandlerTrigger
  readonly handles: { readonly name: string; readonly prototype: object }
  readonly providers?: readonly ZentraProviderRegistration[]
  readonly inject?: ZentraInject
  readonly logContext?: ZentraLogContext
  readonly parse: (input: unknown) => Result<unknown, Error>
  readonly execute: (handler: unknown, input: unknown) => ResultAsync<unknown, Error>
  readonly isHandler: (value: unknown) => boolean
  readonly gode?: ZentraGodeClassGlue
}

// A class the decorators record on, and the runtime reads.
export type ZentraGodeClass = (new (...args: any[]) => unknown) & {
  readonly [zentraCommandHandlerMetadataKey]?: ZentraGodeHandlerMetadata
  readonly [zentraQueryHandlerMetadataKey]?: ZentraGodeHandlerMetadata
  readonly [zentraAuditedMetadataKey]?: AuditedMetadata
  readonly [zentraDiBindingMetadataKey]?: ZentraDiBindingMetadata
  readonly [zentraGodeClassKey]?: ZentraGodeClassGlue
}

export type ZentraGodeTaggedClass = (abstract new (...args: any[]) => unknown) & {
  readonly [zentraPageMetadataKey]?: ZentraPageOptions
  readonly [zentraComponentMetadataKey]?: ZentraComponentOptions
  readonly [zentraApiMetadataKey]?: ZentraApiOptions
  readonly [zentraEventSubscriberMetadataKey]?: ZentraEventSubscriberOptions
  readonly [zentraModuleMetadataKey]?: ZentraModuleOptions
}

function godeHandlerMetadata(kind: "command" | "query", options: ZentraGodeHandlerOptions): ZentraGodeHandlerMetadata {
  return {
    id: options.id,
    handles: options.handles,
    providers: options.providers,
    inject: options.inject,
    logContext: options.logContext,
    parse: options.parse,
    execute: options.execute,
    isHandler: options.isHandler,
    gode: options.gode,
    kind,
    trigger: options.trigger ?? "manual",
  }
}

export interface ZentraGodeAuditedOptions {
  readonly extractSubjectId?: (command: unknown, result: unknown) => string | null | undefined
  readonly subjectType?: string
  readonly command?: AuditFieldSelection
  readonly output?: AuditFieldSelection
}

export function Audited(eventType: string, options?: ZentraGodeAuditedOptions): (target: ZentraGodeClass) => void {
  return (target) => {
    const meta: AuditedMetadata = {
      eventType,
      extractSubjectId: options?.extractSubjectId,
      subjectType: options?.subjectType,
      command: options?.command,
      output: options?.output,
    }
    Object.defineProperty(target, zentraAuditedMetadataKey, { value: meta })
  }
}

export function ZentraCommandHandler(options: ZentraGodeHandlerOptions): (target: ZentraGodeClass) => void {
  return (target) => {
    Object.defineProperty(target, zentraCommandHandlerMetadataKey, { value: godeHandlerMetadata("command", options) })
    godeDefineGlue(target, options.gode)
  }
}

export function ZentraQueryHandler(options: ZentraGodeHandlerOptions): (target: ZentraGodeClass) => void {
  return (target) => {
    Object.defineProperty(target, zentraQueryHandlerMetadataKey, { value: godeHandlerMetadata("query", options) })
    godeDefineGlue(target, options.gode)
  }
}

export function ZentraPage(options: ZentraPageOptions): (target: ZentraGodeTaggedClass) => void {
  return (target) => {
    Object.defineProperty(target, zentraPageMetadataKey, { value: options })
  }
}

export function ZentraComponent(options: ZentraComponentOptions): (target: ZentraGodeTaggedClass) => void {
  return (target) => {
    Object.defineProperty(target, zentraComponentMetadataKey, { value: options })
  }
}

export function ZentraApi(options: ZentraApiOptions): (target: ZentraGodeTaggedClass) => void {
  return (target) => {
    Object.defineProperty(target, zentraApiMetadataKey, { value: options })
  }
}

export function ZentraEventSubscriber(options: ZentraEventSubscriberOptions): (target: ZentraGodeTaggedClass) => void {
  return (target) => {
    Object.defineProperty(target, zentraEventSubscriberMetadataKey, { value: { ...options, trigger: options.trigger ?? "pubsub" } })
  }
}

export function ZentraModule(options: ZentraModuleOptions): (target: ZentraGodeTaggedClass) => void {
  return (target) => {
    Object.defineProperty(target, zentraModuleMetadataKey, { value: options })
    if (options.persistence) {
      registerZentraModulePersistence(options.id, options.persistence)
    }
  }
}

export interface ZentraGodeBindingOptions {
  readonly scope?: ZentraDiBindingMetadata["scope"]
  readonly inject?: ZentraInject
}

export function ZentraAdapter(
  token: ZentraProviderToken,
  options?: ZentraGodeBindingOptions,
  gode?: ZentraGodeClassGlue,
): (target: ZentraGodeClass) => void {
  return (target) => {
    const binding: ZentraDiBindingMetadata = options ? { token, scope: options.scope, inject: options.inject } : { token }
    Object.defineProperty(target, zentraDiBindingMetadataKey, { value: binding })
    godeDefineGlue(target, gode)
  }
}

export function ZentraRepository(
  token: ZentraProviderToken,
  options?: ZentraGodeBindingOptions,
  gode?: ZentraGodeClassGlue,
): (target: ZentraGodeClass) => void {
  return ZentraAdapter(token, options, gode)
}

export function ZentraStorage(
  token: ZentraProviderToken,
  options?: ZentraGodeBindingOptions,
  gode?: ZentraGodeClassGlue,
): (target: ZentraGodeClass) => void {
  return ZentraAdapter(token, options, gode)
}

export function ZentraPublisher(
  token: ZentraProviderToken,
  options?: ZentraGodeBindingOptions,
  gode?: ZentraGodeClassGlue,
): (target: ZentraGodeClass) => void {
  return ZentraAdapter(token, options, gode)
}
