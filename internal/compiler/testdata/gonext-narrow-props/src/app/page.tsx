import { listPlans, withId } from "../lib/plans"

// The plans, read as objects of fewer properties: a copy of each.
function PlanList({ plans, owner }: { plans: readonly { id: string; title: string; priceCents: number }[]; owner: string }) {
  return (
    <ul data-owner={owner}>
      {plans.map((p) => (
        <li key={p.id}>
          {p.title}: {p.priceCents / 100}
        </li>
      ))}
    </ul>
  )
}

export default async function Page() {
  const plans = await listPlans()
  const session = withId({ user: { id: "" } }, "u1")
  return (
    <main>
      <PlanList plans={plans} owner={session.user.id} />
    </main>
  )
}
