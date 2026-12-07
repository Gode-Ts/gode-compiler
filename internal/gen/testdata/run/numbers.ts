function show(label: string, n: number): void {
  console.log(label, n, String(n), `${n}`)
}

export function main(): void {
  show("sum", 0.1 + 0.2)
  show("div", 7 / 2)
  const a = 7
  const b = 2
  show("vars", a / b)
  show("mod", -7 % 3)
  show("pow", 2 ** 10)
  show("big", 1e21)
  show("small", 0.0000001)
  show("nan", 0 / 0)
  show("inf", -1 / 0)
  show("round", Math.round(-2.5))
  show("round2", Math.round(2.5))
  show("floor", Math.floor(-1.5))
  show("min", Math.min(3, 1, 2))
  show("number", Number(" 42 "))
  show("number2", Number("4x"))
  show("hex", Number("0x1f"))
  show("parseInt", parseInt("12px"))
  show("parseInt16", parseInt("ff", 16))
  show("parseFloat", parseFloat("3.5e2abc"))
  let total = 0
  for (let i = 0; i < 5; i++) {
    total += i * 1.5
  }
  show("loop", total)
  let n = 10
  while (n > 1) {
    n = n % 2 === 0 ? n / 2 : n * 3 + 1
  }
  show("collatz", n)
  console.log(isNaN(Number("abc")), Boolean(0), Boolean(""), !!"x")
}
