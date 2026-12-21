import { err, ok, type Result } from "neverthrow"

interface User {
  id: string
  name: string
}

function find(id: string): Result<User, Error> {
  return id === "u1" ? ok({ id, name: "Ana" }) : err(new Error("no " + id))
}

function userOrNull(id: string): User | null {
  return find(id).match(
    (user) => user,
    () => null,
  )
}

export async function main(): Promise<void> {
  console.log(JSON.stringify(userOrNull("u1")), JSON.stringify(userOrNull("u2")))
  const name = find("u2").match((u) => u.name, () => undefined)
  console.log(name ?? "nadie")
}
