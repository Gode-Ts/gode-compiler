type Empty = Record<never, never>

export type Success<TData extends object = Empty> = {
  message?: string
  ok: true
} & TData

export type Failure<TData extends object = Empty> = {
  message: string
  ok: false
} & TData

export type State<S extends object = Empty, F extends object = Empty> = Success<S> | Failure<F>

function ok<TData extends object = Empty>(input?: (TData & { message?: string }) | string): Success<TData> {
  if (typeof input === "string") {
    return { message: input, ok: true } as Success<TData>
  }
  return { ...(input ?? {}), ok: true } as Success<TData>
}

function fail<TData extends object = Empty>(message: string, data?: TData): Failure<TData> {
  return { ...(data ?? {}), message, ok: false } as Failure<TData>
}

function show(s: State<{ id: string }, { field: string }>): string {
  if (s.ok) return "ok " + s.id + " " + (s.message ?? "-")
  return "fail " + s.message + " " + s.field
}

export function main(): void {
  const a: Success = ok("hecho")
  const b = ok<{ id: string }>({ id: "7" })
  const c = fail<{ field: string }>("mal", { field: "email" })
  console.log(JSON.stringify(a), b.ok, b.id, b.message ?? "-", c.ok, c.message, c.field)
  console.log(show(b), show(c))
}
