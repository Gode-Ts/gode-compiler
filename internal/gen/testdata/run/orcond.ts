interface Query {
  from: Date | null
  to: Date | null
  name: string | null
  alias: string | null
}

interface Where {
  occurredAt?: { gte?: string; lte?: string }
}

function where(q: Query): string {
  const filter: Where = {
    ...(q.from || q.to
      ? {
          occurredAt: {
            ...(q.from ? { gte: q.from.toISOString() } : {}),
            ...(q.to ? { lte: q.to.toISOString() } : {}),
          },
        }
      : {}),
  }
  const label = q.name || q.alias ? "named" : "anon"
  if (q.name || q.alias) {
    return label + " " + JSON.stringify(filter)
  }
  return label + " " + JSON.stringify(filter)
}

export async function main(): Promise<void> {
  const d = new Date("2026-01-02T03:04:05.000Z")
  console.log(where({ from: null, to: null, name: null, alias: null }))
  console.log(where({ from: d, to: null, name: "", alias: "x" }))
  console.log(where({ from: null, to: d, name: "n", alias: null }))
  console.log(where({ from: d, to: d, name: "", alias: "" }))
}
