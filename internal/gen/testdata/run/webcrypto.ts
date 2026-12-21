const uuidShape = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/

function newId(): string {
  return globalThis.crypto.randomUUID()
}

const deps = {
  randomId: () => crypto.randomUUID(),
}

export async function main(): Promise<void> {
  const a = newId()
  const b = deps.randomId()
  console.log(a.length, uuidShape.test(a), uuidShape.test(b), a !== b)
}
