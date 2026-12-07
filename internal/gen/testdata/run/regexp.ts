// Regular expressions: literals, new RegExp, exec and test with lastIndex,
// match, matchAll, replace with $ patterns and functions, split, search,
// named groups, and how console.log and JSON write them.

export function main(): void {
  const re = /(\d+)-(\d+)/
  console.log(re.test("a 12-34 b"), re.source, re.flags, re.global, String(re), `${re}`)
  const m = re.exec("a 12-34 b")
  console.log(m)
  if (m) {
    console.log(m[0], m[1], m[2], m.index, m.input, m.length)
  }
  const g = /o/g
  console.log("foo boo".match(g), "xyz".match(g), "foo".search(/o/), "foo".search(/z/))
  console.log("a1b22c333".replace(/\d+/g, "<$&>"), "a1b22c333".replace(/\d+/, "[$`|$']"))
  console.log("John Smith".replace(/(\w+)\s(\w+)/, "$2, $1"))
  console.log("2024-05-06".replace(/(?<y>\d+)-(?<m>\d+)-(?<d>\d+)/, "$<d>/$<m>/$<y>"))
  const d = /(?<y>\d+)-(?<m>\d+)(-(?<d>\d+))?/.exec("2024-05")
  console.log(d)
  console.log(d?.groups?.y, d?.groups)
  console.log("a, b,c ,  d".split(/\s*,\s*/), "abc".split(/(b)/), "abc".split(/x*/), "".split(/x/), "a1b2c3".split(/\d/, 2))
  console.log("aaa".replace(/a*?/g, "-"), "ab".match(/a|/g), "abc".replace(/x*/g, "-"))
  for (const mm of "k1=v1;k2=v2".matchAll(/(\w+)=(\w+)/g)) {
    console.log(mm[1], mm[2], mm.index)
  }
  console.log("hello world".replace(/o/g, (s) => s.toUpperCase()))
  console.log("x1y2".replace(/(\d)/g, (s, d, off) => `[${d}@${off}]`))
  const w = /\bfoo\b/g
  const text = "foo foobar barfoo foo"
  let count = 0
  while (true) {
    const r = w.exec(text)
    if (!r) break
    count++
    console.log(r.index, w.lastIndex)
  }
  console.log(count)
  const dyn = new RegExp("a/b", "gi")
  console.log(dyn, dyn.source, dyn.flags, "A/B a/b".match(dyn))
  console.log(new RegExp(""), /\s+/.test(" "), /^\w+$/m.test("x\nyy"), /./.test("\n"), /./s.test("\n"))
  console.log({ re: /x/i, list: [/a/, /b/g] })
  console.log("ümlaut café".replace(/é/, "e"), "😀a😀b".match(/[ab]/g), "😀a😀b".search(/b/))
  console.log("aBc".replace(/b/i, "X"), "x".replace("x", "$&$&"), "abab".replaceAll("b", "[$&]"), "ab".replaceAll("", "-"))
  try {
    console.log(new RegExp("(", ""))
  } catch (e) {
    console.log(e.message)
  }
  try {
    console.log(new RegExp("a", "gg"))
  } catch (e) {
    console.log(e.message)
  }
}
