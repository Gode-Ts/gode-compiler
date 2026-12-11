const log: string[] = []
let ready = false

function setUp(name: string): void {
  log.push("setup " + name)
  ready = true
}

function report(): void {
  console.log(log.join(", "), ready)
}

setUp("db")
setUp("cache")

export function main(): void {
  report()
}
