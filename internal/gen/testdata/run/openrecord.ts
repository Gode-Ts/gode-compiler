// An object of an interface of an index of unknowns, in a property read
// as a Record<string, unknown> | null: the Record of its properties.
interface Audience {
  readonly brandId: string
}

export interface EventData<TPayload = unknown> {
  readonly [key: string]: unknown
  readonly audience: Audience
  readonly payload: TPayload
}

interface Envelope {
  readonly id: string
  readonly data: Record<string, unknown> | null
}

interface Event {
  readonly id: string
  readonly data: EventData
}

function store(e: Envelope): string {
  return e.id + " " + JSON.stringify(e.data) + " " + Object.keys(e.data ?? {}).join(",")
}

export function main(): void {
  const event: Event = { id: "e1", data: { audience: { brandId: "apex" }, payload: [1, 2] } }
  console.log(store(event))
  const env: Envelope = event
  console.log(env.data === null ? "none" : String(env.data["payload"] !== undefined))
}
