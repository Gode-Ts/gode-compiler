// A generic class that extends a class, "k" in an instance of the base
// class, views of an error as a partial type, and object literals spread
// into a typed object.
class AppError extends Error {
  readonly code: string
  constructor(message: string, code: string) {
    super(message)
    this.name = "AppError"
    this.code = code
  }
  describe(): string {
    return this.name + "[" + this.code + "]: " + this.message
  }
}

class JobError<TSummary = unknown> extends AppError {
  readonly summary: TSummary
  constructor(message: string, summary: TSummary) {
    super(message, "job.failed")
    this.name = "JobError"
    this.summary = summary
  }
}

interface Options {
  code?: string
  retry?: boolean
  name?: string
}

interface WideOptions extends Options {
  extra: number
}

interface Out {
  code: string
  has?: boolean
  n?: number
  retry?: boolean
  name?: string
}

function summaryOf(e: AppError): unknown {
  return "summary" in e ? e.summary : "none"
}

function context(error: AppError): Record<string, unknown> {
  return {
    code: error.code,
    ...("summary" in error ? { summary: error.summary } : {}),
  }
}

function make(b: boolean, e: { n?: number }, options?: Options): Out {
  return { code: "k", ...(b ? { has: true } : {}), ...(e.n ? { n: e.n } : {}), ...options }
}

function widen(options: WideOptions): Out {
  return { code: "w", name: "first", ...options }
}

function codeOf(cause: unknown): string {
  if (cause instanceof Error) {
    const view = cause as { code?: string; message?: string }
    const partial = cause as Partial<AppError>
    return String(view.code ?? "none") + " " + view.message + " " + partial.name
  }
  return "?"
}

export function main(): void {
  const j = new JobError("job", { done: 2, failed: 1 })
  console.log(j.describe(), j.summary.done, j.summary.failed, j instanceof AppError, j instanceof Error)
  const k = new JobError<string[]>("lista", ["a", "b"])
  console.log(k.summary.join("+"), k.name, k.code)
  try {
    throw k
  } catch (err) {
    if (err instanceof AppError) console.log("app", err.code, err.message)
  }
  console.log(JSON.stringify(summaryOf(j)), summaryOf(new AppError("y", "c")))
  console.log(JSON.stringify(context(k)), JSON.stringify(context(new AppError("b", "c"))))
  console.log(JSON.stringify(make(true, { n: 2 })), JSON.stringify(make(false, {}, { retry: true })))
  console.log(JSON.stringify(make(false, {}, { code: "o" })), JSON.stringify(make(false, {}, undefined)))
  // A wider object spread: the properties Out has.
  const w = widen({ extra: 1, retry: false })
  console.log(w.code, w.name, w.retry, w.has)
  console.log(codeOf(j), "|", codeOf(new Error("plain")), "|", codeOf(3))
}
