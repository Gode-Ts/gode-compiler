// Nullable values in template strings and concatenation; a type and a
// function of the same name.

function f(n: number | null, s?: string, b?: boolean): string {
  return `n=${n} s=${s} b=${b} ` + n + "|" + s + (b ?? false)
}
function main1(): void {
  console.log(f(null), f(1.5, "x", true), "v:" + f(2, undefined, false))
}

type Point = { x: number; y: number }
function point(x: number, y: number): Point { return { x, y } }
class Box<T> { constructor(public v: T) {} }
function box<T>(v: T): Box<T> { return new Box(v) }
function main2(): void { console.log(point(1, 2), box(3).v, box("s").v) }

export function main(): void {
  main1()
  main2()
}
