// pino as gode compiles it. logger.out is what pino 10.3.1 prints under
// Node, less the frames of the stacks, which gode has not.
import pino, { type Logger, type LoggerOptions, type LevelWithSilent } from "pino"

class NotFound extends Error {
  code: string
  constructor(message: string, code: string) {
    super(message)
    this.code = code
  }
}

class Gone extends Error {
  readonly since: number
  constructor(message: string) {
    super(message)
    this.name = "Gone"
    this.since = 2020
  }
}

function make(options: LoggerOptions | undefined, level: LevelWithSilent): Logger {
  return pino({ ...options, level, name: "svc" })
}

export function main(): void {
  const log = make({ base: {}, timestamp: false }, "debug")
  log.info("hola")
  log.debug({ operation: "crear", count: 2, ok: true, tags: ["a", "b"] }, "empezó")
  log.trace("no sale")
  const child = log.child({ requestId: "r-1", name: "hijo" })
  child.warn({ durationMs: 12, nested: { a: [1, 2], b: "c" } }, "lento")
  child.error({ err: new Error("se cayó"), operation: "crear" }, "falló")
  child.error(new NotFound("no está", "E404"))
  child.info({ err: new Error("afuera", { cause: new Error("adentro") }) })
  child.info({ msg: "propio", err: new Error("no pisa") })
  child.warn({ err: new Gone("ya no"), extra: new Gone("otro") })
  log.level = "error"
  child.info("no sale")
  child.fatal({ n: NaN, level: log.level, childLevel: child.level }, "fatal")
  child.fatal({ warn: log.isLevelEnabled("warn"), fatal: child.isLevelEnabled("fatal"), nope: child.isLevelEnabled("nope") })
  const quiet = pino({ level: "silent", base: null, timestamp: false })
  quiet.fatal("nada")
}
