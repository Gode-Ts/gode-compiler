// A boolean discriminant, ok: true | ok: false, tells a union's members
// apart: if (r.ok), !r.ok, r.ok === false and ternaries narrow it.
type Result<T> = { ok: true; value: T } | { ok: false; error: string }
function parse(s: string): Result<number> {
  const n = Number(s)
  if (Number.isNaN(n)) return { ok: false, error: `not a number: ${s}` }
  return { ok: true, value: n }
}
function show(r: Result<number>): string {
  if (r.ok) return `value ${r.value}`
  return `error ${r.error}`
}
export function main(): void {
  for (const s of ["12", "x", "3.5"]) {
    const r = parse(s)
    console.log(show(r), r.ok ? r.value * 2 : r.error.length, r)
    if (!r.ok) continue
    console.log("ok", r.value)
  }
  const r = parse("7")
  if (r.ok === false) throw new Error(r.error)
  console.log(r.value + 1, JSON.stringify(r))
}
