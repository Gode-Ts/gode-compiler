// Runtime validation of unknown data, as contracts packages write it:
// guards to a Record, an array and an object type, typeof of unknown
// properties, Array.isArray, and filter with an inferred predicate.

type Item = { id: string; title: string; done: boolean }

function isRecord(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === "object" && !Array.isArray(value)
}

function isItem(value: unknown): value is Item {
  return isRecord(value) && typeof value.id === "string" && typeof value.title === "string" && typeof value.done === "boolean"
}

function parseItems(value: unknown): Item[] {
  if (!isRecord(value) || !Array.isArray(value.items)) {
    throw new Error("no items")
  }
  const out: Item[] = []
  for (const item of value.items) {
    if (!isItem(item)) {
      throw new Error("bad item")
    }
    out.push(item)
  }
  return out
}

function tags(value: unknown): string[] {
  if (!isRecord(value)) return []
  return Array.isArray(value.tags) ? value.tags.filter((t) => typeof t === "string") : []
}

function titleOf(value: unknown): string {
  const item = value as { title?: unknown }
  if (typeof item.title !== "string") {
    return "(sin título)"
  }
  return item.title.toUpperCase()
}

function count(value: unknown): number {
  if (Array.isArray(value)) return value.length
  return -1
}

export function main(): void {
  const raw: unknown = JSON.parse(`{"items":[{"id":"1","title":"uno","done":false},{"id":"2","title":"dos","done":true}],"tags":["a",1,"b",null]}`)
  const items = parseItems(raw)
  console.log(items.length, items[1].title, items[1].done, JSON.stringify(items))
  console.log(tags(raw), tags(5), titleOf({ title: "tres" }), titleOf({ id: 1 }))
  try {
    parseItems(JSON.parse(`{"items":[{"id":3}]}`))
  } catch (e) {
    console.log(e instanceof Error ? e.message : "?")
  }
  try {
    parseItems(JSON.parse(`{"other":1}`))
  } catch (e) {
    console.log(e instanceof Error ? e.message : "?")
  }
  // A typed object of the program, passed as unknown.
  const typed: Item = { id: "9", title: "nueve", done: true }
  const asUnknown: unknown = typed
  console.log(isItem(asUnknown), isRecord(asUnknown), count([1, 2, 3]), count("x"))
  const wrapped: unknown = { items: [typed] }
  console.log(parseItems(wrapped)[0].title)
}
