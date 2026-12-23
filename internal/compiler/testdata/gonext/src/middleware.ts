import { NextResponse } from "next/server"
import type { NextRequest } from "next/server"

export function middleware(request: NextRequest) {
  if (request.nextUrl.pathname === "/api/old") {
    return NextResponse.rewrite(new URL("/api/tasks", request.url))
  }
  if (request.nextUrl.pathname === "/api/private") {
    // A clone of the URL, its path and query set: href follows them.
    const url = request.nextUrl.clone()
    url.pathname = "/login"
    url.searchParams.set("callbackUrl", `${request.nextUrl.pathname}${request.nextUrl.search}`)
    return NextResponse.redirect(url)
  }
  if (request.headers.get("x-override") === "1") {
    // The request goes on with these headers, and no others.
    const headers = new Headers(request.headers)
    headers.set("x-real-ip", "10.9.9.9")
    return NextResponse.next({ request: { headers } })
  }
  if (request.headers.get("x-block") === "1") {
    return NextResponse.json({ error: "blocked" }, { status: 403 })
  }
  const res = NextResponse.next()
  res.headers.set("x-mw", request.nextUrl.pathname)
  return res
}

export const config = {
  matcher: ["/api/:path*"],
}
