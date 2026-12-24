// A string of the program's own literal unions (as a Prisma client's
// enum field) passed where (typeof statuses)[number] is read.
export const statuses = ["PENDING", "DONE"] as const
export type Status = (typeof statuses)[number]
type RowStatus = "PENDING" | "DONE"

interface Row {
  readonly id: string
  readonly status: RowStatus
}

interface StatusRecord {
  readonly id: string
  readonly status: Status
}

function toRecord(row: Row): StatusRecord {
  return { id: row.id, status: row.status }
}

const labels: Record<Status, string> = { PENDING: "Pendiente", DONE: "Hecha" }

export function main(): void {
  const r = toRecord({ id: "a", status: "DONE" })
  console.log(r.id, r.status, labels[r.status], statuses.includes(r.status))
}
