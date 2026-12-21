import { ResultAsync } from "neverthrow"

function toError(e: unknown): Error {
  return e instanceof Error ? e : new Error(String(e))
}

async function fetchCount(tenantId: string): Promise<number> {
  if (tenantId === "bad") throw new Error("db down")
  return tenantId.length
}

function countTwice(tenantId: string): ResultAsync<number, Error> {
  return ResultAsync.fromPromise(
    (async () => {
      const a = await fetchCount(tenantId)
      const b = await fetchCount(tenantId + "x")
      return a + b
    })(),
    toError,
  )
}

function pick(custom: ((n: number) => string) | undefined, n: number): string {
  const fallback = (x: number) => `#${x}`
  return (custom ?? fallback)(n)
}

export async function main(): Promise<void> {
  const ok = await countTwice("t1")
  const bad = await countTwice("bad")
  console.log(ok.isOk() ? ok.value : -1, bad.isErr() ? bad.error.message : "")
  const label = (() => {
    const parts = ["a", "b"]
    return parts.join("-")
  })()
  console.log(label, pick(undefined, 3), pick((n) => `n=${n}`, 4))
  const computed = await (async () => {
    return (await fetchCount("abc")) * 2
  })()
  console.log(computed)
}
