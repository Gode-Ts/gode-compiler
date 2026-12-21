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
  // Headers made from other headers, as a proxy forwards them.
  const incoming = new Request("http://localhost/api/register", { method: "POST", headers: { "x-tenant": "t9", Accept: "text/plain" } })
  const forward = new Headers(incoming.headers)
  forward.set("x-forwarded-by", "gode")
  const proxied = new Request("http://upstream/register", { method: "POST", headers: forward })
  const back = new Response("{}", { status: 201, headers: { "content-type": "application/json", "x-trace": "1" } })
  const relayed = new Response(back.body, { status: back.status, headers: back.headers })
  console.log(proxied.headers.get("x-tenant"), proxied.headers.get("accept"), proxied.headers.get("x-forwarded-by"), incoming.headers.get("x-forwarded-by"), relayed.status, relayed.headers.get("x-trace"))
  const failed = replyJson({ ok: false }, 400)
  const withCors = replyJson({ ok: true }, 200, new Headers({ "access-control-allow-origin": "*" }))
  console.log(failed.status, failed.headers.get("content-type"), await failed.text(), withCors.headers.get("access-control-allow-origin"))
  // fetch of a port nothing listens on.
  try {
    await fetch("http://127.0.0.1:1/health", { method: "POST", body: "{}", headers: { "content-type": "application/json" }, signal: AbortSignal.timeout(2_000) })
    console.log("answered")
  } catch (error) {
    console.log(error instanceof Error ? `${error.name}: ${error.message}` : "other")
  }
  const redirect = Response.redirect("http://localhost/login", 303)
  console.log(redirect.status, redirect.headers.get("location"))
  // A URL's user and password, and what is not a URL, which throws.
  console.log(urlParts("http://ana:p%40ss@host.local:8080/x"), urlParts("https://example.com"), urlParts("not a url"))
}

function urlParts(raw: string): string {
  try {
    const u = new URL(raw)
    return [u.protocol, u.username, u.password, u.host, u.pathname].join("|")
  } catch (error) {
    return error instanceof TypeError ? `TypeError ${error.message}` : "other"
  }
}

function replyJson(body: unknown, status: number, headers: HeadersInit = {}): Response {
  const h = new Headers(headers)
  h.set("content-type", "application/json")
  return new Response(JSON.stringify(body), { status, headers: h })
}
