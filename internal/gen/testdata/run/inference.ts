type Base = { id: number, name: string }

function stats(xs: number[]) {
  let sum = 0
  for (const x of xs) {
    sum += x
  }
  return { count: xs.length, sum, mean: sum / xs.length }
}

function label(n: number) {
  if (n > 1) {
    return "many"
  }
  return "one"
}

function maybe(n: number) {
  if (n > 0) {
    return n * 2
  }
  return null
}

function log(msg: string) {
  console.log("log:", msg)
}

export function main(): void {
  const s = stats([1, 2, 3, 4])
  console.log(JSON.stringify(s), label(s.count), label(1))
  const base: Base = { id: 1, name: "x" }
  const merged = { kind: "item", ...base, name: "renamed", ...s }
  console.log(JSON.stringify(merged))
  const m = maybe(3)
  console.log(m ?? -1, maybe(-1) ?? -1)
  log("done")
  const t0 = performance.now()
  console.log(performance.now() >= t0)
}
