// Math functions and ** give V8's results bit for bit: Go's math package
// differs in the last digit for many of these inputs.

function inputs(): number[] {
  const xs: number[] = [0, -0, 0.5, 1, 2, 3, 10, 100, 1e-10, 1e10, 1e300, -1e300, 0.1, 0.7, 1.5, 2.5, 709.78, -745.1]
  let seed = 7
  for (let i = 0; i < 300; i++) {
    seed = (seed * 16807) % 2147483647
    const u = seed / 2147483647
    xs.push((u - 0.5) * 20, u * 1e6, (u - 0.5) * 1e-3, u + 0.5, 1 / (u + 0.001))
  }
  return xs
}

export function main(): void {
  const xs = inputs()
  const lines: string[] = []
  for (const x of xs) {
    lines.push([
      Math.sin(x), Math.cos(x), Math.tan(x), Math.exp(x), Math.log(Math.abs(x)), Math.log10(Math.abs(x)),
      Math.log2(Math.abs(x)), Math.log1p(Math.abs(x)), Math.expm1(x), Math.cbrt(x), Math.atan(x),
      Math.sinh(x), Math.cosh(x), Math.tanh(x), Math.asinh(x), Math.acosh(Math.abs(x) + 1), Math.atanh(x / (Math.abs(x) + 1)),
      Math.asin(Math.sin(x)), Math.acos(Math.cos(x)), Math.atan2(x, 1.5 - x),
      Math.pow(Math.abs(x), 1.37), Math.abs(x) ** -0.61, 1.0001 ** x, x ** 3,
    ].join(" "))
  }
  let acc = 1.1
  acc **= 7.3
  lines.push(String(acc), String(2 ** 0.5), String(10 ** -5), String(Math.pow(-8, 1 / 3)))
  console.log(lines.join("\n"))
}
