// A generic function taken as a value with nothing to tell its type
// parameters: TypeScript erases them, gode makes them unknown.
const metaKey = Symbol.for("meta")

type Tagged<T> = (new (...args: any[]) => unknown) & { readonly [metaKey]?: { tag: string; sample?: T } }

function getMeta<T>(target: Tagged<T>): { tag: string; sample?: T } | undefined {
  return target[metaKey]
}

function first<T>(xs: T[]): T | undefined {
  return xs[0]
}

const readers = { getMeta, first, id: "readers" } as const

class Plain {}

export function main(): void {
  const m: { tag: string; sample?: unknown } = { tag: "plain" }
  Object.defineProperty(Plain, metaKey, { value: m })
  const meta = readers.getMeta(Plain)
  console.log(readers.id, meta?.tag, JSON.stringify(readers.first([1, 2])), typeof readers.first)
}
