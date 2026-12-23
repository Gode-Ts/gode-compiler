// An object literal of a union no property tells apart is of the member
// whose types take the literals it is written with.
type A = { name: string } | { name: number }
type B = { kind: "a"; v: number } | { kind: "a"; v: string; extra?: boolean }

export function main(): void {
  const a: A = { name: 1 }
  const s: A = { name: "uno" }
  console.log(typeof a.name, typeof s.name, a.name, s.name)
  const b: B = { kind: "a", v: "x" }
  const c: B = { kind: "a", v: 2 }
  console.log(typeof b.v, typeof c.v, JSON.stringify([a, s]), JSON.stringify([b, c]))
}
