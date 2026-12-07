// return, break and continue inside try blocks: nested tries, loops
// inside tries inside loops, do...while, switch, void and async functions.

function parseOr(s: string, fallback: number): number {
  try {
    const v = JSON.parse(s)
    if (typeof v === "number") return v
    return fallback
  } catch (e) {
    return -1
  }
}

function firstValid(items: string[]): string {
  for (const it of items) {
    try {
      if (it === "") continue
      if (it === "stop") break
      const n = JSON.parse(it)
      if (typeof n === "number" && n > 10) return `big ${n}`
    } catch (e) {
      console.log("skip", it)
      continue
    }
    console.log("checked", it)
  }
  return "none"
}

function nested(a: number): string {
  try {
    try {
      if (a === 1) return "inner"
      if (a === 2) throw new Error("boom")
    } catch (e) {
      if (a === 2) return "caught " + e.message
    }
    if (a === 3) return "outer"
  } catch (e) {
    return "never"
  }
  return "end"
}

function loopNested(xs: number[]): number {
  let sum = 0
  for (const x of xs) {
    try {
      for (let i = 0; i < 3; i++) {
        try {
          if (i === x) continue
          if (x < 0) break
          if (x > 100) return sum
          sum += i
        } catch (e) {
          sum = -1000
        }
      }
    } catch (e) {
      sum = -2000
    }
  }
  return sum
}

function voidReturn(flag: boolean): void {
  try {
    if (flag) return
    console.log("not returned")
  } catch (e) {
    console.log("caught")
  }
  console.log("after")
}

async function fetchish(n: number): Promise<string> {
  try {
    if (n > 0) return "positive"
    throw new Error("non-positive")
  } catch (e) {
    return "err: " + e.message
  }
}

function doWhile(): number {
  let i = 0
  let hits = 0
  do {
    i++
    try {
      if (i % 2 === 0) continue
      hits++
    } catch (e) {
      hits = -1
    }
  } while (i < 7)
  return hits
}

function inSwitch(k: string): string {
  let out = ""
  for (const c of k.split("")) {
    switch (c) {
      case "a":
        try {
          if (out.length > 2) return out + "!"
          out += "A"
        } catch (e) {
          out += "?"
        }
        break
      default:
        out += c
    }
  }
  return out
}

export async function main(): Promise<void> {
  console.log(parseOr("5", 0), parseOr('"x"', 9), parseOr("{", 0))
  console.log(firstValid(["", "3", "x{", "42", "7"]), firstValid(["1", "stop", "99"]))
  console.log(nested(1), nested(2), nested(3), nested(4))
  console.log(loopNested([0, 1, 2]), loopNested([5, -1, 1]), loopNested([1, 200, 0]))
  voidReturn(true)
  voidReturn(false)
  console.log(await fetchish(1), await fetchish(0))
  console.log(doWhile(), inSwitch("xaya"), inSwitch("aaaaa"))
}
