// A private helper both files have, and an exported name both declare.
function failure(message: string): Error {
  return new Error(`orders: ${message}`)
}

const SAFE_CODE = "ORD"

export interface Record {
  id: string
  total: number
}

export function describe(r: Record): string {
  return `${SAFE_CODE}-${r.id}:${r.total}`
}

export function checkOrder(r: Record): Error | null {
  return r.total < 0 ? failure("negative total") : null
}
