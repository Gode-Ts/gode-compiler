// A promise kept in a variable and awaited later: of an async call, or
// of a ternary of one and Promise.resolve; its error raised at the await.
interface Row {
  id: string
}

async function findMany(tag: string): Promise<Row[]> {
  console.log("query", tag)
  return [{ id: tag + "1" }, { id: tag + "2" }]
}

async function failing(fail: boolean): Promise<number> {
  if (fail) throw new Error("sin conexión")
  return 7
}

export async function main(): Promise<void> {
  const bad = failing(true)
  const good = failing(false)
  console.log("started both")
  try {
    console.log(await bad)
  } catch (e) {
    console.log("caught", (e as Error).message)
  }
  console.log(await good)
  const pending = findMany("a")
  console.log("after start")
  const rows = await pending
  console.log(rows.length)
  for (const featured of [true, false]) {
    const maybe = featured ? findMany("b") : Promise.resolve<Row[]>([])
    const plain = featured ? Promise.resolve([]) : findMany("c")
    console.log((await plain).length)
    console.log("between", featured)
    console.log((await maybe).map((r) => r.id).join(","))
  }
}
