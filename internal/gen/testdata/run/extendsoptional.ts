// An interface that extends another with optional properties takes a
// value of the one it extends, as TypeScript reads it.
interface Snapshot {
  readonly id: string
  readonly version: number
  readonly tags: readonly string[]
}

interface State extends Snapshot {
  readonly pendingEvents?: readonly string[]
}

class Aggregate {
  private readonly events: string[]
  private constructor(private readonly state: State) {
    this.events = [...(state.pendingEvents ?? [])]
  }

  static reconstitute(snapshot: Snapshot): Aggregate {
    return new Aggregate(snapshot)
  }

  static create(id: string): Aggregate {
    return new Aggregate({ id, version: 1, tags: [], pendingEvents: ["created"] })
  }

  describe(): string {
    return `${this.state.id}@${this.state.version} [${this.state.tags.join(",")}] ${this.events.join(",") || "-"}`
  }
}

function load(state: State): string {
  return state.pendingEvents === undefined ? "none" : String(state.pendingEvents.length)
}

export function main(): void {
  const snap: Snapshot = { id: "a1", version: 3, tags: ["x", "y"] }
  console.log(Aggregate.reconstitute(snap).describe(), Aggregate.create("b2").describe())
  console.log(load(snap), load({ ...snap, pendingEvents: ["e1"] }))
}
