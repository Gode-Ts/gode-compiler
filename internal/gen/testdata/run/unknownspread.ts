interface Filter {
  status: string
  limit?: number
  note: string | null
}

function scope(where: unknown, tenantId: string): Record<string, unknown> {
  return { ...(where as object | undefined), tenantId }
}

function tagged(args: Record<string, unknown>): Record<string, unknown> {
  args.data = { ...(args.data as object | undefined), tenantId: "t9", source: "api" }
  return args
}

export function main(): void {
  const typed: Filter = { status: "open", note: null }
  const rec: Record<string, unknown> = { a: 1, tenantId: "old", list: [1, 2] }
  console.log(JSON.stringify(scope(typed, "t1")))
  console.log(JSON.stringify(scope({ status: "done", limit: 5, note: "x" } as Filter, "t2")))
  console.log(JSON.stringify(scope(rec, "t3")))
  console.log(JSON.stringify(scope(undefined, "t4")))
  console.log(JSON.stringify(scope(null, "t5")))
  console.log(JSON.stringify(tagged({ data: { name: "Ana" }, where: { id: 1 } })))
  console.log(JSON.stringify(tagged({})))
  const plain: unknown = { x: true }
  const merged = { ...(plain as object), y: 2 }
  console.log(JSON.stringify(merged), Object.keys(merged).length)
}
