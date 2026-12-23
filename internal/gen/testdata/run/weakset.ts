function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value)
}

function validate(data: unknown, expected: string, seen = new WeakSet<object>()): boolean {
  if (Array.isArray(data)) {
    if (seen.has(data)) return false
    seen.add(data)
    const ok = data.every((item) => validate(item, expected, seen))
    seen.delete(data)
    return ok
  }
  if (!isRecord(data)) return true
  if (seen.has(data)) return false
  seen.add(data)
  if (data.tenantId !== undefined && data.tenantId !== expected) {
    seen.delete(data)
    return false
  }
  const ok = Object.entries(data).every(([key, value]) => key === "tenantId" || validate(value, expected, seen))
  seen.delete(data)
  return ok
}

function count(xs: string[], acc = new Set<string>()): number {
  for (const x of xs) acc.add(x)
  return acc.size
}

export async function main(): Promise<void> {
  const parse = (s: string): unknown => JSON.parse(s)
  console.log(validate(parse('{"tenantId":"t1","items":[{"tenantId":"t1"},{"name":"x"}]}'), "t1"))
  console.log(validate(parse('{"tenantId":"t1","items":[{"tenantId":"t2"}]}'), "t1"))
  console.log(validate(parse('[1, "a", {"nested": {"tenantId": "t1"}}]'), "t1"))
  console.log(count(["a", "b", "a"]), count(["c"], new Set(["c", "d"])))
}
