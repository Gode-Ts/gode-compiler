// Object.assign({}, ...sources): a new object, as {...a, ...b}.
interface Opts {
  color: string
  size: number
  tags: string[]
}
const defaults: Opts = { color: "red", size: 3, tags: ["a"] }
function withOpts(o: Partial<Opts>): Opts {
  return Object.assign({}, defaults, o)
}
function main1(): void {
  const merged = Object.assign({}, defaults, { size: 5 })
  const copy = { ...merged, tags: [...merged.tags, "b"] }
  console.log(merged, copy, Object.keys(copy).length, defaults.size)
  console.log(withOpts({ color: "blue" }), withOpts({}))
}
interface Conf {
  host: string
  port?: number
  debug: boolean
}
function configure(over: Partial<Conf>): Required<Conf> {
  const base: Conf = { host: "localhost", debug: false }
  const c = { ...base, ...over }
  return { host: c.host, port: c.port ?? 80, debug: c.debug }
}
function freeze(c: Readonly<Conf>): string {
  return `${c.host}:${c.port ?? "-"}`
}
function main2(): void {
  console.log(configure({}), configure({ port: 8080, debug: true }), freeze({ host: "h", debug: true }))
  const p: Partial<Conf> = {}
  p.host = "set"
  console.log(p, Object.keys(p))
}
export function main(): void {
  main1()
  main2()
}
