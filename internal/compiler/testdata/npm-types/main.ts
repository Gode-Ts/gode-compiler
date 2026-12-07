import textcase, { words, count } from "textcase"
import type { Options } from "textcase"
import { pick, dist, mid, later, greet, tools } from "kit"
import type { Point } from "kit"
import legacy from "legacy"

export async function main(): Promise<void> {
  const o: Options = { upper: true }
  console.log(textcase("hello  big world"), textcase("a b", o), textcase("a b", { sep: "-" }))
  console.log(words(" x y z ").length, count("a bb a ccc", { min: 1 })["a"] ?? 0)
  console.log(pick(["p", "q"]), pick(["p", "q"], 1))
  const a: Point = { x: 0, y: 0 }
  const b: Point = { x: 3, y: 4 }
  const m = mid(a, b)
  console.log(dist(a, b), m.x, m.y, m.label ?? "-")
  console.log(await later(41))
  console.log(greet("Ana"), greet("Bo", "!"))
  console.log(tools.twice(21))
  console.log(legacy(3.14159))
}
