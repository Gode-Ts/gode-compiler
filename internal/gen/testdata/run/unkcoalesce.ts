// unknown ?? d: d for a missing key, null, or an unknown that is null.
export function main(): void {
  const raw: Record<string, unknown> = JSON.parse('{"a": 1, "n": null}')
  const a = raw["a"] ?? "def"
  const b = raw["missing"] ?? "def"
  const n = raw["n"] ?? 7
  console.log(a, b, n, typeof b, typeof n)
  const u: unknown = JSON.parse("null")
  const v = u ?? [1, 2]
  console.log(v)
}
