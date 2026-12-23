// The plans of the catalog, with a property the page does not show.
export interface PlanRecord {
  id: string
  title: string
  priceCents: number
  isActive: boolean
}

export async function listPlans(): Promise<readonly PlanRecord[]> {
  return [
    { id: "p1", title: "Básico", priceCents: 900, isActive: true },
    { id: "p2", title: "Pro", priceCents: 2900, isActive: true },
  ]
}

// A session's user, whose id the program sets, as next-auth's callbacks
// do: a property named as the plans' is.
export function withId(session: { user: { id: string } }, sub: string): { user: { id: string } } {
  session.user.id = sub
  return session
}
