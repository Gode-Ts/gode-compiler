// Assignments used as values: while ((m = re.exec(s)) !== null), xs[i++],
// a = b = 5, ++x and x++, compound assignments, inside && and ?:, and
// narrowing by a loop condition whose body assigns the name again.

type Node = { val: number; next: Node | null }

export function main(): void {
  const re = /(\w)(\d)/g
  const s = "a1 b2 c3"
  let m: RegExpExecArray | null
  while ((m = re.exec(s)) !== null) {
    console.log(m[1], m[2], m.index, re.lastIndex)
  }
  let i = 0
  const xs = [10, 20, 30]
  const ys: number[] = []
  while (i < xs.length) {
    ys.push(xs[i++])
  }
  console.log(ys, i)
  let a = 0
  let b = 0
  a = b = 5
  console.log(a, b, ++a, a++, a, --b, b--, b)
  let total = 0
  for (const x of xs) {
    console.log((total += x))
  }
  const counts: Record<string, number> = {}
  for (const w of ["x", "y", "x"]) {
    counts[w] = (counts[w] ?? 0) + 1
  }
  console.log(counts)
  let head: Node | null = { val: 1, next: { val: 2, next: null } }
  let sum = 0
  while (head !== null) {
    sum += head.val
    head = head.next
  }
  console.log(sum)
  let line: string | undefined
  const lines = ["one", "two"]
  let k = 0
  while ((line = lines[k++]) !== undefined) {
    console.log(line.toUpperCase(), k)
  }
  const o = { n: 1 }
  console.log(o.n++, o.n, (o.n *= 3), o)
  let found = 0
  if ((found = xs.indexOf(20)) >= 0) console.log("at", found)
  main2()
}



function build(n: number): Node | null {
  let head: Node | null = null
  for (let i = n; i > 0; i--) {
    head = { val: i, next: head }
  }
  return head
}

function main2(): void {
  let total = 0
  for (let n = build(4); n !== null; n = n.next) {
    total += n.val
  }
  console.log(total)
  let calls = 0
  const bump = (): number => (calls += 1)
  bump()
  bump()
  console.log(calls, bump())
  let a: number | null = null
  const ok = false
  if (ok && (a = 5) > 0) console.log("never")
  console.log(a)
  let b = 0
  const c = b > 100 || (b = 9) > 0
  console.log(b, c)
  const arr = [0, 0, 0, 0]
  let k = 0
  arr[k++] = 7
  arr[k++] = arr[k] = 3
  console.log(arr, k)
  let s = "x"
  const t = `${(s += "y")}-${s}`
  console.log(t, s)
  let n = 1
  const v = n > 0 ? (n *= 10) : (n = -1)
  console.log(v, n)
  let idx = 0
  const words = ["a", "b"]
  let w: string | undefined
  while ((w = words[idx++])) {
    console.log(w)
  }
}
