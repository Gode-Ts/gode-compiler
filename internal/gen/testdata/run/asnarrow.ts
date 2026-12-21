interface RideRow {
  id: string
  driverId: string | null
  createdAt: Date
}

interface PendingRow extends RideRow {
  passenger: { id: string; fullName: string }
}

function load(): { id: string; driverId: string | null; createdAt: Date; skippedAt: Date | null }[] {
  return [{ id: "r1", driverId: null, createdAt: new Date(0), skippedAt: null }]
}

function loadOne(): { id: string; driverId: string | null; createdAt: Date; skippedAt: Date | null; passenger: { id: string; fullName: string; phone: string } } | null {
  return { id: "r2", driverId: "d1", createdAt: new Date(1000), skippedAt: new Date(2000), passenger: { id: "p1", fullName: "Ana", phone: "1" } }
}

function describe(row: RideRow): string {
  return `${row.id}:${row.driverId ?? "-"}:${row.createdAt.toISOString()}`
}

export async function main(): Promise<void> {
  const rows = (load() as RideRow[]).map(describe)
  console.log(rows.join(","))
  const one = loadOne()
  const p = one ? (one as PendingRow) : null
  console.log(p ? `${describe(p)} ${p.passenger.fullName}` : "none")
  const plain = load()[0] as RideRow
  console.log(describe(plain))
}
