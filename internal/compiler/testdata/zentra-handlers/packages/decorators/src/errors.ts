// The errors of Zentra's handler runtime and DI, as Zentra words them.
import type { ZentraCqrsKind } from "@zentra-os/cqrs"
import { ZentraPackageError } from "@zentra-os/runtime-errors"

export class ZentraHandlerMetadataError extends ZentraPackageError {
  constructor(message: string) {
    super(`Invalid Zentra handler metadata: ${message}`)
    this.name = "ZentraHandlerMetadataError"
  }
}

export class ZentraHandlerNotFoundError extends ZentraPackageError {
  constructor(id: string) {
    super(`Zentra handler "${id}" was not found`)
    this.name = "ZentraHandlerNotFoundError"
  }
}

export class ZentraProviderNotFoundError extends ZentraPackageError {
  constructor(token: string) {
    super(`Zentra provider "${token}" was not found`)
    this.name = "ZentraProviderNotFoundError"
  }
}

export class ZentraNamedInjectOrderError extends ZentraPackageError {
  constructor(targetName: string, parameterNames: readonly string[], injectKeys: readonly string[]) {
    super(
      `Named inject order for "${targetName}" must match its positional parameters. ` +
        `Use { ${parameterNames.join(", ")} } or a destructured constructor/factory; received { ${injectKeys.join(", ")} }.`,
    )
    this.name = "ZentraNamedInjectOrderError"
  }
}

export class ZentraDuplicateHandlerError extends ZentraPackageError {
  constructor(kind: ZentraCqrsKind, id: string) {
    super(`Zentra ${kind} handler "${id}" is registered more than once`)
    this.name = "ZentraDuplicateHandlerError"
  }
}

export class ZentraModuleMetadataError extends ZentraPackageError {
  constructor(moduleName: string) {
    super(`Missing ZentraModule metadata for ${moduleName}`)
    this.name = "ZentraModuleMetadataError"
  }
}

export class ZentraComponentNotFoundError extends ZentraPackageError {
  constructor(id: string) {
    super(`Zentra component "${id}" was not found`)
    this.name = "ZentraComponentNotFoundError"
  }
}

export class ZentraEventSubscriberMetadataError extends ZentraPackageError {
  constructor(message: string) {
    super(`Invalid Zentra event subscriber metadata: ${message}`)
    this.name = "ZentraEventSubscriberMetadataError"
  }
}

export class ZentraEventSubscriberNotFoundError extends ZentraPackageError {
  constructor(id: string) {
    super(`Zentra event subscriber "${id}" was not found`)
    this.name = "ZentraEventSubscriberNotFoundError"
  }
}
