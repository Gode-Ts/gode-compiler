// A zod union of unions of object schemas no one property tells apart
// (modes repeat): the members in order, narrowed by their mode and by
// "k" in, and a parsed value read as the member that fits it.
import { z } from "zod/v3"

const exact = z.object({ mode: z.literal("exact"), url: z.string() }).strict()
const blocked = z.object({ mode: z.literal("blocked"), blocker: z.string() }).strict()
const localP = z.object({ mode: z.literal("local"), tenantKey: z.string(), url: z.string() }).strict()
const localD = z.object({ mode: z.literal("local"), tenantBinding: z.literal("backend-derived"), url: z.string() }).strict()
const fixed = z.discriminatedUnion("mode", [exact.extend({ tenantId: z.string() }), blocked.extend({ tenantId: z.undefined().optional() })])
const driver = z.discriminatedUnion("mode", [exact, blocked])
const local = z.union([localP, localD])
const profile = z.object({ api: z.union([fixed, driver, local]), environment: z.enum(["local", "production"]) })
type Profile = z.infer<typeof profile>

const profiles: Record<string, Profile> = {
  a: { api: { mode: "exact", url: "https://a", tenantId: "t1" }, environment: "production" },
  b: { api: { mode: "local", tenantKey: "k", url: "http://127.0.0.1" }, environment: "local" },
  c: { api: { mode: "blocked", blocker: "no" }, environment: "production" },
}

export function main(): void {
  const owns = Object.values(profiles).some((p) => p.api.mode === "exact" && "tenantId" in p.api && p.api.tenantId === "t1")
  console.log(owns)
  const local = Object.values(profiles).find((p) => p.environment === "local" && p.api.mode === "local" && "tenantKey" in p.api)
  if (local?.api.mode !== "local" || !("tenantKey" in local.api)) {
    console.log("none")
    return
  }
  console.log(local.api.tenantKey, local.api.url)
  for (const p of Object.values(profiles)) {
    console.log(p.api.mode, "url" in p.api ? p.api.url : "-", p.api.mode === "blocked" ? p.api.blocker : "")
  }
  console.log(profile.safeParse({ api: { mode: "local", tenantBinding: "backend-derived", url: "u" }, environment: "local" }).success)
  for (const input of [
    { api: { mode: "exact", url: "https://x", tenantId: "t9" }, environment: "production" },
    { api: { mode: "exact", url: "https://y" }, environment: "production" },
    { api: { mode: "local", tenantBinding: "backend-derived", url: "http://d" }, environment: "local" },
    { api: { mode: "blocked", blocker: "b" }, environment: "local" },
  ]) {
    const parsed = profile.parse(input)
    const api = parsed.api
    const tenant = "tenantId" in api ? api.tenantId ?? "undefined" : "-"
    const binding = "tenantBinding" in api ? api.tenantBinding : "-"
    console.log(api.mode, tenant, binding, JSON.stringify(api))
  }
}
