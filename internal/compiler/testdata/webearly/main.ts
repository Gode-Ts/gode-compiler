// A type reads a function's result first (ReturnType<typeof link>): the
// URL methods its body calls, and the getter search, read the classes'
// members then.
type Link = ReturnType<typeof link>

function link(base: string) {
  const u = new URL(base)
  u.searchParams.set("page", "2")
  return u.search
}

export function main(): void {
  const l: Link = link("http://x.test/list?q=a")
  console.log(l)
}
