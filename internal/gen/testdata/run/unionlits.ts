// Members of a union that differ only in their discriminant's literal
// are different members.
type B = { kind: "a"; text: string } | { kind: "code"; lang: string; body: string } | { kind: "quote"; text: string } | { kind: "rule" }
function f(b: B): string {
  switch (b.kind) {
    case "a":
      return b.text
    case "code":
      return `${b.lang}${b.body}`
    case "quote":
      return b.text
    case "rule":
      return "-"
  }
}
export function main(): void {
  console.log(f({ kind: "quote", text: "q" }), f({ kind: "rule" }))
}
