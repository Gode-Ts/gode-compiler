// Methods called by a computed name, logger[level](msg).
type Level = "info" | "warn" | "error"

class Logger {
  lines: string[] = []
  private prefix = ">"
  info(msg: string): void {
    this.lines.push(this.prefix + "info " + msg)
  }
  warn(msg: string): void {
    this.lines.push(this.prefix + "warn " + msg)
  }
  error(msg: string): void {
    this.lines.push(this.prefix + "error " + msg)
  }
  count(): number {
    return this.lines.length
  }
}

class Calc {
  double(n: number): number {
    return n * 2
  }
  square(n: number): number {
    return n * n
  }
}

function levelOf(i: number): Level {
  return i === 0 ? "info" : i === 1 ? "warn" : "error"
}

export function main(): void {
  const log = new Logger()
  for (let i = 0; i < 3; i++) {
    log[levelOf(i)]("paso " + i)
  }
  const level: Level | undefined = undefined
  log[level ?? "info"]("por defecto")
  console.log(log.lines.join(" | "), log.count())
  const calc = new Calc()
  const ops = ["double", "square"]
  console.log(ops.map((op) => calc[op as "double" | "square"](7)).join(","))
  try {
    const op: string = "cube"
    calc[op as "double"](2)
  } catch (e) {
    console.log(e instanceof TypeError, e instanceof Error ? e.name : "")
  }
}
