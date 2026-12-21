import NextAuth, { type NextAuthConfig } from "next-auth"

import Credentials from "next-auth/providers/credentials"

interface Account {
  id: string
  email: string
  name: string
  role: string
}

const accounts: Account[] = [{ id: "u1", email: "ana@example.com", name: "Ana", role: "owner" }]

function check(credentials: Record<string, unknown>): Account | null {
  const email = typeof credentials.email === "string" ? credentials.email : ""
  const password = typeof credentials.password === "string" ? credentials.password : ""
  const found = accounts.find((a) => a.email === email)
  return found && password === "secreto" ? found : null
}

const authCookies: NextAuthConfig["cookies"] = {
  sessionToken: { name: "demo.session-token", options: { httpOnly: true, sameSite: "lax", path: "/" } },
}

export const { handlers, auth, signIn, signOut } = NextAuth({
  secret: "una-clave-de-prueba-larga",
  trustHost: true,
  session: { strategy: "jwt" },
  cookies: authCookies,
  providers: [
    Credentials({
      credentials: {},
      authorize: async (credentials) => check(credentials),
    }),
  ],
  callbacks: {
    jwt: async ({ token, user }) => {
      if (user?.role) {
        token.role = user.role
      }
      return token
    },
    session: async ({ session, token }) => {
      if (session.user && token.sub) {
        session.user.id = token.sub
        session.user.role = token.role
      }
      return session
    },
  },
  logger: { error: (error) => console.log("auth error:", error.name) },
})
