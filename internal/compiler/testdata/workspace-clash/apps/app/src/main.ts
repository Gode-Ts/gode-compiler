import { checkInvoice, checkOrder, describeInvoice, describeOrder, type InvoiceRecord } from "@pz/lib"
import { describe } from "@pz/lib/runtime-api"

export function main(): void {
  const inv: InvoiceRecord = { invoice: "F1", order: { id: "o1", total: 12 } }
  console.log(describeOrder(inv.order))
  console.log(describeInvoice(inv))
  console.log(checkOrder({ id: "o2", total: -1 })?.message, checkInvoice({ invoice: "", order: inv.order })?.message)
  console.log(describe(-3), describe(4))
}
