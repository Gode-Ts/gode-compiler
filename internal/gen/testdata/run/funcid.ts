// Functions compare by identity: === and indexOf of handlers.
type Handler = (msg: string, n: number) => void
class Bus {
  private hs: Handler[] = []
  on(h: Handler): void { if (!this.hs.includes(h)) this.hs.push(h) }
  off(h: Handler): void {
    const i = this.hs.indexOf(h)
    if (i >= 0) this.hs.splice(i, 1)
  }
  offAll(h: Handler): void { this.hs = this.hs.filter((x) => x !== h) }
  emit(msg: string): void { this.hs.forEach((h, i) => h(msg, i)) }
  get count(): number { return this.hs.length }
}
const out: string[] = []
function loud(msg: string, _n: number): void { out.push(msg.toUpperCase()) }
function make(tag: string): Handler { return (m, n) => out.push(`${tag}${n}:${m}`) }
export function main(): void {
  const b = new Bus()
  const a = make("a")
  const c = make("c")
  b.on(a); b.on(loud); b.on(c); b.on(a); b.on(loud)
  console.log(b.count)
  b.emit("x")
  b.off(loud)
  b.emit("y")
  b.offAll(a)
  b.emit("z")
  console.log(out, a === c, a === a, make("q") === make("q"), loud === loud)
  let cur: Handler | undefined = a
  console.log(cur === a, cur !== c)
  cur = undefined
  console.log(cur === a)
}
