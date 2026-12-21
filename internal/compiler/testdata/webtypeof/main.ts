interface Handlers {
  GET: (request: Request) => Promise<Response>
  POST: (request: Request) => Promise<Response>
}

function make(): { handlers: Handlers } {
  return {
    handlers: {
      GET: async (request) => new Response("get " + new URL(request.url).pathname),
      POST: async (request) => new Response("post " + (await request.text())),
    },
  }
}

const auth = make()
const originalPost = auth.handlers.POST
type PostRequest = Parameters<typeof originalPost>[0]

export const handlers = {
  ...auth.handlers,
  POST: async (request: PostRequest) => {
    if (new URL(request.url).pathname.endsWith("/blocked")) {
      return new Response("no", { status: 429 })
    }
    return originalPost(request)
  },
}

export async function main(): Promise<void> {
  const a = await handlers.POST(new Request("http://x/api/auth/callback", { method: "POST", body: "hola" }))
  const b = await handlers.POST(new Request("http://x/blocked", { method: "POST", body: "x" }))
  const c = await handlers.GET(new Request("http://x/api/auth/session"))
  console.log(await a.text(), b.status, await c.text())
}
