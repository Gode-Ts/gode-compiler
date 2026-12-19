const key = Symbol.for("@app/metadata")
const local = Symbol("local")

interface Tagged {
  readonly name: string
  readonly tag: symbol
}

export function main(): void {
  const again = Symbol.for("@app/metadata")
  console.log(key === again, local === Symbol("local"), key !== local)
  console.log(String(key), String(local), String(Symbol()))
  console.log(key.description, local.description, Symbol().description)
  console.log(Symbol.keyFor(key), Symbol.keyFor(local))
  console.log(typeof key)
  console.log(key)
  const t: Tagged = { name: "a", tag: local }
  console.log(t)
  const tags: symbol[] = [key, local]
  console.log(tags.length, tags.includes(again))
  console.log(JSON.stringify(t), JSON.stringify([Symbol("y")]))
}
