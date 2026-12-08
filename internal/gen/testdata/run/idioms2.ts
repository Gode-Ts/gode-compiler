// Static blocks, void 0, for...of over a string, defaults in a destructured parameter.
class Temp {
  static #count = 0
  static { Temp.#count = 10 }
  constructor(public c: number) { Temp.#count++ }
  get f(): number { return this.c * 9 / 5 + 32 }
  static get count(): number { return Temp.#count }
}
interface Opts { retries?: number; verbose?: boolean; name?: string }
function run({ retries = 3, verbose = false, name = "job" }: Opts = {}): string {
  return `${name}:${retries}:${verbose}`
}
export function main(): void {
  const t = new Temp(100)
  console.log(t.f, Temp.count, run(), run({ verbose: true }))
  const [first = "none", ...rest] = "a,b,c".split(",")
  const { length } = rest
  console.log(first, rest, length)
  const n = 1_000_000
  console.log(n.toLocaleString(), 0b1010, 0o17, 0xff, 2 ** 10, 7 % -3, -7 % 3)
  const text = `line1
line2`
  console.log(text.split("\n").length, "a-b-c".replaceAll("-", "+"), " x ".trimStart() + "|")
  try { JSON.parse("{bad") } catch { console.log("bad json") }
  const m = new Map<string, number>()
  m.set("a", 1).set("b", 2)
  console.log([...m.keys()], Array.from(m.values()).reduce((a, b) => a + b), m.size)
  const label = (x: number) => (x > 0 ? "pos" : x < 0 ? "neg" : "zero")
  console.log([-1, 0, 1].map(label), [3, 1, 2].sort().reverse(), [..."héllo"].length)
  let s = ""
  for (const ch of "abc") s = ch + s
  console.log(s, typeof s, void 0, Number.isInteger(5.0), (12.345).toFixed(1), parseInt("08"), Math.max())
}
