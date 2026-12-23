// AsyncLocalStorage across chains that interleave: each reads its own store
// after its awaits, a timer set inside run reads run's, outside none.
import { AsyncLocalStorage } from "node:async_hooks"

const requestId = new AsyncLocalStorage<string>()
const log: string[] = []

function current(): string {
  return requestId.getStore() ?? "none"
}

async function pause(ms: number): Promise<void> {
  await new Promise<void>((resolve) => setTimeout(resolve, ms))
}

async function handle(id: string, ms: number): Promise<void> {
  await requestId.run(id, async () => {
    for (let i = 0; i < 3; i++) {
      log.push(id + "#" + i + "=" + current())
      await pause(ms)
    }
    setTimeout(() => {
      log.push(id + " timer=" + current())
    }, 5)
  })
  log.push(id + " after=" + current())
}

export async function main(): Promise<void> {
  void handle("r1", 7)
  void handle("r2", 11)
  void handle("r3", 3)
  log.push("main=" + current())
  await pause(80)
  log.sort()
  for (const line of log) {
    console.log(line)
  }
}
