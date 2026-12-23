// An object of more properties passed for a parameter whose type its default
// gives, which may be left out: a copy of the parameter's type.
interface Snapshot {
  tenantId: string | null
  dayBaseCents: number
  perKmCents: number
}

interface Pricing {
  dayBaseCents: number
  perKmCents: number
}

function pricingFor(kind: string): Pricing {
  return kind === "premium" ? { dayBaseCents: 500, perKmCents: 90 } : { dayBaseCents: 300, perKmCents: 60 }
}

function estimate(km: number, kind: string, pricing = pricingFor(kind)): number {
  return pricing.dayBaseCents + Math.round(km * pricing.perKmCents)
}

export const Rules = { estimate }

export function main(): void {
  const snap: Snapshot = { tenantId: "t1", dayBaseCents: 100, perKmCents: 10 }
  snap.tenantId = null
  console.log(Rules.estimate(3, "basic"), Rules.estimate(3, "basic", snap), estimate(2, "premium", snap))
}
