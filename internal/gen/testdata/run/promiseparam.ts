async function ignoreError<T>(promise: Promise<T>, fallback: T): Promise<T> {
  try {
    return await promise
  } catch {
    return fallback
  }
}

class Cache {
  hits = 0
  async recordHit(fail: boolean): Promise<void> {
    if (fail) {
      throw new Error("down")
    }
    this.hits++
  }
  async find(key: string): Promise<string | null> {
    if (key === "x") {
      throw new Error("down")
    }
    return key === "a" ? "A" : null
  }
}

export async function main(): Promise<void> {
  const cache = new Cache()
  const a = await ignoreError(cache.find("a"), null)
  const x = await ignoreError(cache.find("x"), null)
  console.log(cache.hits, a, x)
  await extra()
}

let runs = 0
async function counted(label: string): Promise<number> {
  console.log("counted runs", label)
  runs++
  return runs * 10
}

async function twice(p: Promise<number>, label: string): Promise<number> {
  console.log("twice starts", label)
  const a = await p
  const b = await p
  return a + b
}

async function unused(p: Promise<number>): Promise<string> {
  console.log("unused starts")
  return "ignored"
}

export async function extra(): Promise<void> {
  console.log(await twice(counted("a"), "a"), runs)
  console.log(await unused(counted("b")), runs)
  console.log(await twice(Promise.resolve(7), "c"), runs)
}
