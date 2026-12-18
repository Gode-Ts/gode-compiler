// Async functions as values, made in functions that are not async and
// called later: each runs in the context of its caller.
const calls: string[] = []

async function twice(n: number): Promise<number> {
  if (n < 0) {
    throw new Error("negativo")
  }
  return n * 2
}

function logged(name: string, fn: (n: number) => Promise<number>): (n: number) => Promise<number> {
  return async (n: number): Promise<number> => {
    calls.push(name + " empieza " + n)
    try {
      const r = await fn(n)
      calls.push(name + " ok " + r)
      return r
    } catch (e) {
      calls.push(name + " falló")
      throw e
    }
  }
}

class Registry {
  private handlers = new Map<string, (n: number) => Promise<number>>()
  add(name: string, fn: (n: number) => Promise<number>): void {
    this.handlers.set(name, logged(name, fn))
  }
  async run(name: string, n: number): Promise<number> {
    const h = this.handlers.get(name)
    if (h === undefined) {
      return -1
    }
    return await h(n)
  }
}

export async function main(): Promise<void> {
  const r = new Registry()
  r.add("doble", twice)
  r.add("suma", async (n: number) => n + 1)
  console.log(await r.run("doble", 4), await r.run("suma", 4), await r.run("nada", 1))
  try {
    await r.run("doble", -1)
  } catch (e) {
    console.log("atrapado", e instanceof Error ? e.message : "")
  }
  const fs = [logged("a", twice), logged("b", async (n: number) => n * 10)]
  for (const f of fs) {
    console.log(await f(3))
  }
  console.log(calls.join(" | "))
}
