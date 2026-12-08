// flat, flatMap and Object.fromEntries.

function main1(): void {
  const grid = [[1, 2], [3], [], [4, 5, 6]]
  const deep = [[[1], [2, 3]], [[4]]]
  console.log(grid.flat(), deep.flat(), deep.flat(2), deep.flat(0).length, [1, 2].flat())
  const words = ["hello world", "a b c"]
  console.log(words.flatMap((s) => s.split(" ")), words.flatMap((s, i) => s.length + i))
  const pairs = [1, 2, 3].flatMap((n) => [n, n * 10])
  pairs.push(99)
  console.log(pairs, grid)
}

function main2(): void {
  const m = new Map<string, number>([["b", 2], ["a", 1], ["2", 0]])
  console.log(Object.fromEntries(m))
  const pairs: [string, string[]][] = [["x", ["1"]], ["y", []]]
  const o = Object.fromEntries(pairs)
  o["z"] = ["new"]
  console.log(o, Object.keys(o))
  const byLen = Object.fromEntries(["aa", "b", "ccc"].map((s): [number, string] => [s.length, s]))
  console.log(byLen, Object.fromEntries(new Map<number, boolean>([[3, true]]).entries()))
  const inv = Object.fromEntries(Object.entries({ a: "1", b: "2" } as Record<string, string>).map(([k, v]) => [v, k]))
  console.log(inv)
}

export function main(): void {
  main1()
  main2()
}
