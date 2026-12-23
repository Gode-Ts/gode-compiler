interface AuditContext {
  readonly actorUserId: string | null
  readonly tenantId: string
  readonly source: string
  readonly eventTypeOverride?: string
}

interface Ctx {
  id: string
}

function auditFor(source: string) {
  return (ctx: Ctx) => ({
    actorUserId: ctx.id,
    source,
    tenantId: "system",
  })
}

interface Options {
  readonly resolveAudit?: (ctx: Ctx) => AuditContext
}

function run(o: Options): string {
  const a = o.resolveAudit?.({ id: "u9" })
  return a ? a.tenantId + " " + a.source + " " + (a.actorUserId ?? "-") + " " + (a.eventTypeOverride ?? "none") : "no"
}

export function main(): void {
  console.log(run({ resolveAudit: auditFor("admin") }), run({}))
  const f: (ctx: Ctx) => AuditContext = auditFor("x")
  console.log(f({ id: "z" }).actorUserId)
}
