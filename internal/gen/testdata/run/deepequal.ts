// node:util's isDeepStrictEqual, and ReadonlyArray<T>.
import { isDeepStrictEqual } from "node:util"

interface Event {
  readonly id: string
  readonly version: number
  readonly data: Record<string, unknown> | null
  readonly tags: string[]
  readonly at: Date
}

function make(id: string, data: Record<string, unknown> | null): Event {
  return { id, version: 1, data, tags: ["a", "b"], at: new Date("2026-12-18T10:00:00.000Z") }
}

function sum(xs: ReadonlyArray<number>): number {
  let total = 0
  for (const x of xs) {
    total += x
  }
  return total
}

export function main(): void {
  const nums: ReadonlyArray<number> = [1, 2, 3]
  console.log(sum(nums), nums.length, isDeepStrictEqual(nums, [1, 2, 3]))
  const a = make("e1", { x: 1, y: { z: [1, 2] } })
  const b = make("e1", { y: { z: [1, 2] }, x: 1 })
  const c = make("e1", { x: 1, y: { z: [1, 3] } })
  const d = make("e2", null)
  console.log(isDeepStrictEqual(a, b), isDeepStrictEqual(a, c), isDeepStrictEqual(d, make("e2", null)), isDeepStrictEqual(a, d))
  console.log(isDeepStrictEqual([1, 2, 3], [1, 2, 3]), isDeepStrictEqual([1, 2], [2, 1]), isDeepStrictEqual("x", "x"))
  console.log(isDeepStrictEqual(0, -0), isDeepStrictEqual(NaN, NaN), isDeepStrictEqual(1, 1))
  const later = { ...a, at: new Date("2026-12-19T10:00:00.000Z") }
  console.log(isDeepStrictEqual(a, later))
}
