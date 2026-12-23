// (await request.json().catch(() => ({}))) as T: T is what the call the
// catch follows resolves to.
async function read(request: Request): Promise<Record<string, unknown>> {
  const body = (await request.json().catch(() => ({}))) as Record<string, unknown>
  return body
}

export async function main(): Promise<void> {
  const good = await read(new Request("http://x.test/", { method: "POST", body: JSON.stringify({ a: 1, b: "dos" }) }))
  const bad = await read(new Request("http://x.test/", { method: "POST", body: "{nope" }))
  console.log(JSON.stringify(good), JSON.stringify(bad))
}
