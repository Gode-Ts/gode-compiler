// Number(x) of an unknown: of what it holds, as JavaScript converts it.
function year(body: Record<string, unknown>): number {
  return Number(body.vehicleYear)
}

export function main(): void {
  const parsed = JSON.parse('{"a": "2019", "b": 2020, "c": null, "d": true, "e": "", "f": [7], "g": {"x": 1}, "h": "12px", "i": [], "j": [1, 2]}') as Record<string, unknown>
  const out: number[] = []
  for (const k of ["a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "missing"]) {
    out.push(Number(parsed[k]))
  }
  console.log(out.map(String).join(","), year({ vehicleYear: "2021" }), year({}))
}
