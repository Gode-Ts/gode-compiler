// string | Record<string, unknown>, typeof of a property that may be
// missing, and Records spread into an object written without a type.
type Ctx = Record<string, unknown>

interface Input {
  context?: string | Ctx
  count?: number
  label: string | null
}

function ctxOf(input: Input): Ctx {
  const context = typeof input.context === "string" ? { context: input.context } : (input.context ?? {})
  return { ...context, extra: 1 }
}

function both(a: Ctx, b: Ctx) {
  return { ...a, ...b, z: "last" }
}

export function main(): void {
  console.log(JSON.stringify(ctxOf({ context: "texto", label: null })))
  console.log(JSON.stringify(ctxOf({ context: { a: 1, b: "x" }, label: "l" })), JSON.stringify(ctxOf({ label: null })))
  console.log(JSON.stringify(both({ a: 1 }, { b: 2, a: 3 })))
  const v: string | Ctx = Math.random() > 2 ? "s" : { k: true }
  if (typeof v === "string") {
    console.log("str", v)
  } else {
    console.log("rec", JSON.stringify(v), Object.keys(v).length)
  }
  const inputs: Input[] = [{ count: 2, label: "a" }, { label: null }]
  for (const i of inputs) {
    console.log(typeof i.count, typeof i.label, typeof i.context)
  }
}
