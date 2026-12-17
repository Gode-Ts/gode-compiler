// neverthrow Results, which gode compiles natively; neverthrow.out is
// what neverthrow 8.2.0 prints under Node (the test runs offline).
import { err, ok, type Result } from "neverthrow"

class AppError extends Error {
  constructor(message: string, readonly code: string) {
    super(message)
    this.name = "AppError"
  }
}

class Email {
  private constructor(readonly value: string) {}
  static create(input: string): Result<Email, Error> {
    if (!input.includes("@")) return err(new AppError("inválido: " + input, "email"))
    return ok(new Email(input.toLowerCase()))
  }
}

function half(n: number): Result<number, string> {
  return n % 2 === 0 ? ok(n / 2) : err("impar " + n)
}

function parseAge(s: string): Result<number, AppError> {
  const n = Number(s)
  return Number.isNaN(n) ? err(new AppError("no es número", "age")) : ok(n)
}

const START: Result<number, string> = ok(3)

export function main(): void {
  const a = Email.create("Ana@Example.com")
  console.log(a.isOk(), a.isErr(), a.isOk() ? a.value.value : "-")
  const b = Email.create("nada")
  if (b.isErr()) console.log(b.error.message, b.error instanceof AppError)
  console.log(half(8).map((n) => n * 10).unwrapOr(-1), half(7).map((n) => n * 10).unwrapOr(-1))
  const chained = half(20).andThen(half).andThen(half)
  console.log(chained.isOk(), chained.isErr() ? chained.error : chained.value)
  console.log(half(12).andThen(half).andThen(half).match((v) => "ok " + v, (e) => "err " + e))
  const mapped = parseAge("x").mapErr((e) => e.code + ":" + e.message)
  console.log(mapped.isErr() ? mapped.error : "")
  const r: Result<string, Error> = parseAge("41").map((n) => "edad " + (n + 1))
  console.log(r.isOk() ? r.value : r.error.message)
  const emails = ["x@y.z", "malo"].map((s) => Email.create(s))
  console.log(emails.filter((e) => e.isOk()).length, emails.map((e) => (e.isOk() ? e.value.value : "err")).join(","))
  console.log(START.isOk() ? START.value : -1)
  const fallback = parseAge("z").orElse((e) => ok(e.code.length))
  console.log(fallback.isOk() ? fallback.value : -1)
  more()
}

function tick(ms: number): Result<void, Error> {
  if (!Number.isFinite(ms)) return err(new AppError("no finito", "tick"))
  return ok(undefined)
}

function maybe(s: string): Result<string | null, Error> {
  return s === "" ? ok(null) : ok(s)
}

function optional(s: string): Result<string | undefined, string> {
  return ok(s === "" ? undefined : s.trim())
}

export function more(): void {
  console.log(tick(5).isOk(), tick(Infinity).isErr())
  console.log(JSON.stringify(maybe("").unwrapOr("x")), maybe("a").unwrapOr("x"))
  console.log(optional(" b ").map((v) => (v === undefined ? "none" : v)).unwrapOr("?"), optional("").map((v) => v ?? "none").unwrapOr("?"))
}
