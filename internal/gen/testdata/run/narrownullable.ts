// A nullable object type asserted as a nullable narrower one (a session's user).
interface Session {
  user?: { id?: string; email?: string | null; image?: string | null; name?: string | null; role?: string }
  expires: string
}

interface AdminActionSession {
  user?: { email?: string | null; id?: string; role?: string }
}

async function auth(n: number): Promise<Session | null> {
  if (n === 0) return null
  return { user: { id: "u" + n, email: n > 1 ? "a@b.c" : null, name: "N", role: "super-admin" }, expires: "x" }
}

async function context(n: number): Promise<string> {
  const session = (await auth(n)) as AdminActionSession | null
  const user = session?.user
  if (!user?.id) return "none"
  return `${user.id} ${user.email ?? "-"} ${user.role}`
}

export async function main(): Promise<void> {
  console.log(await context(0), "|", await context(1), "|", await context(2))
}
