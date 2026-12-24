// A generic function of T extends a union, given an object literal
// where one member is expected: T is that member, its literals kept.
interface EventBase<TData> {
  readonly aggregateId: string
  readonly version: 1
  readonly data: TData
}

interface CreatedEvent extends EventBase<{ readonly status: "pending" }> {
  readonly type: "doc.created.v1"
}

interface ArchivedEvent extends EventBase<{ readonly status: "archived" }> {
  readonly type: "doc.archived.v1"
}

type DocEvent = CreatedEvent | ArchivedEvent

function base(id: string) {
  return { aggregateId: id, version: 1 as const }
}

function freeze<TEvent extends DocEvent>(event: TEvent): TEvent {
  Object.freeze(event.data)
  return Object.freeze(event)
}

const events = {
  archived(id: string): ArchivedEvent {
    const type = "doc.archived.v1"
    return freeze({ ...base(id), data: { status: "archived" }, type })
  },
  created(id: string): CreatedEvent {
    return freeze({ ...base(id), data: { status: "pending" }, type: "doc.created.v1" })
  },
}

export function main(): void {
  const a = events.archived("d1")
  const c = events.created("d2")
  console.log(a.type, a.data.status, a.version)
  console.log(JSON.stringify(c))
}
