// Arrows kept as values that throw: called directly, through parameters,
// properties and Map entries, caught by the caller's try, retried, and
// arrows returning arrows.

type Rule = { name: string; check: (s: string) => void }

function required(s: string): void {
  if (s === "") throw new Error("required")
}

function runRules(rules: Rule[], value: string): string[] {
  const errors: string[] = []
  for (const r of rules) {
    try {
      r.check(value)
    } catch (e) {
      errors.push(`${r.name}: ${e.message}`)
    }
  }
  return errors
}

function retry(times: number, f: () => number): number {
  let last = ""
  for (let i = 0; i < times; i++) {
    try {
      return f()
    } catch (e) {
      last = e.message
    }
  }
  throw new Error("gave up after " + times + ": " + last)
}

export function main(): void {
  const maxLen = (n: number) => (s: string): void => {
    if (s.length > n) throw new Error(`longer than ${n}`)
  }
  const rules: Rule[] = [
    { name: "req", check: (s) => required(s) },
    { name: "max3", check: maxLen(3) },
    { name: "digits", check: (s) => {
      if (!/^\d*$/.test(s)) throw new Error("not digits")
    } },
  ]
  console.log(runRules(rules, ""), runRules(rules, "12345"), runRules(rules, "ab"), runRules(rules, "12"))
  let calls = 0
  const flaky = (): number => {
    calls++
    if (calls < 3) throw new Error("flaky " + calls)
    return calls * 10
  }
  console.log(retry(5, flaky), calls)
  try {
    retry(2, () => {
      throw new Error("always")
    })
  } catch (e) {
    console.log(e.message)
  }
  const handlers = new Map<string, (x: number) => number>()
  handlers.set("half", (x) => {
    if (x % 2 !== 0) throw new Error("odd " + x)
    return x / 2
  })
  for (const x of [4, 3]) {
    try {
      console.log(handlers.get("half")!(x))
    } catch (e) {
      console.log("handler:", e.message)
    }
  }
  const safe = (f: () => number): number => {
    try {
      return f()
    } catch (e) {
      return -1
    }
  }
  console.log(safe(() => 1), safe(flaky), safe(() => { throw new Error("x") }))
  main0()
}

function parse0(s: string): number {
  const n = Number(s)
  if (Number.isNaN(n)) throw new Error("bad " + s)
  return n
}
const apply0 = (f: (x: number) => number, x: number): number => f(x)
function main0(): void {
  try {
    console.log(["1", "2"].map((s) => parse0(s)))
    console.log(["1", "x"].map((s) => parse0(s)))
  } catch (e) {
    console.log("caught", e.message)
  }
  const check = (n: number): number => {
    if (n < 0) throw new Error("neg")
    return n
  }
  try {
    console.log(check(1), apply0(check, 2), check(-1))
  } catch (e) {
    console.log("caught2", e.message)
  }
}
