// gode's module-registry-factory.ts of @zentra-os/decorators: the
// registries of ZentraRuntime, of the handlers, pages, components, APIs
// and event subscribers of its modules, which resolve their instances
// with the modules' providers. A class is called through what gode
// writes of it (ZentraGodeClassGlue), and a named inject is put in the
// order of its constructor's parameters, as the handler runtime does.
import type { ZentraCqrsKind } from "@zentra-os/cqrs"
import { err, ok, type Result } from "@zentra-os/result"
import { DefaultZentraApiRegistry } from "./api-registry"
import { DefaultZentraComponentRegistry } from "./component-registry"
import {
  createClassProvider,
  godeDescribeToken,
  godeHandlerInject,
  godeInstantiateProvider,
  godeKeyOf,
  type godeTokenKey,
  type NormalizedProvider,
  normalizeProvider,
  resolveInjectArguments,
} from "./di-resolution"
import {
  ZentraComponentNotFoundError,
  ZentraEventSubscriberMetadataError,
  ZentraEventSubscriberNotFoundError,
  ZentraHandlerMetadataError,
  ZentraModuleMetadataError,
  ZentraProviderNotFoundError,
} from "./errors"
import { DefaultZentraEventSubscriberRegistry, type ZentraEventSubscriberRegistryEntry } from "./event-subscriber-registry"
import {
  DefaultZentraExecutableHandlerRegistry,
  discoverHandlersFromProviders,
  godeHandlerClassOf,
  type ZentraGodeHandlerEntry,
} from "./handler-registry"
import { ZentraHandlerRuntime } from "./handler-runtime"
import { isZentraEventSubscriber } from "./helpers"
import type {
  ZentraCommandHandlerClass,
  ZentraEventSubscriberClass,
  ZentraModuleClass,
  ZentraQueryHandlerClass,
} from "./interfaces"
import { defaultRouteResolver } from "./metadata-keys"
import {
  collectApiEntries,
  collectComponentEntries,
  collectPageEntries,
  getZentraEventSubscriberMetadata,
  getZentraModuleMetadata,
} from "./metadata-readers"
import { DefaultZentraPageRegistry } from "./page-registry"
import { registerZentraModulePersistence } from "./persistence"
import type {
  ZentraApiRuntimeEntry,
  ZentraComponentRuntimeEntry,
  ZentraPageRuntimeEntry,
  ZentraRuntimeOptions,
  ZentraRuntimeRenderContext,
} from "./runtime-types"
import type { ZentraProviderRegistration, ZentraProviderToken } from "./types"

export interface RuntimeRegistries {
  readonly commandHandlers: DefaultZentraExecutableHandlerRegistry<ZentraCommandHandlerClass>
  readonly queryHandlers: DefaultZentraExecutableHandlerRegistry<ZentraQueryHandlerClass>
  readonly pages: DefaultZentraPageRegistry
  readonly components: DefaultZentraComponentRegistry
  readonly apis: DefaultZentraApiRegistry
  readonly eventSubscribers: DefaultZentraEventSubscriberRegistry
}

export class ZentraModuleRuntimeRegistryFactory {
  private readonly providerCache = new Map<godeTokenKey, unknown>()
  private readonly providers = new Map<godeTokenKey, NormalizedProvider>()
  private readonly visitedModules: ZentraModuleClass[] = []
  private readonly commandEntries: ZentraGodeHandlerEntry<ZentraCommandHandlerClass>[] = []
  private readonly queryEntries: ZentraGodeHandlerEntry<ZentraQueryHandlerClass>[] = []
  private readonly eventSubscriberEntries: ZentraEventSubscriberRegistryEntry[] = []
  private readonly pages: ZentraPageRuntimeEntry[] = []
  private readonly components: ZentraComponentRuntimeEntry[] = []
  private readonly apis: ZentraApiRuntimeEntry[] = []

