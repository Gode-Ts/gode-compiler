type Opts = { a: number; b?: string }

function ctx(context: Record<string, unknown> | null, op: string): Record<string, unknown> {
  const out = {
    ...(context ?? {}),
    operation: op,
  }
  return out
}

function withOpts(o: Opts | undefined): Opts {
  return { ...(o ?? {}), a: 1 }
}

function both(x: Record<string, unknown> | undefined, y: Record<string, unknown> | null): Record<string, unknown> {
  return { ...(x || {}), ...(y ?? {}), z: true }
}

export function main(): void {
  console.log(JSON.stringify(ctx(null, "run")), JSON.stringify(ctx({ id: 7 }, "run")))
  console.log(JSON.stringify(withOpts(undefined)), JSON.stringify(withOpts({ a: 5, b: "x" })))
  console.log(JSON.stringify(both(undefined, { k: 1 })), JSON.stringify(both({ j: 2 }, null)))
}
