// A class that implements a generic interface is that interface of
// unknowns too, as TypeScript reads methods; and an object made of it
// is still an instance of the class.
interface Handler<I, R> {
  execute(input: I): R
}

class Lengths implements Handler<string, number> {
  execute(s: string): number {
    return s.length
  }
}

type HandlerClass = new (...args: any[]) => Handler<unknown, unknown>

function make(c: HandlerClass): Handler<unknown, unknown> {
  return new c()
}

export function main(): void {
  const h: Handler<unknown, unknown> = new Lengths()
  console.log(h.execute("abc"))
  const all: HandlerClass[] = [Lengths]
  console.log(all.map((c) => c.name).join(","))
  console.log(make(Lengths).execute("hello"))
  const u: unknown = h
  console.log(u instanceof Lengths, h instanceof Lengths)
  const opts: { handler?: Handler<unknown, unknown> } = { handler: new Lengths() }
  const back: unknown = opts.handler
  console.log(back instanceof Lengths, (back as Lengths).execute("four"))
  console.log(JSON.stringify(h), h)
}
