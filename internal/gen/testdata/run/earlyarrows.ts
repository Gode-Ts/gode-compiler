function machine(limit: number): string[] {
  const out: string[] = []
  const ping = (n: number) => {
    out.push("ping " + n)
    if (n < limit) {
      pong(n + 1)
    }
  }
  const pong = (n: number): void => {
    out.push("pong " + n)
    if (n < limit) {
      ping(n + 1)
    }
  }
  ping(1)
  return out
}

async function flow(): Promise<string> {
  let state = "idle"
  const start = async () => {
    state = "started"
    await finish("ok")
  }
  const finish = async (how: string) => {
    await new Promise((resolve) => setTimeout(resolve, 1))
    state = "finished " + how
  }
  await start()
  return state
}

function counter(): () => number {
  let n = 0
  const next = (): number => bump(1)
  const bump = (by: number): number => {
    n += by
    return n
  }
  return next
}

export async function main(): Promise<void> {
  console.log(machine(4).join(", "))
  console.log(await flow())
  const c = counter()
  c()
  console.log(c())
}
