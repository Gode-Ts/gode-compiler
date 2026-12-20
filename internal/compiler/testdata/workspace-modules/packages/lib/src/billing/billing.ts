import { describe as describeOrder, type Record as OrderRecord } from "../orders/orders"

function failure(message: string): Error {
  return new Error(`billing: ${message}`)
}

const SAFE_CODE = "BIL"

export interface Record {
  invoice: string
  order: OrderRecord
}

export function describe(r: Record): string {
  return `${SAFE_CODE}-${r.invoice}<${describeOrder(r.order)}>`
}

export function checkInvoice(r: Record): Error | null {
  return r.invoice === "" ? failure("no invoice") : null
}
