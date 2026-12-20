// gode's di-resolution.ts of @zentra-os/decorators: the DI container
// ZentraHandlerRuntime resolves a handler's dependencies with. A class is
// called through what gode writes of it (ZentraGodeClassGlue); a named
// inject is put in the order of the constructor's parameters, which gode
// read where the class is written.
import { err, ok, type Result } from "@zentra-os/result"
import type { ZentraGodeClass, ZentraGodeClassGlue, ZentraGodeHandlerMetadata } from "./decorators"
import { zentraGodeClassKey } from "./decorators"
import { ZentraHandlerNotFoundError, ZentraNamedInjectOrderError, ZentraProviderNotFoundError } from "./errors"
import type { ZentraDiBindingScope } from "./interfaces"
import { zentraCommandHandlerMetadataKey, zentraDiBindingMetadataKey, zentraQueryHandlerMetadataKey } from "./metadata-keys"
import { isTypedProviderToken, normalizeTokenKey } from "./tokens"
import type { ZentraClassProvider, ZentraInject, ZentraProviderClass, ZentraProviderRegistration, ZentraProviderToken } from "./types"

export interface NormalizedProvider {
  readonly inject?: ZentraInject
  readonly provide: ZentraProviderToken
  readonly scope?: ZentraDiBindingScope
  readonly useClass?: ZentraProviderClass
  readonly useFactory?: (...dependencies: readonly unknown[]) => unknown
  readonly useValue?: unknown
  readonly hasValue: boolean
}

function godeClassOf(target: ZentraProviderClass): ZentraGodeClass {
  return target
}

export type godeTokenKey = string | symbol | (abstract new (...args: unknown[]) => unknown)

export function godeKeyOf(token: ZentraProviderToken): godeTokenKey {
  return normalizeTokenKey(token)
}

export function godeDescribeToken(token: ZentraProviderToken): string {
  if (isTypedProviderToken(token)) {
    return token.id
  }
  if (typeof token === "string") {
    return token
  }
  if (typeof token === "symbol") {
    return token.toString()
  }
  return token.name
}

export function normalizeProvider(provider: ZentraProviderRegistration): Result<NormalizedProvider, Error> {
  if (typeof provider === "function") {
    const binding = godeClassOf(provider)[zentraDiBindingMetadataKey]
    if (binding) {
      return ok({ provide: binding.token, useClass: provider, inject: binding.inject, scope: binding.scope, hasValue: false })
    }
    return ok({ provide: provider, useClass: provider, hasValue: false })
  }
  if ("useValue" in provider) {
    return ok({ provide: provider.provide, useValue: provider.useValue, hasValue: true })
  }
  if ("useFactory" in provider) {
    return ok({ provide: provider.provide, useFactory: provider.useFactory, inject: provider.inject, hasValue: false })
  }
  return ok({ provide: provider.provide, useClass: provider.useClass, inject: provider.inject, hasValue: false })
}

export function createClassProvider(
  provide: ZentraProviderToken,
  useClass: ZentraProviderClass,
  inject?: ZentraInject,
): ZentraClassProvider {
  return inject ? { inject, provide, useClass } : { provide, useClass }
}

export function isNamedInject(inject: ZentraInject): inject is Readonly<Record<string, ZentraProviderToken>> {
  return !Array.isArray(inject)
}

// The dependencies of an inject: the array's in its order, a named
// inject's by its keys.
export interface godeInjectArguments {
  readonly values: readonly unknown[]
  readonly keys?: readonly string[]
}

export function resolveInjectArguments(
  inject: ZentraInject,
  resolve: (token: ZentraProviderToken) => Result<unknown, Error>,
): Result<godeInjectArguments, Error> {
  const values: unknown[] = []
  if (isNamedInject(inject)) {
    const keys: string[] = []
    for (const [key, token] of Object.entries(inject)) {
      const dependency = resolve(token)
      if (dependency.isErr()) {
        return err(dependency.error)
      }
      keys.push(key)
      values.push(dependency.value)
    }
    return ok({ values, keys })
  }
  for (const token of inject) {
    const dependency = resolve(token)
    if (dependency.isErr()) {
      return err(dependency.error)
    }
    values.push(dependency.value)
  }
  return ok({ values })
}

// godeOrderFor puts a named inject's dependencies in the order of the
// parameters, as Zentra does by the parameters' names.
function godeOrderFor(targetName: string, parameters: readonly string[], args: godeInjectArguments): readonly unknown[] {
  const keys = args.keys
  if (!keys) {
    return args.values
  }
  if (parameters.length > 0 && parameters.every((p) => keys.includes(p))) {
    if (parameters.length > 1 && parameters.some((p, i) => p !== keys[i])) {
      throw new ZentraNamedInjectOrderError(targetName, parameters, keys)
    }
    return parameters.map((p) => args.values[keys.indexOf(p)])
  }
  return args.values
}

export function resolveHandlerWithProviders(
  target: ZentraGodeClass,
  metadata: ZentraGodeHandlerMetadata,
  providers: readonly ZentraProviderRegistration[],
): Result<unknown, Error> {
  const providerCache = new Map<godeTokenKey, unknown>()
  const providerMap = new Map<godeTokenKey, NormalizedProvider>()
  for (const provider of [...providers, ...(metadata.providers ?? [])]) {
    const normalized = normalizeProvider(provider)
    if (normalized.isErr()) {
      return err(normalized.error)
    }
    providerMap.set(godeKeyOf(normalized.value.provide), normalized.value)
  }
  const key = godeKeyOf(target)
  if (!providerMap.has(key)) {
    providerMap.set(key, { provide: target, useClass: target, inject: metadata.inject, hasValue: false })
  }
  return resolveProviderToken(target, providerMap, providerCache).andThen((handler) =>
    metadata.isHandler(handler) ? ok(handler) : err(new ZentraHandlerNotFoundError(metadata.id)),
  )
}

export function godeHandlerInject(target: ZentraProviderClass): ZentraInject | undefined {
  const c = godeClassOf(target)
  return c[zentraCommandHandlerMetadataKey]?.inject ?? c[zentraQueryHandlerMetadataKey]?.inject
}

export function resolveProviderToken(
  token: ZentraProviderToken,
  providers: ReadonlyMap<godeTokenKey, NormalizedProvider>,
  providerCache: Map<godeTokenKey, unknown>,
): Result<unknown, Error> {
  const key = godeKeyOf(token)
  const provider = providers.get(key)
  if (!provider) {
    return err(new ZentraProviderNotFoundError(godeDescribeToken(token)))
  }
  const isTransient = provider.scope === "transient"
  if (!isTransient && providerCache.has(key)) {
    return ok(providerCache.get(key))
  }
  const inject = provider.inject ?? (provider.useClass ? godeHandlerInject(provider.useClass) : undefined) ?? []
  const args = resolveInjectArguments(inject, (dependency) => resolveProviderToken(dependency, providers, providerCache))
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
    providerCache.set(key, value)
  }
  return ok(value)
}

export function godeInstantiateProvider(provider: NormalizedProvider, args: godeInjectArguments): unknown {
  if (provider.hasValue) {
    return provider.useValue
  }
  if (provider.useFactory) {
    return provider.useFactory(...args.values)
  }
  const useClass = provider.useClass
  if (useClass) {
    const glue: ZentraGodeClassGlue | undefined = godeClassOf(useClass)[zentraGodeClassKey]
    if (glue) {
      return glue.construct(godeOrderFor(useClass.name, glue.parameters, args))
    }
    return Reflect.construct(useClass, [...args.values])
  }
  return undefined
}
