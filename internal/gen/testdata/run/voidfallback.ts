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
  await ignoreError(cache.recordHit(false), undefined)
  await ignoreError(cache.recordHit(true), undefined)
  const a = await ignoreError(cache.find("a"), null)
  const x = await ignoreError(cache.find("x"), null)
  console.log(cache.hits, a, x)
}
