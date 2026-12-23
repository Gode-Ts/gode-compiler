type Extendable = {
  $extends(...args: unknown[]): unknown
}

export function wrap<TClient extends Extendable>(prisma: TClient, tag: string): TClient {
  return prisma.$extends({ tag }) as TClient
}

class Fake {
  constructor(readonly label: string) {}
  $extends(...args: unknown[]): unknown {
    return new Fake(this.label + "+" + String(args.length))
  }
}

export function main(): void {
  const client: unknown = new Fake("base")
  const out = wrap(client as Parameters<typeof wrap>[0], "t") as unknown as Fake
  console.log(out.label)
}
