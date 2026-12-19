// return [] beside return [entry] in a callback of flatMap, and in a
// function whose result is inferred.
type Entry = { id: string; size: number }

function entries(xs: readonly unknown[]): readonly Entry[] {
  return xs.flatMap((x) => {
    if (typeof x === "number") {
      if (x < 0) {
        return []
      }
      const entry: Entry = { id: "n" + x, size: x }
      return [entry]
    }
    return []
  })
}

function evens(n: number) {
  if (n % 2 === 1) {
    return []
  }
  return [n, n * 2]
}

export function main(): void {
  console.log(JSON.stringify(entries([1, "a", -2, 3])))
  console.log(JSON.stringify(evens(3)), JSON.stringify(evens(4)))
}
