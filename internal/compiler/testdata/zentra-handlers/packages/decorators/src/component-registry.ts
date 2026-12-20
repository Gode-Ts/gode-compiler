// The components of a runtime's modules.
import { ZentraComponentNotFoundError } from "./errors"
import type { ZentraComponentRuntimeEntry, ZentraRuntimeRenderContext } from "./runtime-types"

export class DefaultZentraComponentRegistry {
  constructor(
    private readonly components: readonly ZentraComponentRuntimeEntry[],
    private readonly zentra: ZentraRuntimeRenderContext,
  ) {}

  get(id: string): ZentraComponentRuntimeEntry | undefined {
    return this.components.find((c) => c.id === id)
  }

  list(): readonly ZentraComponentRuntimeEntry[] {
    return this.components
  }

  listForSlot(pageId: string, slot: string): readonly ZentraComponentRuntimeEntry[] {
    return this.components.filter((c) => c.id === `${pageId}.${slot}`)
  }

  async render(id: string, props: Record<string, unknown> | null): Promise<unknown> {
    const component = this.get(id)
    if (!component) {
      throw new ZentraComponentNotFoundError(id)
    }
    return `${component.id} ${JSON.stringify(props)}`
  }
}
