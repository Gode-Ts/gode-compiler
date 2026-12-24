// An array literal with no type of provider objects of different shapes
// and spreads of such lists, a function returns with no result type:
// TypeScript reads them as a union of their shapes.
interface ClassProvider {
  provide: string
  useClass: new () => unknown
}

interface FactoryProvider {
  provide: string
  useFactory: (...deps: unknown[]) => unknown
  inject?: string[]
}

interface ValueProvider {
  provide: string
  useValue: unknown
}

type Provider = ClassProvider | FactoryProvider | ValueProvider

class SystemClock {
  now(): number {
    return 1
  }
}

class UuidIds {
  next(): string {
    return "id-1"
  }
}

function moreProviders(options: { readonly withFlag?: boolean } = {}) {
  return [
    { provide: "clock2", useClass: SystemClock },
    { provide: "ids2", useClass: UuidIds },
    ...(options.withFlag === true ? [{ provide: "flag", useFactory: () => true }] : []),
    { provide: "flag2", useValue: true },
  ]
}

const providers = [
  ...moreProviders({ withFlag: true }),
  { provide: "clock", useClass: SystemClock },
  {
    provide: "ids",
    useFactory: (clock: unknown) => ({ clock }),
    inject: ["clock"],
  },
  { provide: "name", useValue: "task" },
]

function describe(list: readonly Provider[]): string {
  return list
    .map((p) => ("useClass" in p ? `${p.provide}:class` : "useFactory" in p ? `${p.provide}:factory` : `${p.provide}:value`))
    .join(",")
}

export function main(): void {
  console.log(providers.length, describe(providers))
}
