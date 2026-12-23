// An object read as an interface of optional fields (as), then written.
interface User {
  id?: string
  name?: string | null
}

interface Session {
  user?: User
  expires: string
}

function extend(session: Session, token: unknown): Session {
  const user = session.user as (typeof session.user & { role?: string }) | undefined
  const role = (token as { role?: unknown }).role
  if (user) {
    user.role = typeof role === "string" ? role : undefined
  }
  return session
}

export function main(): void {
  const s = extend({ user: { id: "u1", name: "Ana" }, expires: "x" }, { role: "admin" })
  console.log(JSON.stringify(s))
  const t = extend({ expires: "y" }, { role: "admin" })
  console.log(JSON.stringify(t))
  const u = extend({ user: { id: "u2" }, expires: "z" }, { role: 3 })
  console.log(JSON.stringify(u))
}
