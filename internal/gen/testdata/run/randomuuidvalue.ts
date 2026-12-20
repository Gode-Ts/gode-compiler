// randomUUID as a value of () => string: a default of a dependency.
import { randomUUID } from "node:crypto"

type Deps = { createId?: () => string; prefix?: string }

class Recorder {
  private readonly createId: () => string
  constructor(deps: Deps = {}) {
    this.createId = deps.createId ?? randomUUID
  }
  id(): string {
    return this.createId()
  }
}

function fixed(): string {
  return "fixed-1"
}

export function main(): void {
  const a = new Recorder().id()
  const b = new Recorder({ createId: fixed }).id()
  const make: () => string = randomUUID
  console.log(a.length, /^[0-9a-f-]{36}$/.test(a), b, make().length)
}
