// An object of functions and class instances passed through unknown to a
// function whose parameter is a typed object ({ ...context, zentra } to an
// API handler): its keys are the fields, functions included.
interface Runtime {
  query: { execute(id: string, input: { n: number }): string }
  name: string
}

interface RequestContext {
  path: string
  params?: Record<string, string>
}

interface HandlerContext extends RequestContext {
  zentra: Runtime
}

function invoke(handleable: unknown, context: Record<string, unknown>): unknown {
  return typeof handleable === "function" ? Reflect.apply(handleable, undefined, [context]) : handleable
}

function dashboard(context: HandlerContext): string {
  const id = context.params?.id ?? "none"
  return `${context.path} ${id} ${context.zentra.name} ${context.zentra.query.execute("q1", { n: 2 })}`
}

const runtime: Runtime = {
  name: "rt",
  query: {
    execute(id, input) {
      return `${id}:${input.n * 10}`
    },
  },
}

const handlers: unknown[] = [dashboard]

export function main(): void {
  const request: RequestContext = { path: "/fleet", params: { id: "7" } }
  console.log(invoke(handlers[0], { ...request, zentra: runtime }))
  const bare: RequestContext = { path: "/bare" }
  console.log(invoke(handlers[0], { ...bare, zentra: runtime }))
}
