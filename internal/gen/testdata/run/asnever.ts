// x as never where a value of x's type is taken, as a typed route is
// passed to redirect: the value itself.
interface Router {
  push(href: string): string
}

const router: Router = {
  push: (href) => "to " + href,
}

function go(href: string, replace?: boolean): string {
  return (replace ? "replace " : "push ") + href
}

const routes = { home: "/", users: (id: string) => `/users/${id}` }

export function main(): void {
  const href = routes.home + "inicio"
  console.log(go(href as never))
  console.log(go(`/a/${routes.users("u1")}` as never, true))
  console.log(router.push(routes.users("u2") as never))
  const list: string[] = [href as never, "b"]
  console.log(list.join(","))
}
