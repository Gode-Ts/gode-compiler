// An array of class types is an array of unknowns, also in an
// optional property.
class A {}
class B {}
type C = new (...args: any[]) => unknown

interface Reg {
  readonly items?: readonly unknown[]
}

export function main(): void {
  const xs: C[] = [A, B]
  const ys: readonly unknown[] = xs
  const maybe: readonly C[] | undefined = xs
  const r: Reg = { items: maybe ?? [] }
  console.log(ys.length, r.items?.length)
}
