// Object.is, Object.getPrototypeOf and Object.hasOwn on unknown values:
// a structural equality of snapshot values, and a plain-record check.
class Money {
  constructor(readonly amount: number) {}
}

function isSame(left: unknown, right: unknown): boolean {
  if (Object.is(left, right)) return true
  if (
    typeof left !== "object" ||
    typeof right !== "object" ||
    left === null ||
    right === null ||
    Object.getPrototypeOf(left) !== Object.getPrototypeOf(right)
  ) {
    return false
  }
  if (left instanceof Date && right instanceof Date) {
    return Object.is(left.getTime(), right.getTime())
  }
  if (Array.isArray(left) && Array.isArray(right)) {
    return left.length === right.length && left.every((item, index) => isSame(item, right[index]))
  }
  const leftEntries = Object.entries(left)
  const rightRecord = right as Record<string, unknown>
  return (
    leftEntries.length === Object.keys(right).length &&
    leftEntries.every(([key, value]) => Object.hasOwn(rightRecord, key) && isSame(value, rightRecord[key]))
  )
}

function isPlainRecord(value: unknown): value is Record<string, unknown> {
  if (typeof value !== "object" || value === null) return false
  const prototype: unknown = Object.getPrototypeOf(value)
  return prototype === Object.prototype || prototype === null
}

export function main(): void {
  const at = new Date("2026-03-01T10:00:00Z")
  console.log(isSame(NaN, NaN), isSame(0, -0), isSame(1, 1), isSame("a", "a"))
  console.log(isSame({ a: 1, b: [1, 2] }, { b: [1, 2], a: 1 }), isSame({ a: 1 }, { a: 2 }))
  console.log(isSame(at, new Date("2026-03-01T10:00:00Z")), isSame(at, { a: 1 }))
  console.log(isSame([1, { x: "y" }], [1, { x: "y" }]), isSame([1], { length: 1 }))
  console.log(isSame(new Money(2), new Money(2)), isSame(new Money(2), { amount: 2 }))
  console.log(isPlainRecord({ a: 1 }), isPlainRecord([1]), isPlainRecord(new Money(1)), isPlainRecord(at), isPlainRecord("s"))
  console.log(Object.is(NaN, 0 / 0), Object.is(-0, 0))
}
