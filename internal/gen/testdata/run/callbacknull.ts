// A callback that returns null beside one type T: it returns T | null.
interface RideRecord {
  id: string
  status: string
}

async function transaction<T>(fn: (tx: number) => Promise<T>, options?: { timeout: number }): Promise<T> {
  return fn(options?.timeout ?? 1)
}

class Repo {
  async decide(response: string): Promise<RideRecord | null> {
    return transaction(
      async (tx) => {
        if (response === "skip") {
          return null
        }
        if (tx > 5) {
          return null
        }
        const accepted = { id: "r" + tx, status: response }
        return accepted
      },
      { timeout: 3 },
    )
  }
}

async function fare(km: number): Promise<number | null> {
  return transaction(async (tx) => {
    if (km <= 0) {
      return null
    }
    return km * tx * 2
  })
}

export async function main(): Promise<void> {
  const repo = new Repo()
  console.log(await repo.decide("skip"), await repo.decide("accepted"))
  console.log(await fare(0), await fare(4))
  const late = await transaction(async () => (Date.now() < 0 ? "never" : null))
  console.log(late)
}
