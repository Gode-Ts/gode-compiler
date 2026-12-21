interface Where {
  tenantId: string
  publishedAt?: string | null
  lockToken?: string | null
}

function describe(w: Where): string {
  return `${w.tenantId} ${w.publishedAt === null ? "unpublished" : w.publishedAt ?? "any"} ${w.lockToken ?? "-"}`
}

export async function main(): Promise<void> {
  const where = { tenantId: "t1", publishedAt: null, lockToken: "abc" }
  console.log(describe(where))
  const open = { tenantId: "t2", publishedAt: "2026-01-01" }
  console.log(describe(open))
  await more(true)
  await more(false)
}

export async function more(flag: boolean): Promise<void> {
  const blank = { id: "b1", content: null, count: 2 }
  console.log(blank)
  console.log(JSON.stringify(blank), blank.content === null, blank.content ?? "empty")
  const either = flag ? { tenantId: "t3", publishedAt: null } : { tenantId: "t4", publishedAt: "2026-02-02" }
  console.log(describe(either))
  const rows = [{ tenantId: "t5", publishedAt: null }, { tenantId: "t6", publishedAt: "2026-03-03" }]
  console.log(rows.map((r) => describe(r)).join(" | "))
}
