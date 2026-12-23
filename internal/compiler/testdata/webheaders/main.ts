export function main(): void {
  const h = new Headers({ "X-Trace": "a", "content-type": "text/plain" })
  h.append("x-trace", "b")
  h.append("Set-Cookie", "a=1")
  h.append("Set-Cookie", "b=2")
  console.log(JSON.stringify(Object.fromEntries(h)))
  console.log(JSON.stringify([...h.entries()]), JSON.stringify([...h.values()]))
  const merged = { "access-control-allow-origin": "*", ...Object.fromEntries(new Headers({ Vary: "Origin" })) }
  console.log(JSON.stringify(merged))
}
