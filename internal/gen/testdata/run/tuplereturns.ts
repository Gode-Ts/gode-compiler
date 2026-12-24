// A callback whose returns are pairs that differ in an element, one of
// them unknown there: pairs of an unknown, as Object.fromEntries reads.
function toSchema(schema: Record<string, unknown>): Record<string, unknown> {
  const entries = Object.entries(schema)
  return Object.fromEntries(
    entries.map(([key, entry]) => {
      if (key === "type" && typeof entry === "string") return [key, entry.toUpperCase()]
      if (key === "enum" && Array.isArray(entry)) return [key, entry.map(String)]
      return [key, entry]
    }),
  )
}

export function main(): void {
  console.log(JSON.stringify(toSchema({ type: "string", enum: [1, 2], description: "x", n: 3 })))
}
