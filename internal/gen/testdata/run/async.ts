type Account = { id: string, balance: number }

const accounts: Record<string, Account> = {}
let operations = 0

async function open(id: string, initial: number): Promise<Account> {
  const acc: Account = { id, balance: initial }
  accounts[id] = acc
  operations++
  return acc
}

async function square(n: number): Promise<number> {
  if (n < 0) {
    throw new Error("negative " + n)
  }
  return n * n
}

async function withdraw(id: string, amount: number): Promise<number> {
  const acc = accounts[id] ?? null
  if (acc === null) {
    throw new Error("no account " + id)
  }
  if (acc.balance < amount) {
    throw new Error("insufficient funds in " + id)
  }
  acc.balance -= amount
  operations++
  return acc.balance
}

export async function main(): Promise<void> {
  const [a, b] = await Promise.all([square(3), square(4)])
  console.log("squares", a, b)
  const [x, y] = await Promise.all([open("x", 10), open("y", 5)])
  console.log("opened", x.id, y.balance, operations)
  console.log("left", await withdraw("x", 3))
  try {
    await withdraw("y", 50)
  } catch (e) {
    console.log("error:", e.message)
  }
  try {
    const [p, q] = await Promise.all([square(2), square(-1)])
    console.log("not reached", p, q)
  } catch (e) {
    console.log("error:", e.message)
  }
  try {
    await withdraw("z", 1)
  } catch (e) {
    console.log("error:", e.message)
  }
  console.log("operations", operations)
}
