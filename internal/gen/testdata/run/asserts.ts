// Type assertions: x as T (JSON.parse, unknown, T | null), as const,
// satisfies and the non-null assertion x!.

type Item = { id: number; name: string; tags?: string[] }
type Conf = { items: Item[]; limits: Record<string, number> }

function first(xs: Item[]): Item | undefined {
  return xs.find((x) => x.id > 0)
}

export function main(): void {
  const conf = JSON.parse('{"items":[{"id":1,"name":"a"},{"id":2,"name":"b","tags":["t"]}],"limits":{"z":1,"a":2}}') as Conf
  console.log(conf.items.length, conf.items[1].tags, conf.limits)
  const raw: unknown = JSON.parse('{"id":7,"name":"seven"}')
  const item = raw as Item
  console.log(item.id + 1, item.name, item)
  const n: unknown = 42
  console.log((n as number) * 2)
  const it = first(conf.items)!
  console.log(it.name)
  const m = new Map<string, number>([["a", 1]])
  console.log(m.get("a")! + 1)
  const re = /(\d+)/.exec("abc 123")!
  console.log(re[1], re.index)
  const names = ["x", "y"] as const
  console.log(names.length, names[0])
  const empty = [] as string[]
  empty.push("z")
  console.log(empty)
  const maybe: number | null = 3
  console.log(maybe as number)
  const cfg = { port: 80, host: "h" } satisfies { port: number; host: string }
  console.log(cfg.port, cfg)
  const xs = [3, 1, 2]
  console.log(xs.find((v) => v > 1)! * 10)
}
