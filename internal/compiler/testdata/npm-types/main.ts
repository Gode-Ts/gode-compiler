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
import { render as fill, encode, sortWith, Formatter, join, list, defaults, print, headings, keys, style, tag, choose, each as eachOf, lookup, revive, pluck, rank } from "optkit"
import type { EncodeOptions, Heading } from "optkit"
import { twice, count as countChars, flat } from "augkit"
import { prop, column, pick as pickKeys, omit, has, keysOf, where, patch, describe, settled, indexBy } from "keykit"
import { chain } from "chainkit"
import { shift, latest, length, days, isDay, stamp, soon } from "datekit"
import { partition, toPairs, fromPairs, zip as zipPairs, stats, span, findBy, mapAll, initial, nth, blank, decode, loose, tidy, yell } from "pairkit"
import { isText, isCount, isNil, keep, head, unwrap, wrapIt, peel, must } from "guardkit"
import { box, unbox, zip, leaf, depth, List, listOf, Stack, Cache } from "boxkit"
import type { Box as BoxOf } from "boxkit"
import plugkit from "plugkit"
import { makeCard } from "cardkit"
import type { Card } from "cardkit"
import { createCard, completeCard, cardStatus, openCards } from "cardflow"
import { succeed, fail, isOk, emptyResult } from "resultkit"
import type { Envelope, Result, Json } from "resultkit"
import { note, tagged, describeNote, summary, Title } from "srckit"
import type { Note } from "srckit"
import ago from "plugkit/plugin/ago.js"
import "plugkit/plugin/hello.js"
import { executePaginatedQuery, guarded, afterAll } from "pagekit"

// A plugin and settings, for every JavaScript runtime.
plugkit.extend(ago, { suffix: " atrás" })
plugkit.use({ unit: "s" })

// A result of a package, told apart by ok: narrowed as the program's own.
function describeResult(r: Result<Json>): string {
  if (r.ok) {
    return "ok " + JSON.stringify(r.data) + " " + r.warnings.length
  }
  return "fail " + r.error.code + ": " + r.error.message
}

function isPet(p: Pet | null): p is Pet {
  return p !== null
}

function isWord(v: unknown): v is string {
  return typeof v === "string" && v.length > 1
}

function describeValue(v: unknown): string {
  if (isText(v)) {
    return "text:" + v.toUpperCase()
  }
  if (isCount(v)) {
    return "count:" + (v + 1)
  }
  if (isWord(v)) {
    return "never"
  }
  return isNil(v) ? "nil" : "other"
}
import { first, map, groupBy, pair, identity, times as timesOf, maxBy, compact, wrap, Seq } from "gen"

let seen = 0

function label(i: number): string {
  return "#" + i
}

function shout(h: Heading): string {
  return h.text.toUpperCase() + "!"
}

function byQty(p: { name: string; qty: number }): number {
  return -p.qty
}

interface Pet {
  name: string
  legs: number
  tags: string[]
}