  static create(moduleClasses: readonly ZentraModuleClass[], options: ZentraRuntimeOptions = {}): Result<RuntimeRegistries, Error> {
    const factory = new ZentraModuleRuntimeRegistryFactory()
    for (const moduleClass of moduleClasses) {
      const result = factory.collectModule(moduleClass)
      if (result.isErr()) {
        return err(result.error)
      }
    }
    for (const provider of options.providers ?? []) {
      const result = factory.registerProvider(provider)
      if (result.isErr()) {
        return err(result.error)
      }
    }
    const commandRegistry = new DefaultZentraExecutableHandlerRegistry<ZentraCommandHandlerClass>("command", [], factory.commandEntries)
    const queryRegistry = new DefaultZentraExecutableHandlerRegistry<ZentraQueryHandlerClass>("query", [], factory.queryEntries)
    const eventSubscriberRegistry = new DefaultZentraEventSubscriberRegistry(factory.eventSubscriberEntries)
    let componentRegistry: DefaultZentraComponentRegistry | undefined
    const zentra: ZentraRuntimeRenderContext = {
      command: {
        execute: (id, input, runOptions) => commandRegistry.execute(id, input, runOptions),
        get: (id) => commandRegistry.get(id),
        list: () => commandRegistry.list(),
      },
      component: {
        get: (id) => componentRegistry?.get(id),
        list: () => componentRegistry?.list() ?? [],
        listForSlot: (pageId, slot) => componentRegistry?.listForSlot(pageId, slot) ?? [],
        render: async (id, props) => {
          if (!componentRegistry) {
            throw new ZentraComponentNotFoundError(id)
          }
          return componentRegistry.render(id, props)
        },
      },
      query: {
        execute: (id, input, runOptions) => queryRegistry.execute(id, input, runOptions),
        get: (id) => queryRegistry.get(id),
        list: () => queryRegistry.list(),
      },
      routes: options.routes ?? defaultRouteResolver,
    }
    componentRegistry = new DefaultZentraComponentRegistry(factory.components, zentra)
    return ok({
      apis: new DefaultZentraApiRegistry(factory.apis, zentra),
      commandHandlers: commandRegistry,
      components: componentRegistry,
      eventSubscribers: eventSubscriberRegistry,
      pages: new DefaultZentraPageRegistry(factory.pages, componentRegistry, zentra),
      queryHandlers: queryRegistry,
    })
  }

  private collectModule(moduleClass: ZentraModuleClass): Result<ZentraModuleRuntimeRegistryFactory, Error> {
    if (this.visitedModules.includes(moduleClass)) {
      return ok(this)
    }
    const metadata = getZentraModuleMetadata(moduleClass)
    if (!metadata) {
      return err(new ZentraModuleMetadataError(moduleClass.name))
    }
    this.visitedModules.push(moduleClass)
    if (metadata.persistence) {
      registerZentraModulePersistence(metadata.id, metadata.persistence)
    }
    for (const importedModule of metadata.imports ?? []) {
      const result = this.collectModule(importedModule)
      if (result.isErr()) {
        return result
      }
    }
    for (const provider of metadata.providers ?? []) {
      const result = this.registerProvider(provider)
      if (result.isErr()) {
        return err(result.error)
      }
    }
    this.pages.push(...collectPageEntries(metadata.id, metadata.pages ?? []))
    this.components.push(...collectComponentEntries(metadata.id, metadata.components ?? []))
    this.apis.push(...collectApiEntries(metadata.id, metadata.apis ?? []))

    const commandHandlers: readonly ZentraCommandHandlerClass[] =
      metadata.commandHandlers ??
      discoverHandlersFromProviders(metadata.providers ?? [], "command").map((h) => h as ZentraCommandHandlerClass)
    const queryHandlers: readonly ZentraQueryHandlerClass[] =
      metadata.queryHandlers ??
      discoverHandlersFromProviders(metadata.providers ?? [], "query").map((h) => h as ZentraQueryHandlerClass)
    for (const handler of commandHandlers) {
      const result = this.registerHandler(handler, "command")
      if (result.isErr()) {
        return err(result.error)
      }
      this.commandEntries.push({ handlerClass: handler, resolveHandler: result.value })
    }
    for (const handler of queryHandlers) {
      const result = this.registerHandler(handler, "query")
      if (result.isErr()) {
        return err(result.error)
      }
      this.queryEntries.push({ handlerClass: handler, resolveHandler: result.value })
    }
    for (const subscriber of metadata.eventSubscribers ?? []) {
      const result = this.registerEventSubscriber(subscriber)
      if (result.isErr()) {
        return err(result.error)
      }
    }
    return ok(this)
  }

