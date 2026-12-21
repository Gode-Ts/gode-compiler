type ServiceType = "standard" | "premium"

interface FarePricing {
  baseCents: number
  perKmCents: number
}

function estimate(service: ServiceType, km: number, pricing = pricingFor(service), at = new Date(0)): string {
  return `${service}: ${pricing.baseCents + Math.round(km * pricing.perKmCents)} at ${at.toISOString()}`
}

function pricingFor(service: ServiceType): FarePricing {
  return service === "premium" ? { baseCents: 500, perKmCents: 120 } : { baseCents: 300, perKmCents: 80 }
}

export async function main(): Promise<void> {
  console.log(estimate("standard", 2.5))
  console.log(estimate("premium", 1, { baseCents: 0, perKmCents: 1000 }))
}
