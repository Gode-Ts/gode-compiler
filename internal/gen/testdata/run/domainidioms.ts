// Idioms of domain packages: string | Date told apart by instanceof,
// Number() of a match group that may be missing, a static field reading
// a constant, typeof of a generic function's instance, object methods
// with defaults, callbacks with defaults, a generic function as a value,
// randomUUID from node:crypto.
import { randomUUID } from "node:crypto"

export const INVALID_MESSAGE = "valor inválido"
const BOOT_ID = randomUUID()

class Code {
  static readonly invalidMessage = INVALID_MESSAGE
  static readonly prefix = `C-`
}

function dayOf(value: Date | string): string | Date {
  if (value instanceof Date) {
    if (Number.isNaN(value.getTime())) return value
    return value.toISOString().slice(0, 10)
  }
  return value.trim()
}

function describe(v: string | Date): string {
  if (typeof v !== "string") return "date " + (Number.isNaN(v.getTime()) ? "invalid" : v.toISOString())
  return "text " + v
}

const datePattern = /^(\d{4})-(\d{2})(?:-(\d{2}))?$/

function parts(text: string): string {
  const m = datePattern.exec(text)
  if (!m) return "none"
  const [, y, mo, d] = m
  return [Number(y), Number(mo), Number(d)].join("/")
}

function pair<T>(value: T, label: string) {
  return { value, label: label.toUpperCase() }
}

interface Labeled<T> {
  make(value: T): ReturnType<typeof pair<T>>
}

function labeler(prefix: string): Labeled<number> {
  return { make: (value: number) => pair(value, prefix + value) }
}

const formatter = {
  pad(text: string, width = 6): string {
    return text.padStart(width, ".")
  },
  wrap(text: string, open = "[", close = "]"): string {
    return open + text + close
  },
}

function firstOf<T extends readonly [string, ...string[]]>(values: T): string {
  return values[0] + "+" + (values.length - 1)
}

const kit = { firstOf } as const

function apply(f: (text: string, times?: number) => string): string {
  return f("ab") + "|" + f("ab", 3)
}

export function main(): void {
  console.log(Code.invalidMessage, Code.prefix)
  console.log(describe(dayOf(new Date(Date.UTC(2024, 4, 6, 12)))))
  console.log(describe(dayOf("  2024-02-03 ")))
  console.log(describe(dayOf(new Date("nope"))))
  const u: unknown = new Date(0)
  const s: unknown = "2024"
  console.log(u instanceof Date, s instanceof Date)
  console.log(parts("2024-05-06"), parts("2024-05"), parts("x"))
  const l = labeler("n").make(7)
  console.log(l.value, l.label)
  console.log(formatter.pad("x"), formatter.pad("x", 3), formatter.wrap("y"), formatter.wrap("y", "<", ">"))
  console.log(kit.firstOf(["a", "b", "c"]))
  console.log(apply((text, times = 1) => text.repeat(times)))
  const id = randomUUID()
  console.log(id.length, /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/.test(id), id !== randomUUID(), BOOT_ID.length)
}
