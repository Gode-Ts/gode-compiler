// null and undefined held in unknown values: Go holds undefined as nil and
// null as godeNull, and each prints, compares and serializes as Node does.
interface Opt { a?: string; b: string | null }

function show(label: string, v: unknown): void {
  console.log(label, typeof v, v === undefined, v === null, v == null, String(v), JSON.stringify(v), JSON.stringify({ v }), JSON.stringify([v]))
  console.log(label, v)
  console.log(label, v ?? "dflt", v ? "truthy" : "falsy")
}

function pass(v?: string): unknown {
  return v
}

export function main(): void {
  show("undef", undefined)
  show("null", null)
  const o: Opt = { b: null }
  show("field", o.a)
  show("nullfield", o.b)
  show("param", pass())
  const r: Record<string, unknown> = { x: undefined, y: null }
  console.log(JSON.stringify(r), Object.keys(r).length, r.x === undefined, r.y === null, r.z === undefined)
  const xs: unknown[] = [undefined, null, 1]
  console.log(xs, JSON.stringify(xs), xs.map((x) => typeof x).join(","))
  const u: unknown = JSON.parse('{"a":null}')
  console.log(typeof (u as Record<string, unknown>).a, (u as Record<string, unknown>).b === undefined)
}
