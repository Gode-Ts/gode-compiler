import textcase, { words, count } from "textcase"
import type { Options } from "textcase"
import { pick, dist, mid, later, greet, tools } from "kit"
import type { Point } from "kit"
import legacy from "legacy"
import moment from "moment-lite"
import type { Moment } from "moment-lite"
import Registry, { Tally } from "tally"

function inWeeks(m: Moment, weeks: number): Moment {
  return m.add(weeks, "week")
}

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

  const d = moment(3)
  const e = inWeeks(d.add(2).day(10), 1)
  console.log(d.day(), e.day(), e.format(), e.format("day "), e.weeks, e.isAfter(d), d.isAfter(e))
  console.log(moment().format())
  try {
    e.fail()
  } catch (err) {
    console.log("caught", err.message)
  }
  const t = new Tally("apples", 2).add(3).add(4)
  console.log(t.name, t.total, t.summary().steps, t.reset().add(1).total)
  const reg = new Registry()
  reg.open("x").add(5)
  const found = reg.find("x")
  console.log(reg.size, found ? found.total : -1, reg.find("y") === undefined)
}
