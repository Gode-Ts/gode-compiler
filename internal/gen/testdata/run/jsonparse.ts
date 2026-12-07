// JSON.parse reads its value as the type expected of it, or as unknown.

type Item = { id: number; tags: string[]; note?: string }
type Conf = { name: string; port: number; debug: boolean; items: Item[]; limits: Record<string, number>; pair: [string, number] }

function load(text: string): Conf {
  return JSON.parse(text)
}

function count(text: string): number {
  const xs: number[] = JSON.parse(text)
  return xs.length
}

export function main(): void {
  const conf = load('{"name":"api","port":8080,"debug":false,"items":[{"id":1,"tags":["a"]},{"id":2,"tags":[],"note":"x"}],"limits":{"z":1,"a":2},"pair":["k",3]}')
  console.log(conf.name, conf.port + 1, conf.debug, conf.items.length, conf.items[1].note, conf.items[0].note)
  console.log(Object.keys(conf.limits).join(","), conf.pair[0], conf.pair[1])
  console.log(conf)
  console.log(count("[1, 2, 3]"))
  const u: unknown = JSON.parse('{"b": [1, {"c": null}], "a": "x", "n": -0, "big": 1e400}')
  console.log(u, JSON.stringify(u))
  const s: string = JSON.parse('"text \\u00e9"')
  const n: number = JSON.parse(" 12.5e1 ")
  console.log(s, n)
  try {
    load('{"name": "api", "port": }')
  } catch (e) {
    console.log("caught:", e.message)
  }
  try {
    count("[1, 2")
  } catch (e) {
    console.log("caught:", e.message)
  }
}
