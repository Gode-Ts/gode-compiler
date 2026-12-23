export interface Consumer {
  readonly isRunning: boolean
  readonly name: string
  start(): void
  stop(): Promise<void>
}

function make(name: string): Consumer {
  let running = false
  let starts = 0
  return {
    get isRunning() {
      return running
    },
    name,
    start() {
      if (running) return
      running = true
      starts++
    },
    async stop() {
      running = false
      console.log("stopped after", starts)
    },
  }
}

const ports: Record<string, unknown> = {}

export async function main(): Promise<void> {
  const c = make("pull")
  console.log(c.name, c.isRunning)
  c.start()
  c.start()
  console.log(c.isRunning)
  const seen = c
  await seen.stop()
  console.log(c.isRunning, seen.isRunning)
  ports["c"] = c
  const view = { running: c.isRunning, ...{ n: 1 } }
  console.log(JSON.stringify(view))
  await more()
}

export async function more(): Promise<void> {
  const c = make("x")
  c.start()
  const copy = { ...c }
  const rec: Record<string, unknown> = { ...c }
  await c.stop()
  console.log(copy.isRunning, c.isRunning, JSON.stringify(rec))
  const { isRunning } = c
  const n: { isRunning: boolean } = c
  console.log(isRunning, n.isRunning, JSON.stringify(c))
}
