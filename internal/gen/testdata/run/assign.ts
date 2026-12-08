// Object.assign(target, { ... }) as a statement: every value first, then
// the properties set.
interface Pt {
  x: number
  y: number
  label?: string
}
class Sprite {
  x = 0
  y = 0
  visible = true
  constructor(opts: { x: number; y: number }) {
    Object.assign(this, { x: opts.x, y: opts.y })
  }
  move(dx: number): void {
    Object.assign(this, { x: this.x + dx, visible: this.x + dx >= 0 })
  }
}
export function main(): void {
  const p: Pt = { x: 1, y: 2 }
  Object.assign(p, { x: p.y, y: p.x }, { label: "swapped" })
  const counts: Record<string, number> = {}
  for (const w of ["a", "b", "a"]) Object.assign(counts, { [w]: (counts[w] ?? 0) + 1 })
  const s = new Sprite({ x: 3, y: 4 })
  s.move(-5)
  console.log(p, counts, s)
}
