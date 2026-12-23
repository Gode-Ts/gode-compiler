// A generic class of defaults as a value: decorated, and in a list of
// classes, as its instance of the defaults.
const registry: Array<new (...args: unknown[]) => unknown> = []

function Adapter(token: string) {
  return (target: new (...args: unknown[]) => unknown): void => {
    registry.push(target)
    console.log("adapter", token, target.name)
  }
}

interface Clock {
  now(): string
}

class FixedClock implements Clock {
  now(): string {
    return "2026-12-23"
  }
}

@Adapter("uow")
export class UnitOfWork<TClock extends Clock = FixedClock> {
  constructor(private readonly clock: TClock = new FixedClock() as unknown as TClock) {}

  stamp(label: string): string {
    return label + "@" + this.clock.now()
  }
}

type Provider = (new (...args: unknown[]) => unknown) | { readonly provide: string; readonly useValue: unknown }

const appBindings: readonly Provider[] = [FixedClock, UnitOfWork, { provide: "clock", useValue: 1 }]

function register(bindings: readonly Provider[]): string[] {
  return bindings.map((p) => (typeof p === "function" ? p.name : p.provide))
}

export function main(): void {
  const uow = new UnitOfWork()
  console.log(uow.stamp("run"), appBindings.length, registry.length)
  console.log(register(appBindings).join(","))
}
