// An instance passed as a port before its class's methods without a
// return type are checked: their results are inferred first.
interface FactsPort {
  facts(input: { readonly id: string }): Promise<{ readonly size: number }>
  label(): string
}

async function describe(port: FactsPort, id: string): Promise<string> {
  const facts = await port.facts({ id })
  return port.label() + ":" + facts.size
}

export async function main(): Promise<void> {
  console.log(await describe(new FactsRepository("repo"), "abc"))
  console.log(await describe(new FactsRepository("other"), ""))
}

class FactsRepository {
  constructor(private readonly name: string) {}

  async facts(input: { readonly id: string }) {
    return { size: input.id.length, extra: true }
  }

  label() {
    return this.name.toUpperCase()
  }
}
