class ClientError extends Error {
  constructor(message: string, readonly code: string) {
    super(message)
    this.name = "ClientError"
  }
}

interface Client {
  name: string
  fail: boolean
}

async function disconnect(c: Client): Promise<void> {
  if (c.fail) {
    throw new ClientError("cannot disconnect " + c.name, "E_" + c.name)
  }
}

async function load(id: number): Promise<string> {
  if (id % 2 === 0) {
    throw new Error("even " + id)
  }
  return "row" + id
}

export async function main(): Promise<void> {
  const clients: Client[] = [
    { name: "audit", fail: false },
    { name: "admin", fail: true },
    { name: "core", fail: true },
  ]
  const results = await Promise.allSettled(clients.map((client) => disconnect(client)))
  const failures = results.flatMap((result) => (result.status === "rejected" ? [result.reason] : []))
  console.log(results.length, failures.length, results.map((r) => r.status).join(","))
  for (const f of failures) {
    console.log(f instanceof ClientError ? f.code + " " + f.message : "other")
  }
  const loaded = await Promise.allSettled([load(1), load(2), load(3)])
  for (const r of loaded) {
    if (r.status === "fulfilled") {
      console.log("ok", r.value)
    } else {
      console.log("err", r.reason instanceof Error ? r.reason.message : "?")
    }
  }
}
