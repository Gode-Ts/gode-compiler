// Tokens of a DI container: a string, a symbol, a class type or an object,
// one union typeof, a type guard and their properties tell apart.
// Tokens of a DI container: a string, a symbol, a class or a typed token.
interface TypedToken<_T = unknown> {
  readonly __brand: "TypedToken"
  readonly __token: symbol
  readonly id: string
}

type Token = string | symbol | (abstract new (...args: any[]) => unknown) | TypedToken

function typed<T>(id: string): TypedToken<T> {
  return { __brand: "TypedToken", __token: Symbol.for(`di/${id}`), id }
}

function isTyped(value: unknown): value is TypedToken {
  return typeof value === "object" && value !== null && "__brand" in value && (value as TypedToken).__brand === "TypedToken"
}

function describeToken(token: Token): string {
  if (isTyped(token)) {
    return "typed " + token.id
  }
  if (typeof token === "string") {
    return "string " + token
  }
  if (typeof token === "symbol") {
    return "symbol " + token.toString()
  }
  return "class " + token.name
}

class Clock {
  now(): string {
    return "12:00"
  }
}

const tokens: readonly Token[] = ["repo", Symbol("s"), Clock, typed<Clock>("clock")]

export function main(): void {
  for (const t of tokens) {
    console.log(describeToken(t))
  }
  console.log(describeToken("x"), describeToken(Clock))
}
