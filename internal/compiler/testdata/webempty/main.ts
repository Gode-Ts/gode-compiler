function reply(ok: boolean): Response {
  if (!ok) {
    return Response.json({ ok: false, message: "no", suggestions: [], meta: { tags: [], page: 1 } }, { status: 503 })
  }
  return Response.json({ ok: true, suggestions: [] }, { status: 200 })
}

export async function main(): Promise<void> {
  const a = reply(true)
  const b = reply(false)
  console.log(a.status, await a.text())
  console.log(b.status, await b.text())
  console.log(JSON.stringify({ items: [], nested: { more: [] } }))
}
