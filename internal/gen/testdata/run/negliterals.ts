function compare(a: number, b: number): -1 | 0 | 1 {
  if (a < b) return -1
  if (a > b) return 1
  return 0
}
function move(list: string[], index: number, direction: -1 | 1): string[] {
  const next = [...list]
  const target = index + direction
  if (target < 0 || target >= next.length) return next
  ;[next[index], next[target]] = [next[target]!, next[index]!]
  return next
}
interface Host { resolveRouteById?: (id: string) => string | null; label: string }
let reads = 0
const hosts: Host[] = [{ label: "a", resolveRouteById: (id) => "/r/" + id }, { label: "b" }]
function current(): Host { return hosts[reads++ % 2]! }
function href(id: string): string | null { return current().resolveRouteById?.(id) ?? null }
export function main(): void {
  console.log(compare(1, 2), compare(2, 1), compare(3, 3))
  const d: -1 | 1 = compare(5, 1) === 1 ? -1 : 1
  console.log(move(["x", "y", "z"], 1, d).join(","), move(["x", "y"], 0, 1).join(","))
  console.log(href("7"), href("8"), href("9"), reads)
}
