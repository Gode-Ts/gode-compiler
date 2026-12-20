// JSON.parse read as a union of objects with a discriminant.
type R = { mode: "local"; resolver: string } | { mode: "remote"; resolver: string; transport: string }
export function main(): void {
  const r = JSON.parse('{"mode":"remote","resolver":"x","transport":"http"}') as R
  if (r.mode === "remote") {
    console.log(r.transport, r.resolver)
  }
}
