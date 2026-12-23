interface Decision {
  allowed: boolean
  remaining: number
}

class Limiter {
  protected count = 0
  async consume(key: string, limit: number): Promise<Decision> {
    this.count++
    return { allowed: this.count <= limit, remaining: Math.max(0, limit - this.count) }
  }
}

class FailingStoreError extends Error {
  constructor() {
    super("store unavailable")
    this.name = "FailingStoreError"
  }
}

class Facade extends Limiter {
  constructor(private readonly broken: boolean) {
    super()
  }

  override async consume(key: string, limit: number): ReturnType<Limiter["consume"]> {
    if (this.broken) {
      throw new FailingStoreError()
    }
    const d = await super.consume(key, limit)
    return { ...d, remaining: d.remaining * 10 }
  }
}

async function load(id: string): Promise<{ id: string; n: number }> {
  return { id, n: id.length }
}

async function loadTwice(id: string): ReturnType<typeof load> {
  const a = await load(id)
  return { id: a.id + a.id, n: a.n * 2 }
}

export async function main(): Promise<void> {
  const f: Limiter = new Facade(false)
  console.log(JSON.stringify(await f.consume("k", 2)), JSON.stringify(await f.consume("k", 2)), JSON.stringify(await f.consume("k", 2)))
  try {
    await new Facade(true).consume("k", 1)
  } catch (e) {
    console.log(e instanceof Error ? e.name + ": " + e.message : "?")
  }
  console.log(JSON.stringify(await loadTwice("ab")))
}
