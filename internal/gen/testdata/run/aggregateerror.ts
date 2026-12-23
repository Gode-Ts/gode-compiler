async function disconnectAll(names: string[]): Promise<number> {
  const results = await Promise.allSettled(
    names.map(async (n) => {
      if (n.startsWith("x")) {
        throw new Error("cannot disconnect " + n)
      }
    }),
  )
  const failures = results.flatMap((r) => (r.status === "rejected" ? [r.reason] : []))
  if (failures.length > 0) {
    throw new AggregateError(failures, `Failed to disconnect ${failures.length} client(s)`)
  }
  return names.length
}

export async function main(): Promise<void> {
  console.log(await disconnectAll(["a", "b"]))
  try {
    await disconnectAll(["a", "x1", "x2"])
  } catch (e) {
    console.log(e instanceof Error ? e.name + " | " + e.message + " | " + String(e) : "?")
  }
  const agg = new AggregateError([new Error("one")], "many")
  console.log(agg.message, agg.name)
}
