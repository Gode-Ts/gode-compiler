// a?.[i]: undefined when a is not there, and the rest of the chain with it.

type Box = { tags?: string[]; scores: Record<string, number> | null; pair: [string, number] | null }

function first(xs: number[] | null): number | undefined {
  return xs?.[0]
}

function show(b: Box): string {
  const tag = b.tags?.[1]
  const up = b.tags?.[0].toUpperCase()
  const len = b.tags?.[0].length
  const score = b.scores?.["math"]
  const name = b.pair?.[0]
  return [String(tag), String(up), String(len), String(score), String(name)].join(" ")
}

export function main(): void {
  console.log(first([4, 5]), first(null))
  console.log(show({ tags: ["a", "bb"], scores: { math: 9 }, pair: ["p", 1] }))
  console.log(show({ scores: null, pair: null }))
  const grid: number[][] | null = [[1, 2], [3]]
  console.log(grid?.[1][0], grid?.[0]?.[1])
  const word: string | null = "hey"
  console.log(word?.[1])
  const none: string | null = null
  console.log(none?.[1])
}
