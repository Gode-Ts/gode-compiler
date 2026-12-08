// Array entries(), keys(), values(), and [a, b] as const as a tuple.
interface User {
  id: string
  age: number
}
export function main(): void {
  const names = ["ann", "bob", "cy"]
  for (const [i, n] of names.entries()) console.log(i, n)
  console.log([...names.keys()], [...names.values()], Array.from(names.entries()))
  const users: User[] = [{ id: "u1", age: 30 }, { id: "u2", age: 41 }]
  const byId = new Map(users.map((u) => [u.id, u] as const))
  console.log(byId.get("u2")?.age, byId.size)
  const pair = ["x", 1] as const
  const colors = ["red", "green"] as const
  console.log(pair, pair[0].toUpperCase(), pair[1] + 1, colors.includes("red"), colors.length)
  const ages = new Map(users.map((u) => [u.age, u.id] as const))
  for (const [age, id] of ages) console.log(age, id)
}
