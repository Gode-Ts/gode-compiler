// Promise.all over xs.map(...) and [f(), g()], run at once in an
// errgroup, or one after another when the callback changes shared state;
// await new Promise((r) => setTimeout(r, ms)), sleep helpers, async arrows
// and return f() of an async f.

async function fetchUser(id: number): Promise<string> {
  await new Promise<void>((r) => setTimeout(r, 10 - id))
  if (id === 99) throw new Error("no user " + id)
  return "user" + id
}

async function mainA(): Promise<void> {
  const ids = [1, 2, 3]
  const users = await Promise.all(ids.map((id) => fetchUser(id)))
  console.log(users)
  const lens = await Promise.all(ids.map(async (id) => {
    const u = await fetchUser(id)
    return u.length + id
  }))
  console.log(lens)
  try {
    await Promise.all([1, 99].map(async (id) => fetchUser(id)))
  } catch (e) {
    console.log("failed:", e.message)
  }
}

type Item = { id: number; price: number }

let fetched = 0

async function loadItem(id: number): Promise<Item> {
  await new Promise((resolve) => setTimeout(resolve, 5))
  return { id, price: id * 10 }
}

async function countedLoad(id: number): Promise<Item> {
  fetched++
  return loadItem(id)
}

async function save(it: Item): Promise<void> {
  await new Promise<void>((r) => setTimeout(() => r(), 1))
  if (it.price > 100) throw new Error("too expensive: " + it.id)
}

const sleep = (ms: number): Promise<void> => new Promise((r) => setTimeout(r, ms))

async function mainB(): Promise<void> {
  const items = await Promise.all([1, 2, 3].map(loadItem2))
  console.log(items)
  const total = (await Promise.all(items.map(async (it) => it.price * 2))).reduce((a, b) => a + b, 0)
  console.log(total)
  const seen: number[] = []
  const doubled = await Promise.all(items.map(async (it, i) => {
    const again = await loadItem(it.id + i)
    seen.push(again.id)
    return again.price
  }))
  console.log(doubled, seen)
  await Promise.all(items.map((it) => save(it)))
  try {
    await Promise.all([5, 20].map(async (id) => save(await loadItem(id))))
  } catch (e) {
    console.log("error:", e.message)
  }
  const pair = await Promise.all([loadItem(7), loadItem(8)])
  console.log(pair.map((p) => p.price))
  const counted = await Promise.all([countedLoad(1), countedLoad(2)])
  console.log(counted.length, fetched)
  await new Promise((resolve) => {
    setTimeout(resolve, 2)
  })
  console.log("done")
}

async function loadItem2(id: number): Promise<Item> {
  return loadItem(id)
}

const nap = (ms: number): Promise<void> => new Promise((r) => setTimeout(r, ms))
const load = async (id: number): Promise<number> => {
  await nap(2)
  return id * 2
}
async function mainC(): Promise<void> {
  await nap(1)
  console.log(await load(4))
  const local = async (n: number): Promise<number> => (await load(n)) + 1
  console.log(await local(5))
}

export async function main(): Promise<void> {
  await mainA()
  await mainB()
  await mainC()
}
