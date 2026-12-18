// The npm package uuid, which Go backs: v3 and v5 are what Node gives;
// v4 and v7 are checked by their shape, and v7 by its order. uuid.out is
// what uuid 11.1.1 prints under Node (the test runs offline).
import { v3, v4, v5, v7, validate, version, NIL, MAX } from "uuid"

function shape(id: string): string {
  return id.length + " v" + version(id) + " " + validate(id)
}

export function main(): void {
  console.log(v5("zentra", v5.DNS), v5("https://example.com/a", v5.URL), v3("zentra", v3.DNS))
  console.log(v5("hola", "1b671a64-40d5-491e-99b0-da01ff1f3341"), v3("", v5.URL), v5("ñandú ☃", v5.DNS))
  console.log(shape(v4()), shape(v7()), NIL, MAX, validate(NIL), validate(MAX))
  const xs: unknown[] = ["", "nope", 42, null, undefined, "123E4567-E89B-12D3-A456-426614174000", "123e4567-e89b-92d3-a456-426614174000", "123e4567-e89b-12d3-c456-426614174000"]
  console.log(xs.map((x) => validate(x)).join(","))
  console.log(version("123e4567-e89b-12d3-a456-426614174000"), version(NIL), version(MAX))
  try {
    version("x")
  } catch (e) {
    console.log(e instanceof TypeError, e instanceof Error ? e.message : "")
  }
  try {
    v5("a", "not-a-namespace")
  } catch (e) {
    console.log(e instanceof TypeError)
  }
  const ids: string[] = []
  for (let i = 0; i < 2000; i++) ids.push(v7())
  const sorted = [...ids].sort()
  console.log(ids.every((id, i) => id === sorted[i]), new Set(ids).size)
  const t = parseInt(v7().replace(/-/g, "").slice(0, 12), 16)
  console.log(Math.abs(Date.now() - t) < 5000)
}
