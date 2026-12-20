// declare global { var x }: a value kept on globalThis, as a client cache.
declare global {
  // eslint-disable-next-line no-var
  var __clients: Record<string, string> | undefined
}

function client(key: string): string {
  if (!globalThis.__clients) {
    globalThis.__clients = {}
  }
  const existing = globalThis.__clients[key]
  if (existing) {
    return `cached ${existing}`
  }
  globalThis.__clients[key] = `client-${key}`
  return `new ${globalThis.__clients[key]}`
}

export function main(): void {
  console.log(client("a"))
  console.log(client("a"))
  console.log(client("b"))
  console.log(Object.keys(globalThis.__clients ?? {}).join(","))
}

export {}
