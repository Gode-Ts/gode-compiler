// Generic wrappers of functions, (...args: TArgs) => R: TArgs is the
// tuple of the parameters of the function given.
const seen: string[] = []

function traced<TArgs extends unknown[], TResult>(name: string, fn: (...args: TArgs) => Promise<TResult>): (...args: TArgs) => Promise<TResult> {
  return async (...args: TArgs): Promise<TResult> => {
    seen.push(name + "(" + args.length + ")")
    const result = await fn(...args)
    seen.push(name + " listo")
    return result
  }
}

function timed<TArgs extends unknown[], TResult>(fn: (...args: TArgs) => TResult): (...args: TArgs) => TResult {
  return (...args: TArgs): TResult => {
    seen.push("timed")
    return fn(...args)
  }
}

async function join(a: string, b: number): Promise<string> {
  return a + "-" + b
}

async function ping(): Promise<string> {
  return "pong"
}

function area(w: number, h: number): number {
  return w * h
}

export async function main(): Promise<void> {
  const j = traced("join", join)
  const p = traced("ping", ping)
  console.log(await j("x", 2), await p())
  const a = timed(area)
  console.log(a(3, 4))
  const pair: [string, number] = ["y", 7]
  console.log(await join(...pair))
  console.log(seen.join(", "))
}
