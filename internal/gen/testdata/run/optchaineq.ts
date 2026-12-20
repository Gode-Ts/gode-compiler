// x?.p === y, of a y that is never undefined: where it holds, x is there.
type Meta = { eventType: string; source?: string }
type Envelope = { type: string; source: string }

function meta(id: number): Meta | undefined {
  if (id === 0) {
    return undefined
  }
  return id === 1 ? { eventType: "created" } : { eventType: "created", source: "billing" }
}

function matches(id: number, event: Envelope): boolean {
  const metadata = meta(id)
  return metadata?.eventType === event.type && (!metadata.source || metadata.source === event.source)
}

export function main(): void {
  const event: Envelope = { type: "created", source: "crm" }
  console.log(matches(0, event), matches(1, event), matches(2, event), matches(2, { type: "created", source: "billing" }))
  const m = meta(2)
  if (m?.source !== "billing") {
    console.log("not billing")
  } else {
    console.log("billing", m.eventType)
  }
}
