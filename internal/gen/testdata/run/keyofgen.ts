// K extends keyof T and T[K] in generic functions and methods of the
// program: each call with a property name makes an instance for it.
interface Settings {
  theme: string
  fontSize: number
  tags: string[]
}
interface Events {
  saved: { file: string; bytes: number }
  closed: { reason: string }
}
function prop<T, K extends keyof T>(obj: T, key: K): T[K] {
  return obj[key]
}
class Log {
  lines: string[] = []
  emit<K extends keyof Events>(name: K, payload: Events[K]): void {
    this.lines.push(`${name}: ${JSON.stringify(payload)}`)
  }
}
export function main(): void {
  const s: Settings = { theme: "dark", fontSize: 14, tags: ["a"] }
  const size = prop(s, "fontSize")
  const theme = prop(s, "theme")
  console.log(size + 1, theme.toUpperCase(), prop(s, "tags").length)
  const log = new Log()
  log.emit("saved", { file: "a.txt", bytes: 120 })
  log.emit("closed", { reason: "done" })
  console.log(log.lines)
}
