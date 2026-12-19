// The options and metadata of Zentra's decorators, as Zentra writes them.
import type { ZentraModulePersistenceRegistration } from "./persistence"
import type { ZentraEventSubscriberTrigger, ZentraInject, ZentraProviderToken } from "./types"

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
  readonly trigger?: ZentraEventSubscriberTrigger
}

export interface ZentraModuleOptions {
  readonly id: string
  readonly persistence?: ZentraModulePersistenceRegistration
}
