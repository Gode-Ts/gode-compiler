// pino as gode compiles it. options.out is what pino 10.3.1 prints under
// Node, less the frames of the stacks, which gode has not.
import pino from "pino"

export function main(): void {
  const named = pino({ base: { app: "x", name: "viejo" }, name: "nuevo", timestamp: false, messageKey: "message" })
  named.info("ok")
  named.info({ a: 1 })
  named.info()
  named.warn(42 as unknown)
  named.child({ step: 1 }).info({ message: "propio" }, "gana el argumento")
  try {
    named.level = "verbose"
  } catch (e) {
    named.error(e instanceof Error ? e.message : "")
  }
  try {
    pino({ level: "verbose" as "info" })
  } catch (e) {
    named.error(e instanceof Error ? e.message : "")
  }
}
