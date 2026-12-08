// throw in the callbacks of built-in methods: map, filter, forEach, sort,
// replace with a function, nested, caught around the call or inside.
function parseAll(xs: string[]): number[] {
  return xs.map((s) => {
    const n = Number(s)
    if (Number.isNaN(n)) throw new Error(`bad number: ${s}`)
    return n
  })
}
function render(tpl: string, vars: Record<string, string>): string {
  return tpl
    .split("\n")
    .map((line, i) =>
      line.replace(/\{(\w+)\}/g, (_m: string, name: string) => {
        const v = vars[name]
        if (v === undefined) throw new RangeError(`line ${i + 1}: unknown ${name}`)
        return v
      }),
    )
    .join("\n")
}
export function main(): void {
  console.log(parseAll(["1", "2.5"]))
  try {
    parseAll(["1", "x", "y"])
  } catch (e) {
    console.log("caught", (e as Error).message)
  }
  console.log(render("hi {name}\nbye {name}", { name: "ann" }))
  try {
    console.log(render("a {x}\nb {y}", { x: "1" }))
  } catch (e) {
    console.log(e instanceof RangeError, (e as Error).message)
  }
  const safe = ["3", "z", "4"].map((s) => {
    try {
      if (s === "z") throw new Error("zed")
      return Number(s)
    } catch {
      return -1
    }
  })
  console.log(safe)
  let seen = 0
  try {
    ;[1, 2, 3].forEach((n) => {
      seen += n
      if (n === 2) throw new Error("stop at 2")
    })
  } catch (e) {
    console.log((e as Error).message, seen)
  }
}
