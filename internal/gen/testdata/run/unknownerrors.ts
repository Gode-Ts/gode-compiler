// instanceof on an unknown, as a catch's error passed on in strict
// TypeScript: Error, a native error's name and a class of the program.

class DomainError extends Error {
  readonly code: string
  constructor(code: string, message: string) {
    super(message)
    this.name = "DomainError"
    this.code = code
  }
}

class NotFound extends DomainError {
  constructor(what: string) {
    super("not_found", what + " no existe")
  }
}

class Point {
  constructor(readonly x: number) {}
}

function describe(error: unknown): string {
  if (error instanceof NotFound) return "404 " + error.code + " " + error.message
  if (error instanceof DomainError) return "400 " + error.code + " " + error.message
  if (error instanceof RangeError) return "range " + error.message
  if (error instanceof Error) return "500 " + error.name + ": " + error.message
  if (error instanceof Point) return "point " + error.x
  return "? " + JSON.stringify(error)
}

function attempt(f: () => void): string {
  try {
    f()
    return "ok"
  } catch (error) {
    return describe(error)
  }
}

export function main(): void {
  console.log(attempt(() => { throw new NotFound("la tarea 7") }))
  console.log(attempt(() => { throw new DomainError("title_required", "el título es obligatorio") }))
  console.log(attempt(() => { throw new RangeError("fuera de rango") }))
  console.log(attempt(() => { throw new Error("se rompió") }))
  console.log(attempt(() => { JSON.parse("{") }).startsWith("500 SyntaxError"))
  console.log(attempt(() => {}))
  console.log(describe(new Point(3)), describe("texto"), describe(42))
  const e: unknown = new DomainError("x", "y")
  console.log(e instanceof Error, e instanceof NotFound, e instanceof DomainError)
}
