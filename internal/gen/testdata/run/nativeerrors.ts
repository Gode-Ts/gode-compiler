// RangeError, TypeError and the other native errors: new, throw, catch,
// instanceof, name and message.
function check(n: number): number {
  if (n < 0) throw new RangeError(`negative: ${n}`)
  if (Number.isNaN(n)) throw new TypeError("not a number")
  if (n > 100) throw new Error("too big")
  return n
}
class Account {
  private _balance = 0
  get balance(): number {
    return this._balance
  }
  set balance(v: number) {
    if (v < 0) throw new RangeError("balance must be positive")
    this._balance = v
  }
}
function main1(): void {
  for (const n of [1, -2, NaN, 500]) {
    try {
      console.log("ok", check(n))
    } catch (e) {
      if (e instanceof RangeError) console.log("range:", e.message, e.name)
      else if (e instanceof TypeError) console.log("type:", e.message, String(e))
      else if (e instanceof Error) console.log("other:", e.name, e.message, e instanceof RangeError)
    }
  }
  const a = new Account()
  a.balance = 5
  try {
    a.balance = -1
  } catch (e) {
    console.log(e instanceof RangeError, (e as Error).message, a.balance)
  }
  const err = new SyntaxError("bad token")
  console.log(err.name, err.message, `${err}`, err instanceof SyntaxError, err instanceof URIError)
}
function main2(): void {
  const bad = ["{", "[1,]", "%E0%A4%A", "(", "nope"]
  try {
    JSON.parse(bad[0]!)
  } catch (e) {
    console.log(e instanceof SyntaxError, (e as Error).name, (e as Error).message)
  }
  try {
    decodeURIComponent(bad[2]!)
  } catch (e) {
    console.log(e instanceof URIError, e instanceof SyntaxError, (e as Error).name, (e as Error).message)
  }
  try {
    console.log(new RegExp(bad[3]!).source)
  } catch (e) {
    console.log(e instanceof SyntaxError, (e as Error).name)
  }
  try {
    new Date(NaN).toISOString()
  } catch (e) {
    console.log(e instanceof RangeError, String(e))
  }
}
export function main(): void {
  main1()
  main2()
}
