// { ...where, status } of a Record, where may be undefined: of undefined,
// no properties.
interface Where {
  tenantId?: string
  status?: string
}

function record(where: Where | undefined): Record<string, unknown> {
  return { ...where, status: "completado" }
}

export function main(): void {
  console.log(JSON.stringify(record({ tenantId: "t1", status: "x" })))
  console.log(JSON.stringify(record(undefined)))
}
