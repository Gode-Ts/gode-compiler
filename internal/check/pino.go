package check

import "github.com/Gode-Ts/gode-compiler/internal/syntax"

// The npm package pino is TypeScript of its own, PinoSource, added to the
// program when a file imports it: loggers that write a JSON line to
// stdout for each message, as pino 10 does by default, through three
// functions of the runtime. The compiler renames what a file imports from
// it to the names PinoSource declares, which the program cannot clash
// with.

// PinoModule is the package name, and PinoFile the file it is added as.
const (
	PinoModule = "pino"
	PinoFile   = "gode_pino.ts"
)

// PinoExports maps what gode supports of pino's exports to the names
// PinoSource gives them; "default" is the function pino().
var PinoExports = map[string]string{
	"default":         "godePino",
	"pino":            "godePino",
	"Logger":          "GodePinoLogger",
	"LoggerOptions":   "GodePinoLoggerOptions",
	"Level":           "GodePinoLevel",
	"LevelWithSilent": "GodePinoLevelWithSilent",
	"Bindings":        "GodePinoBindings",
}

// PinoSource is the module's TypeScript.
const PinoSource = `// pino, as gode compiles it: pino(options) is a logger that writes a JSON
// line to stdout for each message at its level or above.
export type GodePinoLevel = "fatal" | "error" | "warn" | "info" | "debug" | "trace"
export type GodePinoLevelWithSilent = GodePinoLevel | "silent"
export type GodePinoBindings = Record<string, unknown>

export interface GodePinoLoggerOptions {
  level?: GodePinoLevelWithSilent
  name?: string
  // base is an object, or null; unknown, to tell null from a base not
  // given.
  base?: unknown
  timestamp?: boolean
  enabled?: boolean
  messageKey?: string
  errorKey?: string
  // redact is paths, or { paths, censor?, remove? }.
  redact?: unknown
}

function godePinoValue(level: string): number {
  switch (level) {
    case "trace":
      return 10
    case "debug":
      return 20
    case "info":
      return 30
    case "warn":
      return 40
    case "error":
      return 50
    case "fatal":
      return 60
    case "silent":
      return Infinity
  }
  return -1
}

export class GodePinoLogger {
  private chindings: string
  private parent: GodePinoLogger | null
  // own is the level set on this logger; "" for a child, whose level is
  // its parent's until one is set.
  private own: string
  private time: boolean
  private messageKey: string
  private errorKey: string
  private redaction: string

  constructor(chindings: string, parent: GodePinoLogger | null, own: string, time: boolean, messageKey: string, errorKey: string, redaction: string) {
    this.chindings = chindings
    this.parent = parent
    this.own = own
    this.time = time
    this.messageKey = messageKey
    this.errorKey = errorKey
    this.redaction = redaction
  }

  get level(): string {
    if (this.own === "" && this.parent !== null) {
      return this.parent.level
    }
    return this.own
  }

  set level(level: string) {
    if (godePinoValue(level) < 0) {
      throw new Error("unknown level " + level)
    }
    this.own = level
  }

  isLevelEnabled(level: string): boolean {
    const value = godePinoValue(level)
    return value >= 0 && value >= godePinoValue(this.level)
  }

  child(bindings: unknown): GodePinoLogger {
    return new GodePinoLogger(this.chindings + __godePinoBindings(bindings, undefined), this, "", this.time, this.messageKey, this.errorKey, this.redaction)
  }

  trace(obj?: unknown, msg?: string): void {
    this.write(10, obj, msg)
  }

  debug(obj?: unknown, msg?: string): void {
    this.write(20, obj, msg)
  }

  info(obj?: unknown, msg?: string): void {
    this.write(30, obj, msg)
  }

  warn(obj?: unknown, msg?: string): void {
    this.write(40, obj, msg)
  }

  error(obj?: unknown, msg?: string): void {
    this.write(50, obj, msg)
  }

  fatal(obj?: unknown, msg?: string): void {
    this.write(60, obj, msg)
  }

  silent(obj?: unknown, msg?: string): void {}

  private write(level: number, obj: unknown, msg: string | undefined): void {
    if (level >= godePinoValue(this.level)) {
      __godePinoWrite(level, this.time, this.chindings, this.messageKey, this.errorKey, this.redaction, obj, msg)
    }
  }
}

function godePino(options?: GodePinoLoggerOptions): GodePinoLogger {
  const o: GodePinoLoggerOptions = options ?? {}
  const level = o.enabled === false ? "silent" : (o.level ?? "info")
  if (godePinoValue(level) < 0) {
    throw new Error("default level:" + level + " must be included in custom levels")
  }
  let chindings = ""
  if (o.base !== null) {
    const base: unknown = o.base === undefined ? __godePinoBase() : o.base
    chindings = __godePinoBindings(base, o.name)
  }
  const redaction = o.redact === undefined ? "" : __godePinoRedaction(o.redact)
  return new GodePinoLogger(chindings, null, level, o.timestamp ?? true, o.messageKey ?? "msg", o.errorKey ?? "err", redaction)
}
`

// PinoCall stands for the runtime functions of pino.
var PinoCall = &FuncInfo{Name: "pino", GoName: "pino", Type: &Func{Result: Void}}

func (c *Checker) pinoCall(e *syntax.CallExpr, name string) *Type {
	params := map[string][]*Type{
		"__godePinoBase":      {},
		"__godePinoBindings":  {Unknown, Unknown},
		"__godePinoWrite":     {Number, Bool, String, String, String, String, Unknown, Unknown},
		"__godePinoRedaction": {Unknown},
	}[name]
	if len(e.Args) != len(params) {
		c.errorf(e.Pos, "GODE_TYPE_002", "%s takes %d arguments", name, len(params))
		c.args(e.Args)
		return Invalid
	}
	for i, a := range e.Args {
		c.want(a, c.expr(a, params[i]), params[i])
	}
	c.noteCall(e.Pos, PinoCall)
	switch name {
	case "__godePinoBase":
		return RecordOf(Unknown)
	case "__godePinoBindings", "__godePinoRedaction":
		return String
	}
	return Void
}
