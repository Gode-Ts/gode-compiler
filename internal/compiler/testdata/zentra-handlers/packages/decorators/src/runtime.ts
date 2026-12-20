// The part of Zentra's ZentraRuntime that runs a module's handlers by id.
import { errAsync, type Result, type ResultAsync } from "@zentra-os/result"
import type { ZentraModuleClass } from "./interfaces"
import { type RuntimeRegistries, ZentraModuleRuntimeRegistryFactory } from "./module-registry-factory"
import type { RunZentraHandlerOptions, ZentraCommandRuntimeApi, ZentraQueryRuntimeApi, ZentraRuntimeOptions } from "./runtime-types"

export class ZentraRuntime {
  private readonly registries: Result<RuntimeRegistries, Error>

  readonly command: ZentraCommandRuntimeApi = {
    execute: (id, input, options) => this.executeCommand(id, input, options),
    get: (id) => (this.registries.isOk() ? this.registries.value.commandHandlers.get(id) : undefined),
    list: () => (this.registries.isOk() ? this.registries.value.commandHandlers.list() : []),
  }

  readonly query: ZentraQueryRuntimeApi = {
    execute: (id, input, options) => this.executeQuery(id, input, options),
    get: (id) => (this.registries.isOk() ? this.registries.value.queryHandlers.get(id) : undefined),
    list: () => (this.registries.isOk() ? this.registries.value.queryHandlers.list() : []),
  }

  private constructor(moduleClasses: readonly ZentraModuleClass[], options: ZentraRuntimeOptions = {}) {
    this.registries = ZentraModuleRuntimeRegistryFactory.create(moduleClasses, options)
  }

  static fromModule(moduleClass: ZentraModuleClass, options?: ZentraRuntimeOptions): ZentraRuntime {
    return new ZentraRuntime([moduleClass], options)
  }

  static fromModules(moduleClasses: readonly ZentraModuleClass[], options?: ZentraRuntimeOptions): ZentraRuntime {
    return new ZentraRuntime(moduleClasses, options)
  }

  executeCommand<TResult = unknown>(id: string, input: unknown, options?: RunZentraHandlerOptions): ResultAsync<TResult, Error> {
    if (this.registries.isErr()) {
      return errAsync(this.registries.error)
    }
    return this.registries.value.commandHandlers.execute<TResult>(id, input, options)
  }

  executeQuery<TResult = unknown>(id: string, input: unknown, options?: RunZentraHandlerOptions): ResultAsync<TResult, Error> {
    if (this.registries.isErr()) {
      return errAsync(this.registries.error)
    }
    return this.registries.value.queryHandlers.execute<TResult>(id, input, options)
  }
}
