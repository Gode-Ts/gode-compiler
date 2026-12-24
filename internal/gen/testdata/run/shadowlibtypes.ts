// A type of the program named as one of the standard library's,
// interface Record or Event, is the program's, as TypeScript reads it.
interface Record {
  readonly recordId: string
  readonly label: string
}

interface Event {
  readonly type: string
  readonly at: number
}

function show(r: Record | null): string {
  return r === null ? "none" : `${r.recordId}:${r.label}`
}

function counts(events: readonly Event[]): { [k: string]: number } {
  const out: { [k: string]: number } = {}
  for (const e of events) out[e.type] = (out[e.type] ?? 0) + 1
  return out
}

export function main(): void {
  const byId: { [k: string]: Record } = { a: { recordId: "a", label: "uno" } }
  console.log(show(byId["a"] ?? null), show(null))
  console.log(JSON.stringify(counts([{ type: "open", at: 1 }, { type: "open", at: 2 }, { type: "close", at: 3 }])))
}
