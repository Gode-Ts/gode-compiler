// Timers: setTimeout and setInterval call their function later, on its
// own; clearTimeout and clearInterval cancel them; the program runs until
// those still set have fired.
const log: string[] = []
let saved = 0

function schedule(label: string, ms: number): ReturnType<typeof setTimeout> {
  return setTimeout(() => {
    log.push(label)
    console.log("fired", label)
  }, ms)
}

async function save(n: number): Promise<void> {
  await new Promise((resolve) => setTimeout(resolve, 10))
  saved += n
}

export async function main(): Promise<void> {
  schedule("b", 250)
  schedule("a", 30)
  const cancelled = schedule("never", 60)
  clearTimeout(cancelled)
  clearTimeout(undefined)
  let ticks = 0
  let timer: ReturnType<typeof setInterval> | undefined
  timer = setInterval(() => {
    ticks++
    console.log("tick", ticks)
    if (ticks === 3 && timer !== undefined) {
      clearInterval(timer)
      timer = undefined
    }
  }, 100)
  setTimeout(async () => {
    await save(2)
    console.log("saved", saved)
  }, 150)
  await new Promise((resolve) => setTimeout(resolve, 5))
  console.log("before", log.length, cancelled > 0)
  setTimeout(() => {
    console.log("last", log.join(","), ticks, saved)
  }, 500)
}
