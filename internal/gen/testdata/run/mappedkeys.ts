// A mapped type over the keys of a generic function's object argument.
interface Definition {
  readonly description: string
  readonly key: string
}

interface Config<TKeys extends Record<string, Definition>> {
  readonly moduleId: string
  readonly permissions: TKeys
}

interface Defined<TKeys extends Record<string, Definition>> {
  readonly keys: { readonly [K in keyof TKeys]: TKeys[K]["key"] }
  readonly list: readonly { id: string; description: string }[]
}

function definePermissions<TKeys extends Record<string, Definition>>(config: Config<TKeys>): Defined<TKeys> {
  const keys = {} as Record<string, string>
  const list: { id: string; description: string }[] = []
  for (const [alias, perm] of Object.entries(config.permissions)) {
    keys[alias] = perm.key
    list.push({ id: perm.key, description: perm.description })
  }
  return { keys: keys as Defined<TKeys>["keys"], list }
}

const alerts = definePermissions({
  moduleId: "alerts",
  permissions: {
    view: { key: "alerts.view", description: "Ver alertas" },
    manage: { key: "alerts.manage", description: "Gestionar alertas" },
  },
})

export function main(): void {
  console.log(alerts.keys.view, alerts.keys.manage)
  console.log(alerts.list.map((p) => `${p.id}: ${p.description}`).join("; "))
  console.log(JSON.stringify(alerts.keys))
}
