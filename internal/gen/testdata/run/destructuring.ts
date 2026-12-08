// Object destructuring in declarations, parameters and for...of, nested,
// renamed, with defaults and ...rest; array destructuring of arrays;
// let a, b; ||=, ??= on names, properties and Record entries.

type Addr = { city: string; zip?: string }
type User = { id: number; name: string; addr: Addr; tags: string[]; "e-mail"?: string; nick?: string }

function label({ name, addr: { city } }: User): string {
  return `${name}@${city}`
}

function opts({ verbose = false, depth = 2 }: { verbose?: boolean; depth?: number }): string {
  return `${verbose}/${depth}`
}

class Greeter {
  greet({ name }: User, [first, second]: [string, number]): string {
    return `${first} ${name} x${second}`
  }
}

export function main(): void {
  const users: User[] = [
    { id: 1, name: "ana", addr: { city: "BA", zip: "1000" }, tags: ["a", "b"], "e-mail": "a@x" },
    { id: 2, name: "bo", addr: { city: "MVD" }, tags: [], nick: "b" },
  ]
  const { id, name: who, addr: { city, zip = "none" }, ...others } = users[0]
  console.log(id, who, city, zip, others)
  let { nick } = users[1]
  nick ??= "anon"
  console.log(nick, Object.keys(users[0]), Object.keys(users[1]))
  for (const { name, tags: [firstTag] } of users) {
    console.log(name, firstTag ?? "-")
  }
  const pairs: [string, User][] = users.map((u): [string, User] => [u.name, u])
  for (const [key, { addr }] of pairs) console.log(key, addr.city)
  console.log(users.map(label), users.map(({ id, tags }) => id + tags.length))
  console.log(opts({}), opts({ verbose: true }), opts({ depth: 5 }))
  console.log(new Greeter().greet(users[1], ["hi", 3]))
  let a = 1, b = "x", c: number[] = []
  a ||= 10
  b ||= "never"
  c.push(a)
  const counts: Record<string, number> = {}
  for (const u of users) {
    counts[u.addr.city] ??= 0
    counts[u.addr.city] += u.id
  }
  const box = { n: 0, s: "" }
  box.n ||= 7
  box.s ||= "filled"
  console.log(a, b, c, counts, box)
  const [cmd, arg, extra] = "run fast".split(" ")
  const [only] = [42]
  const rows: string[][] = [["a", "1"], ["b"]]
  for (const [k, v] of rows) console.log(k, v ?? "(none)")
  console.log(cmd, arg, extra === undefined ? "missing" : extra, only)
}
