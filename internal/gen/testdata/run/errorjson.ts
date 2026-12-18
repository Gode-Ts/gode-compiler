// JSON of errors: a name the class sets is a property, after those set
// before it; an undefined property is left out.
class NotFound extends Error {
  code: string
  constructor(message: string, code: string) {
    super(message)
    this.name = "NotFound"
    this.code = code
  }
}
class Gone extends NotFound {
  since: number
  constructor(message: string) {
    super(message, "E410")
    this.name = "Gone"
    this.since = 2020
  }
}
class Plain extends Error {
  constructor(message: string) {
    super(message)
  }
}
class Late extends Plain {
  extra = 1
  constructor(message: string) {
    super(message)
    this.name = "Late"
  }
}
class Field extends Error {
  override name = "Field"
  kind = "f"
}
interface Opts {
  name?: string
  code?: string
}
class ZErr extends Error {
  readonly code: string
  readonly context: string | undefined
  constructor(description: string, options: Opts = {}) {
    super(description)
    this.name = options.name ?? "ZErr"
    this.code = options.code ?? "unknown"
    this.context = undefined
  }
}
class ZDomain extends ZErr {
  constructor(description: string) {
    super(description, { code: "domain.invalid" })
  }
}
export function main(): void {
  console.log(JSON.stringify(new NotFound("x", "E1")), JSON.stringify(new Plain("y")), JSON.stringify({ e: new Error("z") }))
  console.log(JSON.stringify(new Gone("g")), JSON.stringify(new Late("l")), JSON.stringify(new Field()))
  console.log(JSON.stringify(new ZErr("a")), JSON.stringify(new ZDomain("b")), JSON.stringify([new ZErr("c", { name: "Otro" })]))
  const e: Error = new Gone("h")
  console.log(e.name, String(e), JSON.stringify({ wrapped: e }))
}
