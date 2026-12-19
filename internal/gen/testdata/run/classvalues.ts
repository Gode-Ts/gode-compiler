abstract class Handler<TInput, TResult = string> {
  abstract handle(input: TInput): TResult
}

class Hello extends Handler<string> {
  handle(input: string): string {
    return "hola " + input
  }
}

class Plain {}

export const registry = {
  id: "registry",
  Handler,
  Hello,
} as const

interface Entry {
  readonly kind: typeof Hello
  readonly label: string
}

export function main(): void {
  console.log(registry)
  console.log(registry.Hello.name, Plain.name, typeof Plain, registry.Hello === Hello)
  console.log(JSON.stringify(registry), JSON.stringify([Plain]))
  const e: Entry = { kind: Hello, label: "x" }
  console.log(e.kind === registry.Hello, e)
  console.log(new Hello().handle("ana"))
}
