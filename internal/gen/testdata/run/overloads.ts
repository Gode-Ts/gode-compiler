// Overload signatures before an implementation; flat() of an array of
// tuples, of one element type or of primitive ones.
interface Point {
  x: number
  y: number
}

function pad(s: string): string
function pad(s: string, width: number): string
function pad(s: string, width?: number, fill?: string): string {
  return s.padStart(width ?? 8, fill ?? ".")
}

export function main(): void {
  console.log(pad("a"), pad("bc", 4))
  const boxes: [Point, Point][] = [[{ x: 1, y: 2 }, { x: 3, y: 4 }], [{ x: -1, y: 0 }, { x: 0, y: 9 }]]
  const all = boxes.flat()
  console.log(all.map((p) => p.x), all.length)
  const pairs: [string, number][] = [["a", 1], ["b", 2]]
  const flat = pairs.flat()
  console.log(flat, flat.filter((v) => typeof v === "number"))
  console.log(Object.entries({ w: 2, h: 3 }).flat())
}
