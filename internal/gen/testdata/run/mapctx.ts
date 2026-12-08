// The objects a map callback returns take the element type expected of
// the result: a return type, an annotation or a parameter.
interface Sale {
  region: string
  units: number
  note?: string
}

function parse(rows: string[]): Sale[] {
  return rows.map((row) => {
    const [region = "", units = "0"] = row.split(",")
    return { region, units: Number(units) }
  })
}

function total(sales: Sale[]): number {
  return sales.reduce((n, s) => n + s.units, 0)
}

export function main(): void {
  const sales = parse(["north,3", "south,5"])
  const doubled: Sale[] = sales.map((s) => ({ region: s.region.toUpperCase(), units: s.units * 2, note: "x2" }))
  console.log(sales, doubled, total(sales.map((s) => ({ region: s.region, units: 1 }))))
  const maybe: Sale[] | null = sales.map((s) => ({ ...s, units: 0 }))
  console.log(maybe)
}
