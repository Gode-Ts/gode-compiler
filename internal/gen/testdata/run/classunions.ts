// A union of class types: a class of either, as a class type of their
// properties, those not in both optional.
const commandKey = Symbol.for("command")
const queryKey = Symbol.for("query")

type Meta = { id: string; kind: "command" | "query" }
type Handler = { execute(input: string): string }

type CommandClass = (new (...args: any[]) => Handler) & { readonly [commandKey]?: Meta }
type QueryClass = (new (...args: any[]) => Handler) & { readonly [queryKey]?: Meta }

function metaOf(target: CommandClass | QueryClass): Meta | undefined {
  return (target as CommandClass)[commandKey] ?? (target as QueryClass)[queryKey]
}

class Create implements Handler {
  execute(input: string): string {
    return "created " + input
  }
}

class List implements Handler {
  execute(input: string): string {
    return "listed " + input
  }
}

export function main(): void {
  const c: Meta = { id: "create", kind: "command" }
  const q: Meta = { id: "list", kind: "query" }
  Object.defineProperty(Create, commandKey, { value: c })
  Object.defineProperty(List, queryKey, { value: q })
  const handlers: (CommandClass | QueryClass)[] = [Create, List]
  for (const h of handlers) {
    const meta = metaOf(h)
    console.log(h.name, meta?.id, meta?.kind, new h().execute("x"))
  }
}
