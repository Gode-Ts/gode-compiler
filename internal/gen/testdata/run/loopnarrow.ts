// The condition of while and for narrows the body and for's step even
// when they assign the name: the statements after an assignment see it
// nullable again. A const arrow with its types written may call itself.
const prev: Record<string, string | undefined> = { c: "b", b: "a" }
export function main(): void {
  const path: string[] = []
  for (let cur: string | undefined = "c"; cur !== undefined; cur = prev[cur]) path.unshift(cur)
  console.log(path)
  let n: number | null = 5
  while (n !== null) {
    console.log(n * 2)
    n = n > 1 ? n - 2 : null
    if (n !== null) n += 0
  }
  let s: string | undefined = "a"
  for (; s !== undefined && s.length < 4; ) {
    s += "b"
    const f = () => s
    console.log(s, f())
    if (s.length === 3) s = undefined
  }
  console.log(n, s)
  const fib = (k: number): number => (k < 2 ? k : fib(k - 1) + fib(k - 2))
  const seen = new Map<string, Set<string>>([["a", new Set(["b"])], ["b", new Set(["c"])]])
  const walk = (from: string, depth: number): string[] => {
    const out = [from]
    for (const to of seen.get(from) ?? []) out.push(...walk(to, depth + 1))
    return out
  }
  console.log(fib(15), walk("a", 0), [...(seen.get("zz") ?? [])].length)
}
