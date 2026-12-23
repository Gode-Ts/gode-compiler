// A registry of events, as @zentra-os/integration-events defines it: an
// intersection of overloads, entries as tuples of fewer properties, and
// keys read back as an object of literal keys.
export interface EntryDef<TType extends string = string, TTopic extends string = string> {
  readonly description: string
  readonly topic: TTopic
  readonly type: TType
  readonly version: number
}

export interface Config<TEvents extends Record<string, EntryDef>> {
  readonly moduleId: string
  readonly events: TEvents
}

export interface Registry<TEvents extends Record<string, EntryDef>> {
  readonly describe: (<TKey extends keyof TEvents>(key: TKey) => TEvents[TKey]) &
    ((key: string) => EntryDef | undefined)
  readonly keys: { readonly [K in keyof TEvents]: K }
  readonly list: () => ReadonlyArray<{ readonly key: string } & EntryDef>
  readonly moduleId: string
}

export function defineEvents<TEvents extends Record<string, EntryDef>>(config: Config<TEvents>): Registry<TEvents> {
  const entries = Object.entries(config.events) as Array<[string, EntryDef]>
  const map = new Map<string, EntryDef>(entries)
  const keys = Object.fromEntries(entries.map(([key]) => [key, key])) as Registry<TEvents>["keys"]
  return {
    describe: (key: string) => map.get(key),
    keys,
    list: () => entries.map(([key, entry]) => ({ key, ...entry })),
    moduleId: config.moduleId,
  } as unknown as Registry<TEvents>
}

const definitions = {
  driverCreated: { description: "A driver", owner: "fleet", topic: "fleet-events", type: "driver.created.v1", version: 1 },
  rideRequested: { description: "A ride", owner: "dispatch", topic: "ride-events", type: "ride.requested.v1", version: 1 },
} as const

export const events = defineEvents({ events: definitions, moduleId: "movitaxi" })

export function main(): void {
  console.log(events.moduleId, events.list().map((e) => e.key + ":" + e.topic).join(","))
  console.log(events.describe("rideRequested")?.type, events.describe("nope") === undefined)
  console.log(JSON.stringify(events.keys))
}
