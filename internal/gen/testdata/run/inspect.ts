// console.log writes objects, arrays, Maps and Dates as Node's
// util.inspect does.

type Item = { id: number; label: string; tags: string[]; note?: string; parent: Item | null }
type Wide = { alpha: string; beta: string; gamma: string; delta: string; epsilon: number }

export function main(): void {
  const root: Item = { id: 1, label: "root", tags: [], parent: null }
  const child: Item = { id: 2, label: "child", tags: ["a", "b"], note: "it's", parent: root }
  console.log(root)
  console.log(child)
  console.log([child, child])
  const nums: number[] = []
  for (let i = 0; i < 30; i++) {
    nums.push(i * i * (i % 3 === 0 ? -1 : 1))
  }
  console.log(nums)
  const many: number[] = []
  for (let i = 0; i < 120; i++) {
    many.push(i)
  }
  console.log(many)
  const words = ["apple", "banana", "cherry", "date", "elderberry", "fig", "grape", "honeydew", "kiwi"]
  console.log(words)
  console.log([1.5, -0, 1e21, 0.000001, 1e-7, NaN, -Infinity])
  const wide: Wide = { alpha: "aaaaaaaaaa", beta: "bbbbbbbbbb", gamma: "cccccccccc", delta: "dddddddddd", epsilon: 12345 }
  console.log(wide, [wide])
  const rec: Record<string, number> = { b: 1, "with space": 2, "10": 3, a_1: 4 }
  console.log(rec)
  const pairs: [string, number][] = [["x", 1], ["y", 2]]
  console.log(pairs)
  console.log({ deep: { more: { evenmore: { x: 1 } } }, list: [[[[1]]]] })
  console.log(["it's", 'say "hi"', "both ' and \" and `", "tab\there", "new\nline"])
  const long = "first line of a long text\nsecond line of the long text\nthird line"
  console.log([long], { long })
  console.log(new Date(0), [new Date(86400000)], { when: new Date(NaN) })
  const m = new Map<string, Item>()
  m.set("root", root)
  console.log(m, { m }, new Set(words))
  const grid: number[][] = [[1, 2, 3], [4, 5, 6], [7, 8, 9], [10, 11, 12], [13, 14, 15], [16, 17, 18], [19, 20, 21]]
  console.log(grid)
  const empty: Record<string, string> = {}
  const none: string[] = []
  console.log(empty, none, [none], { none })
  const maybe: Item | null = null
  const opt: Item | undefined = undefined
  console.log(maybe, opt, child.parent)
  const flags = [true, false, true, false, true, false, true, false]
  console.log(flags)
}
