import { NextResponse } from "next/server"
import type { NextRequest } from "next/server"

export function middleware(request: NextRequest) {
  if (request.nextUrl.pathname === "/api/old") {
    return NextResponse.rewrite(new URL("/api/tasks", request.url))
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
