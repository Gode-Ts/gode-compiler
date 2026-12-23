// An object passed where one of fewer properties is read is copied:
// optional nested objects too, and a property a constructor sets on its
// new instance (this.origin = ...) is no write the copy would miss.
class Site {
  origin: string
  constructor(href: string) {
    this.origin = href.split("/").slice(0, 3).join("/")
  }
}

type Point = { label: string; latitude: number; longitude: number }
type Context = { tenantId?: string; userId?: string; role?: "passenger" | "driver" | "owner" }
type Trip = { origin: Point; destination: Point; requestContext?: Context | undefined }

function scopeKey(input: { requestContext?: { tenantId?: string } }): string {
  return `tenant:${input.requestContext?.tenantId ?? "global"}`
}

function key(input: { origin: { latitude: number; longitude: number }; requestContext?: { tenantId?: string } }): string {
  return `${input.origin.latitude},${input.origin.longitude}|${scopeKey(input)}`
}

function relabel(input: { origin: { label: string }; destination: { label: string } }): string {
  return input.origin.label + "->" + input.destination.label
}

export function main(): void {
  const t: Trip = {
    origin: { label: "a", latitude: 1, longitude: 2 },
    destination: { label: "b", latitude: 3, longitude: 4 },
    requestContext: { tenantId: "t", role: "driver" },
  }
  const bare: Trip = { origin: t.origin, destination: t.destination }
  console.log(key(t), key(bare), relabel(t))
  console.log(new Site("https://x.test/a/b").origin)
}
