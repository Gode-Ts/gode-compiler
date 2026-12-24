// The options and metadata of Zentra's decorators, as Zentra writes them.
import type { ZentraCqrsHandler, ZentraCqrsKind } from "@zentra-os/cqrs"
import type { ResultAsync } from "@zentra-os/result"
import type {
  zentraCommandHandlerMetadataKey,
  zentraEventSubscriberMetadataKey,
  zentraModuleMetadataKey,
  zentraQueryHandlerMetadataKey,
} from "./metadata-keys"
import type { ZentraModulePersistenceRegistration } from "./persistence"
import type {
  ZentraEventSubscriberTrigger,
  ZentraHandlerInputClass,
  ZentraHandlerTrigger,
  ZentraInject,
  ZentraProviderClass,
  ZentraProviderRegistration,
  ZentraProviderToken,
} from "./types"

export type ZentraDiBindingScope = "singleton" | "transient"

export interface ZentraDiBindingMetadata {
  readonly token: ZentraProviderToken
  readonly scope?: ZentraDiBindingScope
  readonly inject?: ZentraInject
}

export type AuditFieldSelection =
  | { readonly include: readonly string[]; readonly exclude?: never }
  | { readonly exclude: readonly string[]; readonly include?: never }

export interface AuditedMetadata {
  readonly eventType: string
  readonly extractSubjectId?: (command: unknown, result: unknown) => string | null | undefined
  readonly subjectType?: string
  readonly command?: AuditFieldSelection
  readonly output?: AuditFieldSelection
}

export interface ZentraPageOptions {
  readonly id: string
  readonly path: string
}

export interface ZentraComponentOptions {
  readonly id: string
}

export interface ZentraApiOptions {
  readonly id: string
  readonly path: string
}

export interface ZentraEventSubscriberOptions {
  readonly id: string
  readonly eventType: string
  readonly providers?: readonly ZentraProviderRegistration[]
  readonly inject?: ZentraInject
  readonly trigger?: ZentraEventSubscriberTrigger
}

export interface ZentraModuleOptions {
  readonly id: string
  readonly imports?: readonly ZentraModuleClass[]
  readonly providers?: readonly ZentraProviderRegistration[]
  readonly pages?: readonly unknown[]
  readonly components?: readonly unknown[]
  readonly apis?: readonly unknown[]
  readonly commandHandlers?: readonly ZentraCommandHandlerClass[]
  readonly queryHandlers?: readonly ZentraQueryHandlerClass[]
  readonly eventSubscribers?: readonly ZentraEventSubscriberClass[]
  readonly persistence?: ZentraModulePersistenceRegistration
}

export interface ZentraModuleMetadata extends ZentraModuleOptions {}

export type ZentraModuleClass = {
  readonly name: string
  readonly prototype: object
  readonly [zentraModuleMetadataKey]?: ZentraModuleMetadata
}

interface ZentraExecutableHandlerOptions<TInput = unknown> {
  readonly id: string
  readonly handles: ZentraHandlerInputClass<TInput>
  readonly providers?: readonly ZentraProviderRegistration[]
  readonly inject?: ZentraInject
  readonly trigger?: ZentraHandlerTrigger
}

interface ZentraExecutableHandlerMetadata<TInput = unknown, TResult = unknown> extends ZentraExecutableHandlerOptions<TInput> {
  readonly kind: ZentraCqrsKind
  readonly trigger: ZentraHandlerTrigger
  readonly _result?: TResult
}

export interface ZentraCommandHandlerMetadata<TInput = unknown, TResult = unknown>
  extends ZentraExecutableHandlerMetadata<TInput, TResult> {
  readonly kind: "command"
}

export interface ZentraQueryHandlerMetadata<TInput = unknown, TResult = unknown>
  extends ZentraExecutableHandlerMetadata<TInput, TResult> {
  readonly kind: "query"
}

export type ZentraCommandHandlerClass<TInput = unknown, TResult = unknown> = ZentraProviderClass<
  ZentraCqrsHandler<TInput, TResult>
> & {
  readonly [zentraCommandHandlerMetadataKey]?: ZentraCommandHandlerMetadata<TInput, TResult>
}

export type ZentraQueryHandlerClass<TInput = unknown, TResult = unknown> = ZentraProviderClass<
  ZentraCqrsHandler<TInput, TResult>
> & {
  readonly [zentraQueryHandlerMetadataKey]?: ZentraQueryHandlerMetadata<TInput, TResult>
}

export interface ZentraEventEnvelope {
  readonly eventId: string
  readonly type: string
  readonly data: unknown
}

export interface ZentraEventSubscriberMetadata extends ZentraEventSubscriberOptions {
  readonly trigger: ZentraEventSubscriberTrigger
}

export interface ZentraEventSubscriberInstance {
  handle(event: ZentraEventEnvelope): ResultAsync<void, Error>
}

export type ZentraEventSubscriberClass = ZentraProviderClass<ZentraEventSubscriberInstance> & {
  readonly [zentraEventSubscriberMetadataKey]?: ZentraEventSubscriberMetadata
}

export interface TransactionalOptions {
  /** Max time (ms) to wait for the transaction to start (Prisma `maxWait`). */
  readonly maxWait?: number;
  /** Max time (ms) for the transaction to complete (Prisma `timeout`). */
  readonly timeout?: number;
}
