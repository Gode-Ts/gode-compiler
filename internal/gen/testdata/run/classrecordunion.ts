class Bag {
  list: string[][] = []

  constructor(init?: BagInit) {
    if (init instanceof Bag) {
      for (const kv of init.list) {
        this.list.push([kv[0], kv[1]])
      }
    } else if (init !== undefined) {
      for (const k of Object.keys(init)) {
        this.list.push([k, init[k]])
      }
    }
  }

  get(name: string): string | null {
    const kv = this.list.find((p) => p[0] === name)
    return kv ? kv[1] : null
  }
}

type BagInit = Bag | Record<string, string>

interface SendInit {
  status?: number
  headers?: BagInit
}

function send(body: string, init: SendInit = {}): string {
  const h = new Bag(init.headers)
  const kind = init.headers instanceof Bag ? "bag" : init.headers === undefined ? "none" : "record"
  return `${init.status ?? 200} ${kind} ${JSON.stringify(h.list)} ${body}`
}

function json(body: unknown, status: number, headers: BagInit = {}): string {
  return send(JSON.stringify(body), { status, headers })
}

export async function main(): Promise<void> {
  const a = new Bag({ x: "1", y: "2" })
  const b = new Bag(a)
  b.list.push(["z", "3"])
  console.log(JSON.stringify(a.list), JSON.stringify(b.list), new Bag().list.length, b.get("z"), b.get("w"))
  const cors: Record<string, string> = { "access-control-allow-origin": "*" }
  const headers = new Bag(cors)
  console.log(send("a", { headers }))
  console.log(send("b", { status: 201, headers: cors }))
  console.log(send("c"))
  console.log(json({ ok: false }, 400))
  console.log(json({ ok: true }, 200, headers))
  console.log(json({ ok: true }, 200, { "x-id": "7" }))
}
