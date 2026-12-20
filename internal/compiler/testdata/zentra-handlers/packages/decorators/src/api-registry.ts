// The APIs of a runtime's modules.
import type { ZentraApiRuntimeEntry, ZentraRuntimeRenderContext } from "./runtime-types"

export class DefaultZentraApiRegistry {
  constructor(
    private readonly apis: readonly ZentraApiRuntimeEntry[],
    private readonly zentra: ZentraRuntimeRenderContext,
  ) {}

  list(): readonly ZentraApiRuntimeEntry[] {
    return this.apis
  }
}