  private registerProvider(provider: ZentraProviderRegistration): Result<void, Error> {
    const normalized = normalizeProvider(provider)
    if (normalized.isErr()) {
      return err(normalized.error)
    }
    this.providers.set(godeKeyOf(normalized.value.provide), normalized.value)
    return ok(undefined)
  }

  private registerEventSubscriber(subscriber: ZentraEventSubscriberClass): Result<void, Error> {
    const metadata = getZentraEventSubscriberMetadata(subscriber)
    if (!metadata) {
      return err(new ZentraEventSubscriberMetadataError(subscriber.name))
    }
    for (const provider of metadata.providers ?? []) {
      const result = this.registerProvider(provider)
      if (result.isErr()) {
        return err(result.error)
      }
    }
    if (!this.providers.has(godeKeyOf(subscriber))) {
      const result = this.registerProvider(createClassProvider(subscriber, subscriber, metadata.inject))
      if (result.isErr()) {
        return err(result.error)
      }
    }
    this.eventSubscriberEntries.push({
      resolveSubscriber: () =>
        this.resolve(subscriber).andThen((resolved) =>
          isZentraEventSubscriber(resolved) ? ok(resolved) : err(new ZentraEventSubscriberNotFoundError(metadata.id)),
        ),
      subscriberClass: subscriber,
    })
    return ok(undefined)
  }

  // registerHandler registers the providers of handler, and the handler
  // as one, and gives how its instance is resolved.
  private registerHandler(
    handler: ZentraCommandHandlerClass | ZentraQueryHandlerClass,
    kind: ZentraCqrsKind,
  ): Result<() => Result<unknown, Error>, Error> {
    const metadata = ZentraHandlerRuntime.getMetadata(godeHandlerClassOf(handler))
    if (!metadata) {
      return err(new ZentraHandlerMetadataError(handler.name))
    }
    if (metadata.kind !== kind) {
      return err(new ZentraHandlerMetadataError(`${handler.name} is registered as ${kind} but declares ${metadata.kind}`))
    }
    for (const provider of metadata.providers ?? []) {
      const result = this.registerProvider(provider)
      if (result.isErr()) {
        return err(result.error)
      }
    }
    if (!this.providers.has(godeKeyOf(handler))) {
      const result = this.registerProvider(createClassProvider(handler, handler, metadata.inject))
      if (result.isErr()) {
        return err(result.error)
      }
    }
    return ok(() => this.resolve(handler))
  }

  private resolve(token: ZentraProviderToken): Result<unknown, Error> {
    const key = godeKeyOf(token)
    const provider = this.providers.get(key)
    if (!provider) {
      return err(new ZentraProviderNotFoundError(godeDescribeToken(token)))
    }
    const isTransient = provider.scope === "transient"
    if (!isTransient && this.providerCache.has(key)) {
      return ok(this.providerCache.get(key))
    }
    const inject = provider.inject ?? (provider.useClass ? godeHandlerInject(provider.useClass) : undefined) ?? []
    const args = resolveInjectArguments(inject, (dependency) => this.resolve(dependency))
    if (args.isErr()) {
      return err(args.error)
    }
    let value: unknown
    try {
      value = godeInstantiateProvider(provider, args.value)
    } catch (error) {
      return err(error instanceof Error ? error : new Error(String(error)))
    }
    if (!isTransient) {
      this.providerCache.set(key, value)
    }
    return ok(value)
  }
}
