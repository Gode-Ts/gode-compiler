import { checkOrder as check } from "./orders/orders"

export function describe(n: number): string {
  return `runtime ${n} ${check({ id: "x", total: n })?.message ?? "ok"}`
}

export async function listModes(tenant: string): Promise<string[]> {
  return [`${tenant}:maintenance`]
}

export const VERSION = 7

export type Mode = "on" | "off"
