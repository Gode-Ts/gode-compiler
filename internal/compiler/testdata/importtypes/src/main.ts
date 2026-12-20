import { area } from "./lib/reexport"
import type { Shape } from "./lib/reexport"

function describe(s: import("./lib/shapes").Shape): string {
  return `${s.kind}:${area(s)}`
}

const p: import("./lib/shapes").Pair<string, number> = { first: "a", second: 1 }

const fn: (s: Shape) => number = area

export function main(): void {
  const s: Shape = { kind: "sq", size: 3 }
  console.log(describe(s), p.first, p.second, fn(s))
}
