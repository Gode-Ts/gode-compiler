// void f() of an async f starts it: it runs until it first waits, and
// the code after goes on while it does, as JavaScript runs it.
function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms))
}

let ticks = 0
const log: string[] = []

async function emit(label: string): Promise<void> {
  log.push("start " + label)
  await sleep(20)
  ticks++
  log.push("end " + label + " " + ticks)
}

async function quick(label: string): Promise<number> {
  log.push("quick " + label)
  return 1
}

export async function main(): Promise<void> {
  void emit("a")
  log.push("after a")
  void quick("b")
  log.push("after b")
  await sleep(50)
  log.push("slept")
  console.log(log.join("\n"))
}
