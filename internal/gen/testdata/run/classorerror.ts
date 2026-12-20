// Client | Error, told apart by instanceof, and return reject(e) of an
// async function: reject's T is what the function returns.
class Client {
  constructor(readonly name: string) {}
  async count(): Promise<number> {
    return this.name.length
  }
}

class Failure extends Error {
  constructor(message: string, readonly code: string) {
    super(message)
  }
}

let ok = true

function getClient(): Client | Error {
  return ok ? new Client("alpha") : new Failure("no client", "E1")
}

function reject<T = never>(cause: unknown): Promise<T> {
  return Promise.reject(cause instanceof Error ? cause : new Error(String(cause)))
}

interface Hit {
  count: number
}

async function hit(): Promise<Hit> {
  const client = getClient()
  if (client instanceof Error) return reject(client)
  return { count: await client.count() }
}

async function name(): Promise<string> {
  const client = getClient()
  if (client instanceof Error) {
    return reject(client)
  }
  return client.name
}

interface Res<T> {
  ok: boolean
  value: T | null
  error: Error | null
}

function fromRes(r: Res<Client>): Client | Error {
  return r.ok && r.value ? r.value : r.error ?? new Error("empty")
}

function describeIt(x: Client | Error | null): string {
  if (x === null) return "none"
  if (x instanceof Client) return `client ${x.name}`
  return `error ${x.message}`
}

export async function main(): Promise<void> {
  console.log(describeIt(fromRes({ ok: true, value: new Client("beta"), error: null })))
  console.log(describeIt(fromRes({ ok: false, value: null, error: new Failure("down", "E2") })))
  console.log(describeIt(null))
  const items: (Client | Error)[] = [new Client("x"), new Error("y")]
  console.log(items.filter((i) => i instanceof Error).length)
  console.log((await hit()).count, await name())
  ok = false
  try {
    await hit()
  } catch (e) {
    console.log("hit failed", e instanceof Failure ? e.code : "?", e instanceof Error ? e.message : "")
  }
  const c = getClient()
  console.log(c instanceof Client, c instanceof Error)
}
