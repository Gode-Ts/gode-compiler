// Promise.all of values that are not calls: a promise kept in a
// variable, a ternary of a call and Promise.resolve, undefined, and a
// plain object.
interface Params {
  readonly id: string
}

async function canView(user: string): Promise<boolean> {
  return user.startsWith("a")
}

async function loadCount(id: string): Promise<number> {
  return id.length
}

async function page(params: Promise<Params>, searchParams: Record<string, string> | undefined, user: string, cached: boolean): Promise<string> {
  const [resolved, search, allowed, count, nothing] = await Promise.all([
    params,
    searchParams ?? {},
    cached ? Promise.resolve(true) : canView(user),
    loadCount(user),
    cached ? undefined : loadCount("x"),
  ])
  return [resolved.id, JSON.stringify(search), String(allowed), String(count), String(nothing ?? "none")].join(" ")
}

export async function main(): Promise<void> {
  console.log(await page(Promise.resolve({ id: "p1" }), { q: "1" }, "ana", false))
  console.log(await page(Promise.resolve({ id: "p2" }), undefined, "bob", true))
}
