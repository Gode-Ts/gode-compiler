interface User {
  id?: string
  email?: string | null
  name?: string | null
  role?: string
}

interface AppUser {
  id: string
  email: string
  name: string
  role: string
}

function roleOf<T extends { id: string }>(user: User | undefined): string {
  const app = user as T | undefined
  return app ? app.id : "none"
}

function describe(user: User | undefined): string {
  const app = user as AppUser | undefined
  if (!app) {
    return "anon"
  }
  return app.name + " <" + app.email + "> " + app.role
}

export async function main(): Promise<void> {
  const user: User = { id: "u1", email: "ana@example.com", name: "Ana", role: "owner" }
  console.log(describe(user))
  console.log(describe(undefined))
  console.log(roleOf<AppUser>(user))
  const one = user as AppUser
  console.log(one.id, one.role)
}
