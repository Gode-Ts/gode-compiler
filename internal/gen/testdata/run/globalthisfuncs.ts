// globalThis.setTimeout and its siblings: the global functions.
function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => {
    globalThis.setTimeout(resolve, ms)
  })
}

export async function main(): Promise<void> {
  const order: string[] = []
  const id = globalThis.setTimeout(() => order.push("never"), 5)
  globalThis.clearTimeout(id)
  await sleep(10)
  order.push("slept")
  const copy = globalThis.structuredClone({ a: [1, 2] })
  copy.a.push(3)
  console.log(order.join(","), copy.a.length)
}
