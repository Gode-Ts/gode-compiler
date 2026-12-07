// Spread in array literals, push and Math.min/max/hypot.

type Item = { name: string; n: number }

function total(xs: number[]): number {
  let t = 0
  for (const x of xs) {
    t += x
  }
  return t
}

function grow(xs: number[]): number[] {
  const out: number[] = [0]
  out.push(...xs, 99, ...xs)
  return out
}

export function main(): void {
  const a = [1, 2, 3]
  const b = [...a]
  b.push(4)
  console.log(a.length, b.length, b.join(","))
  const none: number[] = []
  const c = [0, ...a, 10, ...b, 20]
  console.log(c.join(" "), total([...c, ...c]))
  console.log(Math.max(...a), Math.min(...c, -5), Math.max(), Math.min(...none), Math.hypot(...[3, 4]))
  console.log(grow([7, 8]).join(","))
  const chars = [..."héllo😀"]
  console.log(chars.length, chars.join("|"))
  const items: Item[] = [{ name: "x", n: 1 }]
  const more: Item[] = [...items, { name: "y", n: 2 }]
  more[0].n = 5
  console.log(items[0].n, more.map((i) => i.name + i.n).join(","))
  const nested: number[][] = [[1], [2, 3]]
  const flat: number[] = []
  for (const row of nested) {
    flat.push(...row)
  }
  console.log(flat.join(","), [...flat].reverse().join(","), flat.join(","))
  const words = ["b", "a"]
  console.log([...words].sort().join(","), words.join(","))
  const maybe: (number | null)[] = [...a, null]
  console.log(maybe.length, maybe[3])
  console.log(Array.from("ab").join("") + [..."cd"].join(""))
}
