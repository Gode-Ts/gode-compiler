// { active, [field]: version } without a type: a Record of its values'
// type, or of unknowns when they differ.
function versionField(kind: "owner" | "fleet"): string {
  return kind === "owner" ? "ownerVersion" : "fleetVersion"
}

function upsert(input: { create: Record<string, unknown>; update: Record<string, unknown> }): string {
  return JSON.stringify(input)
}

export function main(): void {
  for (const kind of ["owner", "fleet"] as const) {
    const data = {
      active: kind === "owner",
      activeVehicleId: kind === "owner" ? "v1" : null,
      [versionField(kind)]: 7,
    }
    console.log(upsert({ create: { ...data, driverId: "d1" }, update: data }))
    const counts = { [kind]: 1, total: 2 }
    console.log(JSON.stringify(counts), counts.total + 1)
  }
}
