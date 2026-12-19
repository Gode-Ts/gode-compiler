type ProviderClass<T = unknown> = new (...args: any[]) => T

interface Named {
  label(): string
}

class Alpha implements Named {
  label(): string {
    return "alpha"
  }
}

class Beta implements Named {
  constructor(readonly n: number = 3) {}
  label(): string {
    return "beta " + this.n
  }
}

function make(c: ProviderClass<Named>, ...args: unknown[]): Named {
  return new c(...args)
}

export function main(): void {
  const a: ProviderClass<Named> = Alpha
  const b: ProviderClass<Named> = Alpha
  const list: ProviderClass<Named>[] = [Alpha, Beta]
  console.log(a === b, list.includes(a), list.indexOf(Beta), a === Alpha, list[1] === Alpha)
  const loose: ProviderClass = Beta
  const back = loose === list[1]
  console.log(back, loose.name)
  console.log(make(Beta).label(), make(Beta, 7).label(), make(Alpha).label())
  const found = list.find((c) => c.name === "Beta")
  console.log(found ? new found(9).label() : "none")
}
