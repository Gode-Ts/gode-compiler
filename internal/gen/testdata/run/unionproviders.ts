// Provider registrations: a class, or objects told apart by the property
// only each has; inject, an array or a Record; Map keys of the union.
type Token = string | symbol | (abstract new (...args: any[]) => unknown)
type ProviderClass = new (...args: any[]) => unknown
type Inject = readonly Token[] | Readonly<Record<string, Token>>

interface ClassProvider {
  readonly provide: Token
  readonly useClass: ProviderClass
  readonly inject?: Inject
}
interface FactoryProvider {
  readonly provide: Token
  readonly useFactory: (...deps: readonly unknown[]) => unknown
  readonly inject?: Inject
}
interface ValueProvider {
  readonly provide: Token
  readonly useValue: unknown
}
type Registration = ProviderClass | ClassProvider | FactoryProvider | ValueProvider

interface Port {
  now(): string
}

class Clock implements Port {
  now(): string {
    return "12:00"
  }
}

class Repo {
  constructor(private readonly clock: Port) {}
  hello(): string {
    return "repo at " + this.clock.now()
  }
}

function isNamed(inject: Inject): inject is Readonly<Record<string, Token>> {
  return !Array.isArray(inject)
}

function describe(p: Registration): string {
  if (typeof p === "function") {
    return "class " + p.name
  }
  if ("useValue" in p) return "value " + String(p.provide)
  if ("useFactory" in p) return "factory " + String(p.provide)
  return "class " + String(p.provide) + " " + p.useClass.name + (p.inject ? (isNamed(p.inject) ? " named " + Object.keys(p.inject).join(",") : " " + p.inject.length) : "")
}

const providers: readonly Registration[] = [
  Repo,
  { provide: "clock", useClass: Clock },
  { provide: "repo", useClass: Repo, inject: ["clock"] },
  { provide: "repo2", useClass: Repo, inject: { clock: "clock" } },
  { provide: "n", useValue: 3 },
  { provide: "f", useFactory: () => new Clock() },
]

function keyOf(p: Registration): Token {
  return typeof p === "function" ? p : p.provide
}

export function main(): void {
  for (const p of providers) console.log(describe(p))
  const m = new Map<Token, Registration>()
  for (const p of providers) m.set(keyOf(p), p)
  console.log(m.size, m.has(Repo), m.has("n"), m.has(Clock))
  const r = m.get("repo")
  if (r !== undefined && typeof r !== "function" && "useClass" in r) {
    const made = Reflect.construct(r.useClass, [new Clock()]) as Repo
    console.log(made.hello())
  }
}
