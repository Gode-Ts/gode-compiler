// gode's handler-registry.ts of @zentra-os/decorators: the handlers of a
// kind by their id, run by ZentraHandlerRuntime on the instance an
// entry resolves. A handler class is called through what gode writes of
// it (ZentraGodeClassGlue), and an entry resolves its handler as the
// value the runtime checks is one (unknown): what Zentra's resolves is
// what the class's instances are.
import type { ZentraCqrsHandler, ZentraCqrsKind } from "@zentra-os/cqrs"
import { err, errAsync, ok, type Result, type ResultAsync as ResultAsyncType } from "@zentra-os/result"
import type { ZentraGodeClass, ZentraGodeClassGlue } from "./decorators"
import { zentraGodeClassKey } from "./decorators"
import { ZentraDuplicateHandlerError, ZentraHandlerMetadataError, ZentraHandlerNotFoundError } from "./errors"
import { ZentraHandlerRuntime } from "./handler-runtime"
import type { ZentraCommandHandlerClass, ZentraQueryHandlerClass } from "./interfaces"
import type { RunZentraHandlerOptions, ZentraExecutableHandlerRegistry } from "./runtime-types"
import type { ZentraProviderClass, ZentraProviderRegistration } from "./types"

export function godeHandlerClassOf(target: ZentraProviderClass): ZentraGodeClass {
  return target
}

// An entry of the registry: the handler class, and how its instance is
// resolved.
export interface ZentraGodeHandlerEntry<THandler extends ZentraCommandHandlerClass | ZentraQueryHandlerClass> {
  readonly handlerClass: THandler
  readonly resolveHandler: () => Result<unknown, Error>
}

export function discoverHandlersFromProviders(
  providers: readonly ZentraProviderRegistration[],
  kind: ZentraCqrsKind,
): readonly (ZentraCommandHandlerClass | ZentraQueryHandlerClass)[] {
  const handlers: (ZentraCommandHandlerClass | ZentraQueryHandlerClass)[] = []
  for (const provider of providers) {
    const providerClass = extractProviderClass(provider)
    if (!providerClass) {
      continue
    }
    const metadata = ZentraHandlerRuntime.getMetadata(godeHandlerClassOf(providerClass))
    if (metadata && metadata.kind === kind) {
      handlers.push(providerClass as ZentraCommandHandlerClass | ZentraQueryHandlerClass)
    }
  }
  return handlers
}

function extractProviderClass(provider: ZentraProviderRegistration): ZentraProviderClass | undefined {
  if (typeof provider === "function") {
    return provider
  }
  if ("useClass" in provider) {
    return provider.useClass
  }
  return undefined
}

// godeConstruct is Reflect.construct(handlerClass, []): the class called
// with no arguments, through what gode wrote of it.
function godeConstruct(handlerClass: ZentraProviderClass): Result<unknown, Error> {
  const glue: ZentraGodeClassGlue | undefined = godeHandlerClassOf(handlerClass)[zentraGodeClassKey]
  if (!glue) {
    return err(new ZentraHandlerMetadataError(handlerClass.name))
  }
  try {
    return ok(glue.construct([]))
  } catch (error) {
    return err(error instanceof Error ? error : new Error(String(error)))
  }
}

export class DefaultZentraExecutableHandlerRegistry<THandler extends ZentraCommandHandlerClass | ZentraQueryHandlerClass>
  implements ZentraExecutableHandlerRegistry<THandler>
{
  private readonly handlersById = new Map<string, ZentraGodeHandlerEntry<THandler>>()
  private readonly constructionError: Error | undefined

  // handlers are the classes, each made with no arguments, or entries
  // that resolve them: classes, unless entries is given.
  constructor(
    private readonly kind: ZentraCqrsKind,
    handlers: readonly THandler[],
    entries?: readonly ZentraGodeHandlerEntry<THandler>[],
  ) {
    let constructionError: Error | undefined
    const all: ZentraGodeHandlerEntry<THandler>[] = entries
      ? [...entries]
      : handlers.map((handlerClass) => ({ handlerClass, resolveHandler: () => godeConstruct(handlerClass) }))
    for (const entry of all) {
      const metadata = ZentraHandlerRuntime.getMetadata(godeHandlerClassOf(entry.handlerClass))
      if (!metadata) {
        continue
      }
      if (metadata.kind !== kind) {
        constructionError = new ZentraHandlerMetadataError(
          `${entry.handlerClass.name} is registered as ${kind} but declares ${metadata.kind}`,
        )
        continue
      }
      if (this.handlersById.has(metadata.id)) {
        constructionError = new ZentraDuplicateHandlerError(kind, metadata.id)
        continue
      }
      this.handlersById.set(metadata.id, entry)
    }
    this.constructionError = constructionError
  }

  execute<TResult = unknown>(id: string, input: unknown, options?: RunZentraHandlerOptions): ResultAsyncType<TResult, Error> {
    if (this.constructionError) {
      return errAsync(this.constructionError)
    }
    const entry = this.handlersById.get(id)
    if (!entry) {
      return errAsync(new ZentraHandlerNotFoundError(id))
    }
    const handler = entry.resolveHandler()
    if (handler.isErr()) {
      return errAsync(handler.error)
    }
    return ZentraHandlerRuntime.run<TResult>(godeHandlerClassOf(entry.handlerClass), input, {
      ...options,
      handler: handler.value as ZentraCqrsHandler<unknown, unknown>,
    })
  }

  get(id: string): THandler | undefined {
    return this.handlersById.get(id)?.handlerClass
  }

  list(): readonly THandler[] {
    return [...this.handlersById.values()].map((entry) => entry.handlerClass)
  }
}
