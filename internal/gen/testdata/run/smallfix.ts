// filter(Boolean), map(Number), map(String), split with a limit, and
// && / || of different types as a condition.
function wrap(text: string, width: number): string[] {
  const words = text.split(/\s+/).filter(Boolean)
  const lines: string[] = []
  let cur = ""
  for (const w of words) {
    if (cur && (cur + " " + w).length > width) {
      lines.push(cur)
      cur = w
    } else {
      cur = cur ? `${cur} ${w}` : w
    }
  }
  if (cur) lines.push(cur)
  return lines
}
function check(n: number | null): void {
  const s = "x"
  if (!(s && n !== null && n > 2) || (s.length && s === "y")) console.log("no")
  else console.log("yes")
}
export function main(): void {
  check(3)
  check(null)
  check(1)
  console.log(wrap("  the quick  brown fox jumps over the lazy dog ", 10))
  console.log("2026-12-08".split("-").map(Number), [1, 2.5].map(String), ["", "a", "", "b"].filter(Boolean), [0, 1, NaN, 2].filter(Boolean))
  console.log("a,b,c,d".split(",", 2), "a,b".split(",", 0), "a,b".split(",", 9), "abc".split("", 2))
  const n: number | null = Math.random() > 2 ? null : 1
  const s = "x"
  let i = 0
  while (s && i < 3) i++
  console.log(i, s.length > 0 && n !== null ? "both" : "not")
}
