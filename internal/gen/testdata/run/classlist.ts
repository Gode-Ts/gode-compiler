const apiKey = Symbol.for("demo.api")

type ApiMeta = { id: string; method: string }

type HandleableClass = {
  readonly name: string
  readonly prototype: object
  readonly handle?: unknown
}

type ApiClass = HandleableClass & {
  readonly [apiKey]?: ApiMeta
}

type ModuleOptions = {
  readonly id: string
  readonly apis?: readonly ApiClass[]
}

class AcceptApi {
  static async handle(body: string): Promise<string> {
    return "accept " + body
  }
}

class RejectApi {
  static async handle(body: string): Promise<string> {
    return "reject " + body
  }
}

class ListApi {
  static count = 3
  static async handle(body: string): Promise<string> {
    return "list " + body + " " + ListApi.count
  }
}

const driverApis = [AcceptApi, RejectApi] as const
const fleetApis = [ListApi]

function describe(options: ModuleOptions): string {
  return options.id + ": " + (options.apis ?? []).map((api) => api.name).join(",")
}

export async function main(): Promise<void> {
  const all = [...driverApis, ...fleetApis]
  console.log(describe({ id: "movitaxi", apis: [...driverApis, ...fleetApis] }), all.length, driverApis[1].name)
  console.log(await AcceptApi.handle("x"), await ListApi.handle("y"))
}
