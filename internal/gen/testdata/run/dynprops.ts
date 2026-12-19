// What a page and API registry does with what it was given, held as
// unknown: a class with a static render or handle, a function, or a value;
// a handler with an execute method; an error with a status.
type RenderableClass = {
  readonly name: string
  readonly prototype: object
  readonly render?: unknown
}

interface Handler {
  execute(input: unknown): string
}

function isHandler(value: unknown): value is Handler {
  return typeof value === "object" && value !== null && "execute" in value && typeof value.execute === "function"
}

function isRenderableClass(renderable: unknown): renderable is RenderableClass & {
  render: (props: Record<string, unknown>) => Promise<unknown> | unknown
} {
  return typeof renderable === "function" && "render" in renderable && typeof renderable.render === "function"
}

function renderRegistered(renderable: unknown, props: Record<string, unknown>): Promise<unknown> | unknown {
  if (isRenderableClass(renderable)) {
    return renderable.render(props)
  }
  return typeof renderable === "function" ? Reflect.apply(renderable, undefined, [props]) : renderable
}

function readErrorStatus(error: unknown): number {
  if (typeof error === "object" && error !== null && "status" in error && typeof (error as { status: unknown }).status === "number") {
    return (error as { status: number }).status
  }
  return 500
}

class HomePage {
  static render(props: Record<string, unknown>): string {
    return `home of ${String(props.user)}`
  }
}

class AsyncPage {
  static async render(props: Record<string, unknown>): Promise<string> {
    return `async ${Object.keys(props).join("+")}`
  }
}

class Plain {}

class CountHandler {
  execute(input: unknown): string {
    return `count ${String(input)}`
  }
}

class HttpError extends Error {
  constructor(
    message: string,
    readonly status: number,
  ) {
    super(message)
  }
}

function greet(props: Record<string, unknown>): string {
  return `hi ${String(props.user)}`
}

export async function main(): Promise<void> {
  console.log(await renderRegistered(HomePage, { user: "ana" }))
  console.log(await renderRegistered(AsyncPage, { a: 1, b: 2 }))
  console.log(await renderRegistered(greet, { user: "leo" }))
  console.log(await renderRegistered("static text", {}))
  try {
    await renderRegistered(Plain, {})
  } catch (error) {
    console.log(error instanceof Error ? `${error.name}: ${error.message}` : "?")
  }
  const handler: unknown = new CountHandler()
  console.log(isHandler(handler), isHandler({ execute: 1 }), isHandler(null))
  if (isHandler(handler)) {
    console.log(handler.execute(3))
  }
  console.log(readErrorStatus(new HttpError("nope", 404)), readErrorStatus(new Error("x")), readErrorStatus({ status: 409 }), readErrorStatus("s"))
}
