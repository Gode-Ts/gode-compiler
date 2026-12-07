// Map and Set: insertion order, live iteration, SameValueZero keys, and
// console.log as Node writes them.

type User = { name: string; age: number }

function counts(words: string[]): Map<string, number> {
  const m = new Map<string, number>()
  for (const w of words) {
    m.set(w, (m.get(w) ?? 0) + 1)
  }
  return m
}

export function main(): void {
  const m = counts(["b", "a", "b", "c", "a", "b"])
  console.log(m.size, m.get("b"), m.get("zz"), m.has("a"), m.has("q"))
  console.log(m)
  for (const [k, v] of m) {
    console.log(k, v)
  }
  m.delete("a")
  m.set("a", 9)
  console.log([...m.keys()].join(","), Array.from(m.values()).join(","), JSON.stringify(m), [...m.entries()].length)
  for (const [k, v] of m.entries()) {
    console.log(k + "=" + v)
  }
  for (const k of m.keys()) {
    if (k === "b") {
      m.delete("c")
      m.set("d", 4)
    }
    console.log("key", k)
  }
  const pairs = new Map([["x", 1], ["y", 2]])
  pairs.set("x", 5).set("z", 3)
  console.log(pairs, Array.from(pairs).length)

  const nums = new Map<number, string>()
  nums.set(NaN, "nan").set(-0, "zero").set(1, "one")
  console.log(nums.get(NaN), nums.get(0), nums.size, nums)

  const s = new Set([3, 1, 3, 2, 1])
  console.log(s.size, s.has(2), s.has(5), [...s].join(","), s)
  s.add(10).add(1)
  s.delete(3)
  const seen: number[] = []
  s.forEach((v) => seen.push(v))
  console.log(seen.join(","))
  seen.forEach((v) => seen.length + v)
  const doubled: number[] = []
  seen.forEach((v) => doubled.push(v * 2))
  console.log(doubled.join(","))

  // Live iteration: an entry added during for...of is visited.
  const live = new Set<string>(["a"])
  const order: string[] = []
  for (const x of live) {
    order.push(x)
    if (x === "a") {
      live.add("b")
    }
    if (x === "b") {
      live.delete("c")
    }
  }
  console.log(order.join(","))

  const ann: User = { name: "Ann", age: 30 }
  const byUser = new Map<User, number>()
  byUser.set(ann, 1)
  byUser.set({ name: "Ann", age: 30 }, 2)
  console.log(byUser.size, byUser.get(ann))
  const tags = new Set<string>()
  console.log(tags, new Map<string, boolean>(), tags.size)
  const words = new Set(["it's", "say \"hi\"", "plain"])
  console.log(words)
  const big = new Map<string, number>()
  for (let i = 0; i < 12; i++) {
    big.set("key" + i, i * 100)
  }
  console.log(big)
  let total = 0
  big.forEach((v, k) => {
    total += v + k.length
  })
  console.log(total)
  big.clear()
  console.log(big.size, big)

  // Deleting most entries while iterating compacts the table; the
  // iteration goes on at the same entry.
  const churn = new Map<number, number>()
  for (let i = 0; i < 40; i++) {
    churn.set(i, i)
  }
  const visited: number[] = []
  for (const [k] of churn) {
    visited.push(k)
    if (k === 5) {
      for (let j = 0; j < 38; j++) {
        if (j !== 5 && j !== 20) {
          churn.delete(j)
        }
      }
      churn.set(100, 1)
    }
    if (k === 20) {
      churn.clear()
      churn.set(7, 7)
    }
  }
  console.log(visited.join(","), churn.size)
  const once = new Set([1, 2, 3]).values()
  console.log([...once].length, [...once].length)
}