interface Member {
  name: string
  age: number
  active: boolean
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
  console.log(textcase("hello  big world"), textcase("a b", o), textcase("a b", { sep: "-" }), textcase("a b c", "+"))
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
  // Static methods, called on the class.
  const of = Tally.of("pears", 5).add(1)
  console.log(of.total, Tally.of("kiwis").total, Tally.describe(of.summary()), Tally.describe(of.summary(), "peras"))
  const made = Registry.create()
  made.open("y")
  console.log(made.size)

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
  // The package's key order: "z", then the index "7" moves first.
  console.log(Object.keys(groupBy(["a", "dd", "bbb", "c"], (w) => (w.length === 1 ? "z" : w.length === 2 ? "m" : "7"))).join(","), JSON.stringify(groupBy(["x", "yy"], (w) => (w === "x" ? "q" : "b"))))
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
  console.log(fill("{a}-{b}", { escape: (s) => "<" + s + ">" }), fill("{x}", { upper: true }), fill("{y}"))
  const scores: Record<string, number> = { a: 1, b: 2, c: 3 }
  let calls = 0
  const opts: EncodeOptions = {
    prefix: "?",
    sort: (a, b) => (a < b ? 1 : a > b ? -1 : 0),
    filter: (k, v) => {
      calls++
      return v > 1 || k === "a"
    },
    hooks: { key: (k) => k.toUpperCase() },
  }
  console.log(encode(scores, opts), calls, encode(scores, { filter: null }), encode(scores))
  console.log(sortWith(["pear", "fig", "apple"], { compare: (a, b) => a.length - b.length }).join(","))
  const fmt = new Formatter({ digits: 1, format: (n, d) => Math.round(n * 10) / 10 + "!" + d })
  console.log(fmt.format(3.14159), fmt.describe(), new Formatter({}).format(2))
  console.log(join(["a", "b"], { sep: "+", end: ".", map: (s) => s + s }), list(["x", "y", "z"], { limit: 2, end: "!", map: (s) => "<" + s + ">" }), defaults({ map: (s) => s.toUpperCase() }))
  const doc = "# Hola\nmundo\n## Chau"
  console.log(print(doc), print(doc, { renderer: null }))
  console.log(print(doc, { renderer: { heading: (h) => "[" + h.depth + ":" + h.text + "]", text: (t, last) => (last ? t : t.toUpperCase()) } }))
  console.log(print(doc, { renderer: { heading: (h) => (h.depth > 1 ? false : "[" + h.text + "]"), text: (t) => false } }))
  console.log(print(doc, {
    renderer: {
      heading: (h) => {
        if (h.depth === 1) {
          return false
        }
        return "{" + h.text + "}"
      },
    },
  }), print(doc, { renderer: { heading: shout } }))
  const hs = headings(doc)
  console.log(hs.length, hs[1].depth, hs[1].text)
  const counts: Record<string, number> = { a: 1, b: 2, c: 3 }
  console.log(keys(counts), keys(counts, { sortKeys: true }), keys(counts, { sortKeys: (x, y) => (x < y ? 1 : -1), format: (k, v) => k + "=" + v }))
  console.log(style("hi", { bold: true }), style("yo", { italic: true, bold: false }))
  const picked = choose(["a", "b", "c", "d"], (s, i) => {
    if (i === 0) {
      return "skip"
    }
    if (s === "c") {
      return null
    }
    return i === 1 ? 3 : "keep"
  })
  console.log(picked, eachOf(["x", "y"], (s) => {}))
  console.log(lookup(["a", "b"], (k) => (k === "a" ? "A" : undefined)), lookup(["c"], (k) => undefined))
  const abc: Record<string, number> = { a: 1, b: 2, c: 3 }
  console.log(revive(abc, (k, v) => {
    if (k === "a") {
      return null
    }
    return k === "b" ? undefined : v
  }))
  const people: Record<string, string>[] = [{ city: "Rosario", name: "ana" }, { city: "Lima", name: "bo" }]
  const field = "city"
  console.log(pluck(people, "name").join(","), pluck(people, field).join(","), pluck(people, (p) => p.name + "@" + p.city).join(","))
  const stock = [{ name: "pen", qty: 3 }, { name: "ink", qty: 9 }, { name: "cap", qty: 1 }]
  const names = (xs: { name: string; qty: number }[]) => xs.map((x) => x.name).join(",")
  console.log(names(rank(stock, "name")), names(rank(stock, (p) => p.qty)), names(rank(stock, byQty)), names(rank(stock)), rank([3, 1, 2], null).join(""))
  console.log(revive(abc, (k, v) => (typeof v === "number" ? v * 10 : v)), revive(abc, (k, v) => (v === 2 ? undefined : k)))
  const mem: Member = { name: "ana", age: 31, active: true }
  const members: Member[] = [mem, { name: "bo", age: 27, active: false }]
  const nm: string = prop(mem, "name")
  const ageKey = "age"
  console.log(nm, prop(mem, ageKey) + 1, prop(mem, "active") ? "on" : "off", column(members, "age").join(","), column(members, "name").join("|"))
  const picked2 = pickKeys(mem, "name", "age")
  console.log(picked2.name, picked2.age, JSON.stringify(picked2))
  const rest = omit(mem, "active")
  console.log(JSON.stringify(rest), rest.age, has(mem, "age"), keysOf(mem).join(","))
  const pets: Pet[] = [{ name: "rex", legs: 4, tags: ["dog"] }, { name: "tweety", legs: 2, tags: [] }, { name: "tom", legs: 4, tags: ["cat"] }]
  console.log(where(pets, { legs: 4 }).map((p) => p.name).join(","), where(pets, { legs: 4, name: "tom" }).length, where(pets, {}).length)
  console.log(indexBy([4, 9, 16], (x) => x === 9), indexBy(pets, { name: "tom" }), indexBy(pets, (p) => p.legs === 2))
  const older = patch(mem, { age: 40 })
  console.log(older.name, older.age, mem.age, describe("hi").text, describe(7).value + 1, settled())
  console.log(tag(1), tag(2, { label: "n" }), tag(3, { label: (n) => "<" + n * 2 + ">" }), tag(4, { label: null }))

