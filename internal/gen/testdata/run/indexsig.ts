// An object type of properties and an index signature, as a Record of
// them, and a template literal type, as a string.
interface Datum {
  name: string
  value?: number
  [key: string]: string | number | undefined
}

interface Env {
  readonly [key: string]: string | undefined
  readonly CHANNEL?: string | undefined
}

type Route<N extends string> = `${N}.list`

function route(ns: string): Route<string> {
  return `${ns}.list`
}

export function main(): void {
  const d: Datum = { name: "a", value: 2, extra: "x" }
  const env: Env = { CHANNEL: "beta", OTHER: "1" }
  console.log(d.name, d.value, d["extra"], env.CHANNEL, env["OTHER"], route("tickets"))
}
