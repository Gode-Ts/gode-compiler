// { ...e, at: n } of a discriminated union copies the member e holds.
type Ev = { type: "click"; at: number; x: number } | { type: "key"; at: number; key: string } | { type: "idle"; at: number }
function shift(e: Ev, by: number): Ev { return { ...e, at: e.at + by } }
class Log { last: Ev = { type: "idle", at: 0 } }
export function main(): void {
  const evs: Ev[] = [{ type: "click", at: 1, x: 5 }, { type: "key", at: 2, key: "a" }, { type: "idle", at: 3 }]
  const moved = evs.map((e) => shift(e, 10))
  console.log(moved, evs)
  const l = new Log()
  l.last = { ...moved[1], at: -1 }
  const copy = { ...l.last, at: 99 }
  console.log(l.last, copy, copy.type, JSON.stringify(copy))
  if (copy.type === "key") console.log(copy.key.toUpperCase())
}
