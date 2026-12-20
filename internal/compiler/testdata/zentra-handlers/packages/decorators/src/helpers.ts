// What Zentra's runtime tells of a value.
import type { ZentraEventSubscriberInstance } from "./interfaces"

export function isZentraEventSubscriber(value: unknown): value is ZentraEventSubscriberInstance {
  return typeof value === "object" && value !== null && "handle" in value && typeof value.handle === "function"
}