  // Generic interfaces and classes, instantiated by each use.
  const bx = box(5)
  const hi: BoxOf<string> = box("hi")
  console.log(bx.value + 1, bx.history.length, unbox(hi).toUpperCase(), unbox(box(true)), unbox({ value: 2, history: [] }) * 3)
  const zipped = zip([1, 2], ["a", "b"])
  console.log(zipped[0].left + 1, zipped[1].right.toUpperCase(), JSON.stringify(zipped))
  const tree = leaf("root", leaf("a"), leaf("b", leaf("c")))
  console.log(depth(tree), tree.children[1].children[0].value)
  const nlist = new List([1, 2, 3])
  const labels = nlist.map((x) => "n" + x).push("end")
  console.log(nlist.size, nlist.get(0) + 1, labels.toArray().join(","), labels.filter((s) => s.length > 2).size)
  const head0 = nlist.first()
  console.log(head0 !== undefined ? head0.value * 10 : -1, listOf("p", "q").map((s, i) => s + i).toArray().join(""))
  const wstack = new Stack<string>()
  wstack.push("x")
  wstack.push("y")
  const nstack: Stack<number> = new Stack()
  nstack.push(7)
  const top = wstack.pop()
  const n7 = nstack.pop()
  console.log(top !== undefined ? top.toUpperCase() : "", n7 !== undefined ? n7 + 1 : 0, wstack.size, nstack.pop() === undefined)
  const lru = new Cache<string, number>({ max: 2 })
  lru.set("a", 1).set("b", 2).set("c", 3)
  const b2 = lru.get("b")
  const aged = new Cache<number, boolean>({ ttl: 10 })
  console.log(lru.get("a") === undefined, b2 !== undefined ? b2 * 2 : 0, lru.limit, aged.set(1, true).get(1), aged.limit)

  // Type guards: from npm and the program's own, as conditions and as
  // callbacks that pick the elements' type.
  console.log(describeValue("hi"), describeValue(41), describeValue(null), describeValue(true))
  const maybe: Pet | null = pets.length > 0 ? pets[0] : null
  if (isPet(maybe)) {
    console.log(maybe.name)
  }
  const tagLabel: string | null = pets.length > 5 ? "many" : null
  if (!isNil(tagLabel)) {
    console.log(tagLabel.length)
  } else {
    console.log("no label")
  }
  const mixed: unknown[] = ["a", 1, "bb", 2, true]
  const texts = keep(mixed, (v): v is string => isText(v))
  const nums2 = keep(mixed, (v, i): v is number => typeof v === "number" && i > 0)
  const big = keep([1, 5, 9], (n) => n > 4)
  console.log(texts.map((t) => t.toUpperCase()).join(""), nums2.reduce((a, b) => a + b, 0), big.join(","), keep(mixed, isWord).length)

