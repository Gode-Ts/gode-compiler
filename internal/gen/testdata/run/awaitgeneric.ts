// await r.json<T>(): the await of a generic method's call, through a subclass too.
class Req {
  body: string
  constructor(b: string) { this.body = b }
  async json<T>(): Promise<T> { return JSON.parse(this.body) as T }
}
class Req2 extends Req {}
export async function main() {
  const r = new Req('{"title":"x"}')
  const b = await r.json<{ title: string }>()
  console.log(b.title)
  const r2: Req = new Req2('{"title":"y"}')
  const c = await r2.json<{ title: string }>()
  console.log(c.title)
}
