// An as const array of rows, array literals of one length, is an array of
// tuples: for (const [id, tenant] of ...) reads each part.
type Distribution = "movitaxi-conductor" | "movitaxi-cliente" | "apex-cliente"

function bind(distributionId: Distribution, tenantId: string): string {
  return distributionId + "@" + tenantId
}

export function main(): void {
  const a = "t-1"
  const b = "t-2"
  for (const [distributionId, candidate] of [
    ["movitaxi-cliente", a],
    ["apex-cliente", b],
  ] as const) {
    console.log(bind(distributionId, candidate), candidate.length)
  }
}
