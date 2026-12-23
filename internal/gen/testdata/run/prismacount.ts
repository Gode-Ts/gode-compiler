// Fields whose Go names clash (_count and count, as Prisma's where inputs).
interface WhereInput {
  _count?: number
  count?: number
  id?: string
}

function describe(w: WhereInput): string {
  return `${w._count ?? "-"} ${w.count ?? "-"} ${w.id ?? "-"}`
}

export function main(): void {
  const w: WhereInput = { _count: 2, count: 5 }
  console.log(describe(w), JSON.stringify(w))
  w.count = 9
  console.log(describe(w), JSON.stringify({ ...w, id: "x" }))
}
