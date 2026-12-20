// typeof of a generic function, which is a function of no instance of it.
function identity<T>(x: T): T {
  return x
}

function pair<A, B>(a: A, b: B): [A, B] {
  return [a, b]
}

interface Definition {
  readonly description: string
}

interface Defined<TKeys extends Record<string, Definition>> {
  readonly keys: { readonly [K in keyof TKeys]: TKeys[K]["description"] }
}

function define<TKeys extends Record<string, Definition>>(config: { readonly keys: TKeys }): Defined<TKeys> {
  const keys = {} as Record<string, string>
  for (const [k, v] of Object.entries(config.keys)) {
    keys[k] = v.description
  }
  return { keys: keys as Defined<TKeys>["keys"] }
}

export function main(): void {
  console.log(typeof identity, typeof pair, typeof define)
  const names: Record<string, string> = { identity: typeof identity }
  console.log(JSON.stringify(names), identity("x"), define({ keys: { a: { description: "A" } } }).keys.a, `${pair(1, "y")[0]},${pair(1, "y")[1]}`)
}
