function check(n: number): number {
  if (n < 0) {
    throw new Error("negative: " + n)
  }
  return Math.sqrt(n)
}

function twice(n: number): number {
  return check(n) * 2
}

function safe(n: number): string {
  let out = ""
  try {
    out = "ok " + twice(n)
  } catch (e) {
    out = "caught " + e.message
  }
  return out
}

function rethrow(n: number): number {
  let r = 0
  try {
    r = check(n)
  } catch (e) {
    console.log("rethrowing")
    throw e
  }
  return r
}

export function main(): void {
  console.log(safe(16))
  console.log(safe(-4))
  try {
    twice(-1)
    console.log("not reached")
  } catch (err) {
    console.log("main caught", err.message, String(err))
  }
  try {
    console.log(rethrow(9))
    rethrow(-9)
  } catch (e) {
    console.log("outer", e.message)
  }
}
