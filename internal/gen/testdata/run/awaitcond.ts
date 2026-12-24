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
  const resolved = await params
  const search = await (searchParams ?? {})
  const allowed = await (cached ? Promise.resolve(true) : canView(user))
  const nothing = await (cached ? undefined : loadCount("x"))
  const viaArrow = await (async () => await (cached ? Promise.resolve(2) : loadCount(user)))()
  return [resolved.id, JSON.stringify(search), String(allowed), String(nothing ?? "none"), String(viaArrow)].join(" ")
}

export async function main(): Promise<void> {
  console.log(await page(Promise.resolve({ id: "p1" }), { q: "1" }, "ana", false))
  console.log(await page(Promise.resolve({ id: "p2" }), undefined, "bob", true))
}
