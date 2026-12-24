// A package constant parsed with a schema of unions of object types, read
// as they are before init functions run (a catalog of zod-parsed
// distributions): its members are the union's.
import { z } from "zod"

const nonEmpty = z.string().trim().min(1)
const exactApiSchema = z.object({ mode: z.literal("exact"), url: z.string().url() }).strict()
const blockedApiSchema = z.object({ mode: z.literal("blocked"), blocker: nonEmpty }).strict()
const localPassengerApiSchema = z.object({ mode: z.literal("local"), tenantKey: z.enum(["movitaxi-local", "apex-local"]), url: z.string() }).strict()
const localDriverApiSchema = z.object({ mode: z.literal("local"), tenantBinding: z.literal("backend-derived"), url: z.string() }).strict()
const localApiSchema = z.union([localPassengerApiSchema, localDriverApiSchema])
const fixedTenantApiSchema = z.discriminatedUnion("mode", [
  exactApiSchema.extend({ tenantId: nonEmpty }),
  blockedApiSchema.extend({ tenantId: z.undefined().optional() }),
])
const driverApiSchema = z.discriminatedUnion("mode", [exactApiSchema, blockedApiSchema])

const profileSchema = z.object({
  api: z.union([fixedTenantApiSchema, driverApiSchema, localApiSchema]),
  name: nonEmpty,
}).strict()
const distributionSchema = z.object({ id: nonEmpty, profiles: z.record(z.string(), profileSchema) }).strict()
type Distribution = z.infer<typeof distributionSchema>

function parseDistribution(input: Distribution): Distribution {
  return distributionSchema.parse(input)
}

const catalog = [
  parseDistribution({ id: "driver", profiles: { preview: { api: { mode: "exact", url: "https://a.example" }, name: "p" }, local: { api: { mode: "local", tenantBinding: "backend-derived", url: "http://x" }, name: "l" } } }),
  parseDistribution({ id: "passenger", profiles: { prod: { api: { mode: "exact", url: "https://b.example", tenantId: "t1" }, name: "p" }, blocked: { api: { mode: "blocked", blocker: "no" }, name: "b" }, local: { api: { mode: "local", tenantKey: "movitaxi-local", url: "http://y" }, name: "l" } } }),
] as const satisfies readonly Distribution[]

function owner(tenantId: string): string {
  const d = catalog.find((c) => Object.values(c.profiles).some((p) => p.api.mode === "exact" && "tenantId" in p.api && p.api.tenantId === tenantId))
  return d ? d.id : "none"
}

export function main(): void {
  console.log(owner("t1"), owner("t2"))
  console.log(catalog.map((c) => Object.values(c.profiles).map((p) => p.api.mode).join(",")).join(" | "))
}
