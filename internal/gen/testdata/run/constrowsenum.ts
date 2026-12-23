// as const rows keep the literals of a place: a z.enum's member, not any
// string. constrowsenum.out is Node's.
import { z } from "zod"

const distributionIdSchema = z.enum(["movitaxi-conductor", "movitaxi-cliente", "apex-cliente"])
type DistributionId = z.infer<typeof distributionIdSchema>

function bind(input: { distributionId: Extract<DistributionId, "movitaxi-cliente" | "apex-cliente">; tenantId: string }): string {
  return input.distributionId + "@" + input.tenantId
}

export function main(): void {
  const a = "t-1"
  const b = "t-2"
  for (const [distributionId, candidate] of [
    ["movitaxi-cliente", a],
    ["apex-cliente", b],
  ] as const) {
    console.log(bind({ distributionId, tenantId: candidate }))
  }
}
