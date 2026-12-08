// toExponential, with and without a number of digits; Object.values and
// Object.entries of objects whose properties have one type; object.
export function main(): void {
  const xs = [0, 1, -1, 2.5, 1.45, 123456, 0.000123, 1e21, -9.995e-7, 5e-324, 1.7976931348623157e308, 1 / 3, NaN, -Infinity]
  for (const x of xs) console.log(x.toExponential(), x.toExponential(0), x.toExponential(2), x.toExponential(5))
  const st: { mean: number; sd: number; min?: number; max?: number } = { mean: 1.5, sd: 0.25, max: 3 }
  console.log(Object.values(st), Object.entries(st).map(([k, v]) => `${k}=${v}`).join(" "))
  const o: object = { a: 1 }
  console.log(o, typeof o)
}
