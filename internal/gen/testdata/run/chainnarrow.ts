interface Session {
  user?: {
    id?: string
    role?: string
  }
}

function needs(id: string): string {
  return "id=" + id
}

function check(session: Session | null): string {
  if (!session?.user?.id) {
    return "anon"
  }
  if (session.user.role !== "owner") {
    return "not owner " + needs(session.user.id)
  }
  return needs(session.user.id)
}

export async function main(): Promise<void> {
  console.log(check(null), check({}), check({ user: { id: "u1" } }), check({ user: { id: "u2", role: "owner" } }))
}
