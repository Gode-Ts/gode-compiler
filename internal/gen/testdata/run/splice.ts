// splice, shift and unshift: negative, fractional and out-of-range
// indexes, inserted items, queues on properties and Map entries.

type Q = { jobs: string[] }

function drain(q: Q): string[] {
  const done: string[] = []
  while (q.jobs.length > 0) {
    const j = q.jobs.shift()
    if (j !== undefined) done.push(j.toUpperCase())
  }
  return done
}

export function main(): void {
  const xs = [1, 2, 3, 4, 5, 6]
  console.log(xs.splice(1, 2), xs)
  console.log(xs.splice(-2), xs)
  console.log(xs.splice(1, 0, 10, 11), xs)
  console.log(xs.splice(0, 1.9, 99), xs)
  console.log(xs.splice(100, 1), xs.splice(-100, 1), xs)
  console.log(xs.splice(1), xs)
  const q: Q = { jobs: ["a", "b", "c"] }
  q.jobs.unshift("z", "y")
  console.log(q.jobs.unshift(), drain(q), q)
  const m = new Map<string, number[]>([["k", [5, 6, 7]]])
  console.log(m.get("k")!.shift(), m.get("k")!.unshift(0), m.get("k")!.splice(1, 1), m)
  const empty: string[] = []
  console.log(empty.shift(), empty.splice(0, 3), empty.unshift("only"), empty)
  const queue: number[] = [3, 1, 2]
  let total = 0
  while (queue.length) {
    const n = queue.shift()!
    total += n
    if (n === 3) queue.push(10)
  }
  console.log(total, queue)
}
