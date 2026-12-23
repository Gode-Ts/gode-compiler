// A function read from an unknown value, as a container passes a class's
// constructor its dependencies: the function itself, or nothing.
function call(value: unknown): string {
  const f = value as (() => string) | undefined
  return f ? f() : "none"
}

function twice(value: unknown, n: number): number {
  const f = value as (x: number) => number
  return f(f(n))
}

export function main(): void {
  console.log(call(() => "called"))
  console.log(call(undefined))
  console.log(twice((x: number) => x * 3, 2))
}
