// An object with more properties passed to a function that only reads its
// parameter, and to one that passes it on to another that only reads it,
// though the program writes such properties of other objects.
interface Point {
  latitude: number
  longitude: number
}

function scopeKey(input: { requestContext?: { tenantId?: string; role?: "passenger" | "driver" } }): string {
  const tenantId = input.requestContext?.tenantId?.trim()
  const role = input.requestContext?.role?.trim()
  if (!tenantId) return "global"
  return `tenant:${tenantId}:role:${role || "unknown"}`
}

function buildLookupKey(input: {
  origin: { latitude: number; longitude: number }
  destination: { latitude: number; longitude: number }
  requestContext?: { tenantId?: string; role?: "passenger" | "driver" }
}): string {
  const scoped = scopeKey(input)
  return [scoped, input.origin.latitude, input.destination.longitude].join("|")
}

class PlanRouteQuery {
  constructor(private readonly origin: Point, private readonly destination: Point) {}
  toPrimitives() {
    return {
      origin: this.origin,
      destination: this.destination,
      requestContext: { tenantId: " t1 ", role: "driver" as const },
      requestedAt: "2026-12-23",
    }
  }
}

export function main(): void {
  const input = new PlanRouteQuery({ latitude: 1, longitude: 2 }, { latitude: 3, longitude: 4 }).toPrimitives()
  console.log(buildLookupKey(input))
  const draft: { origin: Point | null; destination: Point | null } = { origin: null, destination: null }
  draft.origin = { latitude: 7, longitude: 8 }
  draft.destination = draft.origin
  console.log(JSON.stringify(draft))
  input.origin.latitude = 9
  console.log(buildLookupKey(input), JSON.stringify(input.origin))
}
