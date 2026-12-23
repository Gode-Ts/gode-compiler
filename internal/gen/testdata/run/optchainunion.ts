// Comparing a literal property through an optional chain (p?.api.mode)
// narrows the union where it holds, and tells the chain is there.
type Api = { mode: "exact"; url: string } | { mode: "local"; tenantKey: string; url: string }
interface Profile {
  api: Api
  name: string
}

function a(p: Profile | undefined): string {
  if (p?.name !== "x") return "no"
  return p.name
}

function b(p: Profile | undefined): string {
  if (p?.api.mode !== "local") return "no"
  return p.api.tenantKey
}

export function main(): void {
  console.log(a({ api: { mode: "exact", url: "u" }, name: "x" }), a(undefined))
  console.log(b({ api: { mode: "local", tenantKey: "k", url: "u" }, name: "y" }), b(undefined))
}
