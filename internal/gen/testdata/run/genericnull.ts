// value as T of an unknown, in a generic function, of a T bound to null.
function read<T>(raw: string): T {
  const value: unknown = JSON.parse(raw)
  return value as T
}

export function main(): void {
  console.log(read<null>("null") === null)
  const n = read<number>("3")
  console.log(n + 1)
}