  // infer: the element of an array, a property, a generic interface's
  // argument; a nullable type distributed over null.
  console.log(head(["x", "y"]).toUpperCase(), head([3, 4]) * 2, unwrap({ data: 5 }) + 1, unwrap("plain").length)
  const lone: Pet = { name: "w", legs: 0, tags: [] }
  const peeled = peel(wrapIt(lone))
  console.log(peeled.name, peel(7) + 1, must(tagLabel === null ? "set" : tagLabel).toUpperCase())

  // Tuples from and to packages: destructured, indexed, in arrays.
  const [adults, kids] = partition(members, (m) => m.age >= 18)
  console.log(adults.length, kids.length, JSON.stringify(partition([1, 2, 3, 4], (n) => n % 2 === 0)))
  const [wordList, others] = partition(mixed, (v): v is string => isText(v))
  console.log(wordList.map((w) => w.toUpperCase()).join("-"), others.length)
  const weights: Record<string, number> = { b: 2, a: 1 }
  const pairs = toPairs(weights)
  const ks: string[] = []
  for (const [k, v] of pairs) {
    ks.push(k + "=" + v * 10)
  }
  console.log(ks.join("&"), JSON.stringify(fromPairs([["x", true], ["y", false]])), pairs[0][1] + 1)
  const zipped2 = zipPairs(["a", "b", "c"], [1, 2])
  const tail = zipped2[2][1]
  console.log(zipped2.length, zipped2[1][0], tail === undefined ? -1 : tail)
  const [mn, mx, avg] = stats([3, 9, 6])
  const sp = span("a-b-c", "-")
  const sp2 = span("abc", "b")
  console.log(mn, mx, avg, sp[0], sp[1] !== undefined ? sp[1] : -1, sp2.length, JSON.stringify(sp2))
  const byKey = findBy(members, ["age", 31])
  const byFn = findBy(members, (m) => m.name === "bo")
  console.log(byKey !== undefined ? byKey.name : "none", byFn !== undefined ? byFn.age : -1, findBy(members, ["name", "zed"]) === undefined)

