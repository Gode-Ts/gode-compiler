// Exclude and Extract of unions of literals.
type Level = "fatal" | "error" | "warn" | "info" | "debug" | "trace" | "silent"
type Loud = Exclude<Level, "silent" | "debug" | "trace">
type Quiet = Extract<Level, "debug" | "trace" | "nope">

function pick(l: Loud): string {
  return l.toUpperCase()
}

export function main(): void {
  const all: Loud[] = ["fatal", "error", "warn", "info"]
  const q: Quiet = "trace"
  console.log(all.map(pick).join(","), q)
}
