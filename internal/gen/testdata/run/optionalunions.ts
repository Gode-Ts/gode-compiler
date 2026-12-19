// An optional property of a union set from an optional chain; a ternary of
// a member of a union and the union; Array.isArray of an optional property.
type Token = string | symbol
type Inject = readonly Token[] | Record<string, Token>

interface Binding {
  readonly token: Token
  readonly inject?: Inject
}

interface Options {
  readonly inject?: Inject
}

function bind(token: Token, options?: Options): Binding {
  return { token, inject: options?.inject }
}

export function main(): void {
  const a = bind("a")
  const b = bind("b", { inject: ["x", "y"] })
  const c = bind("c", { inject: { repo: "r" } })
  console.log(a.inject === undefined, Array.isArray(b.inject), c.inject !== undefined && !Array.isArray(c.inject) ? c.inject.repo : "-")
}