  // npm functions passed by name: called with the arguments they take, a
  // guard carried over; and the overload of blank that returns undefined
  // left out.
  const [texts2, rest2] = partition(mixed, isText)
  const counted = keep(mixed, isCount)
  console.log(texts2.length, rest2.length, counted.join("+"), mapAll(["ana", "bo"], initial).join(""), mapAll(["ana", "bo"], nth).join(","), blank(5))
  // npm calls inside built-in callbacks, also within an npm callback.
  const inits = ["ana", "bo"].map(initial)
  const nested2 = mapAll([["x", "yz"]], (row) => row.map((w) => nth(w, 0)).join(""))
  console.log(inits.join(""), ["ana", "bo"].filter(isText).length, nested2.join(","), mixed.filter(isText).map((t) => t.length).join(""))
  // A type parameter only the result mentions: named by the call, or its
  // default.
  const decoded = decode<Member>('{"name":"zoe","age":40,"active":true}')
  const looseVal = decode('{"k":[1,2]}')
  console.log(decoded.name, decoded.age + 1, JSON.stringify(looseVal))
  // unknown values inside declared types keep their keys' order.
  console.log(JSON.stringify(loose()))
  // Chains whose methods return types picked by conditional types.
  const adultNames = chain(members).filter((m) => m.age >= 18).map((m) => m.name).value()
  const firstMember = chain(members).first().value()
  const firstName = chain(members).map("name").first().value()
  console.log(adultNames.join(","), chain(members).size().value(), firstMember !== undefined ? firstMember.name : "none", firstName, chain(members).first().keys().value().join(""))
  // Dates cross as JavaScript Dates, alone, in arrays, in objects and as unknown.
  const d0 = new Date(Date.UTC(2024, 1, 28))
  const week = days({ start: d0, end: shift(d0, 3) })
  console.log(shift(d0, 2).toISOString(), latest([d0, shift(d0, -1), shift(d0, 5)]).toISOString(), length({ start: d0, end: shift(d0, 10) }))
  console.log(week.length, week[3].getUTCDate(), isDay(d0), isDay(new Date("x")), isDay("2024"), stamp({ label: "go", when: d0 }), soon().when.getUTCFullYear())
  // A result of different kinds is unknown; export * from "./extra.ts".
  const t1 = tidy("  hi ")
  const t2 = tidy("   ")
  console.log(typeof t1 === "string" ? t1.length : -1, t2 === false, yell("go"))
  // Members a plugin added, and the function's namespace.
  console.log(plugkit(5).ago(), plugkit(2).until(plugkit(9)), plugkit.label(plugkit(3)), plugkit().format())
  // A type one package takes from another is the same type.
  const cards: Card[] = [createCard("1", "  uno "), makeCard("2", "dos")]
  cards[0] = completeCard(cards[0])
  const third: Card = completeCard(makeCard("3", "tres"))
  for (const c of cards) console.log(c.id, c.title, c.done, cardStatus(c))
  console.log(third.done, cardStatus(third), openCards(cards).length)
  // A union of objects told apart by ok, over a recursive JSON type
  // (unknown): typed, narrowed, passed back to the package as a Result<Json>.
  const env: Envelope = succeed({ open: openCards(cards).length, ids: cards.map((c) => c.id) })
  const failed = fail("cards.none", "No hay tarjetas.")
  console.log(JSON.stringify(succeed({ cards })), JSON.stringify(env))
  console.log(isOk(env), isOk(failed), JSON.stringify(failed), JSON.stringify(emptyResult))
  console.log(describeResult(env), describeResult(failed), describeResult(succeed("x", ["w"])))
  if (!failed.ok) console.log(failed.error.code.toUpperCase(), failed.warnings.length)
  const one = succeed({ title: "uno", done: false })
  if (one.ok) console.log(one.data.title.length, one.data.done)
  // An imported const is narrowed as a local is.
  if (emptyResult.ok) console.log(Object.keys(emptyResult.data).length, emptyResult.warnings.length)
  if (!emptyResult.ok) console.log("never", emptyResult.error.code)
  const raw: unknown = succeed("x", ["w"])
  console.log(typeof raw === "string", JSON.stringify(raw))
  // A package of TypeScript sources, typed from them.
  const n: Note = tagged(tagged(note("  revisar contrato "), "api"), "zentra")
  console.log(describeNote(n), n.tags.length, n.tags[1].name, JSON.stringify(summary(n)))
  const title = Title.create("  mi tarea ")
  console.log(title.value, Title.create("x", "Etiqueta").upper())
  await asyncCallbacks()
}

// Async callbacks a package awaits: each gets a promise, settled with
// what the program's async function returns or throws.
const pageRows = [{ id: 1 }, { id: 2 }, { id: 3 }]

class PageStore {
  async count(): Promise<number> {
    return pageRows.length
  }

  async findMany(args: { skip: number; take: number }): Promise<{ id: number }[]> {
    return pageRows.slice(args.skip, args.skip + args.take)
  }
}

async function failing(): Promise<string> {
  throw new Error("sin datos")
}

async function asyncCallbacks(): Promise<void> {
  const store = new PageStore()
  const page = await executePaginatedQuery({
    count: () => store.count(),
    findMany: ({ skip, take }) => store.findMany({ skip, take }),
    page: 2,
    pageSize: 2,
  })
  console.log(page.total, page.records.map((r) => r.id).join(","))
  console.log(await guarded(async () => "listo"), await guarded(() => failing()))
  const seen: number[] = []
  const n = await afterAll(3, async (i) => {
    seen.push(i * 10)
  })
  console.log(n, seen.join(","))
}
