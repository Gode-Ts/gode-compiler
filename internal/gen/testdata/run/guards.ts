// Type guards the program declares: x is T narrows where they return true.
type Item = { name: string, qty: number }

function isText(v: unknown): v is string {
  return typeof v === "string"
}

function isNumber(v: unknown): v is number {
  return typeof v === "number" && !isNaN(v)
}

function isItem(x: Item | null): x is Item {
  return x !== null
}

function isMissing(x: string | null): x is null {
  return x === null
}

function size(v: unknown): number {
  if (isText(v)) {
    return v.length
  }
  return isNumber(v) ? v : -1
}

function qty(x: Item | null): number {
  if (!isItem(x)) {
    return 0
  }
  return x.qty * 2
}

function shout(s: string | null): string {
  if (isMissing(s)) {
    return "-"
  }
  return s.toUpperCase()
}

export function main(): void {
  const values: unknown[] = ["abc", 4, true, null, "z"]
  const sizes: number[] = []
  for (const v of values) {
    sizes.push(size(v))
  }
  console.log(sizes.join(","))
  const stock: Item | null = { name: "pen", qty: 3 }
  const none: Item | null = null
  console.log(qty(stock), qty(none), isItem(stock) && stock.name === "pen")
  console.log(shout("hey"), shout(null))
  const texts = values.filter((v): v is string => isText(v))
  console.log(texts.length)
}
