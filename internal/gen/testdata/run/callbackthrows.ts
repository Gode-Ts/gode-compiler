// Calls that can throw inside the callbacks of built-in methods: the error
// leaves the method's call, as in JavaScript.
function parse(s: string): number {
  const n = Number(s)
  if (isNaN(n)) {
    throw new Error("not a number: " + s)
  }
  return n
}

function total(xs: string[]): number {
  return xs.map((s) => parse(s)).reduce((a, b) => a + b, 0)
}

function firstBig(xs: string[]): number {
  const found = xs.find((s) => parse(s) > 10)
  return found !== undefined ? parse(found) : -1
}

function safeTotal(xs: string[]): number {
  let r = 0
  try {
    r = total(xs)
  } catch (e) {
    console.log("caught", e.message)
  }
  return r
}

function nested(rows: string[][]): number[] {
  return rows.map((r) => r.map(parse).reduce((a, b) => a + b, 0))
}

export function main(): void {
  console.log(total(["1", "2", "3"]), firstBig(["4", "12"]))
  console.log(safeTotal(["1", "x", "3"]))
  console.log(nested([["1", "2"], ["3"]]).join(","))
  try {
    nested([["1"], ["2", "y"]])
  } catch (e) {
    console.log("nested", e.message)
  }
  const seen: string[] = []
  try {
    ["5", "z", "6"].forEach((s) => {
      seen.push(s)
      parse(s)
    })
  } catch (e) {
    console.log("forEach stopped after", seen.join(""))
  }
}
