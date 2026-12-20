import { routeIds as coreRouteIds } from "@pd/core/public-contract"
import { moduleName } from "@pd/core/module"
import { loginRoute } from "./a"

export function main(): void {
  console.log(coreRouteIds.identity.login, coreRouteIds.tenant, moduleName(), loginRoute())
}
