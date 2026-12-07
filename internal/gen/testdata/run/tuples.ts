// Tuples: fixed-length arrays whose elements have types of their own.
type Range = [number, number]

function minMax(xs: number[]): Range {
  let lo = xs[0]
  let hi = xs[0]
  for (const x of xs) {
    if (x < lo) {
      lo = x
    }
    if (x > hi) {
      hi = x
    }
  }
  return [lo, hi]
}

function split(words: string[]): [string[], string[], number] {
  const short: string[] = []
  const long: string[] = []
  for (const w of words) {
    if (w.length > 3) {
      long.push(w)
    } else {
      short.push(w)
    }
  }
  return [short, long, words.length]
}

export function main(): void {
  const r = minMax([4, -2, 9, 3])
  console.log(r[0], r[1], r.length, JSON.stringify(r))
  const [lo, hi] = minMax([10, 20])
  console.log(lo + hi)
  const [short, , total] = split(["a", "tree", "is", "green"])
  console.log(short.join(","), total)
  const pairs: [string, number][] = [["a", 1], ["b", 2]]
  pairs.push(["c", 3])
  let sum = 0
  const keys: string[] = []
  for (const [k, v] of pairs) {
    keys.push(k)
    sum += v
  }
  console.log(keys.join(""), sum, JSON.stringify(pairs))
  const opt: [string, number?] = ["only"]
  const both: [string, number?] = ["two", 2]
  console.log(opt[1] === undefined, JSON.stringify(opt), opt.length, both.length, JSON.stringify(both))
  const swap = r
  swap[0] = 100
  console.log(r[0])
}
