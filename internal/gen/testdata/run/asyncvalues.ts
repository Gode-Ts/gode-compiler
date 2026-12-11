// Async functions as values, settled promises (Promise<T> props, await of
// a value, Promise.resolve) and generic static methods.
class Resp {
  status: number
  body: string
  constructor(body: string, init?: { status?: number }) {
    this.body = body
    this.status = init?.status ?? 200
  }
  static json<T>(data: T, init?: { status?: number }): Resp {
    return new Resp(JSON.stringify(data), init)
  }
}
class NextResp extends Resp {
  static redirect(url: string): NextResp {
    return new NextResp(url, { status: 307 })
  }
  static json<T>(data: T, init?: { status?: number }): NextResp {
    return new NextResp(JSON.stringify(data), init)
  }
}
async function twice(n: number): Promise<number> {
  return n * 2
}
async function log(s: string): Promise<void> {
  console.log("log", s)
}
async function run(f: (n: number) => Promise<number>, x: number): Promise<number> {
  return (await f(x)) + 1
}
async function each(xs: string[], f: (s: string) => Promise<void>): Promise<void> {
  for (const x of xs) await f(x)
}
type Props = { params: Promise<{ id: string }>; title?: string }
async function page({ params, title }: Props): Promise<string> {
  const { id } = await params
  return "id=" + id + " " + (title ?? "-")
}
export async function main(): Promise<void> {
  const r = Resp.json({ a: 1, b: [1, 2] }, { status: 201 })
  console.log(r.status, r.body)
  console.log(Resp.json("x").body, NextResp.json([true]).body)
  const n = NextResp.redirect("/x")
  console.log(n.status, n.body)
  console.log(await run(twice, 3))
  console.log(await run(async (n) => n + 10, 3))
  await each(["a", "b"], log)
  console.log(await page({ params: Promise.resolve({ id: "7" }) }))
  console.log(await page({ params: { id: "8" }, title: "t" }))
  const v = await "plain"
  console.log(v, await Promise.resolve(42))
}
