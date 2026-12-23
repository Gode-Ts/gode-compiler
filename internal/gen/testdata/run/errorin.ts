class HttpError extends Error {
  readonly status: number
  constructor(message: string, status: number) {
    super(message)
    this.name = "HttpError"
    this.status = status
  }
}

function statusOf(error: Error): number {
  return typeof error === "object" && error !== null && "status" in error && error.status === 404 ? 404 : 400
}

interface Outcome {
  error: Error
}

function describe(result: Outcome): string {
  if ("status" in result.error) {
    return "status " + String(result.error.status)
  }
  return "plain " + result.error.message + " " + String("message" in result.error)
}

export async function main(): Promise<void> {
  console.log(statusOf(new HttpError("missing", 404)), statusOf(new HttpError("bad", 422)), statusOf(new Error("x")))
  console.log(describe({ error: new HttpError("gone", 410) }), "|", describe({ error: new Error("boom") }))
}
