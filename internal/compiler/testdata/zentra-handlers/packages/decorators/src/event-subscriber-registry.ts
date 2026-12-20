// The event subscribers of a runtime's modules.
import type { Result } from "@zentra-os/result"
import type { ZentraEventSubscriberClass, ZentraEventSubscriberInstance } from "./interfaces"

export interface ZentraEventSubscriberRegistryEntry {
  readonly subscriberClass: ZentraEventSubscriberClass
  readonly resolveSubscriber: () => Result<ZentraEventSubscriberInstance, Error>
}

export class DefaultZentraEventSubscriberRegistry {
  constructor(private readonly subscribers: readonly ZentraEventSubscriberRegistryEntry[]) {}

  list(): readonly ZentraEventSubscriberClass[] {
    return this.subscribers.map((s) => s.subscriberClass)
  }
}
