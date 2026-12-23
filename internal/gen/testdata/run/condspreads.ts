// Spreads of a choice of two object literals, in an object of no type
// written: the properties of a branch are optional.
type Policy = { attempts: number }
type Meta = { id: string; source?: string; retry?: Policy; tags: string[] }

function binding(meta: Meta) {
  return {
    id: meta.id,
    ...(meta.retry ? { retryPolicy: meta.retry } : {}),
    ...(meta.source ? { source: meta.source } : {}),
    ...(meta.tags.length ? { tags: meta.tags, first: meta.tags[0] } : { tags: [] as string[] }),
    trigger: "event",
  }
}

// One spread only, of a choice on a value that may be null, the same key
// in the object and in a branch.
function respond(distributionId: string | null, tenantId: string): string {
  return JSON.stringify({
    ok: true,
    tenantId,
    ...(distributionId ? { contractVersion: 2, distributionId, tenantId } : {}),
  })
}

export function main(): void {
  console.log(respond("movitaxi-cliente", "t1"), respond(null, "t2"))
  const a = binding({ id: "a", tags: [] })
  const b = binding({ id: "b", source: "billing", retry: { attempts: 3 }, tags: ["x", "y"] })
  console.log(JSON.stringify(a), a.source === undefined, a.tags.length)
  console.log(JSON.stringify(b), b.source, b.retryPolicy?.attempts, b.first)
  const list = [a, b].flatMap((x) => (x.source ? [x.source] : []))
  console.log(list.join(","))
}
