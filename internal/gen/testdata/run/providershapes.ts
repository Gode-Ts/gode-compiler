// A list of providers of different shapes with no type, as a module
// lists them, passed where the registrations of a DI container are
// read: a class, or { provide, useClass }, { provide, useFactory,
// inject } or { provide, useValue }.
type ProviderClass<T = unknown> = new (...args: any[]) => T

interface ClassProvider<T = unknown> {
  readonly provide: string
  readonly useClass: ProviderClass<T>
  readonly inject?: readonly string[]
}

interface FactoryProvider<T = unknown> {
  readonly provide: string
  readonly useFactory: (...dependencies: readonly unknown[]) => T
  readonly inject?: readonly string[]
}

interface ValueProvider<T = unknown> {
  readonly provide: string
  readonly useValue: T
}

type ProviderRegistration<T = unknown> = ProviderClass<T> | ClassProvider<T> | FactoryProvider<T> | ValueProvider<T>

class SystemClock {
  now(): number {
    return 42
  }
}

class UuidIds {
  next(): string {
    return "id-1"
  }
}

function createReadModel(): { list(): string[] } {
  return { list: () => ["a", "b"] }
}

function moreProviders(options: { readonly withFlag?: boolean } = {}) {
  return [
    { provide: "clock", useClass: SystemClock },
    { provide: "ids", useClass: UuidIds },
    ...(options.withFlag === true ? [{ provide: "flag", useFactory: () => true }] : []),
    { provide: "readModel", useFactory: createReadModel },
  ]
}

const providers = [
  ...moreProviders({ withFlag: true }),
  {
    provide: "service",
    useFactory: (clock: unknown, ids: unknown) => `${(clock as SystemClock).now()}:${(ids as UuidIds).next()}`,
    inject: ["clock", "ids"],
  },
  { provide: "name", useValue: "task" },
]

function resolve(list: readonly ProviderRegistration[], token: string): unknown {
  const found = new Map<string, unknown>()
  const get = (name: string): unknown => {
    if (found.has(name)) return found.get(name)
    for (const p of list) {
      if (typeof p === "function") continue
      if (p.provide !== name) continue
      let value: unknown
      if ("useClass" in p) value = new p.useClass()
      else if ("useFactory" in p) value = p.useFactory(...(p.inject ?? []).map(get))
      else value = p.useValue
      found.set(name, value)
      return value
    }
    return undefined
  }
  return get(token)
}

export function main(): void {
  console.log(providers.length)
  console.log(resolve(providers, "service"), resolve(providers, "name"), resolve(providers, "flag"))
  console.log(((resolve(providers, "readModel") as { list(): string[] }).list()).join(","))
}
