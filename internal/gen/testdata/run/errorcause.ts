// Errors with a cause, their stack's first line, new.target, String() of
// unknown values, type guards to classes, and types taken of functions.
interface MyOptions extends ErrorOptions {
  code?: string
}

const DEFAULT_CODE = "app"

class AppError extends Error {
  readonly code: string
  readonly kind: string
  constructor(message: string, options: MyOptions = {}, code = DEFAULT_CODE) {
    super(message, options)
    this.name = "AppError"
    this.code = options.code ?? code
    this.kind = new.target.name
  }
}

class DbError extends AppError {}

function isAppError(x: unknown): x is AppError {
  return x instanceof AppError
}

function build(message: string, retries: number, tags: [string, ...string[]]): string {
  return message + ":" + retries + ":" + tags.join("/")
}

type BuildArgs = Parameters<typeof build>
type Built = ReturnType<typeof build>

function later(): Built {
  const args: BuildArgs = ["m", 2, ["a", "b"]]
  return build(args[0], args[1], args[2])
}

export function main(): void {
  const root = new Error("raíz")
  const e = new Error("envuelve", { cause: root })
  console.log(e.message, e.cause instanceof Error, (e.cause as Error).message, e.stack?.split("\n")[0])
  const a = new AppError("falló", { cause: e, code: "x" })
  console.log(a.name, a.code, a.kind, a.cause instanceof Error, a.stack?.split("\n")[0])
  const b = new AppError("sin causa")
  console.log(b.cause === undefined, b.code, new DbError("db").kind)
  try {
    throw a
  } catch (err) {
    if (err instanceof Error) {
      console.log(err.name, err.message, (err.cause as Error).message)
    }
    if (isAppError(err)) {
      console.log("guard", err.code)
    }
    const asApp = err as AppError
    console.log(asApp.code)
  }
  const t = new TypeError("tipo", { cause: "texto" })
  console.log(t.name, t.cause)
  const values: unknown[] = ["s", 1, true, null, [1, 2], new Error("boom"), { a: 1 }]
  console.log(values.map((v) => String(v)).join(" | "))
  console.log(later())
}
