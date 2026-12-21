export const capabilityCatalog = [
  {
    id: "app.access",
    label: "Acceso",
    apps: ["web", "admin"],
    requires: [],
  },
  {
    id: "people.directory",
    label: "Directorio",
    apps: ["web"],
    requires: ["app.access"],
  },
  {
    id: "ai.chat",
    label: "Chat IA",
    apps: ["ai"],
    requires: ["app.access", "people.directory"],
  },
] as const

export const pair = [1, "uno"] as const

function requirementsOf(id: string): string {
  const cap = capabilityCatalog.find((c) => c.id === id)
  return cap ? `${cap.label}: ${cap.requires.length === 0 ? "-" : cap.requires.join("+")}` : "none"
}

export async function main(): Promise<void> {
  console.log(capabilityCatalog.map((c) => c.id).join(","))
  console.log(requirementsOf("ai.chat"), requirementsOf("app.access"), requirementsOf("x"))
  console.log(capabilityCatalog.some((c) => c.apps.includes("admin")), capabilityCatalog.filter((c) => c.requires.length > 0).length)
  console.log(capabilityCatalog.length, pair[0] + 1, pair[1].toUpperCase())
}
