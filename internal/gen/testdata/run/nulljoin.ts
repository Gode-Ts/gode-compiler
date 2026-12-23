// A type parameter given a value and null is of both, Rec | null, as
// TypeScript joins the candidates; a Promise<Rec> passes as a
// Promise<Rec | null>.
type Rec = { id: string }

async function orFallback<T>(promise: Promise<T>, fallback: T): Promise<T> {
  try {
    return await promise
  } catch {
    return fallback
  }
}

async function save(id: string): Promise<Rec> {
  if (id === "") throw new Error("empty")
  return { id }
}

async function count(n: number): Promise<number> {
  return n
}

export async function main(): Promise<void> {
  const a = await orFallback(save("x"), null)
  const b = await orFallback(save(""), null)
  const c = await orFallback(count(2), undefined)
  console.log(a?.id ?? "none", b?.id ?? "none", c ?? -1)
}
