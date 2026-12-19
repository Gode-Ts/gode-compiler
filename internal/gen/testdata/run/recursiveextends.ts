// An interface that extends one which, through a class type, names it.
const metaKey = Symbol.for("module")

export interface ModuleOptions {
  readonly id: string
  readonly imports?: readonly ModuleClass[]
}

export interface ModuleMetadata extends ModuleOptions {}

export type ModuleClass = {
  readonly name: string
  readonly [metaKey]?: ModuleMetadata
}

function describe(meta: ModuleMetadata): string {
  return meta.id + ":" + (meta.imports ?? []).map((m) => m.name).join(",")
}

class Core {}
class App {}

export function main(): void {
  const core: ModuleMetadata = { id: "core" }
  Object.defineProperty(Core, metaKey, { value: core })
  const meta: ModuleMetadata = { id: "app", imports: [Core] }
  console.log(describe(meta), describe(core))
  const read = (App as unknown as ModuleClass)[metaKey]
  console.log(read === undefined, (Core as unknown as ModuleClass)[metaKey]?.id)
}
