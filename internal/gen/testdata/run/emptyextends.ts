// An interface that extends one and adds nothing: a value of the one it
// extends passes as it.
interface RouteResolver {
  href(routeId: string, params?: Record<string, string>): string | undefined
}

interface RouteApi extends RouteResolver {}

const defaultResolver: RouteResolver = {
  href: (routeId) => "/" + routeId,
}

class Runtime {
  readonly route: RouteApi
  constructor(resolver?: RouteResolver) {
    this.route = resolver ?? defaultResolver
  }
}

export function main(): void {
  const custom: RouteResolver = { href: (id, params) => "/x/" + id + (params?.tab ? "?tab=" + params.tab : "") }
  console.log(new Runtime().route.href("home"), new Runtime(custom).route.href("alerts", { tab: "open" }))
}
