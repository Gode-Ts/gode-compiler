function describe(v: unknown): string {
  if (typeof v === "string") {
    return "s:" + v.toUpperCase() + v.length
  }
  if (typeof v === "number") {
    return "n:" + v * 2
  }
  if (typeof v !== "boolean") {
    return v === null ? "null" : "other"
  }
  return v ? "yes" : "no"
}

function isAda(v: unknown): boolean {
  return v === "ada" || v === 42 || v === true
}

export function main(): void {
  const parsed: unknown = { name: "ada" }
  const vals: unknown[] = ["ab", 21, true, null, [1], { a: 1 }]
  const out: string[] = []
  for (const v of vals) {
    out.push(describe(v))
  }
  console.log(out.join(" "))
  const n: unknown = 42
  console.log(isAda("ada"), isAda(n), isAda(41), isAda(false), isAda(vals[2]), n !== 42, typeof parsed)
  const s: unknown = "x"
  console.log(typeof s === "string" && s.length === 1, typeof s === "number" && s > 1)
}
