function describe(s: string): string {
  return `${s} len=${s.length} up=${s.toUpperCase()} trim=[${s.trim()}]`
}

export function main(): void {
  console.log(describe("  Hola  "))
  console.log(describe("ñandú"))
  console.log(describe("😀x"))
  const s = "hello world"
  console.log(s.slice(-5), s.slice(2, 4), s.substring(4, 1), s.charAt(1), s[0])
  console.log(s.indexOf("o"), s.lastIndexOf("o"), s.indexOf("z"), s.includes("wor"))
  console.log(s.startsWith("he"), s.endsWith("ld"), s.split(" ").join("|"))
  console.log(s.replace("o", "0"), s.replaceAll("o", "0"), "ab".repeat(3))
  console.log("5".padStart(3, "0"), "x".padEnd(4, "ab") + "|", "😀é".slice(1))
  console.log("a" + 1 + 2, 1 + 2 + "a", "n=" + 0.5, "b=" + true)
  console.log("b" > "a", "B" < "a", "abc" === "abc")
  console.log(build(4), build(0))
}

export function build(n: number): string {
  let out = "["
  let unused = ""
  for (let i = 0; i < n; i++) {
    if (i > 0) {
      out += ","
    }
    out += i * 1.5
    unused += "x"
  }
  out += "]"
  const len = out.length
  out = out + " len=" + len
  return out
}
