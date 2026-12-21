// The Web API in a program that is not a Next.js app: responses made and
// read, a request made, URLs parsed.
function toErrorResponse(error: unknown): Response {
  const message = error instanceof Error ? error.message : "Internal Server Error"
  const name = error instanceof Error ? error.name : "Error"
  return new Response(JSON.stringify({ error: { message, name } }), {
    headers: { "content-type": "application/json" },
    status: 404,
  })
}

async function handle(request: Request): Promise<Response> {
  const body = await request.json<{ title: string }>()
  return Response.json({ created: body.title, method: request.method }, { status: 201 })
}

interface LoginBody {
  email?: string
  password?: string
}

// await request.json() typed by what reads it: an as, or an annotation.
async function login(request: Request): Promise<string> {
  const copy = request.clone()
  let body: LoginBody
  try {
    body = (await request.json()) as LoginBody
  } catch {
    return "invalid"
  }
  const again: { email?: string } = await copy.json()
  return `${body.email ?? "-"}/${body.password ? "***" : "-"}/${again.email ?? "-"}`
}

export async function main(): Promise<void> {
  const r = toErrorResponse(new Error("no such alert"))
  console.log(r.status, r.ok, r.headers.get("content-type"), await r.text())
  const plain = new Response("hola")
  console.log(plain.status, plain.ok, plain.headers.get("content-type"), await plain.text())
  const created = await handle(new Request("http://localhost/alerts", { method: "POST", body: JSON.stringify({ title: "Disk" }) }))
  console.log(created.status, created.headers.get("content-type"), JSON.stringify(await created.json<{ created: string; method: string }>()))
  const url = new URL("/alerts?tenant=t1&tag=a&tag=b#top", "http://localhost:3000")
  console.log(url.href, url.pathname, url.searchParams.get("tenant"), url.searchParams.getAll("tag").join(","), url.hash)
  console.log(await login(new Request("http://localhost/login", { method: "POST", body: JSON.stringify({ email: "a@b.c", password: "x" }) })))
  console.log(await login(new Request("http://localhost/login", { method: "POST", body: "{nope" })))
  // A body passed on, as a proxy does, a clone, and a query built up.
  const upstream = new Response("image-bytes", { status: 200, headers: { "content-type": "image/png" } })
  const copy = upstream.clone()
  const forwarded = new Response(upstream.body, { status: 200, headers: { "cache-control": "no-store" } })
  console.log(await forwarded.text(), forwarded.headers.get("cache-control"), new Response(null).body === null, await copy.text(), copy.headers.get("content-type"))
  const search = new URLSearchParams({ tab: "trips y más" })
  search.set("page", "2")
  search.append("tag", "a&b")
  search.set("tab", "ratings (all)!")
  search.append("tag", "c~")
  search.delete("page")
  console.log(search.toString(), search.getAll("tag").join("|"), search.get("tab"))
  const redirect = Response.redirect("http://localhost/login", 303)
  console.log(redirect.status, redirect.headers.get("location"))
}
