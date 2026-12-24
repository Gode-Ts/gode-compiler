// A property narrowed not null, if (!ctx.value.tenant) return, is not
// null when destructured after: const { tenant, user } = ctx.value.
interface Tenant {
  readonly tenantId: string
  readonly tenantName: string
}

interface Context {
  readonly value: { readonly tenant: Tenant | null; readonly user: { readonly id: string } }
}

function describe(ctx: Context): string {
  if (!ctx.value.tenant) {
    return "sin residencial"
  }
  const { tenant, user } = ctx.value
  return `${tenant.tenantName} (${tenant.tenantId}) de ${user.id}`
}

function name(input: { readonly owner?: { readonly name: string } }): string {
  if (input.owner === undefined) return "-"
  const { owner } = input
  return owner.name.toUpperCase()
}

export function main(): void {
  console.log(describe({ value: { tenant: { tenantId: "t1", tenantName: "Sol" }, user: { id: "u1" } } }))
  console.log(describe({ value: { tenant: null, user: { id: "u2" } } }))
  console.log(name({ owner: { name: "ana" } }), name({}))
}
