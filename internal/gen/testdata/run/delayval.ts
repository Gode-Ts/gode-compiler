// Timer promises that resolve to a value: function delay(ms, v) {
// return new Promise((r) => setTimeout(() => r(v), ms)) }, generic or not,
// as a function or an arrow; the value is read when the timer fires.
function delay<T>(ms: number, value: T): Promise<T> {
  return new Promise((resolve) => setTimeout(() => resolve(value), ms))
}
function later(ms: number): Promise<string> {
  return new Promise((resolve) => {
    setTimeout(() => resolve(`after ${ms}`), ms)
  })
}
const tick = (n: number): Promise<number> => new Promise((r) => setTimeout(() => r(n + 1), 1))
let counter = 0
function snapshot(): Promise<number> {
  return new Promise((r) => setTimeout(() => r(counter), 5))
}
export async function main(): Promise<void> {
  const a = await delay(3, "x")
  const b = await delay(1, { ok: true })
  console.log(a, b.ok, await later(2), await tick(41))
  counter = 7
  console.log(await snapshot())
}
