type Tag = { label: string, weight?: number }
type Doc = {
  title: string
  score: number
  draft: boolean
  tags: Tag[]
  meta: Record<string, number[]>
  parent: Doc | null
  note?: string
}

export function main(): void {
  const child: Doc = {
    title: "quote \" slash \\ tab \t nl \n <b>&amp; ñ 😀 \u0001",
    score: 0.1 + 0.2,
    draft: false,
    tags: [{ label: "a" }, { label: "b", weight: 2.5 }],
    // Record keys come out sorted in Go, in insertion order in JavaScript.
    meta: { a: [], z: [1, 2] },
    parent: null,
  }
  const doc: Doc = {
    title: "root",
    score: 1e21,
    draft: true,
    tags: [],
    meta: {},
    parent: child,
    note: "n",
  }
  console.log(JSON.stringify(doc))
  console.log(JSON.stringify([0 / 0, 1 / 0, -0, 1e-7, 123456789012, 5e-324]))
  console.log(JSON.stringify({ empty: "", list: [[1], [2, 3]], flag: true }))
  console.log(JSON.stringify("x y"), JSON.stringify(3), JSON.stringify(true))
}

type Flags = { a?: boolean | undefined, b?: number | null, c?: string }

export function printFlags(): void {
  const f: Flags = { a: true, c: "x" }
  console.log(JSON.stringify(f))
  const g: Flags = { b: 2 }
  console.log(JSON.stringify(g))
}
