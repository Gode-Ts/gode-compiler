const statuses = ["dead-letter", "pending", "processing", "published"] as const
type Status = (typeof statuses)[number]

function canonicalJson(value: unknown): string {
  if (Array.isArray(value)) {
    return `[${value.map(canonicalJson).join(",")}]`
  }
  if (value !== null && typeof value === "object") {
    return `{${Object.entries(value)
      .sort(([left], [right]) => left.localeCompare(right))
      .map(([key, entry]) => `${JSON.stringify(key)}:${canonicalJson(entry)}`)
      .join(",")}}`
  }
  return JSON.stringify(value)
}

function statusOf(raw: string): Status | null {
  if (!statuses.includes(raw as Status)) return null
  return raw as Status
}

export function main(): void {
  console.log(canonicalJson({ b: [{ z: true, a: null }, { z: false, a: null }], a: "x", n: 1 }))
  console.log(canonicalJson(JSON.parse('{"k":{"y":2,"x":[3]},"c":1}')))
  console.log(statusOf("pending"), statusOf("nope"))
}
