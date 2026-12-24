// An array of classes, as const: TypeScript reads each element as its
// class, and the array where an array of a constructor type is expected.
interface Handler {
  run(): string
}

type HandlerClass = new () => Handler

class AlphaHandler implements Handler {
  run(): string {
    return "alpha"
  }
}

class BetaHandler implements Handler {
  run(): string {
    return "beta"
  }
}

export const handlers = [AlphaHandler, BetaHandler] as const
const plain = [BetaHandler, AlphaHandler]

function runAll(list: readonly HandlerClass[]): string {
  return list.map((H) => new H().run()).join(",")
}

export function main(): void {
  console.log(handlers.map((h) => h.name).join(","))
  console.log(runAll([...handlers]))
  console.log(runAll(handlers))
  console.log(runAll(plain), plain.length)
  console.log(handlers.length)
}
