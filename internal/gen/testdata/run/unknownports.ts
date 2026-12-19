// unknown read as an interface: the object, an instance of a class that
// implements it, or another object of its members; Reflect.construct of
// a class on unknown arguments.
interface Port {
  now(): string
}

interface Labeled {
  readonly label: string
  describe(): string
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

type Make = (deps: readonly unknown[]) => unknown

const makers = new Map<string, Make>()
makers.set("clock", () => new Clock())
makers.set("value", () => ({ now: () => "13:00" }) satisfies Port)
makers.set("plain", () => ({ now: () => "14:00", extra: 1 }))
makers.set("repo", (deps) => new Repo(deps[0] as Port))

export function main(): void {
  const clock: unknown = new Clock()
  console.log((clock as Port).now())
  const v = makers.get("value")!([])
  const r = makers.get("repo")!([v]) as Repo
  console.log(r.hello())
  const r2 = makers.get("repo")!([makers.get("clock")!([])]) as Repo
  console.log(r2.hello(), r2 instanceof Repo)
  const r3 = makers.get("repo")!([makers.get("plain")!([])]) as Repo
  console.log(r3.hello())
  const l: unknown = { label: "a", describe: () => "the a" }
  const lab = l as Labeled
  console.log(lab.label, lab.describe())
  const built = Reflect.construct(Repo, [new Clock()])
  console.log(built.hello())
}
