// Classes that extend Error: thrown, caught and told apart with
// instanceof, two levels deep, with and without a constructor, their name
// and message, String() and templates of errors, and rethrowing.

class HttpError extends Error {
  constructor(message: string, public status: number) {
    super(message)
    this.name = "HttpError"
  }
  isClient(): boolean {
    return this.status >= 400 && this.status < 500
  }
}

class NotFoundError extends HttpError {
  constructor(public resource: string) {
    super(`${resource} not found`, 404)
    this.name = "NotFoundError"
  }
}

class ValidationError extends Error {
  fields: string[] = []
}

class Plain extends Error {}

function find(id: number): string {
  if (id < 0) throw new ValidationError("negative id")
  if (id === 0) throw new NotFoundError("user")
  if (id > 100) throw new HttpError("too big", 413)
  if (id === 7) throw new Error("unlucky")
  if (id === 8) throw new Plain()
  return "user" + id
}

function attempt(id: number): string {
  let r = ""
  try {
    r = find(id)
  } catch (e) {
    if (e instanceof NotFoundError) {
      return `404 ${e.resource} (${e.message}) client=${e.isClient()}`
    }
    if (e instanceof HttpError) {
      return `${e.status} ${e.name}: ${e.message}`
    }
    if (e instanceof ValidationError) {
      e.fields.push("id")
      return `invalid ${e.fields.join()} ${e.name} ${String(e)} ${e}`
    }
    return `other ${e.name} [${e.message}] ${String(e)} ${e instanceof Error} ${e instanceof Plain} ${e}`
  }
  return r
}

function rethrow(): void {
  try {
    find(0)
  } catch (e) {
    if (e instanceof HttpError && e.status === 404) {
      throw new HttpError("wrapped: " + e.message, 500)
    }
    throw e
  }
}

export function main(): void {
  for (const id of [-1, 0, 5, 7, 8, 200]) console.log(attempt(id))
  try {
    rethrow()
  } catch (e) {
    console.log(e.message, e instanceof HttpError, e instanceof NotFoundError)
  }
  const err = new NotFoundError("page")
  const h: HttpError = err
  const asErr: Error = err
  console.log(h.status, h.isClient(), err.resource, asErr.message, asErr.name, err instanceof HttpError)
  console.log(JSON.stringify({ status: err.status, msg: err.message }))
}
