interface A { a: number; b?: string }
interface B extends A { c: boolean }
interface C extends Pick<A, "a"> { d: number }
export function main(): void {
  const b: B = { a: 1, c: true }
  const c: C = { a: 2, d: 3 }
  console.log(b, c)
  more()
}
type D = A & { e: string[] }
type E = Omit<B, "b"> & Pick<C, "d">
export function more(): void {
  const d: D = { a: 1, e: ["x"] }
  const e: E = { a: 5, c: false, d: 9 }
  console.log(d, e, JSON.stringify(e), Object.keys(d))
}
