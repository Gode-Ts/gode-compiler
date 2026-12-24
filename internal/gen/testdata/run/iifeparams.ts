interface State { resolve?: (id: string) => string | null; name: string }
let calls = 0
function state(): State { calls++; return calls > 1 ? { name: "b" } : { name: "a", resolve: (id) => "route:" + id } }
export function main(): void {
  const r = ((o) => o.name + ":" + o.resolve?.("x"))(state())
  console.log(r, calls)
  const n = ((a, b) => a * b)(3, 4)
  console.log(n)
}
