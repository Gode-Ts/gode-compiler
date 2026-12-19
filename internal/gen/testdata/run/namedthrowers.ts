// Functions that throw, taken as values: in an object, a variable, a
// callback; their errors reach the try around the call.
function parse(text: string): number {
  const n = JSON.parse(text) as number
  if (n < 0) {
    throw new Error("negative: " + text)
  }
  return n
}

function check(n: number): void {
  if (n > 10) {
    throw new RangeError("too big")
  }
}

const tools = { parse, check }

function apply(f: (text: string) => number, text: string): number {
  return f(text) * 2
}

export function main(): void {
  console.log(tools.parse("3") + 1)
  const f = parse
  console.log(f("4"), apply(parse, "5"), ["1", "2"].map(parse).join(","))
  try {
    tools.parse("-1")
  } catch (e) {
    console.log("caught", e instanceof Error ? e.message : "?")
  }
  try {
    apply(f, "{")
  } catch (e) {
    console.log("caught", e instanceof SyntaxError)
  }
  try {
    ;["1", "-2"].map(parse)
  } catch (e) {
    console.log("caught", e instanceof Error ? e.message : "?")
  }
  try {
    tools.check(11)
  } catch (e) {
    console.log("caught", e instanceof RangeError, e instanceof Error ? e.message : "?")
  }
  tools.check(1)
  console.log("done")
}
