// A union of object types whose literal property repeats: narrowed by the
// literal to the members of it, then by "k" in, through a path
// (p.api) and in callbacks of Object.values.
type Api =
  | { mode: "exact"; url: string; tenantId: string }
  | { mode: "blocked"; blocker: string; tenantId?: undefined }
  | { mode: "exact"; url: string }
  | { mode: "blocked"; blocker: string }
  | { mode: "local"; tenantKey: string; url: string }
  | { mode: "local"; tenantBinding: "backend-derived"; url: string }

interface Profile {
  api: Api
  environment: "local" | "production"
}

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
}
