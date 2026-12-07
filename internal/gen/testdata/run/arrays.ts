type Item = { name: string, price: number }

export function main(): void {
  const xs = [3, 1, 4, 1, 5]
  console.log(xs.length, xs.indexOf(1), xs.includes(4), xs.join("-"))
  const doubled = xs.map((x) => x * 2)
  const big = xs.filter((x, i) => x > 2 && i > 0)
  console.log(doubled.join(","), big.join(","), xs.slice(1, 3).join(","), xs.slice(-2).join(","))
  console.log(xs.some((x) => x > 4), xs.every((x) => x > 0), xs.findIndex((x) => x === 4))
  const sum = xs.reduce((acc, x) => acc + x, 0)
  console.log(sum, xs.find((x) => x > 3), xs.find((x) => x > 10) ?? -1)
  const items: Item[] = [{ name: "a", price: 2.5 }, { name: "b", price: 4 }]
  items.push({ name: "c", price: 1 })
  const names = items.map((it) => it.name.toUpperCase())
  console.log(names.join(""), items.length, JSON.stringify(items[0]))
  const cheap = items.find((it) => it.price < 2)
  console.log(cheap?.name ?? "none")
  const last = items.pop()
  console.log(last?.name, items.length)
  let total = 0
  for (const it of items) {
    total += it.price
  }
  console.log(total, [1, 2].concat([3]).join(","))
  const words: string[] = []
  words.push("x", "y")
  console.log(words.length, words.pop(), words.pop(), words.pop() ?? "empty")
  items.forEach((it, i) => {
    console.log(i, it.name)
  })
  console.log(JSON.stringify(xs.map((x) => ({ v: x }))))
}
