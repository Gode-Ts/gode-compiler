// The errors of Zentra's handler runtime and DI, as Zentra words them.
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
