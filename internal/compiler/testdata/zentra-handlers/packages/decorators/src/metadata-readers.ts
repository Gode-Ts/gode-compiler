// What Zentra's runtime reads of a module's classes.
import type {
  ZentraCommandHandlerClass,
  ZentraCommandHandlerMetadata,
  ZentraEventSubscriberClass,
  ZentraEventSubscriberMetadata,
  ZentraModuleClass,
  ZentraModuleMetadata,
  ZentraQueryHandlerClass,
  ZentraQueryHandlerMetadata,
} from "./interfaces"
import {
  zentraCommandHandlerMetadataKey,
  zentraEventSubscriberMetadataKey,
  zentraModuleMetadataKey,
  zentraQueryHandlerMetadataKey,
} from "./metadata-keys"
import type { ZentraApiRuntimeEntry, ZentraComponentRuntimeEntry, ZentraPageRuntimeEntry } from "./runtime-types"

export function getZentraCommandHandlerMetadata<TInput, TResult>(
  target: ZentraCommandHandlerClass<TInput, TResult>,
): ZentraCommandHandlerMetadata<TInput, TResult> | undefined {
  return target[zentraCommandHandlerMetadataKey]
}

export function getZentraQueryHandlerMetadata<TInput, TResult>(
  target: ZentraQueryHandlerClass<TInput, TResult>,
): ZentraQueryHandlerMetadata<TInput, TResult> | undefined {
  return target[zentraQueryHandlerMetadataKey]
}

export function getZentraModuleMetadata(target: ZentraModuleClass): ZentraModuleMetadata | undefined {
  return target[zentraModuleMetadataKey]
}

export function getZentraEventSubscriberMetadata(target: ZentraEventSubscriberClass): ZentraEventSubscriberMetadata | undefined {
  return target[zentraEventSubscriberMetadataKey]
}

export function collectPageEntries(moduleId: string, pages: readonly unknown[]): readonly ZentraPageRuntimeEntry[] {
  return pages.map((_, i) => ({ id: `${moduleId}.page${i}`, moduleId }))
}

export function collectComponentEntries(moduleId: string, components: readonly unknown[]): readonly ZentraComponentRuntimeEntry[] {
  return components.map((_, i) => ({ id: `${moduleId}.component${i}`, moduleId }))
}

export function collectApiEntries(moduleId: string, apis: readonly unknown[]): readonly ZentraApiRuntimeEntry[] {
  return apis.map((_, i) => ({ id: `${moduleId}.api${i}`, moduleId }))
}
