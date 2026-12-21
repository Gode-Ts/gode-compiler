// Route handlers a function makes, typed as Next.js calls them: some take
// (request, context), some only the request, and some return a Response
// with no Promise.
import { NextResponse } from "next/server.js"

declare global {
  interface Window {
    __tasksReady?: () => void
  }
}

export type RouteHandler = (
  request: Request,
  context: { readonly params: Promise<Record<string, string>> },
) => Promise<Response>

export function ownerApi(apiId: string): RouteHandler {
  return async (request, context) => {
    const params = await context.params
    return NextResponse.json({ apiId, method: request.method, params })
  }
}

export function corsOptions(methods: string): (request: Request) => Response {
  return (request) =>
    new Response(null, { status: 204, headers: { "access-control-allow-methods": methods, "x-path": new URL(request.url).pathname } })
}

export function plain(request: Request): Response {
  return Response.json({ plain: true, method: request.method })
}
