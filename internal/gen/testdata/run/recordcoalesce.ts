// x ?? d where x reads a Record of optional values: the value, or d.
const env: Record<string, string | undefined> = { A: "a", E: "" }
const counts: Record<string, number | undefined> = { zero: 0 }

export function main(): void {
  const a = env.A ?? "no"
  const b = env["B"] ?? "no"
  const e = env.E ?? "no"
  const z = counts.zero ?? -1
  const m = counts["missing"] ?? -1
  console.log(a, b, JSON.stringify(e), z, m)
}
