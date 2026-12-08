// structuredClone keeps shared references among the copies; groupBy keys.
interface Node { id: number; tags: Set<string>; meta: Map<string, number[]>; at: Date; kids: Node[]; extra?: Record<string, string> }
export function main(): void {
  const leaf: Node = { id: 2, tags: new Set(["a"]), meta: new Map([["k", [1, 2]]]), at: new Date(0), kids: [] }
  const root: Node = { id: 1, tags: new Set(["r"]), meta: new Map(), at: new Date(86400000), kids: [leaf, leaf], extra: { x: "y" } }
  const c = structuredClone(root)
  c.kids[0].tags.add("b")
  c.kids[0].meta.get("k")!.push(3)
  c.extra!.x = "z"
  c.at.setUTCFullYear(2000)
  console.log(root, c, c.kids[0] === c.kids[1], c.kids[0] === leaf)
  const nums = [1, 2, 3, 4, 5, 6, 7]
  console.log(Object.groupBy(nums, (n) => n % 3), Map.groupBy(nums, (n) => n > 3))
  const words = ["x", "yy", "zz", "www"]
  const byLen = Object.groupBy(words, (w, i) => (i % 2 === 0 ? "even" : "odd"))
  console.log(byLen.even, byLen["odd"]?.length, Object.keys(byLen))
}
