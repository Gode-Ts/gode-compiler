// X["status"] of an optional property is T | undefined; status?: of it,
// status?: T.
type Status = "completado" | "cancelado" | "buscando"

interface RideWhere {
  tenantId?: string
  passengerId?: string
  status?: Status | { in: Status[] }
}

type Filter = "all" | "completed" | "cancelled"

function statusWhere(filter: Filter): { status?: NonNullable<RideWhere>["status"] } {
  if (filter === "completed") return { status: "completado" }
  if (filter === "cancelled") {
    return { status: { in: ["cancelado"] } }
  }
  return {}
}

export function main(): void {
  const base: RideWhere = { tenantId: "t1", passengerId: "p1" }
  for (const filter of ["all", "completed", "cancelled"] as const) {
    const where: RideWhere = {
      ...base,
      ...statusWhere(filter),
    }
    console.log(JSON.stringify(where))
  }
}
