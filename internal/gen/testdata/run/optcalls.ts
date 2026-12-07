// x?.method(): the call when x is there, otherwise undefined.

interface Profile {
  nick?: string
  tags?: string[]
  born?: Date
}

function shout(p: Profile): string {
  return p.nick?.toUpperCase() ?? "anon"
}

function firstTag(p: Profile): string | undefined {
  return p.tags?.filter((t) => t.length > 1).map((t) => t.trim()).find((t) => t !== "")
}

function greet(name?: string, times?: number): string {
  console.log(name, times)
  return "hi " + (name ?? "you")
}

function lookup(xs: number[], n: number): number | null {
  const hit = xs.find((x) => x === n)
  console.log(hit)
  return hit ?? null
}

export function main(): void {
  console.log(greet(), greet("bo", 2), lookup([1, 2], 3), lookup([1, 2], 2))
  const stack: string[] = ["a"]
  const top = stack.pop()
  const none = stack.pop()
  const maybe: string | undefined = stack.find((s) => s === "z")
  const nothing: string | null = null
  console.log(top, none, maybe, nothing)
  const a: Profile = { nick: "ana", tags: ["x", "dev ", "go"], born: new Date(Date.UTC(1990, 4, 1)) }
  const b: Profile = {}
  console.log(shout(a), shout(b), firstTag(a), firstTag(b))
  console.log(a.tags?.includes("go"), b.tags?.includes("go"), a.nick?.length, a.born?.getUTCFullYear(), b.born?.getUTCFullYear())
  console.log(a.tags?.join("|"), b.tags?.join("|"), a.nick?.startsWith("a") === true, b.nick?.startsWith("a") === true)
  const found = a.tags?.find((t) => t === "go")
  console.log(found, b.tags?.find((t) => t === "go") ?? "none", a.tags?.slice(1).length)
  a.tags?.forEach((t) => {
    console.log("tag", t)
  })
  b.tags?.forEach((t) => {
    console.log("never", t)
  })
  console.log(JSON.stringify({ n: a.nick?.padStart(5, "*"), m: b.nick?.padStart(5, "*") }))
}
