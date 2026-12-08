// Generators: function* with yield and yield*, run lazily as Go pulls
// their values; Iterable<T> parameters taking iterators and arrays;
// [a, b] = [b, a + b].

function* fib(): Generator<number> {
  let [a, b] = [0, 1]
  while (true) {
    yield a
    ;[a, b] = [b, a + b]
  }
}

function* range(start: number, end: number, step = 1): IterableIterator<number> {
  for (let i = start; i < end; i += step) yield i
}

function* words(text: string): Generator<string> {
  for (const w of text.split(/\s+/)) {
    if (w === "") continue
    if (w === "STOP") return
    yield w.toLowerCase()
  }
}

function* both(): Generator<string> {
  yield "start"
  yield* ["a", "b"]
  yield* words("X Y")
  yield* new Set(["s"])
  yield "end"
}

function take<T>(it: Iterable<T>, n: number): T[] {
  const out: T[] = []
  for (const x of it) {
    if (out.length >= n) break
    out.push(x)
  }
  return out
}

let log: string[] = []
function* noisy(): Generator<number> {
  log.push("started")
  yield 1
  log.push("after 1")
  yield 2
  log.push("done")
}

export function main(): void {
  console.log(take(fib(), 10))
  console.log([...range(0, 10, 3)], Array.from(range(5, 8)))
  console.log([...words("Hello  World foo STOP bar")])
  console.log([...both()])
  const it = noisy()
  console.log(log.length)
  for (const v of it) {
    console.log("got", v, log)
  }
  let sum = 0
  for (const n of range(1, 101)) sum += n
  console.log(sum, log)
}
