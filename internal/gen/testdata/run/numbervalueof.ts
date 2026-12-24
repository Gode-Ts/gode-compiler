// Number(x) of an instance of a class with valueOf(): what valueOf gives,
// read as a number, as a Decimal's string is.
class Decimal {
  constructor(private readonly d: string) {}
  valueOf(): string {
    return this.d
  }
  toString(): string {
    return this.d
  }
}

class Meters {
  constructor(private readonly n: number) {}
  valueOf(): number {
    return this.n
  }
}

interface Row {
  readonly quantity: Decimal
  readonly minimum: Decimal | null
}

export function main(): void {
  const row: Row = { quantity: new Decimal("12.50"), minimum: null }
  console.log(Number(row.quantity) + 1, Number(new Decimal("abc")), Number(new Meters(3)) * 2)
  console.log(row.minimum === null ? 0 : Number(row.minimum))
}
