type Clock = () => number

class RateLimiter {
  constructor(private readonly limit: number, private readonly now: Clock = Date.now) {}

  windowStart(windowMs: number): number {
    return this.now() - (this.now() % windowMs)
  }

  fresh(at: number): boolean {
    return this.now() - at < this.limit
  }
}

function makeLimiter(config: { now?: Clock }): RateLimiter {
  return new RateLimiter(60_000, config.now ?? Date.now)
}

export async function main(): Promise<void> {
  const fixed = new RateLimiter(1000, () => 1_700_000_123_456)
  console.log(fixed.windowStart(60_000), fixed.fresh(1_700_000_123_000))
  const real = makeLimiter({})
  const start = Date.now()
  console.log(real.fresh(start), real.windowStart(1) >= start, makeLimiter({ now: () => 5 }).windowStart(2))
}
