// A property of an object literal that may only be null is there, null:
// JSON and console.log write it; one that may be undefined is left out.
function show(v: unknown): string {
  return JSON.stringify(v)
}

export function main(): void {
  unknowns()
  const owner: string | null = null
  const a = { owner: null as string | null }
  console.log(JSON.stringify(a), show({ owner: null as string | null }), show({ owner }), show({ x: 1, owner: owner }))
  console.log(a, { n: 2, owner })
  const found = { miss: owner }
  console.log(found, JSON.stringify(found))
  const named = { owner: "ana" as string | null }
  console.log(named.owner === null, a.owner === null, JSON.stringify(named))
}

const top: unknown = null

export function unknowns(): void {
  const nothing: unknown = null
  let maybe: unknown = null
  const o = { a: nothing, b: 1 }
  console.log(JSON.stringify(o), o, nothing === null, o.a === null, maybe === null, top === null)
  maybe = 2
  console.log(maybe, JSON.stringify({ top }))
}
