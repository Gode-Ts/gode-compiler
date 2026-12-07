// finally blocks: after returns, throws, break and continue, with and
// without catch, nested, in async functions, and with nothing to throw.

const events: string[] = []

function risky(n: number): number {
  if (n < 0) throw new Error("negative " + n)
  return n * 2
}

function withFinally(n: number): number {
  try {
    events.push("start " + n)
    return risky(n)
  } finally {
    events.push("cleanup " + n)
  }
}

function catchFinally(n: number): string {
  let state = "init"
  try {
    state = "ran " + risky(n)
  } catch (e) {
    state = "caught " + e.message
    return state
  } finally {
    events.push("finally " + state)
  }
  return state + "!"
}

function loopFinally(xs: number[]): number {
  let total = 0
  for (const x of xs) {
    try {
      if (x === 0) continue
      if (x > 50) break
      total += x
    } finally {
      events.push("after " + x)
    }
  }
  return total
}

function pure(): string {
  let s = "a"
  try {
    s += "b"
  } finally {
    s += "c"
  }
  return s
}

function rethrows(n: number): number {
  try {
    try {
      return risky(n)
    } finally {
      events.push("inner " + n)
    }
  } catch (e) {
    events.push("outer caught " + e.message)
    return -1
  } finally {
    events.push("outer " + n)
  }
}

async function asyncFinally(ok: boolean): Promise<string> {
  try {
    if (!ok) throw new Error("bad")
    return "fine"
  } finally {
    events.push("async done " + ok)
  }
}

export async function main(): Promise<void> {
  console.log(withFinally(3))
  try {
    withFinally(-1)
  } catch (e) {
    console.log("main caught", e.message)
  }
  console.log(catchFinally(2), catchFinally(-2))
  console.log(loopFinally([1, 0, 2, 99, 3]), pure())
  console.log(rethrows(4), rethrows(-4))
  console.log(await asyncFinally(true))
  try {
    await asyncFinally(false)
  } catch (e) {
    console.log("async caught", e.message)
  }
  console.log(events)
}
