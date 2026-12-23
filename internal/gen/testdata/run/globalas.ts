const registryKey = Symbol.for("demo.module-persistence.registry")
const stateKey = Symbol.for("demo.rate-limit.state")

interface Options {
  readonly url: string
}

type GlobalWithRegistry = typeof globalThis & {
  [registryKey]?: Map<string, Options>
}

interface RuntimeState {
  configuration?: { limit: number }
}

type GlobalWithState = typeof globalThis & {
  [stateKey]?: RuntimeState
}

function resolveRegistry(): Map<string, Options> {
  const runtimeGlobal = globalThis as GlobalWithRegistry
  const existing = runtimeGlobal[registryKey]
  if (existing) {
    return existing
  }
  const registry = new Map<string, Options>()
  runtimeGlobal[registryKey] = registry
  return registry
}

function resolveState(): RuntimeState {
  const runtimeGlobal = globalThis as GlobalWithState
  const existing = runtimeGlobal[stateKey]
  if (existing) {
    return existing
  }
  const state: RuntimeState = {}
  runtimeGlobal[stateKey] = state
  return state
}

export async function main(): Promise<void> {
  resolveRegistry().set("audit", { url: "postgres://a" })
  resolveRegistry().set("admin", { url: "postgres://b" })
  console.log(resolveRegistry().size, resolveRegistry().get("audit")?.url)
  console.log(resolveRegistry() === resolveRegistry())
  console.log(JSON.stringify(resolveState()))
  resolveState().configuration = { limit: 5 }
  console.log(JSON.stringify(resolveState()), resolveState().configuration?.limit)
}
