// if (!m || !m.groups) continue, if (x?.y), if (!x?.y) return: the checks
// narrow x, and x.y, for the code they guard.
const RX = /(?<a>\d+)-(?<b>\d+)/
interface Cfg {
  port?: number
  name?: string
  inner?: { depth: number }
}
function show(c: Cfg | undefined): string {
  if (!c?.port) return "no port"
  const p: number = c.port
  if (c.name) return `${c.name}:${p + 1}`
  if (c?.inner) return `depth ${c.inner.depth}`
  return String(p)
}
export function main(): void {
  for (const line of ["1-2", "x", "30-4"]) {
    const m = RX.exec(line)
    if (!m || !m.groups) continue
    const g = m.groups
    console.log(Number(g.a) + Number(g.b))
  }
  const m2 = RX.exec("5-6")
  if (m2 && m2.groups) console.log(m2.groups.a)
  if (!m2?.groups) return
  console.log(m2.groups.b, m2.index)
  console.log(show(undefined), show({}), show({ port: 80, name: "web" }), show({ port: 1, inner: { depth: 3 } }), show({ port: 0 }))
}
