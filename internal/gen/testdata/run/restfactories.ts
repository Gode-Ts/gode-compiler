interface FactoryProvider {
  readonly provide: string
  readonly useFactory: (...dependencies: readonly unknown[]) => unknown
  readonly inject?: readonly string[]
}

class Clock {
  now(): number {
    return 5
  }
}

// Factories declared on their own, as useFactory: createClock.
function createClock(): Clock {
  return new Clock()
}

function greet(name: unknown, mark: unknown): string {
  return "hi " + String(name) + String(mark ?? "?")
}

const countAll = (...xs: readonly unknown[]): number => xs.length

const providers: FactoryProvider[] = [
  { provide: "clock", useFactory: createClock },
  { provide: "greeting", useFactory: greet, inject: ["name"] },
  { provide: "count", useFactory: countAll, inject: ["name", "clock"] },
]

const values = new Map<string, unknown>([["name", "ana"]])

export function main(): void {
  for (const p of providers) {
    const deps = (p.inject ?? []).map((t) => values.get(t))
    const v = p.useFactory(...deps)
    values.set(p.provide, v)
    console.log(p.provide, v instanceof Clock ? "Clock " + v.now() : String(v))
  }
}
