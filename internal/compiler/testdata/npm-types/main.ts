import textcase, { words, count } from "textcase"
import type { Options } from "textcase"
import { pick, dist, mid, later, greet, tools } from "kit"
import type { Point } from "kit"
import legacy from "legacy"
import moment from "moment-lite"
import type { Moment } from "moment-lite"
import Registry, { Tally } from "tally"
import { sumBy, times, each, find, retry, attempt, apply, mapValues, filter, Emitter } from "iter"
import type { Item } from "iter"
import fmtkit, { render } from "fmtkit"
import { twice, count as countChars, flat } from "augkit"
import { first, map, groupBy, pair, identity, times as timesOf, maxBy, compact, wrap, Seq } from "gen"

let seen = 0

function label(i: number): string {
  return "#" + i
}

function flaky(n: number): number {
  if (n < 3) {
    throw new Error("try " + n)
  }
  return n * 100
}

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

  const items: Item[] = [{ name: "a", price: 2 }, { name: "b", price: 5 }, { name: "c", price: 1 }]
  console.log(sumBy(items, (it, i) => it.price * (i + 1)), times(3, label).join(","), times(2, (i) => "x" + i).join(""))
  let joined = ""
  each(["p", "q", "r"], (x, i) => {
    joined += x + i
    seen++
  })
  console.log(joined, seen)
  const cheap = find(items, (it) => it.price < 2)
  console.log(cheap ? cheap.name : "none", find(items, (it) => it.price > 9) === undefined)
  console.log(retry(5, flaky))
  try {
    retry(2, flaky)
  } catch (err) {
    console.log("retry:", err.message)
  }
  console.log(attempt(() => {
    throw new Error("boom")
  }), attempt(() => {}))
  try {
    each(["ok", "bad"], (x) => {
      if (x === "bad") {
        throw new Error("bad item " + x)
      }
    })
  } catch (err) {
    console.log("each:", err.message)
  }
  console.log(apply(), apply((x) => x * 3))
  const nested = sumBy(items, (it) => sumBy([it, it], (j) => j.price))
  console.log(nested, mapValues({ one: 1, two: 2 }, (v, k) => k + "=" + v)["two"])
  console.log(filter(["a", "bb", "c"], (x) => x !== "bb").length)
  let log = ""
  const em = new Emitter().on("sale", (p) => {
    log += p.name + ":" + p.price + " "
  }).on("sale", (p) => {
    log += "!"
  })
  console.log(em.emit("sale", { name: "pen", price: 3 }), em.emit("none", { name: "x", price: 0 }), log)
  em.self((e) => {
    console.log("self", e.emit("sale", { name: "cup", price: 4 }))
  })
  console.log(fmtkit.render(3, (n) => "n=" + n), fmtkit.render(4, ["a", "b", "c"]), render(5), render(6, null))
  const nums = [3, 1, 4]
  const f = first(nums)
  console.log(f !== undefined ? f + 1 : -1, first(["x"]), map(nums, (n, i) => n * 10 + i).join(","))
  const labelled = map(items, (it) => ({ label: it.name.toUpperCase(), double: it.price * 2 }))
  console.log(labelled[1].label, labelled[1].double)
  const groups = groupBy(items, (it) => it.price > 1 ? "big" : "small")
  console.log(groups["big"].length, groups["small"][0].name)
  const pr = pair("k", 7)
  console.log(pr.first + pr.second, identity(true), identity("s").length)
  console.log(timesOf(3, (i) => i % 2 === 0).join(","), timesOf(2, (i) => "n" + i).join("+"))
  const empty: number[] = []
  const best = maxBy(items, (it) => it.price)
  console.log(best !== undefined ? best.name : "none", maxBy(empty, (n) => n) === undefined)
  const w = wrap(5)
  const holes: (number | null)[] = [1, null, 2]
  console.log(compact(holes).length, JSON.stringify(w))
  const seq = new Seq([1, 2, 3])
  console.log(seq.map((x) => "v" + x).join(""), seq.reduce((acc, x) => acc + x, 100))
  console.log(twice(["a", "b"]).join(""), countChars("hello"), flat([1, 2]).length)
}
