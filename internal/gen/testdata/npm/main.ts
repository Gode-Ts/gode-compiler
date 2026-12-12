import greet, { shout, describe, maybe, total, failing, later, rejects, people, stats, counter, configure, tag } from "greet"
import type { Person } from "greet"
import perimeter, { area as rect, Box } from "shapes"

configure({ prefix: "» " })

async function tagged(s: string, w: number): Promise<string> {
  const box = new Box(w, 1)
  await later(1)
  return tag(s) + " " + box.label()
}

export async function main(): Promise<void> {
  console.log(greet("Ana"))
  console.log(greet("Bo", { punct: "?" }))
  console.log(greet("Cy", {}))
  console.log(shout("hey"))
  const p: Person = { name: "Di", age: 40, tags: ["x", "y"] }
  console.log(describe(p))
  console.log(describe({ name: "Ed", age: 1, tags: [], nick: "e" }))
  console.log(maybe(1) ?? "none", maybe(-1) ?? "none")
  console.log(total([1, 2, 3.5]))
  try {
    failing()
  } catch (err) {
    console.log("caught", err.message)
  }
  console.log(await later(21))
  try {
    await rejects()
  } catch (err) {
    console.log("rejected", err.message)
  }
  for (const q of people()) {
    console.log(q.name, q.age, q.tags.length, q.nick ?? "-")
  }
  const s = stats()
  console.log(s["a"] ?? 0, s["b"] ?? 0)
  console.log(counter.next(), counter.next(), counter.next())
  counter.reset()
  console.log(counter.next())
  console.log(rect(3, 4), perimeter(3, 4))
  const box = new Box(2, 3).grow(1).scale(2)
  let maybeBox: Box | null = null
  if (rect(1, 1) > 0) {
    maybeBox = box
  }
  console.log(box.area, box.label(), box.label(" cm"), maybeBox !== null ? maybeBox.area : 0)
  // Branches of Promise.all: npm objects they make meet the request's.
  const [t1, t2] = await Promise.all([tagged("a", 1), tagged("b", 2)])
  console.log(t1, t2)
  const labels = await Promise.all([3, 4, 5].map((w) => tagged("c", w)))
  console.log(labels.join(" | "))
}
