// a ? {} : b ? { driverId } : { passengerId } without a type: one object
// type of the properties of each, optional.
interface Access {
  actorKind: "driver" | "passenger" | "staff"
  actorId: string
}

function whereFor(privileged: boolean, access: Access): string {
  const actorWhere = privileged
    ? {}
    : access.actorKind === "driver"
      ? { driverId: access.actorId }
      : { passengerId: access.actorId }
  const where = { ...actorWhere, tripId: "t9" }
  return JSON.stringify(where)
}

export function main(): void {
  console.log(whereFor(true, { actorKind: "staff", actorId: "s1" }))
  console.log(whereFor(false, { actorKind: "driver", actorId: "d1" }))
  console.log(whereFor(false, { actorKind: "passenger", actorId: "p1" }))
}
