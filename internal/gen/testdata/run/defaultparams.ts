// Default parameter values: literals, objects, expressions of earlier
// parameters, explicit undefined, async functions, methods and
// parameter properties.

type Options = { sep: string; upper: boolean }

const DEFAULT_SEP = ", "

function greet(name: string, greeting = "Hello", times: number = 1): string {
  return `${greeting}, ${name}${"!".repeat(times)}`
}

function join(items: string[], opts: Options = { sep: DEFAULT_SEP, upper: false }): string {
  const s = items.join(opts.sep)
  return opts.upper ? s.toUpperCase() : s
}

function range(start: number, end: number = start + 5, step = 1): number[] {
  const out: number[] = []
  for (let i = start; i < end; i += step) out.push(i)
  return out
}

function tally(xs: number[] = [], seen = new Set<number>()): number {
  for (const x of xs) seen.add(x)
  return seen.size
}

function parse(s: string, radix = 10): number {
  const n = parseInt(s, radix)
  if (Number.isNaN(n)) throw new Error(`bad number: ${s}`)
  return n
}

async function delayed(v: string, label = "v"): Promise<string> {
  return `${label}=${v}`
}

class Vec {
  constructor(public x = 0, public y = 0) {}
  scale(k = 2): Vec {
    return new Vec(this.x * k, this.y * k)
  }
}

export async function main(): Promise<void> {
  console.log(greet("ana"), greet("bob", "Hi"), greet("cy", "Yo", 3), greet("di", undefined, 2))
  console.log(join(["a", "b"]), join(["a", "b"], { sep: "-", upper: true }))
  console.log(range(2), range(1, 4), range(0, 10, 3))
  console.log(tally(), tally([1, 2, 2]), tally([3], new Set([1, 2])))
  console.log(parse("42"), parse("ff", 16))
  try {
    parse("zz")
  } catch (e) {
    console.log(e.message)
  }
  console.log(await delayed("x"), await delayed("y", "w"))
  console.log(new Vec(), new Vec(3), new Vec(1, 2).scale(), new Vec(1, 1).scale(5))
  const f = greet
  console.log(f("eve"), ["a", "b"].map((n) => greet(n, "Hey")))
}
