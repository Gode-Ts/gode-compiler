// A small router: RegExp routes, callbacks taking fewer parameters than
// their type, query strings, JSON responses.

type Handler = (req: Request) => Response
interface Request { method: string; path: string; query: Record<string, string>; body?: string }
interface Response { status: number; body: string; headers: Map<string, string> }

class Router {
  private routes: { method: string; pattern: RegExp; keys: string[]; handler: (req: Request, params: Record<string, string>) => Response }[] = []
  on(method: string, path: string, handler: (req: Request, params: Record<string, string>) => Response): this {
    const keys: string[] = []
    const src = path.replace(/:(\w+)/g, (_, k: string) => {
      keys.push(k)
      return "([^/]+)"
    })
    this.routes.push({ method, pattern: new RegExp(`^${src}$`), keys, handler })
    return this
  }
  handle(req: Request): Response {
    for (const r of this.routes) {
      if (r.method !== req.method) continue
      const m = r.pattern.exec(req.path)
      if (!m) continue
      const params: Record<string, string> = {}
      r.keys.forEach((k, i) => {
        params[k] = decodeURIComponent(m[i + 1])
      })
      return r.handler(req, params)
    }
    return json(404, { error: `no route for ${req.method} ${req.path}` })
  }
}

function json(status: number, data: unknown): Response {
  return { status, body: JSON.stringify(data), headers: new Map([["content-type", "application/json"]]) }
}

function parseUrl(url: string): { path: string; query: Record<string, string> } {
  const [path = "", qs = ""] = url.split("?")
  const query: Record<string, string> = {}
  for (const part of qs.split("&")) {
    if (!part) continue
    const [k = "", v = ""] = part.split("=")
    query[decodeURIComponent(k)] = decodeURIComponent(v.replace(/\+/g, " "))
  }
  return { path, query }
}

const users = [
  { id: 1, name: "Ann", email: "ann@x.io" },
  { id: 2, name: "Bo", email: "bo@y.io" },
]

const router = new Router()
  .on("GET", "/users", (req) => {
    const q = (req.query["q"] ?? "").toLowerCase()
    const found = users.filter((u) => u.name.toLowerCase().includes(q))
    return json(200, { count: found.length, users: found })
  })
  .on("GET", "/users/:id", (_req, params) => {
    const u = users.find((x) => x.id === parseInt(params.id, 10))
    return u ? json(200, u) : json(404, { error: "not found" })
  })
  .on("POST", "/echo/:word", (req, { word }) => json(201, { word, body: req.body ?? null, len: (req.body ?? "").length }))

export function main(): void {
  const reqs: [string, string, string?][] = [
    ["GET", "/users?q=a"],
    ["GET", "/users/2"],
    ["GET", "/users/9"],
    ["POST", "/echo/hi%20there", "payload"],
    ["DELETE", "/x"],
  ]
  for (const [method, url, body] of reqs) {
    const { path, query } = parseUrl(url)
    const res = router.handle({ method, path, query, body })
    console.log(res.status, res.headers.get("content-type"), res.body)
  }
}
