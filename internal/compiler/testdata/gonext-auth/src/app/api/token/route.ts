import { getToken } from "next-auth/jwt"

// The claims of the request's session token, read as next-auth/jwt's
// getToken reads them: of the cookie, or a Bearer header; the second
// secret opens it.
export async function GET(request: Request): Promise<Response> {
  const token = await getToken({ req: request, secret: ["otra-clave", "una-clave-de-prueba-larga"], cookieName: "demo.session-token" })
  if (token === null) {
    return Response.json(null)
  }
  return Response.json({ sub: token.sub ?? null, email: token.email ?? null, role: token.role ?? null })
}
