// A const of a string literal, and the elements of a catalog as const,
// passed where a union of literals is read.
const appIds = ["web", "mobile", "ai"] as const
type AppId = (typeof appIds)[number]
type Sort = "name-asc" | "name-desc" | "createdAt-desc"

function enabledByDefault(id: AppId): boolean {
  return id !== "ai"
}

function list(input: { readonly sort: Sort; readonly page: number }): string {
  return `${input.sort}@${input.page}`
}

const defaultSort = "createdAt-desc"

export function main(): void {
  const enabled = appIds.filter(enabledByDefault)
  console.log(enabled.join(","), appIds.map((id) => id.toUpperCase()).join(","))
  const local = "name-asc"
  console.log(list({ sort: defaultSort, page: 1 }), list({ sort: local, page: 2 }))
  for (const id of appIds) console.log(id, enabledByDefault(id))
}
