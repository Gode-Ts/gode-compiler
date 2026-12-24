// A method with no result type that returns an async method's call of a
// field, return this.gcp.summary(): an async method of what it returns.
interface Summary {
  readonly total: number
}

interface CloudPort {
  summary(): Promise<Summary>
  logs(input: { limit: number }): Promise<string[]>
}

class RestAdapter {
  async summary(): Promise<Summary> {
    return { total: 3 }
  }

  async logs(input: { limit: number }): Promise<string[]> {
    return ["a", "b", "c"].slice(0, input.limit)
  }
}

class CloudAdapter implements CloudPort {
  private readonly rest = new RestAdapter()

  summary() {
    return this.rest.summary()
  }

  logs(input: Parameters<CloudPort["logs"]>[0]) {
    return this.rest.logs(input)
  }
}

async function show(port: CloudPort): Promise<void> {
  console.log((await port.summary()).total, (await port.logs({ limit: 2 })).join(","))
}

export async function main(): Promise<void> {
  const adapter = new CloudAdapter()
  console.log((await adapter.summary()).total)
  await show(adapter)
}
