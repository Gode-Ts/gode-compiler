// The pages of a runtime's modules.
import type { DefaultZentraComponentRegistry } from "./component-registry"
import type { ZentraPageRuntimeEntry, ZentraRuntimeRenderContext } from "./runtime-types"

export class DefaultZentraPageRegistry {
  constructor(
    private readonly pages: readonly ZentraPageRuntimeEntry[],
    private readonly components: DefaultZentraComponentRegistry,
    private readonly zentra: ZentraRuntimeRenderContext,
  ) {}

  list(): readonly ZentraPageRuntimeEntry[] {
    return this.pages
  }
}
