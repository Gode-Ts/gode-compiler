import { checkOrder as check } from "./orders/orders"

// Its own describe, as the files above have theirs.
export function describe(n: number): string {
  return `runtime ${n} ${check({ id: "x", total: n })?.message ?? "ok"}`
}
