import { auth } from "@/lib/auth"
import { login, logout } from "./actions"

export default async function Home() {
  const session = await auth()
  if (!session?.user) {
    return (
      <form action={login}>
        <input name="email" />
        <input name="password" type="password" />
        <input type="hidden" name="redirectTo" value="/" />
        <button>Entrar</button>
      </form>
    )
  }
  return (
    <div>
      <p>
        Hola {session.user.name} ({session.user.email}, {session.user.role ?? "sin rol"}, {session.user.id})
      </p>
      <form action={logout}>
        <button>Salir</button>
      </form>
    </div>
  )
}
