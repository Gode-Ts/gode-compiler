import { routeIds } from "@pd/core/public-contract"

// A second file importing the const, once it is compiled.
export function loginRoute(): string {
  return `/${routeIds.identity.login}`
}
